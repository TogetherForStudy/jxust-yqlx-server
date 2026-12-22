package scheduleindex

import (
	"testing"
	"time"
)

func TestParseSemestersConfig(t *testing.T) {
	t.Parallel()
	raw := `{"semesters":[{"id":"2026-2027-1","startDate":"2026-08-31","weeks":20},{"id":"2025-2026-2","startDate":"2026-03-09","weeks":18}],"current":"2026-2027-1"}`
	cfg, err := ParseSemestersConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Current != "2026-2027-1" {
		t.Fatalf("current=%s", cfg.Current)
	}
	entry, ok := cfg.Find(cfg.Current)
	if !ok || entry.Weeks != 20 || entry.StartDate != "2026-08-31" {
		t.Fatalf("entry=%+v ok=%v", entry, ok)
	}
	start, err := entry.StartTime()
	if err != nil || start == nil {
		t.Fatal(err)
	}
	week := CurrentWeek(start, entry.Weeks, time.Date(2026, 9, 7, 0, 0, 0, 0, time.Local))
	if week != 2 {
		t.Fatalf("week=%d", week)
	}
}

func TestCurrentWeek(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 9, 7, 0, 0, 0, 0, time.Local)
	got := CurrentWeek(&start, 20, time.Date(2026, 9, 14, 12, 0, 0, 0, time.Local))
	if got != 2 {
		t.Fatalf("week=%d", got)
	}
	if CurrentWeek(nil, 20, time.Now()) != 0 {
		t.Fatal("nil start should be 0")
	}
}

func TestSplitTeachers(t *testing.T) {
	t.Parallel()
	got := SplitTeachers("龚囱,刘连生、王强 ，赵五,龚囱")
	want := []string{"龚囱", "刘连生", "王强", "赵五"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	if SplitTeachers("  ") != nil {
		t.Fatal("blank text should be nil")
	}
}
