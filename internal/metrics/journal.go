package metrics

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

// Journal records contain the same typed fields used to compute a minute. UserID
// is excluded from Request.JSON. Only the local participant tag crosses this boundary.
type record struct {
	At         int64          `json:"t"`
	Tag        string         `json:"u,omitempty"`
	HTTP       *Request       `json:"h,omitempty"`
	Issue      *Issue         `json:"e,omitempty"`
	Mode       string         `json:"m,omitempty"`
	QuestionID uint           `json:"q,omitempty"`
	ProjectID  uint           `json:"p,omitempty"`
	Runtime    map[string]any `json:"r,omitempty"`
}

type journalStore struct {
	dir        *os.File
	key        []byte
	used       atomic.Int64
	dirChanged atomic.Bool
}

type journal struct {
	store *journalStore
	file  *os.File
	size  int64
	err   error
}

func (a *Archive) journalDir() string {
	return filepath.Join(a.counts.dir, "."+a.counts.prefix+"wal")
}

// One writer per role. Recovery finishes before workers and HTTP start.
// flock is released by the kernel even on SIGKILL.
func (a *Archive) Start(c *Collector) error {
	key, err := archiveKey(a.counts.dir)
	if err != nil {
		return err
	}
	dir := a.journalDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := lockDirectory(dir)
	if err != nil {
		return err
	}
	a.store = &journalStore{dir: f, key: key}
	if err := a.recoverBefore(1<<63 - 1); err != nil {
		f.Close()
		return err
	}
	if a.counts.prefix == "metrics-" {
		if err := a.maintainBridge(time.Time{}); err != nil {
			log.Printf("Recovering temporary HTTP metrics: %v", err)
		}
	}
	c.mu.Lock()
	c.store = a.store
	for ts, m := range c.minutes {
		m.journal = a.store.open(ts)
	}
	c.mu.Unlock()
	return nil
}

func lockDirectory(path string) (*os.File, error) {
	dir, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		dir.Close()
		return nil, err
	}
	return dir, nil
}

// The next deployment might be months away. Only take over abandoned bridge
// journals, and never prune files that a running bridge might be rolling back.
func (a *Archive) maintainBridge(day time.Time) error {
	bridge := NewArchive(a.counts.dir, true)
	prune := !day.IsZero() && a.counts.day != day.Format(time.DateOnly)
	entries, err := os.ReadDir(bridge.journalDir())
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if len(entries) == 0 && !prune {
		return nil
	}
	if err == nil {
		dir, err := lockDirectory(bridge.journalDir())
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil
		}
		if err != nil {
			return err
		}
		defer dir.Close()
		bridge.store = &journalStore{dir: dir}
		if err := bridge.recoverBefore(1<<63 - 1); err != nil {
			return err
		}
	}
	if !prune {
		return nil
	}
	return errors.Join(bridge.counts.prune(day, 0), bridge.issues.prune(day, 0), bridge.trails.prune(day, 0))
}

func (a *Archive) Close(c *Collector) error {
	c.mu.Lock()
	c.store = nil
	c.mu.Unlock()
	return a.store.dir.Close()
}

func (s *journalStore) open(ts int64) *journal {
	if s.used.Load()+1024 > journalLimit {
		return &journal{store: s, err: errBudget}
	}
	path := filepath.Join(s.dir.Name(), strconv.FormatInt(ts, 10)+".wal")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err == nil {
		s.dirChanged.Store(true)
	}
	return &journal{store: s, file: f, err: err}
}

// Each completed append is already in the kernel when the caller returns.
// A periodic sync bounds the separate host power-loss window, off the request path.
func (j *journal) append(r record) {
	if j.err != nil {
		return
	}
	data, err := json.Marshal(r)
	if err != nil {
		j.err = err
		return
	}
	if len(data) > 65535 || j.store.used.Load()+int64(len(data)+6) > journalLimit {
		j.err = errors.New("metrics journal budget exhausted")
		return
	}
	frame := make([]byte, 6, len(data)+6)
	binary.LittleEndian.PutUint16(frame, uint16(len(data)))
	binary.LittleEndian.PutUint32(frame[2:], crc32.ChecksumIEEE(data))
	n, err := j.file.Write(append(frame, data...))
	j.size += int64(n)
	j.store.used.Add(int64(n))
	j.err = err
}

func (c *Collector) Sync() error {
	c.mu.Lock()
	store := c.store
	syncDir := store != nil && store.dirChanged.Swap(false)
	var files []*os.File
	for _, m := range c.minutes {
		if m.journal != nil && m.journal.file != nil {
			files = append(files, m.journal.file)
		}
	}
	c.mu.Unlock()
	var err error
	if syncDir {
		if err = store.dir.Sync(); err != nil {
			store.dirChanged.Store(true)
		}
	}
	for _, file := range files {
		if syncErr := file.Sync(); syncErr != nil && !errors.Is(syncErr, os.ErrClosed) {
			err = errors.Join(err, syncErr)
		}
	}
	return err
}

func (a *Archive) Save(m *Minute) error {
	var bridgeErr error
	if a.counts.prefix == "metrics-" {
		bridgeErr = a.maintainBridge(time.Unix(m.Time, 0).In(beijing))
	}
	return errors.Join(a.saveMinute(m), bridgeErr)
}

