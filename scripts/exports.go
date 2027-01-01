// Package scripts embeds the reporter in the single binary used for 1Panel releases.
package scripts

import _ "embed"

//go:embed export_metrics.py
var ExportMetrics string
