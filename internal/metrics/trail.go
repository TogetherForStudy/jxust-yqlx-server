package metrics

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"
)

const (
	TrailDays     = 30
	tagSize       = 10
	indexSize     = tagSize + 4
	footerSize    = 24
	maxOperations = 120000
)

var errTrail = errors.New("damaged operation block")

type Operation struct {
	TimeMS     int64  `json:"time_ms"`
	Route      string `json:"route"`
	Status     int    `json:"status"`
	Code       int    `json:"code,omitempty"`
	LatencyUS  int64  `json:"latency_us"`
	QuestionID uint   `json:"question_id,omitempty"`
	ProjectID  uint   `json:"project_id,omitempty"`
	RequestID  string `json:"request_id,omitempty"`
}

// Each minute is independent. A route dictionary and a sorted (tag, end offset)
// index precede the compact per-user rows. Read backwards via the fixed footer.
// The archive and the raw tags never need to leave the host.
func encodeTrails(m *Minute) []byte {
	var tags, routes []string
	routeIDs := make(map[string]uint64)
	for tag := range m.trails {
		tags = append(tags, tag)
	}
	sort.Strings(tags)
	index := make([]byte, len(tags)*indexSize)
	var rows []byte
	for i, tag := range tags {
		entry := index[i*indexSize:][:indexSize]
		hex.Decode(entry[:tagSize], []byte(tag))
		start := len(rows)
		for _, op := range m.trails[tag] {
			id, found := routeIDs[op.Route]
			if !found {
				id = uint64(len(routes))
				routeIDs[op.Route] = id
				routes = append(routes, op.Route)
			}
			rows = binary.AppendUvarint(rows, uint64(op.TimeMS-m.Time*1000))
			rows = binary.AppendUvarint(rows, id)
			rows = binary.AppendUvarint(rows, uint64(op.Status))
			rows = binary.AppendUvarint(rows, uint64(op.Code))
			rows = binary.AppendUvarint(rows, uint64(op.LatencyUS))
			rows = binary.AppendUvarint(rows, uint64(op.QuestionID))
			rows = binary.AppendUvarint(rows, uint64(op.ProjectID))
			rows = binary.AppendUvarint(rows, uint64(len(op.RequestID)))
			rows = append(rows, op.RequestID...)
		}
		crc := crc32.Update(crc32.ChecksumIEEE(entry[:tagSize]), crc32.IEEETable, rows[start:])
		rows = binary.LittleEndian.AppendUint32(rows, crc)
		binary.LittleEndian.PutUint32(entry[tagSize:], uint32(len(rows)))
	}
	dict, _ := json.Marshal(routes)
	out := make([]byte, 0, len(dict)+len(index)+len(rows)+footerSize)
	out = append(out, dict...)
	out = append(out, index...)
	out = append(out, rows...)
	out = append(out, "TR01"...)
	out = binary.LittleEndian.AppendUint64(out, uint64(m.Time))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(dict)))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(tags)))
	return binary.LittleEndian.AppendUint32(out, uint32(len(rows)))
}

type trailReader struct {
	file    *os.File
	end     int64
	tag     []byte
	index   []byte
	items   []Operation
	damaged int
}

