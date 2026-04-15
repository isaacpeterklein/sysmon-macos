package monitor

import "time"

// Snapshot is a point-in-time system metrics reading.
type Snapshot struct {
	Timestamp  time.Time
	CPU        float64   // Overall CPU % (0–100)
	CPUCores   []float64 // Per-core CPU %
	MemUsed    uint64    // Bytes used
	MemTotal   uint64    // Bytes total
	MemPercent float64   // 0–100
	SwapUsed   uint64
	SwapTotal  uint64
	Temps      []TempSensor
	Processes  []Process

	// Network I/O (bytes per second since last tick)
	NetInPerSec  float64
	NetOutPerSec float64

	// Battery
	Battery BatteryStat
}

// TempSensor is a single temperature reading.
type TempSensor struct {
	Label string
	Temp  float64 // °C
	High  float64
	Crit  float64
}

// Process is a snapshot of one running process.
type Process struct {
	PID    int32
	Name   string
	CPU    float64 // CPU %
	MemPct float64 // Memory %
	RSS    uint64  // Resident set size in bytes
	User   string
}

// BatteryStat describes the current battery state.
type BatteryStat struct {
	HasBattery bool
	Percent    float64
	Charging   bool
	TimeLeft   string // e.g. "2:15" or "charged"
}

// SortField identifies which process column to sort by.
type SortField int

const (
	SortByCPU SortField = iota
	SortByMem
	SortByPID
	SortByName
)

// RingBuffer is a fixed-capacity circular buffer of float64.
type RingBuffer struct {
	buf  []float64
	head int
	n    int
}

// NewRingBuffer allocates a ring buffer with the given capacity.
func NewRingBuffer(cap int) *RingBuffer {
	if cap < 1 {
		cap = 1
	}
	return &RingBuffer{buf: make([]float64, cap)}
}

// Push adds a value, evicting the oldest entry when full.
func (r *RingBuffer) Push(v float64) {
	r.buf[r.head] = v
	r.head = (r.head + 1) % len(r.buf)
	if r.n < len(r.buf) {
		r.n++
	}
}

// Slice returns values ordered oldest → newest.
func (r *RingBuffer) Slice() []float64 {
	out := make([]float64, r.n)
	c := len(r.buf)
	start := (r.head - r.n + c) % c
	for i := 0; i < r.n; i++ {
		out[i] = r.buf[(start+i)%c]
	}
	return out
}

// Len returns the number of values stored.
func (r *RingBuffer) Len() int { return r.n }
