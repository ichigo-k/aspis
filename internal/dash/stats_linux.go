//go:build linux

package dash

import (
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// cpuSample reads total and idle jiffies from the first line of /proc/stat.
func cpuSample() (total, idle uint64, ok bool) {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, 0, false
	}
	line, _, _ := strings.Cut(string(b), "\n")
	f := strings.Fields(line)
	if len(f) < 5 || f[0] != "cpu" {
		return 0, 0, false
	}
	for i, v := range f[1:] {
		n, _ := strconv.ParseUint(v, 10, 64)
		total += n
		if i == 3 || i == 4 { // idle and iowait
			idle += n
		}
	}
	return total, idle, true
}

func memInfo() (total, avail uint64) {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, 0
	}
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		n, _ := strconv.ParseUint(f[1], 10, 64)
		switch f[0] {
		case "MemTotal:":
			total = n * 1024
		case "MemAvailable:":
			avail = n * 1024
		}
	}
	return total, avail
}

func readStats() Stats {
	var st Stats
	if t1, i1, ok := cpuSample(); ok {
		time.Sleep(200 * time.Millisecond)
		if t2, i2, ok := cpuSample(); ok && t2 > t1 {
			st.CPU = 100 * (1 - float64(i2-i1)/float64(t2-t1))
			st.HasCPU = true
		}
	}
	st.MemTotal, st.MemAvail = memInfo()
	var fs syscall.Statfs_t
	if syscall.Statfs("/", &fs) == nil {
		st.DiskTotal = fs.Blocks * uint64(fs.Bsize)
		st.DiskFree = fs.Bavail * uint64(fs.Bsize)
	}
	if b, err := os.ReadFile("/proc/uptime"); err == nil {
		if f := strings.Fields(string(b)); len(f) > 0 {
			sec, _ := strconv.ParseFloat(f[0], 64)
			st.UptimeSec = int64(sec)
		}
	}
	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		if f := strings.Fields(string(b)); len(f) > 0 {
			st.Load1, _ = strconv.ParseFloat(f[0], 64)
		}
	}
	return st
}
