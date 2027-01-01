package metrics

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func readMinutes(t *testing.T, path string) []Minute {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	decode := json.NewDecoder(gz)
	var minutes []Minute
	for {
		var m Minute
		err := decode.Decode(&m)
		if err == io.EOF {
			return minutes
		}
		if err != nil {
			t.Fatal(err)
		}
		minutes = append(minutes, m)
	}
}

func TestInterruptedJournal(t *testing.T) {
	for _, stage := range []string{"active", "publishing"} {
		t.Run(stage, func(t *testing.T) {
			dir := t.TempDir()
			var c Collector
			a := NewArchive(dir, false)
			if err := a.Start(&c); err != nil {
				t.Fatal(err)
			}
			if err := NewArchive(dir, false).Start(new(Collector)); err == nil {
				t.Fatal("two owners")
			}
			day := time.Date(2026, 12, 29, 4, 10, 0, 0, beijing)
			ts := day.Unix()
			old := &Minute{Time: ts - 60, Seconds: [60]int{1}}
			if err := a.save(old); err != nil {
				t.Fatal(err)
			}
			m := c.minute(ts)
			tag := m.tag(78123456)
			r := Request{Source: SourceMiniProgram, Route: "POST /questions/practice", QuestionID: 789, UserID: 78123456, Status: 503, Latency: 2 * time.Second}
			m.journal.append(record{At: ts*1000 + 123, Tag: tag, HTTP: &r})
			m.journal.append(record{At: ts*1000 + 124, Tag: tag, Mode: "practice", QuestionID: 789})
			m.journal.append(record{At: ts*1000 + 124, Issue: &Issue{Action: "slow_request", Time: ts}})
			path := m.journal.file.Name()
			raw, err := os.ReadFile(path)
			if err != nil || bytes.Contains(raw, []byte("78123456")) {
				t.Fatal("raw user ID in WAL", err)
			}
			if stage == "active" {
				if _, err := m.journal.file.Write([]byte{15, 0, 7}); err != nil {
					t.Fatal(err)
				}
			} else {
				info, err := os.Stat(a.counts.path(day))
				if err != nil {
					t.Fatal(err)
				}
				sealed := path + "." + strconv.FormatInt(info.Size(), 10) + ".0.0"
				if err := os.Rename(path, sealed); err != nil {
					t.Fatal(err)
				}
				// Simulate a kill after writing archives but before removing the WAL.
				partial, err := replay(sealed, ts)
				if err != nil {
					t.Fatal(err)
				}
				if err := a.save(partial); err != nil {
					t.Fatal(err)
				}
			}
			m.journal.file.Close()
			a.Close(&c)
			for range 2 {
				var restarted Collector
				b := NewArchive(dir, false)
				if err := b.Start(&restarted); err != nil {
					t.Fatal(err)
				}
				b.Close(&restarted)
			}
			minutes := readMinutes(t, a.counts.path(day))
			if len(minutes) != 2 || minutes[0].Time != ts-60 {
				t.Fatal("duplicated or missing segment", len(minutes))
			}
			got := minutes[1]
			if !got.Recovered || got.Seconds[0] != 1 || got.Participants[tag] != visited|practiced || got.Practice.Questions[789] != 1 || got.Routes[r.Route].Slow != 1 {
				t.Fatal(got)
			}
			if got.MiniProgram == nil || got.MiniProgram.Seconds[0] != 1 || got.MiniProgram.HTTP.Status[503] != 1 {
				t.Fatal("missing mini program stats after recovery", got.MiniProgram)
			}
			if (stage == "active") != (got.JournalErrors == 1) {
				t.Fatal(got.JournalErrors)
			}
			if n, err := journalBytes(a.journalDir()); err != nil || n != 0 {
				t.Fatal(n, err)
			}
			items, damaged, err := UserTrail(t.Context(), dir, r.UserID, day, day, 0, 31)
			if err != nil || damaged != 0 || len(items) != 1 || items[0].QuestionID != 789 || items[0].TimeMS != ts*1000+123 {
				t.Fatal(items, damaged, err)
			}
		})
	}
}

func TestMainRecoversOnlyAbandonedBridge(t *testing.T) {
	dir := t.TempDir()
	var c, primary Collector
	bridge, main := NewArchive(dir, true), NewArchive(dir, false)
	if err := bridge.Start(&c); err != nil {
		t.Fatal(err)
	}
	c.HTTP(Request{UserID: 4, Route: "POST /study", Status: 200})
	m := c.Take(time.Now().Add(time.Minute), nil)[0]
	day := time.Unix(m.Time, 0).In(beijing)
	if err := main.Start(&primary); err != nil {
		t.Fatal(err)
	}
	defer main.Close(&primary)
	if _, err := os.Stat(m.journal.file.Name()); err != nil {
		t.Fatal("active bridge journal taken over", err)
	}
	m.journal.file.Close()
	bridge.Close(&c)
	for range 2 {
		if err := main.Save(&Minute{Time: m.Time}); err != nil {
			t.Fatal(err)
		}
	}
	minutes := readMinutes(t, bridge.counts.path(day))
	if len(minutes) != 1 || !minutes[0].Recovered || minutes[0].Routes["POST /study"].Count != 1 {
		t.Fatal("bridge recovery mismatch", minutes)
	}
}

