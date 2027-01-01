package bootstrap

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Read Linux counters once a minute. Use whole disks only, since partitions
// report the same sectors. Missing counters stay absent on non-Linux hosts.
type hostStats struct {
	total, idle, wait int64
	read, written     int64
	available         int64
	diskOK            bool
}

func readHostStats() hostStats {
	var h hostStats
	stat, _ := os.ReadFile("/proc/stat")
	first, _, _ := strings.Cut(string(stat), "\n")
	if fields := strings.Fields(first); len(fields) >= 9 && fields[0] == "cpu" {
		for i, field := range fields[1:9] {
			n, _ := strconv.ParseInt(field, 10, 64)
			h.total += n
			switch i {
			case 3:
				h.idle = n
			case 4:
				h.wait = n
			}
		}
	}
	mem, _ := os.ReadFile("/proc/meminfo")
	for line := range strings.SplitSeq(string(mem), "\n") {
		if fields := strings.Fields(line); len(fields) >= 2 && fields[0] == "MemAvailable:" {
			h.available, _ = strconv.ParseInt(fields[1], 10, 64)
			break
		}
	}
	disks, _ := os.ReadDir("/sys/block")
	for _, disk := range disks {
		name := disk.Name()
		if !strings.HasPrefix(name, "vd") && !strings.HasPrefix(name, "sd") && !strings.HasPrefix(name, "nvme") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join("/sys/block", name, "stat"))
		fields := strings.Fields(string(raw))
		if err != nil || len(fields) < 7 {
			continue
		}
		read, _ := strconv.ParseInt(fields[2], 10, 64)
		written, _ := strconv.ParseInt(fields[6], 10, 64)
		h.read += read
		h.written += written
		h.diskOK = true
	}
	return h
}

func (h hostStats) record(prev hostStats, fields map[string]any) {
	if total := h.total - prev.total; prev.total > 0 && total > 0 {
		wait := max(int64(0), h.wait-prev.wait)
		busy := max(int64(0), total-(h.idle-prev.idle)-wait)
		fields["cpu_pct"] = float64(busy*10000/total) / 100
		fields["iowait_pct"] = float64(wait*10000/total) / 100
	}
	if h.available > 0 {
		fields["available_mib"] = h.available / 1024
	}
	if h.diskOK && prev.diskOK && h.read >= prev.read && h.written >= prev.written {
		fields["disk_read_kib"] = (h.read - prev.read) / 2
		fields["disk_write_kib"] = (h.written - prev.written) / 2
	}
}
