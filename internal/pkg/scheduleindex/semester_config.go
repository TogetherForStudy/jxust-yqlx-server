package scheduleindex

import (
	"encoding/json"
	"strings"
	"time"
)

type SemestersConfig struct {
	Semesters []SemesterEntry `json:"semesters"`
	Current   string          `json:"current"`
}

type SemesterEntry struct {
	ID        string `json:"id"`
	StartDate string `json:"startDate"`
	Weeks     int    `json:"weeks"`
}

func ParseSemestersConfig(raw string) (SemestersConfig, error) {
	var cfg SemestersConfig
	if strings.TrimSpace(raw) == "" {
		return cfg, nil
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return SemestersConfig{}, err
	}
	cfg.Current = strings.TrimSpace(cfg.Current)
	out := cfg.Semesters[:0]
	for _, item := range cfg.Semesters {
		item.ID = strings.TrimSpace(item.ID)
		item.StartDate = strings.TrimSpace(item.StartDate)
		if item.ID == "" {
			continue
		}
		out = append(out, item)
	}
	cfg.Semesters = out
	return cfg, nil
}

func (c SemestersConfig) Find(id string) (SemesterEntry, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return SemesterEntry{}, false
	}
	for _, item := range c.Semesters {
		if item.ID == id {
			return item, true
		}
	}
	return SemesterEntry{}, false
}

func (c SemestersConfig) CurrentEntry() (SemesterEntry, bool) {
	if item, ok := c.Find(c.Current); ok {
		return item, true
	}
	return SemesterEntry{}, false
}

func (e SemesterEntry) StartTime() (*time.Time, error) {
	if e.StartDate == "" {
		return nil, nil
	}
	parsed, err := time.ParseInLocation("2006-01-02", e.StartDate, time.Local)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}
