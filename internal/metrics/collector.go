// Package metrics records server counters and authenticated operations.
package metrics

import (
	"sort"
	"sync"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
)

const (
	SlowRequest   = time.Second
	maxExamples   = 32
	maxDimensions = 8192
)

// Participants are deduplicated separately for each mode and authenticated visits.
const (
	visited = 1 << iota
	studied
	practiced
)

var Default Collector

// Millisecond upper bounds. The last bin is overflow, bounded by the recorded maximum.
var latencyBounds = [...]int64{1, 2, 4, 8, 12, 16, 20, 30, 50, 75, 100, 150, 200, 300, 500, 750, 1000, 1500, 2000, 3000, 5000, 10000, 30000}

// Zero denotes old journal records with no source classification.
type RequestSource uint8

const (
	SourceOther RequestSource = iota + 1
	SourceMiniProgram
)

type Request struct {
	Source     RequestSource `json:"src,omitempty"`
	UserID     uint          `json:"-"`
	Route      string        `json:"r"`
	Status     int           `json:"s"`
	Code       int           `json:"c,omitempty"`
	Bytes      int           `json:"b,omitempty"`
	Latency    time.Duration `json:"l"`
	Reason     string        `json:"e,omitempty"`
	HasCache   bool          `json:"hc,omitempty"`
	CacheHit   bool          `json:"ch,omitempty"`
	HasResults bool          `json:"hr,omitempty"`
	Empty      bool          `json:"em,omitempty"`
	QuestionID uint          `json:"q,omitempty"`
	ProjectID  uint          `json:"p,omitempty"`
	RequestID  string        `json:"id,omitempty"`
}

type RouteStats struct {
	Count       int                         `json:"count"`
	TotalUS     int64                       `json:"us"`
	MaxUS       int64                       `json:"max_us"`
	Bytes       int64                       `json:"bytes"`
	Slow        int                         `json:"slow,omitempty"`
	Status      map[int]int                 `json:"status"`
	Codes       map[int]int                 `json:"codes,omitempty"`
	Reasons     map[string]int              `json:"reasons,omitempty"`
	Latency     [len(latencyBounds) + 1]int `json:"latency"`
	CacheChecks int                         `json:"cache_checks,omitempty"`
	CacheHits   int                         `json:"cache_hits,omitempty"`
	Searches    int                         `json:"searches,omitempty"`
	Empty       int                         `json:"empty,omitempty"`
}

type Activity struct {
	Count     int          `json:"count"`
	Questions map[uint]int `json:"questions,omitempty"`
	Overflow  int          `json:"overflow,omitempty"`
}

type MiniProgramStats struct {
	Seconds [60]int    `json:"seconds"`
	HTTP    RouteStats `json:"http"`
}

// Minute is immutable once removed from the collector. Seconds can be added across
// a rolling restart, unlike the peak rate of each process taken separately.
type Minute struct {
	Time              int64                  `json:"minute"`
	Bounds            []int64                `json:"bounds_ms"`
	Seconds           [60]int                `json:"seconds"`
	MiniProgram       *MiniProgramStats      `json:"mini_program,omitempty"`
	Routes            map[string]*RouteStats `json:"routes,omitempty"`
	Practice          Activity               `json:"practice"`
	Study             Activity               `json:"study"`
	Projects          map[uint]int           `json:"projects,omitempty"`
	Runtime           map[string]any         `json:"runtime,omitempty"`
	Omitted           int                    `json:"omitted_examples,omitempty"`
	Recovered         bool                   `json:"recovered,omitempty"`
	JournalErrors     int                    `json:"journal_errors,omitempty"`
	OmittedOperations int                    `json:"omitted_operations,omitempty"`
	Issues            []Issue                `json:"-"`
	Participants      map[string]uint8       `json:"participants,omitempty"`
	Overflow          bool                   `json:"participant_overflow,omitempty"`
	trails            map[string][]Operation
	operations        int
	journal           *journal
	tags              map[uint]string
}

// Issue only contains server-controlled dimensions and one bounded example.
type Issue struct {
	Time      int64  `json:"time"`
	Action    string `json:"action"`
	Route     string `json:"route,omitempty"`
	Status    int    `json:"status,omitempty"`
	Code      int    `json:"code,omitempty"`
	LatencyMS int64  `json:"latency_ms,omitempty"`
	RequestID string `json:"request_id,omitempty"`
	Reason    string `json:"reason,omitempty"`
	Trace     string `json:"trace,omitempty"`
	Count     int    `json:"count"`
}

type Collector struct {
	mu      sync.Mutex
	minutes map[int64]*Minute
	store   *journalStore
}

func (c *Collector) minute(unix int64) *Minute {
	start := unix - unix%60
	if c.minutes == nil {
		c.minutes = make(map[int64]*Minute)
	}
	m := c.minutes[start]
	if m == nil {
		m = &Minute{
			Time: start, Bounds: latencyBounds[:], Routes: make(map[string]*RouteStats),
			MiniProgram: &MiniProgramStats{},
		}
		if c.store != nil {
			m.journal = c.store.open(start)
		}
		c.minutes[start] = m
	}
	return m
}

func (c *Collector) HTTP(r Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	m := c.minute(now.Unix())
	tag := m.tag(r.UserID)
	if m.journal != nil {
		m.journal.append(record{At: now.UnixMilli(), Tag: tag, HTTP: &r})
	}
	m.http(now.UnixMilli(), tag, r)
}