func TestIndependentBudgetsAndRetry(t *testing.T) {
	var c Collector
	a := NewArchive(t.TempDir(), false)
	if err := a.Start(&c); err != nil {
		t.Fatal(err)
	}
	defer a.Close(&c)
	a.trails.limit, a.issues.limit = 1, 1
	day := time.Date(2026, 12, 30, 4, 0, 0, 0, beijing)
	m := c.minute(day.Unix())
	m.http(day.UnixMilli(), m.tag(8), Request{Route: "POST /study", Status: 502})
	m.example(Issue{Action: "test"})
	if err := a.Save(m); err != nil {
		t.Fatal(err)
	}
	got := readMinutes(t, a.counts.path(day))[0]
	if got.Omitted != 1 || got.OmittedOperations != 1 || got.Seconds[0] != 1 {
		t.Fatal(got)
	}
	// A real I/O error must preserve the pending journal for the next minute.
	if err := os.Mkdir(a.issues.path(day), 0700); err != nil {
		t.Fatal(err)
	}
	second := c.minute(day.Unix() + 60)
	second.journal.append(record{At: second.Time * 1000, Mode: "study", QuestionID: 123})
	if err := a.Save(second); err == nil || a.store.used.Load() == 0 {
		t.Fatal("journal discarded after I/O failure")
	}
	if err := os.Remove(a.issues.path(day)); err != nil {
		t.Fatal(err)
	}
	if err := a.Save(c.minute(day.Unix() + 120)); err != nil {
		t.Fatal(err)
	}
	minutes := readMinutes(t, a.counts.path(day))
	if len(minutes) != 3 || minutes[1].Study.Questions[123] != 1 || a.store.used.Load() != 0 {
		t.Fatal("retry lost usage", len(minutes))
	}
}

func TestTrailIsolationAndRotation(t *testing.T) {
	dir := t.TempDir()
	day := time.Date(2026, 12, 29, 23, 59, 0, 0, beijing)
	for _, bridge := range []bool{false, true} {
		var c Collector
		a := NewArchive(dir, bridge)
		if err := a.Start(&c); err != nil {
			t.Fatal(err)
		}
		m := c.minute(day.Unix())
		for i := range 6 {
			if (i%2 == 0) != bridge {
				continue
			}
			m.http(day.UnixMilli()+int64(i), m.tag(7), Request{Route: "GET /items", Status: 200, QuestionID: uint(i + 1)})
			m.http(day.UnixMilli()+int64(i), m.tag(9), Request{Route: "POST /other", Status: 400, QuestionID: 33})
		}
		if err := a.Save(m); err != nil {
			t.Fatal(err)
		}
		a.Close(&c)
	}
	items, damaged, err := UserTrail(t.Context(), dir, 7, day, day, 2, 3)
	if err != nil || damaged != 0 || len(items) != 3 || items[0].QuestionID != 4 || items[2].QuestionID != 2 {
		t.Fatal(items, damaged, err)
	}
	items, _, err = UserTrail(t.Context(), dir, 13, day, day, 0, 10)
	if err != nil || len(items) > 0 {
		t.Fatal(items, err)
	}
	if err := NewArchive(dir, false).Save(&Minute{Time: day.AddDate(0, 0, TrailDays).Unix()}); err != nil {
		t.Fatal(err)
	}
	paths, err := filepath.Glob(filepath.Join(dir, "*trail-*.bin"))
	if err != nil || len(paths) > 0 {
		t.Fatal(paths, err)
	}
}

// A minute of 600 authenticated HTTP requests/s plus 600 committed uses/s.
// Saturate only the log path and compare the recovered totals, not wall clock.
func TestPeakJournalReplay(t *testing.T) {
	dir := t.TempDir()
	var c Collector
	a := NewArchive(dir, false)
	if err := a.Start(&c); err != nil {
		t.Fatal(err)
	}
	defer a.Close(&c)
	const requests = 600 * 60
	start := time.Now()
	for i := range requests {
		uid, question := uint(i%1500+1), uint(i%2000+1)
		c.HTTP(Request{Route: "POST /api/v0/questions/practice", Status: 200, UserID: uid, Latency: 8 * time.Millisecond, QuestionID: question, ProjectID: 36, Bytes: 128})
		c.Usage("practice", uid, question, 0)
	}
	elapsed := time.Since(start)
	if err := c.Sync(); err != nil {
		t.Fatal(err)
	}
	journalSize := a.store.used.Load()
	var total, ops int
	for _, m := range c.Take(time.Now().Add(time.Minute), nil) {
		if m.journal.err != nil {
			t.Fatal(m.journal.err)
		}
		restored, err := replay(m.journal.file.Name(), m.Time)
		if err != nil || restored.JournalErrors > 0 || restored.Practice.Count != m.Practice.Count {
			t.Fatal("replay mismatch", err)
		}
		total += restored.Practice.Count
		ops += restored.operations
		if err := a.Save(m); err != nil {
			t.Fatal(err)
		}
	}
	used, budget, err := DiskUsage(dir)
	if err != nil || total != requests || ops != requests || budget != 4<<30 || a.store.used.Load() != 0 {
		t.Fatal(total, ops, used, budget, err)
	}
	t.Logf("%d HTTP + %d committed uses in %s, WAL %d bytes, archives %d bytes", total, ops, elapsed, journalSize, used)
}
