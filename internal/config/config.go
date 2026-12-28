package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
	"gopkg.in/yaml.v3"
)

const configFileName = "yqlx-config.yaml"

type Runtime struct {
	RunningLevel string `yaml:"running_level" env:"ENV_RUNNING_LEVEL" envDefault:"info"`
	LogFormat    string `yaml:"log_format" env:"ENV_LOG_FORMAT" envDefault:""`
	// Deprecated: 仅兼容旧部署，新配置使用 ENV_RUNNING_LEVEL / running_level。
	GinMode string `yaml:"gin_mode,omitempty" env:"GIN_MODE"`
}

func (r Runtime) Level() string {
	return strings.ToLower(strings.TrimSpace(r.RunningLevel))
}

// Mode 将运行级别映射到应用和 Gin 共用的模式。旧部署可能在 release 下单独开启 debug 日志。
func (r Runtime) Mode() string {
	level := r.Level()
	legacy := strings.ToLower(strings.TrimSpace(r.GinMode))
	switch {
	case level == constant.RuntimeRelease || legacy == constant.RuntimeRelease:
		return constant.RuntimeRelease
	case level == constant.RuntimeDebug || level == constant.RuntimeTest:
		return level
	case legacy == constant.RuntimeTest:
		return constant.RuntimeTest
	default:
		return constant.RuntimeDebug
	}
}

func (r Runtime) IsRelease() bool {
	return r.Mode() == constant.RuntimeRelease
}

type Config struct {
	Runtime `yaml:",inline"`

	Database `yaml:"database"`
	Redis    `yaml:"redis"`
	MinIO    `yaml:"minio"`
	LLM      `yaml:"llm"`

	// 仅用于验证迁移前签发的 JWT。新会话无需签名密钥。
	JWTSecret          string        `yaml:"jwt_secret" env:"JWT_SECRET"`
	RefreshTokenSecret string        `yaml:"refresh_token_secret" env:"REFRESH_TOKEN_SECRET" envDefault:""`
	AccessTokenTTL     time.Duration `yaml:"access_token_ttl" env:"ACCESS_TOKEN_TTL" envDefault:"2h"`
	RefreshTokenTTL    time.Duration `yaml:"refresh_token_ttl" env:"REFRESH_TOKEN_TTL" envDefault:"720h"`
	AdminOrigins       []string      `yaml:"admin_origins" env:"ADMIN_ORIGINS" envSeparator:","`
	TrustedProxies     []string      `yaml:"trusted_proxies" env:"TRUSTED_PROXIES" envSeparator:","`
	ServerPort         string        `yaml:"server_port" env:"SERVER_PORT" envDefault:"8085"`
	HTTPOnly           bool          `yaml:"http_only" env:"GOJXUST_HTTP_ONLY"`
	WechatAppID        string        `yaml:"wechat_app_id" env:"WECHAT_APP_ID"`
	WechatAppSecret    string        `yaml:"wechat_app_secret" env:"WECHAT_APP_SECRET" envDefault:""`
	InitRbac           bool          `yaml:"init_rbac" env:"INIT_RBAC" envDefault:"false"`

	// Upyun/CDN Token 防盗链配置（旧又拍云签名仍走这组，切流期间不要改）
	UpyunTokenSecret string `yaml:"upyun_token_secret" env:"UPYUN_TOKEN_SECRET" envDefault:""`
	CdnBaseURL       string `yaml:"cdn_base_url" env:"CDN_BASE_URL" envDefault:""`

	// 本地图片：磁盘目录 + 对外 URL。不设 ImageBaseURL 时用 Scheme://Host/images
	ImageDir        string `yaml:"image_dir" env:"IMAGE_DIR" envDefault:"/opt/gojxust/images"`
	ImageBaseURL    string `yaml:"image_base_url" env:"IMAGE_BASE_URL" envDefault:""`
	ImageMaxBytes   int64  `yaml:"image_max_bytes" env:"IMAGE_MAX_BYTES" envDefault:"5242880"`
	ImageSignSecret string `yaml:"image_sign_secret" env:"IMAGE_SIGN_SECRET" envDefault:""`

	// Tencent CLS 配置
	ClsEnable    bool   `yaml:"cls_enable" env:"CLS_ENABLE" envDefault:"false"`
	ClsSecretID  string `yaml:"cls_secret_id" env:"CLS_SECRET_ID"`
	ClsSecretKey string `yaml:"cls_secret_key" env:"CLS_SECRET_KEY"`
	ClsEndpoint  string `yaml:"cls_endpoint" env:"CLS_ENDPOINT" envDefault:"ap-guangzhou.cls.tencentcs.com"`
	ClsTopicID   string `yaml:"cls_topic_id" env:"CLS_TOPIC_ID"`

	// SyncWorkerBatchSize 默认每轮处理一个批次。显式设为 0 时连续分批消费到队列为空。
	SyncWorkerBatchSize int `yaml:"sync_worker_batch_size" env:"SYNC_WORKER_BATCH_SIZE"`

	// For minio signature and correct reverse proxy configuration
	Host   string `yaml:"host" env:"HOST" envDefault:"localhost:8085"` // The port is usually the same as the ServerPort.
	Scheme string `yaml:"scheme" env:"SCHEME" envDefault:"http"`

	// MCP 对外域名。配置后 /api/mcp 只在该 Host 上提供，业务 API 域名不再暴露 MCP。
	MCPHost   string `yaml:"mcp_host" env:"MCP_HOST" envDefault:""`
	MCPScheme string `yaml:"mcp_scheme" env:"MCP_SCHEME" envDefault:""`
}

