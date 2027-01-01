package main

import (
	"archive/tar"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/config"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/database"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/reports"
)

// Runs as a separate CLI process, without router, migrations or workers.
func exportMetrics(args []string, out io.Writer) error {
	// The on-host reporter opens the minute files itself, so it only needs
	// the business snapshot and configured directory. Keep the offline tar CLI.
	var mode string
	if len(args) == 3 && (args[0] == "--report-data" || args[0] == "--summary-data") {
		mode, args = args[0], args[1:]
	}
	if len(args) != 2 {
		return fmt.Errorf("用法: gojxust export-metrics [--report-data|--summary-data] YYYY-MM-DD YYYY-MM-DD")
	}
	from, through, err := reports.DateRange(args[0], args[1])
	if err != nil {
		return err
	}
	cfg := config.NewConfig()
	if cfg.MetricsDir() == "" {
		return fmt.Errorf("请配置 LOG_DIR")
	}
	db, err := database.NewDatabase(cfg)
	if err != nil {
		return err
	}
	pool, err := db.DB()
	if err != nil {
		return err
	}
	defer pool.Close()
	summary, err := reports.ReadBusiness(context.Background(), db, args[0], args[1], mode == "--summary-data")
	if err != nil {
		return err
	}
	if mode != "" {
		summary.LogDir = cfg.MetricsDir()
		return json.NewEncoder(out).Encode(summary)
	}
	data, err := json.Marshal(summary)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(out)
	if err := tw.WriteHeader(&tar.Header{Name: "business.json", Mode: 0600, Size: int64(len(data))}); err != nil {
		return err
	}
	if _, err := tw.Write(data); err != nil {
		return err
	}
	for d := from; !d.After(through); d = d.AddDate(0, 0, 1) {
		for _, prefix := range [...]string{"metrics-", "bridge-metrics-", "issues-", "bridge-issues-"} {
			name := prefix + d.Format(time.DateOnly) + ".jsonl.gz"
			if err := copyArchive(tw, filepath.Join(cfg.MetricsDir(), name)); err != nil {
				return err
			}
		}
	}
	return tw.Close()
}

func copyArchive(tw *tar.Writer, path string) error {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return err
	}
	if !stat.Mode().IsRegular() {
		return fmt.Errorf("invalid archive %s", path)
	}
	if err := tw.WriteHeader(&tar.Header{Name: stat.Name(), Mode: 0600, Size: stat.Size()}); err != nil {
		return err
	}
	_, err = io.CopyN(tw, f, stat.Size())
	return err
}
