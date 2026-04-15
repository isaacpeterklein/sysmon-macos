package monitor

import (
	"context"
	"sort"
	"sync"
	"time"

	gocpu "github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/host"
	"github.com/shirou/gopsutil/v3/mem"
	gopsnet "github.com/shirou/gopsutil/v3/net"
	"github.com/shirou/gopsutil/v3/process"
)

// Collector gathers system metrics and maintains history ring buffers.
// All exported history buffers and Snap() are safe for concurrent use.
type Collector struct {
	mu       sync.RWMutex
	maxProcs int
	sortBy   SortField

	// History ring buffers (written only by Collect, safe to read after Snap).
	CPUHistory    *RingBuffer
	MemHistory    *RingBuffer
	TempHistory   *RingBuffer
	NetInHistory  *RingBuffer
	NetOutHistory *RingBuffer

	// Process handle cache: reusing handles between ticks gives accurate
	// CPU% (gopsutil computes it as a delta since the last call on the same handle).
	procCache map[int32]*process.Process
	procNames map[int32]string // detects PID reuse by checking name changes

	// Net I/O: cumulative counters from the previous tick.
	lastNetIn   uint64
	lastNetOut  uint64
	lastNetTime time.Time

	// Snapshot protected by mu.
	lastSnap Snapshot
}

// NewCollector creates a Collector with the given resource limits.
func NewCollector(maxProcs, historySize int) *Collector {
	return &Collector{
		maxProcs:      maxProcs,
		sortBy:        SortByCPU,
		CPUHistory:    NewRingBuffer(historySize),
		MemHistory:    NewRingBuffer(historySize),
		TempHistory:   NewRingBuffer(historySize),
		NetInHistory:  NewRingBuffer(historySize),
		NetOutHistory: NewRingBuffer(historySize),
		procCache:     make(map[int32]*process.Process),
		procNames:     make(map[int32]string),
	}
}

func (c *Collector) SetSort(s SortField) {
	c.mu.Lock()
	c.sortBy = s
	c.mu.Unlock()
}

func (c *Collector) GetSort() SortField {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.sortBy
}

// Snap returns a consistent copy of the most recent snapshot.
func (c *Collector) Snap() Snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.lastSnap
}

// Collect performs a full metrics snapshot and appends to history buffers.
// Safe to call from any goroutine.
func (c *Collector) Collect(ctx context.Context) {
	snap := Snapshot{Timestamp: time.Now()}

	// ── CPU ──────────────────────────────────────────────────────────────
	if pcts, err := gocpu.PercentWithContext(ctx, 0, false); err == nil && len(pcts) > 0 {
		snap.CPU = pcts[0]
	}
	if cores, err := gocpu.PercentWithContext(ctx, 0, true); err == nil {
		snap.CPUCores = cores
	}
	c.CPUHistory.Push(snap.CPU)

	// ── Memory ───────────────────────────────────────────────────────────
	if v, err := mem.VirtualMemoryWithContext(ctx); err == nil {
		snap.MemUsed = v.Used
		snap.MemTotal = v.Total
		snap.MemPercent = v.UsedPercent
	}
	if sw, err := mem.SwapMemoryWithContext(ctx); err == nil {
		snap.SwapUsed = sw.Used
		snap.SwapTotal = sw.Total
	}
	c.MemHistory.Push(snap.MemPercent)

	// ── Temperature ──────────────────────────────────────────────────────
	// Try gopsutil first (works on Intel Macs and some Apple Silicon configs).
	if sensors, err := host.SensorsTemperatures(); err == nil {
		for _, s := range sensors {
			if s.Temperature <= 0 {
				continue
			}
			snap.Temps = append(snap.Temps, TempSensor{
				Label: s.SensorKey,
				Temp:  s.Temperature,
				High:  s.High,
				Crit:  s.Critical,
			})
		}
	}
	// Fallback: osx-cpu-temp (brew install osx-cpu-temp).
	if len(snap.Temps) == 0 {
		if t, ok := tryOSXCPUTemp(); ok {
			snap.Temps = append(snap.Temps, TempSensor{Label: "CPU", Temp: t})
		}
	}

	var maxTemp float64
	for _, t := range snap.Temps {
		if t.Temp > maxTemp {
			maxTemp = t.Temp
		}
	}
	if maxTemp > 0 {
		c.TempHistory.Push(maxTemp)
	} else if c.TempHistory.Len() > 0 {
		prev := c.TempHistory.Slice()
		c.TempHistory.Push(prev[len(prev)-1]) // carry last known value
	} else {
		c.TempHistory.Push(0)
	}

	// ── Network I/O ───────────────────────────────────────────────────────
	if counters, err := gopsnet.IOCounters(false); err == nil && len(counters) > 0 {
		now := snap.Timestamp
		totalIn := counters[0].BytesRecv
		totalOut := counters[0].BytesSent

		if !c.lastNetTime.IsZero() {
			dt := now.Sub(c.lastNetTime).Seconds()
			if dt > 0 && totalIn >= c.lastNetIn && totalOut >= c.lastNetOut {
				snap.NetInPerSec = float64(totalIn-c.lastNetIn) / dt
				snap.NetOutPerSec = float64(totalOut-c.lastNetOut) / dt
			}
		}
		c.lastNetIn = totalIn
		c.lastNetOut = totalOut
		c.lastNetTime = now
	}
	c.NetInHistory.Push(snap.NetInPerSec)
	c.NetOutHistory.Push(snap.NetOutPerSec)

	// ── Battery ───────────────────────────────────────────────────────────
	snap.Battery = collectBattery()

	// ── Processes ─────────────────────────────────────────────────────────
	c.mu.RLock()
	sortBy := c.sortBy
	c.mu.RUnlock()
	snap.Processes = c.collectProcesses(ctx, sortBy)

	c.mu.Lock()
	c.lastSnap = snap
	c.mu.Unlock()
}