// GlobalConfig is a singleton instance of Config that can be accessed globally.
var GlobalConfig = sync.OnceValue[*Config](func() *Config {
	cfg := &Config{SyncWorkerBatchSize: constant.MaxTaskBatchSize}
	if err := load(cfg); err != nil {
		panic(err.Error())
	}
	cfg.AdminOrigins = normalizeAdminOrigins(cfg.AdminOrigins)
	cfg.TrustedProxies = normalizeTrustedProxies(cfg.TrustedProxies)
	return cfg
})

func normalizeTrustedProxies(values []string) []string {
	var proxies []string
	for _, raw := range values {
		if proxy := strings.TrimSpace(raw); proxy != "" {
			proxies = append(proxies, proxy)
		}
	}
	return proxies
}

// 只规范化配置值，浏览器提交的 Origin 仍须精确匹配。
func normalizeAdminOrigins(values []string) []string {
	var origins []string
	for _, raw := range values {
		value := strings.TrimRight(strings.TrimSpace(raw), "/")
		u, err := url.Parse(value)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || value != "https://"+u.Host ||
			strings.Contains(u.Host, "*") || strings.HasSuffix(u.Host, ":") {
			continue
		}
		if port := u.Port(); port != "" {
			n, err := strconv.ParseUint(port, 10, 16)
			if err != nil || n == 0 {
				continue
			}
		}
		origins = append(origins, value)
	}
	return origins
}

// GlobalRuntime is a singleton instance of Runtime used by low-level packages that
// need process settings without requiring the full application config.
var GlobalRuntime = sync.OnceValue[*Runtime](func() *Runtime {
	cfg := &Runtime{}
	if err := load(cfg); err != nil {
		panic(err.Error())
	}
	return cfg
})