func (r *trailReader) previous() error {
	var footer [footerSize]byte
	if r.end < footerSize {
		return errTrail
	}
	if _, err := r.file.ReadAt(footer[:], r.end-footerSize); err != nil {
		return err
	}
	stamp := int64(binary.LittleEndian.Uint64(footer[4:12]))
	dictLen := int64(binary.LittleEndian.Uint32(footer[12:16]))
	count := int(binary.LittleEndian.Uint32(footer[16:20]))
	rowsLen := int64(binary.LittleEndian.Uint32(footer[20:]))
	start := r.end - footerSize - rowsLen - int64(count*indexSize) - dictLen
	if string(footer[:4]) != "TR01" || start < 0 || count > maxOperations || dictLen > 1<<20 || rowsLen > journalLimit {
		return errTrail
	}
	r.end = start
	if cap(r.index) < count*indexSize {
		r.index = make([]byte, count*indexSize)
	}
	index := r.index[:count*indexSize]
	if _, err := r.file.ReadAt(index, start+dictLen); err != nil {
		return err
	}
	i := sort.Search(count, func(i int) bool {
		return bytes.Compare(index[i*indexSize:][:tagSize], r.tag) >= 0
	})
	if i == count || !bytes.Equal(index[i*indexSize:][:tagSize], r.tag) {
		return nil
	}
	var from int64
	if i > 0 {
		from = int64(binary.LittleEndian.Uint32(index[i*indexSize-4:]))
	}
	to := int64(binary.LittleEndian.Uint32(index[i*indexSize+tagSize:]))
	if to < from+4 || to > rowsLen {
		return errTrail
	}
	dict := make([]byte, dictLen)
	if _, err := r.file.ReadAt(dict, start); err != nil {
		return err
	}
	var routes []string
	if err := json.Unmarshal(dict, &routes); err != nil {
		return errTrail
	}
	data := make([]byte, to-from)
	if _, err := r.file.ReadAt(data, start+dictLen+int64(len(index))+from); err != nil {
		return err
	}
	body := data[:len(data)-4]
	if crc32.Update(crc32.ChecksumIEEE(r.tag), crc32.IEEETable, body) != binary.LittleEndian.Uint32(data[len(body):]) {
		return errTrail
	}
	for len(body) > 0 {
		var fields [8]uint64
		for i := range fields {
			v, n := binary.Uvarint(body)
			if n <= 0 {
				return errTrail
			}
			fields[i] = v
			body = body[n:]
		}
		ms, route, idLen := fields[0], fields[1], fields[7]
		if ms >= 60000 || route >= uint64(len(routes)) || idLen > 36 || idLen > uint64(len(body)) || len(r.items) >= maxOperations {
			return errTrail
		}
		r.items = append(r.items, Operation{
			TimeMS: stamp*1000 + int64(ms), Route: routes[route], Status: int(fields[2]), Code: int(fields[3]),
			LatencyUS: int64(fields[4]), QuestionID: uint(fields[5]), ProjectID: uint(fields[6]), RequestID: string(body[:idLen]),
		})
		body = body[idLen:]
	}
	return nil
}

// Skip a broken user block. A broken footer leaves no safe position for the
// previous block, so only that daily stream is stopped.
func (r *trailReader) peek(ctx context.Context) (*Operation, error) {
	for len(r.items) == 0 && r.end > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		end := r.end
		err := r.previous()
		if errors.Is(err, errTrail) || errors.Is(err, io.EOF) {
			r.damaged++
			r.items = nil
			if end == r.end {
				r.end = 0
			}
		} else if err != nil {
			return nil, err
		}
	}
	if len(r.items) == 0 {
		return nil, nil
	}
	return &r.items[len(r.items)-1], nil
}

func readDay(ctx context.Context, dir string, day time.Time, tag []byte, skip *int, limit int, items *[]Operation) (int, error) {
	var readers [2]trailReader
	for i := range readers {
		path := NewArchive(dir, i == 1).trails.path(day)
		f, err := os.Open(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return 0, err
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			return 0, err
		}
		readers[i] = trailReader{file: f, end: info.Size(), tag: tag}
	}
	for len(*items) < limit {
		var chosen *trailReader
		var newest *Operation
		for i := range readers {
			op, err := readers[i].peek(ctx)
			if err != nil {
				return 0, err
			}
			if op != nil && (newest == nil || op.TimeMS > newest.TimeMS) {
				chosen, newest = &readers[i], op
			}
		}
		if chosen == nil {
			break
		}
		if *skip > 0 {
			*skip--
		} else {
			*items = append(*items, *newest)
		}
		chosen.items = chosen.items[:len(chosen.items)-1]
	}
	return readers[0].damaged + readers[1].damaged, nil
}

// UserTrail reads only the selected actor's rows. The caller asks for one extra
// item to indicate whether a subsequent page exists.
func UserTrail(ctx context.Context, dir string, uid uint, start, end time.Time, skip, limit int) ([]Operation, int, error) {
	items := make([]Operation, 0, limit)
	key, err := os.ReadFile(filepath.Join(dir, ".participants.key"))
	if os.IsNotExist(err) {
		return items, 0, nil
	}
	if err != nil || len(key) != 32 {
		return nil, 0, errors.New("invalid participant key")
	}
	tag, _ := hex.DecodeString(participantID(key, uid))
	damaged := 0
	for day := end; !day.Before(start) && len(items) < limit; day = day.AddDate(0, 0, -1) {
		n, err := readDay(ctx, dir, day, tag, &skip, limit, &items)
		if err != nil {
			return nil, 0, err
		}
		damaged += n
	}
	return items, damaged, nil
}
