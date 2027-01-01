package main

import (
	"fmt"
	"os"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/bootstrap"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/perf"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "export-metrics" {
		if err := exportMetrics(os.Args[2:], os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	perf.Warmup()
	app := bootstrap.New()
	app.Run()
}
