package scripts_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/response"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/metrics"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/reports"
	"github.com/TogetherForStudy/jxust-yqlx-server/scripts"
)

func runWebReport(t *testing.T, dir string, data reports.Business, mode string) []byte {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 required for reports")
	}
	data.LogDir = dir
	input, err := json.Marshal(map[string]any{"mode": mode, "data": data})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), python, "-I", "-B", "-c", scripts.ExportMetrics, "--web")
	cmd.Dir, cmd.Stdin, cmd.Stderr = dir, bytes.NewReader(input), os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestHistoricalOverviewCache(t *testing.T) {
	dir := t.TempDir()
	stamp := time.Now().In(time.FixedZone("CST", 8*3600)).AddDate(0, 0, -2).Truncate(time.Minute)
	day := stamp.Format(time.DateOnly)
	data := reports.Business{From: day, Through: stamp.AddDate(0, 0, 1).Format(time.DateOnly)}
	minute := &metrics.Minute{
		Time: stamp.Unix(), Seconds: [60]int{2}, Bounds: []int64{4},
		Participants: map[string]uint8{"reviewer": 2},
		Routes: map[string]*metrics.RouteStats{
			"GET /api/v0/mcp/tokens": {Count: 1, Status: map[int]int{200: 1}, TotalUS: 3000, MaxUS: 3000},
			"GET /api/mcp":           {Count: 1, Status: map[int]int{200: 1}, TotalUS: 60000000, MaxUS: 60000000, Slow: 1},
		},
	}
	minute.Routes["GET /api/v0/mcp/tokens"].Latency[0] = 1
	minute.MiniProgram = &metrics.MiniProgramStats{
		Seconds: [60]int{1}, HTTP: *minute.Routes["GET /api/v0/mcp/tokens"],
	}
	minute.Routes["GET /api/mcp"].Latency[1] = 1
	check := func(want int64) {
		t.Helper()
		var result response.LogOverview
		if err := json.Unmarshal(runWebReport(t, dir, data, "overview"), &result); err != nil {
			t.Fatal(err)
		}
		s := result.Summary
		mini := s.MiniProgram
		if mini == nil || mini.Minutes != 1 || mini.Requests != want || mini.PeakQPS != int(want) || *mini.P95MS != 4 ||
			s.Site.Requests != 2*want || s.Site.Slow != want || *s.Site.P95MS != 60000 {
			t.Fatalf("invalid scoped traffic after reload: %+v, %+v", mini, s.Site)
		}
		if s.Requests != want || s.Slow != 0 || *s.P99MS != 4 || s.MCP.Requests != want || s.MCP.Slow != want ||
			*s.Reviewers != 1 || s.PeakQPS != 2*int(want) || len(result.Routes) != 2 || result.Damaged != 0 {
			t.Fatalf("aggregate after reload: %+v", s)
		}
	}
	if err := metrics.NewArchive(dir, false).Save(minute); err != nil {
		t.Fatal(err)
	}
	check(1)
	cache := filepath.Join(dir, ".overview-"+day+".json.gz")
	if _, err := os.Stat(cache); err != nil {
		t.Fatal(err)
	}
	check(1)
	if err := os.WriteFile(cache, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	check(1)
	if err := metrics.NewArchive(dir, true).Save(minute); err != nil {
		t.Fatal(err)
	}
	check(2)
}

// Exercise the actual gzip, JSON and embedded Python formats together. A rolling
// restart can split one second over several members and two instances.
func TestWebReport(t *testing.T) {
	dir := t.TempDir()
	const day = "2026-01-02"
	const participant = "ab1234567890abcdabcd"
	stamp := time.Date(2026, 1, 1, 16, 0, 0, 0, time.UTC)
	minute := &metrics.Minute{
		Time: stamp.Unix(), Seconds: [60]int{1}, Bounds: []int64{1},
		Participants: map[string]uint8{participant: 4},
		Routes: map[string]*metrics.RouteStats{
			"GET /test": {Count: 1, Status: map[int]int{200: 1}},
		},
	}
	minute.Routes["GET /test"].Latency[0] = 1
	path := filepath.Join(dir, "metrics-"+day+".jsonl.gz")
	if err := os.WriteFile(path, []byte("broken member"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, bridge := range []bool{false, true} {
		if err := metrics.NewArchive(dir, bridge).Save(minute); err != nil {
			t.Fatal(err)
		}
	}
	run := func(mode string) []byte {
		t.Helper()
		return runWebReport(t, dir, reports.Business{From: day, Through: day}, mode)
	}
	var result response.LogOverview
	out := run("overview")
	if err := json.Unmarshal(out, &result); err != nil {
		t.Fatal(err)
	}
	s := result.Summary
	if s.MiniProgram != nil || s.Requests != 2 || s.PeakQPS != 2 || s.Minutes != 1 || s.Reviewers == nil || *s.Reviewers != 1 ||
		result.Damaged != 1 || result.MissingMinutes != 1439 || bytes.Contains(out, []byte(participant)) {
		t.Fatalf("unexpected overview: %s", out)
	}
	for mode, tables := range map[string]int{"summary": 3, "full": 10} {
		out := run(mode)
		z, err := zip.NewReader(bytes.NewReader(out), int64(len(out)))
		if err != nil {
			t.Fatal(err)
		}
		if len(z.File) != tables+1 {
			t.Fatalf("%s: expected %d tables and a warning", mode, tables)
		}
		for _, name := range []string{"summary.csv", "daily.csv", "hourly.csv", "warnings.txt"} {
			file, err := z.Open(name)
			if err != nil {
				t.Fatal(err)
			}
			file.Close()
		}
	}
}

func TestPartialMiniProgramCoverage(t *testing.T) {
	dir := t.TempDir()
	const day = "2026-12-31"
	ts := time.Date(2026, 12, 30, 18, 21, 0, 0, time.UTC).Unix()
	site := &metrics.RouteStats{Count: 36, Status: map[int]int{200: 22, 401: 14}}
	site.Latency[0] = 36
	mini := &metrics.MiniProgramStats{Seconds: [60]int{6: 7},
		HTTP: metrics.RouteStats{Count: 7, Status: map[int]int{200: 7}}}
	mini.HTTP.Latency[0] = 7
	save := func(offset int64, bridge bool, traffic *metrics.MiniProgramStats) {
		t.Helper()
		m := &metrics.Minute{Time: ts + offset, Bounds: []int64{1}, MiniProgram: traffic}
		if traffic == nil || traffic.HTTP.Count > 0 {
			m.Seconds[6] = 36
			m.Routes = map[string]*metrics.RouteStats{"GET /shared": site}
		}
		if err := metrics.NewArchive(dir, bridge).Save(m); err != nil {
			t.Fatal(err)
		}
	}
	save(-60, false, nil)
	save(-60, true, mini)
	save(0, false, mini)
	save(60, false, &metrics.MiniProgramStats{})
	var result response.LogOverview
	out := runWebReport(t, dir, reports.Business{From: day, Through: day}, "overview")
	if err := json.Unmarshal(out, &result); err != nil {
		t.Fatal(err)
	}
	for _, period := range []response.LogPeriod{result.Summary.LogPeriod, result.Daily[0].LogPeriod, result.Hourly[0].LogPeriod} {
		wx := period.MiniProgram
		if wx == nil || wx.Minutes != 2 || wx.PeakQPS != 7 || wx.PeakAt != day+" 02:21:06" ||
			wx.Requests != 7 || wx.ClientErrors != 0 || period.Site.Minutes != 3 ||
			period.Site.PeakQPS != 72 || period.Site.ClientErrors != 42 {
			t.Fatalf("unexpected scope: %+v, %+v", wx, period.Site)
		}
	}
}
