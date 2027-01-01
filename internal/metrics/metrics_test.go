package metrics

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestConcurrentWindows(t *testing.T) {
	var c Collector
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 250 {
				c.HTTP(Request{Route: "GET /items/:id", Status: 503, Code: 123, Latency: time.Second, HasCache: true, CacheHit: true})
				c.Usage("practice", 12, 3, 0)
				c.Example(Issue{Action: "unavailable", Route: "/items/:id", Status: 503})
			}
		})
	}
	var requests, seconds, examples, attempts int
	drain := func() {
		for _, m := range c.Take(time.Now().Add(time.Minute), nil) {
			for _, n := range m.Seconds {
				seconds += n
			}
			if r := m.Routes["GET /items/:id"]; r != nil {
				requests += r.Count
				if r.Slow != r.Count || r.Latency[16] != r.Count || r.Status[503] != r.Count ||
					r.Codes[123] != r.Count || r.CacheHits != r.Count {
					t.Fatal(r)
				}
			}
			attempts += m.Practice.Questions[3]
			if len(m.Issues) > 1 {
				t.Fatal("duplicate issue")
			}
			for _, issue := range m.Issues {
				examples += issue.Count
			}
		}
	}
	for range 8 {
		drain()
	}
	wg.Wait()
	drain()
	if requests != 2000 || seconds != 2000 || examples != 2000 || attempts != 2000 {
		t.Fatal(requests, seconds, examples, attempts)
	}
}

func TestArchive(t *testing.T) {
	dir := t.TempDir()
	start := time.Date(2026, 12, 29, 23, 58, 0, 0, beijing)
	save := func(a *Archive, when time.Time) *Minute {
		t.Helper()
		m := &Minute{Time: when.Unix(), Issues: []Issue{{Action: "failed", Count: 1}}}
		key, err := archiveKey(dir)
		if err != nil {
			t.Fatal(err)
		}
		m.participate(participantID(key, 97111234), visited)
		m.participate(participantID(key, 97111234), studied)
		if err := a.Save(m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	a := NewArchive(dir, false)
	first := save(a, start)
	second := save(NewArchive(dir, false), start.Add(time.Minute))
	bridge := save(NewArchive(dir, true), start)
	if len(first.Participants) != 1 {
		t.Fatal(first.Participants)
	}
	for id, flags := range first.Participants {
		if flags != visited|studied || second.Participants[id] != flags || bridge.Participants[id] != flags {
			t.Fatal("inconsistent participants")
		}
	}
	path := filepath.Join(dir, "metrics-2026-12-29.jsonl.gz")
	compressed, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	r, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(body, []byte("\"97111234\"")) || bytes.Contains(body, []byte("failed")) {
		t.Fatal("unexpected detail in aggregate")
	}
	lines := bytes.Split(bytes.TrimSpace(body), []byte("\n"))
	if len(lines) != 2 || !json.Valid(lines[0]) || !json.Valid(lines[1]) {
		t.Fatal(string(body))
	}

	// Crossing local midnight prunes by bytes independently of expiry.
	a = NewArchive(dir, false)
	a.counts.limit = int64(len(compressed))
	a.issues.days = 1
	other := filepath.Join(dir, "metrics-backup.jsonl.gz")
	if err := os.WriteFile(other, []byte("user data"), 0600); err != nil {
		t.Fatal(err)
	}
	used, budget, err := DiskUsage(dir)
	if err != nil || budget != 4096<<20 {
		t.Fatal(used, budget, err)
	}
	for _, prefix := range []string{"metrics-", "issues-", "bridge-metrics-", "bridge-issues-"} {
		info, err := os.Stat(filepath.Join(dir, prefix+"2026-12-29.jsonl.gz"))
		if err != nil {
			t.Fatal(err)
		}
		used -= info.Size()
	}
	if used != 0 {
		t.Fatalf("archive usage mismatch: %d", used)
	}
	save(a, start.Add(2*time.Minute))
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("old metrics retained")
	}
	if _, err := os.Stat(filepath.Join(dir, "issues-2026-12-29.jsonl.gz")); !os.IsNotExist(err) {
		t.Fatal("old issues retained")
	}
	for _, name := range []string{other, filepath.Join(dir, "bridge-metrics-2026-12-29.jsonl.gz"), filepath.Join(dir, "metrics-2026-12-30.jsonl.gz")} {
		if _, err := os.Stat(name); err != nil {
			t.Fatal(err)
		}
	}
	save(NewArchive(dir, false), start.AddDate(0, 0, 365))
	for _, prefix := range []string{"bridge-metrics-", "bridge-issues-"} {
		if _, err := os.Stat(filepath.Join(dir, prefix+"2026-12-29.jsonl.gz")); !os.IsNotExist(err) {
			t.Fatalf("expired %s file retained", prefix)
		}
	}
}

func TestBoundedExamples(t *testing.T) {
	var c Collector
	for i := range maxExamples + 10 {
		c.Example(Issue{Action: fmt.Sprint(i)})
	}
	total := 0
	for _, m := range c.Take(time.Now().Add(time.Minute), nil) {
		if len(m.Issues) > maxExamples {
			t.Fatal(len(m.Issues))
		}
		total += m.Omitted + len(m.Issues)
	}
	if total != maxExamples+10 {
		t.Fatal(total)
	}
}

func BenchmarkHTTP(b *testing.B) {
	var c Collector
	r := Request{Route: "GET /questions/:id", Status: 200, UserID: 42, Latency: 12 * time.Millisecond, Bytes: 400}
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			c.HTTP(r)
		}
	})
}
