package dash

// Stats is the machine summary on the overview. Zero means unknown.
type Stats struct {
	CPU       float64 `json:"cpu"` // percent busy over a short sample
	HasCPU    bool    `json:"has_cpu"`
	Load1     float64 `json:"load1"`
	MemTotal  uint64  `json:"mem_total"`
	MemAvail  uint64  `json:"mem_avail"`
	DiskTotal uint64  `json:"disk_total"`
	DiskFree  uint64  `json:"disk_free"`
	UptimeSec int64   `json:"uptime_sec"`
}
