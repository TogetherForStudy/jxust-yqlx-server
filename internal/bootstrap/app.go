package bootstrap

import (
	"context"
	"errors"
	"net/http"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/config"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/database"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/metrics"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/router"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/scheduler"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/services"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/worker"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// App 封装了应用的全部基础设施组件及其生命周期。
type App struct {
	cfg           *config.Config
	db            *gorm.DB
	scheduler     *scheduler.Scheduler
	materials     *services.MaterialService
	workerManager *worker.WorkerManager
	workerCancel  context.CancelFunc
	statsWG       sync.WaitGroup
	statsCancel   context.CancelFunc
}

// New 按依赖顺序初始化所有组件并返回 App 实例。
// 任何关键组件初始化失败都会通过 logger.Fatalf 终止进程。
func New() *App {
	cfg := config.NewConfig()

	db, err := database.NewDatabase(cfg)
	if err != nil {
		logger.Fatalf("Failed to initialize database: %v", err)
	}

	app := &App{cfg: cfg, db: db, materials: services.NewMaterialService(db)}
	// 发布期间的临时实例只接收 HTTP。队列仍写入共享 Redis，由主实例恢复消费。
	if cfg.HTTPOnly {
		cfg.InitRbac = false
		InitRedisCache(cfg)
		app.startStats()
		return app
	}

	if err := database.AutoMigrate(db); err != nil {
		logger.Fatalf("Failed to migrate database: %v", err)
	}
	InitRedisCache(cfg)
	InitProjectRedisDataAsync(db)

	// 定时任务和 API 共享同一份榜单，热度重算后立即失效。
	app.scheduler = scheduler.NewScheduler(db, app.materials)
	if err := app.scheduler.Start(); err != nil {
		logger.Fatalf("Failed to start scheduler: %v", err)
	}

	workerManager := InitializeWorkers(db)
	// Recover the previous process before the worker can accept another batch.
	app.workerManager = workerManager
	app.startStats()
	workerCtx, workerCancel := context.WithCancel(context.Background())
	if err := workerManager.StartAll(workerCtx); err != nil {
		logger.Fatalf("Failed to start workers: %v", err)
	}
	app.workerCancel = workerCancel
	return app
}

func (a *App) startStats() {
	ctx, cancel := context.WithCancel(context.Background())
	a.statsCancel = cancel
	archive := a.openArchive()
	a.statsWG.Go(func() { a.reportRuntimeStats(ctx, archive) })
}

func (a *App) openArchive() *metrics.Archive {
	archive := metrics.NewArchive(a.cfg.MetricsDir(), a.cfg.HTTPOnly)
	if archive != nil {
		if err := archive.Start(&metrics.Default); err != nil {
			logger.Errorf("Cannot open metrics archive: %v", err)
			return nil
		}
	}
	return archive
}

// Run 启动HTTP服务器并阻塞等待关闭信号，收到信号后执行优雅关闭。
func (a *App) Run() {
	gin.SetMode(a.cfg.Mode())

	r := router.NewRouter(a.db, a.cfg, a.materials)

	port := a.cfg.ServerPort
	if port == "" {
		port = "8085"
	}

	server := &http.Server{Addr: ":" + port, Handler: r.Handler()}
	quit, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Infof("Server starting on port %s", port)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Fatalf("Failed to start server: %v", err)
		}
	}()

	<-quit.Done()
	logger.Info("Server is shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		logger.Warnf("HTTP shutdown: %v", err)
	}
	a.Shutdown()
}

// Shutdown 按依赖逆序优雅关闭所有组件。
func (a *App) Shutdown() {
	if a.scheduler != nil {
		a.scheduler.Stop()
		logger.Info("Stopping workers...")
		a.workerCancel()
		if err := a.workerManager.StopAll(10 * time.Second); err != nil {
			logger.Warnf("Worker shutdown error: %v", err)
		}
	}

	a.statsCancel()
	a.statsWG.Wait()
	logger.Info("Server shutdown complete")
	logger.ShutdownLogger()
}