func (a *Archive) saveMinute(m *Minute) error {
	j := m.journal
	if j == nil {
		return a.save(m)
	}
	if j.file != nil {
		j.err = errors.Join(j.err, j.file.Sync(), j.file.Close())
	}
	if a.retry {
		if err := a.recoverBefore(m.Time); err != nil {
			return err
		}
		a.retry = false
	}
	if j.err != nil {
		m.JournalErrors++
	}
	if j.file == nil {
		return errors.Join(j.err, a.save(m))
	}
	err := a.publish(m, j.file.Name())
	a.retry = err != nil
	if err == nil {
		j.store.used.Add(-j.size)
	}
	return errors.Join(j.err, err)
}

// Before publishing, the file name records the initial lengths of the three
// daily streams. A second crash during replay uses exactly the same lengths.
func (a *Archive) publish(m *Minute, path string) error {
	day := time.Unix(m.Time, 0).In(beijing)
	sealed := path
	for _, stream := range a.streams() {
		stat, err := os.Stat(stream.path(day))
		var offset int64
		if err == nil {
			if !stat.Mode().IsRegular() {
				return fmt.Errorf("invalid archive path %s", stream.path(day))
			}
			offset = stat.Size()
		} else if !os.IsNotExist(err) {
			return err
		}
		sealed += "." + strconv.FormatInt(offset, 10)
	}
	if err := os.Rename(path, sealed); err != nil {
		return err
	}
	return a.commit(m, sealed)
}

func (a *Archive) commit(m *Minute, sealed string) error {
	if err := a.store.dir.Sync(); err != nil {
		return err
	}
	if err := a.save(m); err != nil {
		return err
	}
	// The parent contains the daily files. Persist new directory entries before
	// unlinking the recovery record.
	if err := syncDirectory(a.counts.dir); err != nil {
		return err
	}
	if err := os.Remove(sealed); err != nil {
		return err
	}
	return a.store.dir.Sync()
}

func parseJournal(name string) (ts int64, offsets []int64, ok bool) {
	parts := strings.Split(name, ".")
	if (len(parts) != 2 && len(parts) != 5) || parts[1] != "wal" {
		return 0, nil, false
	}
	ts, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || ts <= 0 || ts%60 != 0 || strconv.FormatInt(ts, 10) != parts[0] {
		return 0, nil, false
	}
	for _, part := range parts[2:] {
		n, err := strconv.ParseInt(part, 10, 64)
		if err != nil || n < 0 {
			return 0, nil, false
		}
		offsets = append(offsets, n)
	}
	return ts, offsets, true
}

func journalBytes(dir string) (int64, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return 0, nil
	}
	var size int64
	for _, entry := range entries {
		if _, _, ok := parseJournal(entry.Name()); !ok || !entry.Type().IsRegular() {
			continue
		}
		info, err := entry.Info()
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return 0, err
		}
		size += info.Size()
	}
	return size, err
}

func (a *Archive) recoverBefore(before int64) error {
	entries, err := os.ReadDir(a.journalDir())
	if err != nil {
		return err
	}
	for _, entry := range entries {
		ts, offsets, ok := parseJournal(entry.Name())
		if !ok || !entry.Type().IsRegular() || ts >= before {
			continue
		}
		path := filepath.Join(a.journalDir(), entry.Name())
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Size() > journalLimit {
			return fmt.Errorf("oversized journal %s", entry.Name())
		}
		m, err := replay(path, ts)
		if err != nil {
			return err
		}
		if offsets == nil {
			err = a.publish(m, path)
		} else {
			day := time.Unix(ts, 0).In(beijing)
			for i, s := range a.streams() {
				s.day = ""
				if err := rollback(s.path(day), offsets[i]); err != nil {
					return err
				}
			}
			err = a.commit(m, path)
		}
		if err != nil {
			return err
		}
		if a.retry {
			a.store.used.Add(-info.Size())
		}
	}
	return nil
}

func rollback(path string, offset int64) error {
	info, err := os.Stat(path)
	if os.IsNotExist(err) && offset == 0 {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() < offset {
		return fmt.Errorf("invalid recovery offset %d for %s", offset, path)
	}
	if info.Size() == offset {
		return nil
	}
	return os.Truncate(path, offset)
}

func replay(path string, ts int64) (*Minute, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var c Collector
	m := c.minute(ts)
	in := bufio.NewReaderSize(f, 64<<10)
	var header [6]byte
	var body []byte
	for {
		_, err := io.ReadFull(in, header[:])
		if err == io.EOF {
			break
		}
		if err == io.ErrUnexpectedEOF {
			m.JournalErrors++
			break
		}
		if err != nil {
			return nil, err
		}
		length := int(binary.LittleEndian.Uint16(header[:]))
		if cap(body) < length {
			body = make([]byte, length)
		}
		body = body[:length]
		_, err = io.ReadFull(in, body)
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			m.JournalErrors++
			break
		}
		if err != nil {
			return nil, err
		}
		var r record
		if crc32.ChecksumIEEE(body) != binary.LittleEndian.Uint32(header[2:]) ||
			json.Unmarshal(body, &r) != nil || r.At/1000 < ts || r.At/1000 >= ts+60 {
			m.JournalErrors++
			continue
		}
		switch {
		case r.HTTP != nil:
			m.http(r.At, r.Tag, *r.HTTP)
		case r.Issue != nil:
			m.example(*r.Issue)
		case r.Mode != "":
			m.usage(r.Mode, r.Tag, r.QuestionID, r.ProjectID)
		case r.Runtime != nil:
			m.Runtime = r.Runtime
		}
	}
	m.Recovered = true
	return m, nil
}