func (m *Minute) http(at int64, tag string, r Request) {
	second := at / 1000 % 60
	m.Seconds[second]++
	if r.Source == 0 {
		m.MiniProgram = nil
	} else if r.Source == SourceMiniProgram && m.MiniProgram != nil {
		m.MiniProgram.Seconds[second]++
		m.MiniProgram.HTTP.add(r)
	}
	m.participate(tag, visited)
	if tag != "" && m.operations >= maxOperations {
		m.OmittedOperations++
	} else if tag != "" {
		m.operations++
		if m.trails == nil {
			m.trails = make(map[string][]Operation)
		}
		m.trails[tag] = append(m.trails[tag], Operation{
			TimeMS: at, Route: r.Route, Status: r.Status, Code: r.Code,
			LatencyUS: r.Latency.Microseconds(), QuestionID: r.QuestionID,
			ProjectID: r.ProjectID, RequestID: r.RequestID,
		})
	}
	stats := m.Routes[r.Route]
	if stats == nil {
		stats = &RouteStats{}
		m.Routes[r.Route] = stats
	}
	stats.add(r)
}

func (stats *RouteStats) add(r Request) {
	stats.Count++
	increment(&stats.Status, r.Status)
	stats.TotalUS += r.Latency.Microseconds()
	stats.MaxUS = max(stats.MaxUS, r.Latency.Microseconds())
	stats.Bytes += int64(max(0, r.Bytes))
	bin := 0
	for bin < len(latencyBounds) && r.Latency > time.Duration(latencyBounds[bin])*time.Millisecond {
		bin++
	}
	stats.Latency[bin]++
	if r.Latency >= SlowRequest {
		stats.Slow++
	}
	if r.Code != 0 {
		increment(&stats.Codes, r.Code)
	}
	if r.Reason != "" {
		increment(&stats.Reasons, r.Reason)
	}
	if r.HasCache {
		stats.CacheChecks++
		if r.CacheHit {
			stats.CacheHits++
		}
	}
	if r.HasResults {
		stats.Searches++
		if r.Empty {
			stats.Empty++
		}
	}
}

func increment[K comparable](counts *map[K]int, key K) {
	if *counts == nil {
		*counts = make(map[K]int)
	}
	(*counts)[key]++
}

func (m *Minute) tag(uid uint) string {
	if uid == 0 || m.journal == nil {
		return ""
	}
	if tag := m.tags[uid]; tag != "" {
		return tag
	}
	tag := participantID(m.journal.store.key, uid)
	if m.tags == nil {
		m.tags = make(map[uint]string)
	}
	if len(m.tags) < maxDimensions {
		m.tags[uid] = tag
	}
	return tag
}

func (m *Minute) participate(tag string, mode uint8) {
	if tag == "" {
		return
	}
	if m.Participants == nil {
		m.Participants = make(map[string]uint8)
	}
	if len(m.Participants) >= maxDimensions && m.Participants[tag] == 0 {
		m.Overflow = true
		return
	}
	m.Participants[tag] |= mode
}

// Usage is called only after commit, never on a checkpoint replay.
func (c *Collector) Usage(mode string, userID, questionID, projectID uint) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	m := c.minute(now.Unix())
	tag := m.tag(userID)
	if m.journal != nil {
		m.journal.append(record{At: now.UnixMilli(), Tag: tag, Mode: mode, QuestionID: questionID, ProjectID: projectID})
	}
	m.usage(mode, tag, questionID, projectID)
}

func (m *Minute) usage(mode, tag string, questionID, projectID uint) {
	var activity *Activity
	switch mode {
	case constant.TaskTypeStudy:
		activity = &m.Study
		m.participate(tag, studied)
	case constant.TaskTypePractice:
		activity = &m.Practice
		m.participate(tag, practiced)
	case constant.TaskTypeUsage:
		if len(m.Projects) >= maxDimensions && m.Projects[projectID] == 0 {
			projectID = 0
		}
		increment(&m.Projects, projectID)
		return
	default:
		return
	}
	activity.Count++
	if len(activity.Questions) >= maxDimensions && activity.Questions[questionID] == 0 {
		activity.Overflow++
		return
	}
	increment(&activity.Questions, questionID)
}

// Example returns true for a newly retained sample. The console can then skip
// repeated warnings while the archive still counts every occurrence.
func (c *Collector) Example(issue Issue) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	issue.Time = time.Now().Unix()
	m := c.minute(issue.Time)
	if m.journal != nil {
		m.journal.append(record{At: issue.Time * 1000, Issue: &issue})
	}
	return m.example(issue)
}

func (m *Minute) example(issue Issue) bool {
	for i := range m.Issues {
		prev := &m.Issues[i]
		if prev.Action == issue.Action && prev.Route == issue.Route && prev.Status == issue.Status &&
			prev.Code == issue.Code && prev.Reason == issue.Reason && prev.Trace == issue.Trace {
			prev.Count++
			return false
		}
	}
	if len(m.Issues) >= maxExamples {
		m.Omitted++
		return false
	}
	issue.Count = 1
	m.Issues = append(m.Issues, issue)
	return true
}

// Take detaches completed windows. Compression and sync happen outside the lock.
func (c *Collector) Take(before time.Time, runtime map[string]any) []*Minute {
	c.mu.Lock()
	defer c.mu.Unlock()
	if runtime != nil {
		m := c.minute(before.Unix() - 1)
		m.Runtime = runtime
		if m.journal != nil {
			m.journal.append(record{At: m.Time * 1000, Runtime: runtime})
		}
	}
	var result []*Minute
	for ts, m := range c.minutes {
		if ts < before.Unix() {
			m.tags = nil
			result = append(result, m)
			delete(c.minutes, ts)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Time < result[j].Time })
	return result
}
