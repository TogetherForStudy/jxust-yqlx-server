package metrics

import (
	"bytes"
	"compress/gzip"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"
)

var beijing = utils.GetChinaLocation()

// Per-instance budgets include the temporary HTTP process in the 4 GiB total.
const journalLimit = 32 << 20

var errBudget = errors.New("archive budget exhausted")

type Archive struct {
	counts, issues, trails stream
	buffer                 bytes.Buffer
	compressor             *gzip.Writer
	store                  *journalStore
	retry                  bool
}

type stream struct {
	dir, prefix, suffix string
	days                int
	limit, used         int64
	day                 string
}

func NewArchive(dir string, bridge bool) *Archive {
	if dir == "" {
		return nil
	}
	counts := stream{dir: dir, prefix: "metrics-", suffix: ".jsonl.gz", days: 365, limit: 816 << 20}
	issues := stream{dir: dir, prefix: "issues-", suffix: ".jsonl.gz", days: 90, limit: 120 << 20}
	trails := stream{dir: dir, prefix: "trail-", suffix: ".bin", days: TrailDays, limit: 3040 << 20}
	if bridge {
		// Temporary HTTP processes share the mount but never rotate primary files.
		counts.prefix, counts.limit = "bridge-metrics-", 16<<20
		issues.prefix, issues.limit = "bridge-issues-", 8<<20
		trails.prefix, trails.limit = "bridge-trail-", 32<<20
	}
	return &Archive{counts: counts, issues: issues, trails: trails}
}

func (a *Archive) streams() [3]*stream {
	return [3]*stream{&a.counts, &a.issues, &a.trails}
}

func (s *stream) path(day time.Time) string {
	return filepath.Join(s.dir, s.prefix+day.Format(time.DateOnly)+s.suffix)
}

// DiskUsage inspects only our files, including both instances' live journals.
func DiskUsage(dir string) (used, budget int64, err error) {
	if dir == "" {
		return 0, 0, nil
	}
	main, bridge := NewArchive(dir, false), NewArchive(dir, true)
	archives := []*Archive{main, bridge}
	for _, archive := range archives {
		for _, s := range archive.streams() {
			budget += s.limit
		}
		budget += journalLimit
		size, err := journalBytes(archive.journalDir())
		if err != nil {
			return 0, 0, err
		}
		used += size
	}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return 0, budget, nil
	}
	if err != nil {
		return 0, 0, err
	}
	for _, entry := range entries {
		for _, a := range archives {
			if !a.counts.matches(entry) && !a.issues.matches(entry) && !a.trails.matches(entry) {
				continue
			}
			info, err := entry.Info()
			if os.IsNotExist(err) {
				break
			}
			if err != nil {
				return 0, 0, err
			}
			used += info.Size()
			break
		}
	}
	return used, budget, nil
}

func (s *stream) matches(entry os.DirEntry) bool {
	if !entry.Type().IsRegular() {
		return false
	}
	date, ok := strings.CutPrefix(entry.Name(), s.prefix)
	if !ok {
		return false
	}
	date, ok = strings.CutSuffix(date, s.suffix)
	if !ok {
		return false
	}
	_, err := time.Parse(time.DateOnly, date)
	return err == nil
}

func (a *Archive) save(m *Minute) error {
	day := time.Unix(m.Time, 0).In(beijing)
	date := day.Format(time.DateOnly)
	var err error
	if len(m.trails) != 0 {
		err = a.trails.write(day, encodeTrails(m))
		if errors.Is(err, errBudget) {
			m.OmittedOperations += m.operations
			err = nil
		}
	} else if a.trails.day != date {
		err = a.trails.prune(day, 0)
	}
	if err != nil {
		return err
	}
	if len(m.Issues) > 0 {
		err = a.append(&a.issues, day, m.Issues)
		if errors.Is(err, errBudget) {
			for _, issue := range m.Issues {
				m.Omitted += issue.Count
			}
			err = nil
		}
	} else if a.issues.day != date {
		err = a.issues.prune(day, 0)
	}
	if err != nil {
		return err
	}
	// A saturated stream cannot grow until midnight. Handle that stream alone.
	// Any actual I/O failure must leave the journal intact for a retry.
	err = a.append(&a.counts, day, m)
	if errors.Is(err, errBudget) {
		return nil
	}
	return err
}

