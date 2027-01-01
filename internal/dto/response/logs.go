package response

import "github.com/TogetherForStudy/jxust-yqlx-server/internal/metrics"

type LogHTTP struct {
	Requests       int64    `json:"requests"`
	ClientErrors   int64    `json:"client_errors"`
	ServerErrors   int64    `json:"server_errors"`
	BusinessErrors int64    `json:"business_errors"`
	Slow           int64    `json:"slow"`
	Bytes          int64    `json:"bytes"`
	AverageMS      *float64 `json:"average_ms"`
	P95MS          *int64   `json:"p95_ms"`
	P99MS          *int64   `json:"p99_ms"`
}

type LogTraffic struct {
	LogHTTP
	Minutes int    `json:"minutes"`
	PeakQPS int    `json:"peak_qps"`
	PeakAt  string `json:"peak_at"`
}

type LogPeriod struct {
	LogHTTP
	Site        LogTraffic  `json:"site"`
	MiniProgram *LogTraffic `json:"mini_program"`
	MCP         LogHTTP     `json:"mcp"`
	Minutes     int         `json:"minutes"`
	PeakQPS     int         `json:"peak_qps"`
	PeakAt      string      `json:"peak_at"`
	Practice    int64       `json:"practice"`
	Study       int64       `json:"study"`
	Reviewers   *int        `json:"reviewers"`
	Omitted     int         `json:"omitted"`
}

type LogSummary struct {
	LogPeriod
	Active   int64    `json:"active"`
	Signups  int64    `json:"signups"`
	Accuracy *float64 `json:"accuracy"`
	Answers  int64    `json:"answers"`
	Correct  int64    `json:"correct"`
}

type LogOverview struct {
	Recovered         int        `json:"recovered"`
	JournalErrors     int        `json:"journal_errors"`
	OmittedOperations int        `json:"omitted_operations"`
	MissingMinutes    int        `json:"missing_minutes"`
	ArchiveBytes      int64      `json:"archive_bytes"`
	ArchiveBudget     int64      `json:"archive_budget"`
	Summary           LogSummary `json:"summary"`
	Daily             []struct {
		Day string `json:"day"`
		LogSummary
	} `json:"daily"`
	Hourly []struct {
		Hour int `json:"hour"`
		LogPeriod
	} `json:"hourly"`
	Routes []struct {
		Route string `json:"route"`
		LogHTTP
	} `json:"routes"`
	Damaged int `json:"damaged"`
}

type LogIssues struct {
	Items   []metrics.Issue `json:"items"`
	HasMore bool            `json:"has_more"`
	Damaged int             `json:"damaged"`
}

type LogTrail struct {
	Items   []metrics.Operation `json:"items"`
	HasMore bool                `json:"has_more"`
	Damaged int                 `json:"damaged"`
}