type Database struct {
	DBHost         string `yaml:"db_host" env:"DB_HOST" envDefault:"localhost"`
	DBPort         string `yaml:"db_port" env:"DB_PORT" envDefault:"3306"`
	DBUsername     string `yaml:"db_username" env:"DB_USERNAME" envDefault:"root"`
	DBPassword     string `yaml:"db_password" env:"DB_PASSWORD" envDefault:""`
	DBName         string `yaml:"db_name" env:"DB_NAME" envDefault:"gojxust"`
	DBMaxOpenConns int    `yaml:"db_max_open_conns" env:"DB_MAX_OPEN_CONNS"`
}
type Redis struct {
	RedisHost     string `yaml:"redis_host" env:"REDIS_HOST" envDefault:"localhost"`
	RedisPort     int    `yaml:"redis_port" env:"REDIS_PORT" envDefault:"6379"`
	RedisPassword string `yaml:"redis_password" env:"REDIS_PASSWORD" envDefault:""`
	RedisDB       int    `yaml:"redis_db" env:"REDIS_DB" envDefault:"0"`
}
type MinIO struct {
	MinIOEndpoint  string `yaml:"minio_endpoint" env:"MINIO_ENDPOINT" envDefault:"localhost:9000"`
	MinIOAccessKey string `yaml:"minio_access_key" env:"MINIO_ACCESS_KEY" envDefault:"minioadmin"`
	MinIOSecretKey string `yaml:"minio_secret_key" env:"MINIO_SECRET_KEY" envDefault:"minioadmin"`
	MinIOUseSSL    bool   `yaml:"minio_use_ssl" env:"MINIO_USE_SSL" envDefault:"false"`
	BucketName     string `yaml:"bucket_name" env:"BUCKET_NAME" envDefault:"yqlx"`
}

type LLM struct {
	RAGFlowMCPURL string `yaml:"ragflow_mcp_url" env:"RAGFLOW_MCP_URL" envDefault:""` // e.g., "http://localhost:8080/mcp/sse"
	RAGFlowAPIKey string `yaml:"ragflow_api_key" env:"RAGFLOW_API_KEY" envDefault:""`
	Model         string `yaml:"llm_model" env:"LLM_MODEL" envDefault:"gpt-4"`
	APIKey        string `yaml:"llm_api_key" env:"LLM_API_KEY" envDefault:""`
	BaseURL       string `yaml:"llm_base_url" env:"LLM_BASE_URL" envDefault:""`
}

// NewConfig initializes and return the configuration by reading environment variables.
//
//	If the configuration has already been initialized, it returns the existing instance.
var NewConfig = GlobalConfig

// NewRuntime initializes and returns runtime-only configuration.
var NewRuntime = GlobalRuntime

var loadDotEnvOnce sync.Once

func load[T any](cfg *T) error {
	loadDotEnvOnce.Do(func() {
		_ = godotenv.Load()
	})

	info, err := os.Stat(configFileName)
	if err == nil {
		if info.IsDir() {
			return fmt.Errorf("config path %q is a directory", configFileName)
		}
		file, err := os.Open(configFileName)
		if err != nil {
			return fmt.Errorf("failed to open config file: %w", err)
		}
		defer file.Close()
		if err := yaml.NewDecoder(file).Decode(cfg); err != nil {
			return fmt.Errorf("failed to parse config file: %w", err)
		}
		return nil
	}
	if !os.IsNotExist(err) {
		return fmt.Errorf("failed to stat config file: %w", err)
	}
	if err := env.Parse(cfg); err != nil {
		return fmt.Errorf("failed to parse environment variables: %w", err)
	}
	return nil
}

// MCPEndpointURL 外部 MCP 客户端应使用的 Streamable HTTP 地址。
// 配置了 MCP_HOST 时走独立域名；未配置时回落到业务 HOST（本地开发）。
func (c *Config) MCPEndpointURL() string {
	if c == nil {
		return "http://localhost/api/mcp"
	}
	host := strings.TrimSpace(c.MCPHost)
	scheme := strings.TrimSpace(c.MCPScheme)
	if host == "" {
		host = strings.TrimSpace(c.Host)
	}
	if scheme == "" {
		if strings.TrimSpace(c.MCPHost) != "" {
			scheme = "https"
		} else {
			scheme = strings.TrimSpace(c.Scheme)
		}
	}
	if scheme == "" {
		scheme = "http"
	}
	if host == "" {
		host = "localhost"
	}
	return scheme + "://" + host + "/api/mcp"
}