func syncDirectory(dir string) error {
	parent, err := os.Open(dir)
	if err != nil {
		return err
	}
	return errors.Join(parent.Sync(), parent.Close())
}

// A server-local random key keeps identifiers out of the export. A temporary
// bridge may start concurrently, so publish only a fully written key.
func archiveKey(dir string) ([]byte, error) {
	path := filepath.Join(dir, ".participants.key")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
		var temp *os.File
		temp, err = os.CreateTemp(dir, ".key-*")
		if err != nil {
			return nil, err
		}
		defer os.Remove(temp.Name())
		_, err = io.CopyN(temp, rand.Reader, 32)
		if err = errors.Join(err, temp.Sync(), temp.Close()); err != nil {
			return nil, err
		}
		if err = os.Link(temp.Name(), path); err != nil && !os.IsExist(err) {
			return nil, err
		}
		if err := syncDirectory(dir); err != nil {
			return nil, err
		}
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, err
	}
	if len(data) != 32 {
		return nil, errors.New("invalid participant key")
	}
	return data, nil
}

func participantID(key []byte, uid uint) string {
	mac := hmac.New(sha256.New, key)
	var input [8]byte
	binary.BigEndian.PutUint64(input[:], uint64(uid))
	mac.Write(input[:])
	return hex.EncodeToString(mac.Sum(nil)[:10])
}

func (a *Archive) append(s *stream, day time.Time, records any) error {
	a.buffer.Reset()
	if a.compressor == nil {
		a.compressor, _ = gzip.NewWriterLevel(&a.buffer, gzip.BestSpeed)
	} else {
		a.compressor.Reset(&a.buffer)
	}
	encoder := json.NewEncoder(a.compressor)
	if issues, ok := records.([]Issue); ok {
		for i := range issues {
			if err := encoder.Encode(&issues[i]); err != nil {
				return err
			}
		}
	} else if err := encoder.Encode(records); err != nil {
		return err
	}
	if err := a.compressor.Close(); err != nil {
		return err
	}
	return s.write(day, a.buffer.Bytes())
}

func (s *stream) write(day time.Time, data []byte) error {
	size := int64(len(data))
	date := day.Format(time.DateOnly)
	if date != s.day || s.used+size > s.limit {
		if err := s.prune(day, size); err != nil {
			if errors.Is(err, errBudget) {
				log.Printf("Skipping %s for %s: %v", s.prefix, date, err)
			}
			return err
		}
	}
	path := s.path(day)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		s.day = ""
		return err
	}
	offset, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		_ = f.Close()
		return err
	}
	n, err := f.Write(data)
	if err != nil {
		// Never leave half a gzip member ahead of the next window after ENOSPC.
		if n > 0 {
			err = errors.Join(err, f.Truncate(offset))
		}
		return errors.Join(err, f.Close())
	}
	s.used += size
	return errors.Join(f.Sync(), f.Close())
}

func (s *stream) prune(day time.Time, reserve int64) error {
	if reserve > s.limit {
		return fmt.Errorf("%w: record exceeds %s budget", errBudget, s.prefix)
	}
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return err
	}
	var files []os.FileInfo
	var used int64
	for _, entry := range entries {
		if !s.matches(entry) {
			continue
		}
		info, err := entry.Info()
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		files = append(files, info)
		used += info.Size()
	}
	// os.ReadDir returns filenames in lexical (here chronological) order.
	earliest := s.prefix + day.AddDate(0, 0, 1-s.days).Format(time.DateOnly)
	today := s.prefix + day.Format(time.DateOnly)
	for _, file := range files {
		if file.Name() >= today || (file.Name() >= earliest && used+reserve <= s.limit) {
			break
		}
		if err := os.Remove(filepath.Join(s.dir, file.Name())); err != nil && !os.IsNotExist(err) {
			return err
		}
		used -= file.Size()
	}
	if used+reserve > s.limit {
		return fmt.Errorf("%w: %s archive full: %d bytes", errBudget, s.prefix, s.limit)
	}
	s.day, s.used = day.Format(time.DateOnly), used
	return nil
}