// collectProcesses builds the sorted process list using the handle cache.
func (c *Collector) collectProcesses(ctx context.Context, sortBy SortField) []Process {
	procs, err := process.ProcessesWithContext(ctx)
	if err != nil {
		return nil
	}

	// Build a set of live PIDs and prime the cache with any new processes.
	livePIDs := make(map[int32]struct{}, len(procs))
	for _, p := range procs {
		pid := p.Pid
		livePIDs[pid] = struct{}{}

		name, err := p.NameWithContext(ctx)
		if err != nil || name == "" {
			continue
		}

		// Detect PID reuse: if the name changed, evict the stale handle.
		if cached, ok := c.procCache[pid]; ok {
			if c.procNames[pid] != name {
				_ = cached
				delete(c.procCache, pid)
			}
		}

		// Insert new handle; keep existing ones so CPU% is computed correctly.
		if _, ok := c.procCache[pid]; !ok {
			c.procCache[pid] = p
			c.procNames[pid] = name
		}
	}

	// Evict handles for processes that have exited.
	for pid := range c.procCache {
		if _, alive := livePIDs[pid]; !alive {
			delete(c.procCache, pid)
			delete(c.procNames, pid)
		}
	}

	// Collect metrics using the cached handles (gives accurate CPU%).
	result := make([]Process, 0, len(c.procCache))
	for pid, p := range c.procCache {
		name := c.procNames[pid]
		cpuPct, _ := p.CPUPercentWithContext(ctx)
		memInfo, _ := p.MemoryInfoWithContext(ctx)
		memPct, _ := p.MemoryPercentWithContext(ctx)
		user, _ := p.UsernameWithContext(ctx)

		proc := Process{
			PID:    pid,
			Name:   name,
			CPU:    cpuPct,
			MemPct: float64(memPct),
			User:   user,
		}
		if memInfo != nil {
			proc.RSS = memInfo.RSS
		}
		result = append(result, proc)
	}

	switch sortBy {
	case SortByCPU:
		sort.Slice(result, func(i, j int) bool { return result[i].CPU > result[j].CPU })
	case SortByMem:
		sort.Slice(result, func(i, j int) bool { return result[i].MemPct > result[j].MemPct })
	case SortByPID:
		sort.Slice(result, func(i, j int) bool { return result[i].PID < result[j].PID })
	case SortByName:
		sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	}

	if len(result) > c.maxProcs {
		result = result[:c.maxProcs]
	}
	return result
}
