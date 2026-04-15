package ui

import (
	"context"
	"fmt"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/isaacklein0/sysmon/monitor"
)

// Config holds CLI-level configuration for the application.
type Config struct {
	Theme    string
	Interval int // milliseconds
	MaxProcs int
}

// app bundles all running application state.
type app struct {
	tv        *tview.Application
	cfg       Config
	theme     Theme
	themeIdx  int
	collector *monitor.Collector

	// Graph panels
	cpuGraph  *GraphWidget
	memGraph  *GraphWidget
	tempGraph *GraphWidget
	netGraph  *GraphWidget

	// Per-core sparkline
	coreBar *SparklineWidget

	// Process list
	procList *ProcListWidget

	// Chrome
	header    *tview.TextView
	statusBar *tview.TextView

	// State flags
	paused     bool
	filledMode bool // toggled with 'f'
}

// Run builds and starts the TUI. Blocks until the user quits.
func Run(cfg Config) error {
	t, idx := GetTheme(cfg.Theme)
	a := &app{
		tv:        tview.NewApplication(),
		cfg:       cfg,
		theme:     t,
		themeIdx:  idx,
		collector: monitor.NewCollector(cfg.MaxProcs, 300),
	}

	a.buildLayout()
	a.bindKeys()

	// Prime with one synchronous collect so panels aren't empty on first draw.
	ctx := context.Background()
	a.collector.Collect(ctx)
	a.refresh()

	go a.updateLoop(ctx)

	return a.tv.Run()
}

// ─── Layout ───────────────────────────────────────────────────────────────────

func (a *app) buildLayout() {
	t := a.theme

	// ── Header ───────────────────────────────────────────────────────────
	a.header = tview.NewTextView().
		SetDynamicColors(true).
		SetTextAlign(tview.AlignCenter)
	a.header.SetBackgroundColor(t.BG)
	a.redrawHeader()

	// ── CPU graph ────────────────────────────────────────────────────────
	a.cpuGraph = NewGraphWidget(100, t.TraceCPU, t.Grid, t.BG)
	a.cpuGraph.SetBorder(true)
	a.cpuGraph.SetBorderColor(t.Border)
	a.cpuGraph.SetTitle(" CPU USAGE ")
	a.cpuGraph.SetTitleColor(t.Title)
	a.cpuGraph.SetBackgroundColor(t.BG)

	// ── Per-core sparkline ────────────────────────────────────────────────
	a.coreBar = NewSparklineWidget(t)
	a.coreBar.SetBorder(true)
	a.coreBar.SetBorderColor(t.Border)
	a.coreBar.SetTitle(" CORES ")
	a.coreBar.SetTitleColor(t.DimFG)
	a.coreBar.SetBackgroundColor(t.BG)

	// ── Memory graph ──────────────────────────────────────────────────────
	a.memGraph = NewGraphWidget(100, t.TraceRAM, t.Grid, t.BG)
	a.memGraph.SetBorder(true)
	a.memGraph.SetBorderColor(t.Border)
	a.memGraph.SetTitle(" MEMORY ")
	a.memGraph.SetTitleColor(t.Title)
	a.memGraph.SetBackgroundColor(t.BG)

	// ── Temperature graph ─────────────────────────────────────────────────
	a.tempGraph = NewGraphWidget(120, t.TraceTemp, t.Grid, t.BG)
	a.tempGraph.SetBorder(true)
	a.tempGraph.SetBorderColor(t.Border)
	a.tempGraph.SetTitle(" TEMPERATURE °C ")
	a.tempGraph.SetTitleColor(t.Title)
	a.tempGraph.SetBackgroundColor(t.BG)

	// ── Network graph (dual trace: in=primary, out=secondary) ─────────────
	a.netGraph = NewGraphWidget(0, t.TraceRAM, t.Grid, t.BG)
	a.netGraph.SetDynamic(true)
	a.netGraph.SetColor2(t.TraceTemp)
	a.netGraph.SetBorder(true)
	a.netGraph.SetBorderColor(t.Border)
	a.netGraph.SetTitle(" NETWORK ")
	a.netGraph.SetTitleColor(t.Title)
	a.netGraph.SetBackgroundColor(t.BG)
	a.netGraph.LabelFmt = fmtBytes

	// ── Process list ──────────────────────────────────────────────────────
	a.procList = NewProcListWidget(t)
	a.procList.SetBorder(true)
	a.procList.SetBorderColor(t.Border)
	a.procList.SetTitle(a.procTitle())
	a.procList.SetTitleColor(t.Title)
	a.procList.SetBackgroundColor(t.BG)

	// ── Status bar ────────────────────────────────────────────────────────
	a.statusBar = tview.NewTextView().
		SetDynamicColors(true).
		SetTextAlign(tview.AlignLeft)
	a.statusBar.SetBackgroundColor(t.BG)
	a.redrawStatus()

	// ── Assemble ──────────────────────────────────────────────────────────
	// Left column: stacked graphs.
	graphFlex := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(a.cpuGraph, 0, 2, false).
		AddItem(a.coreBar, 3, 0, false). // fixed 3-row bar (1 content + 2 border)
		AddItem(a.memGraph, 0, 2, false).
		AddItem(a.tempGraph, 0, 2, false).
		AddItem(a.netGraph, 0, 2, false)
	graphFlex.SetBackgroundColor(t.BG)

	root := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(a.header, 1, 0, false).
		AddItem(graphFlex, 0, 2, false).
		AddItem(a.procList, 0, 3, true).
		AddItem(a.statusBar, 1, 0, false)
	root.SetBackgroundColor(t.BG)

	a.tv.SetRoot(root, true)
	a.tv.SetFocus(a.procList)
}

// ─── Key bindings ─────────────────────────────────────────────────────────────

func (a *app) bindKeys() {
	a.tv.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		if ev.Key() != tcell.KeyRune {
			return ev
		}
		switch ev.Rune() {
		case 'q', 'Q':
			a.tv.Stop()
			return nil
		case 't', 'T':
			a.themeIdx = (a.themeIdx + 1) % ThemeCount()
			a.theme = ThemeByIndex(a.themeIdx)
			a.applyTheme()
			return nil
		case 's', 'S':
			next := map[monitor.SortField]monitor.SortField{
				monitor.SortByCPU:  monitor.SortByMem,
				monitor.SortByMem:  monitor.SortByPID,
				monitor.SortByPID:  monitor.SortByName,
				monitor.SortByName: monitor.SortByCPU,
			}
			a.collector.SetSort(next[a.collector.GetSort()])
			a.redrawStatus()
			a.procList.SetTitle(a.procTitle())
			return nil
		case 'p', 'P':
			a.paused = !a.paused
			a.redrawStatus()
			return nil
		case 'f', 'F':
			a.filledMode = !a.filledMode
			a.applyFilled()
			a.redrawStatus()
			return nil
		}
		return ev
	})
}

// ─── Theme switching ──────────────────────────────────────────────────────────

func (a *app) applyTheme() {
	t := a.theme

	a.cpuGraph.SetColors(t.TraceCPU, t.Grid, t.BG)
	a.cpuGraph.SetBorderColor(t.Border)
	a.cpuGraph.SetTitleColor(t.Title)
	a.cpuGraph.SetBackgroundColor(t.BG)

	a.coreBar.SetTheme(t)
	a.coreBar.SetBorderColor(t.Border)
	a.coreBar.SetTitleColor(t.DimFG)
	a.coreBar.SetBackgroundColor(t.BG)

	a.memGraph.SetColors(t.TraceRAM, t.Grid, t.BG)
	a.memGraph.SetBorderColor(t.Border)
	a.memGraph.SetTitleColor(t.Title)
	a.memGraph.SetBackgroundColor(t.BG)

	a.tempGraph.SetColors(t.TraceTemp, t.Grid, t.BG)
	a.tempGraph.SetBorderColor(t.Border)
	a.tempGraph.SetTitleColor(t.Title)
	a.tempGraph.SetBackgroundColor(t.BG)

	a.netGraph.SetColors(t.TraceRAM, t.Grid, t.BG)
	a.netGraph.SetColor2(t.TraceTemp)
	a.netGraph.SetBorderColor(t.Border)
	a.netGraph.SetTitleColor(t.Title)
	a.netGraph.SetBackgroundColor(t.BG)

	a.procList.SetTheme(t)
	a.procList.SetBorderColor(t.Border)
	a.procList.SetTitleColor(t.Title)

	a.statusBar.SetBackgroundColor(t.BG)
	a.header.SetBackgroundColor(t.BG)

	a.redrawHeader()
	a.redrawStatus()
	snap := a.collector.Snap()
	a.procList.Update(snap.Processes, a.collector.GetSort())
}

func (a *app) applyFilled() {
	a.cpuGraph.SetFilled(a.filledMode)
	a.memGraph.SetFilled(a.filledMode)
	a.tempGraph.SetFilled(a.filledMode)
	a.netGraph.SetFilled(a.filledMode)
}

// ─── Update loop ──────────────────────────────────────────────────────────────

func (a *app) updateLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Duration(a.cfg.Interval) * time.Millisecond)
	defer ticker.Stop()
	for range ticker.C {
		if !a.paused {
			a.collector.Collect(ctx)
		}
		a.tv.QueueUpdateDraw(a.refresh)
	}
}

// refresh reads the latest snapshot and pushes data to all UI widgets.
func (a *app) refresh() {
	snap := a.collector.Snap()
	t := a.theme

	// ── CPU ───────────────────────────────────────────────────────────────
	a.cpuGraph.SetValues(a.collector.CPUHistory.Slice())
	a.cpuGraph.SetLabel(fmt.Sprintf("%.1f%%", snap.CPU))
	a.cpuGraph.SetTitle(fmt.Sprintf(" CPU  %.1f%% ", snap.CPU))
	switch {
	case snap.CPU >= 80:
		a.cpuGraph.SetTitleColor(t.ProcHigh)
	case snap.CPU >= 50:
		a.cpuGraph.SetTitleColor(t.ProcMid)
	default:
		a.cpuGraph.SetTitleColor(t.Title)
	}

	// ── Per-core sparkline ─────────────────────────────────────────────────
	a.coreBar.SetCores(snap.CPUCores)

	// ── Memory ────────────────────────────────────────────────────────────
	a.memGraph.SetValues(a.collector.MemHistory.Slice())
	usedGB := float64(snap.MemUsed) / (1 << 30)
	totalGB := float64(snap.MemTotal) / (1 << 30)
	a.memGraph.SetLabel(fmt.Sprintf("%.1f/%.1fG", usedGB, totalGB))
	a.memGraph.SetTitle(fmt.Sprintf(" MEM  %.1f%% ", snap.MemPercent))

	// ── Temperature ───────────────────────────────────────────────────────
	a.tempGraph.SetValues(a.collector.TempHistory.Slice())
	if len(snap.Temps) > 0 {
		maxT := snap.Temps[0].Temp
		for _, s := range snap.Temps[1:] {
			if s.Temp > maxT {
				maxT = s.Temp
			}
		}
		a.tempGraph.SetLabel(fmt.Sprintf("%.0f°C", maxT))
		a.tempGraph.SetTitle(fmt.Sprintf(" TEMP  %.0f°C ", maxT))
		switch {
		case maxT >= 90:
			a.tempGraph.SetTitleColor(t.ProcHigh)
		case maxT >= 70:
			a.tempGraph.SetTitleColor(t.ProcMid)
		default:
			a.tempGraph.SetTitleColor(t.Title)
		}
	} else {
		a.tempGraph.SetLabel("N/A")
		a.tempGraph.SetTitle(" TEMP  N/A ")
		a.tempGraph.SetTitleColor(t.DimFG)
	}

	// ── Network ───────────────────────────────────────────────────────────
	inVals := a.collector.NetInHistory.Slice()
	outVals := a.collector.NetOutHistory.Slice()
	a.netGraph.SetValues(inVals)
	a.netGraph.SetValues2(outVals)
	a.netGraph.SetLabel("↓ " + fmtBytes(snap.NetInPerSec))
	a.netGraph.SetLabel2("↑ " + fmtBytes(snap.NetOutPerSec))

	// Recompute dynamic max across both traces.
	netMax := 1024.0
	for _, v := range append(inVals, outVals...) {
		if v > netMax {
			netMax = v
		}
	}
	a.netGraph.SetMaxVal(netMax * 1.25)
	a.netGraph.SetTitle(fmt.Sprintf(" NET  ↓%s ↑%s ",
		fmtBytes(snap.NetInPerSec), fmtBytes(snap.NetOutPerSec)))

	// ── Process list ──────────────────────────────────────────────────────
	a.procList.SetTitle(a.procTitle())
	a.procList.Update(snap.Processes, a.collector.GetSort())

	// ── Header (timestamp + battery) ─────────────────────────────────────
	a.redrawHeader()
}

// ─── Sub-component renders ────────────────────────────────────────────────────

func (a *app) redrawHeader() {
	t := a.theme
	ts := time.Now().Format("15:04:05")

	battStr := ""
	if snap := a.collector.Snap(); snap.Battery.HasBattery {
		b := snap.Battery
		icon := "▼"
		if b.Charging {
			icon = "▲"
		}
		battStr = fmt.Sprintf("  [%s]%s%.0f%%[-]", t.DimFGHex, icon, b.Percent)
		if b.TimeLeft != "" && b.TimeLeft != "0:00" {
			battStr += fmt.Sprintf("[%s] %s[-]", t.DimFGHex, b.TimeLeft)
		}
	}

	a.header.SetText(fmt.Sprintf(
		"[%s::b] ▐█▌ SYSMON[-]  [%s]%s[-]  [%s]%s[-]%s",
		t.AccentHex, t.DimFGHex, t.Name, t.FGHex, ts, battStr,
	))
}

func (a *app) redrawStatus() {
	t := a.theme
	sortName := map[monitor.SortField]string{
		monitor.SortByCPU:  "CPU",
		monitor.SortByMem:  "MEM",
		monitor.SortByPID:  "PID",
		monitor.SortByName: "NAME",
	}[a.collector.GetSort()]

	fillMark := " "
	if a.filledMode {
		fillMark = "•"
	}
	pauseMark := ""
	if a.paused {
		pauseMark = "  [red::b]⏸ PAUSED[-]"
	}

	a.statusBar.SetText(fmt.Sprintf(
		"[%s] [%s::b]q[-][%s]Quit  [%s::b]t[-][%s]Theme:[%s::b]%s[-]  [%s::b]s[-][%s]Sort:[%s::b]%s[-]  [%s::b]f[-][%s]Fill[%s::b]%s[-]  [%s::b]p[-][%s]Pause  [%s::b]↑↓[-][%s]Scroll[-]%s",
		t.DimFGHex,
		t.AccentHex, t.FGHex,
		t.AccentHex, t.FGHex, t.AccentHex, t.Name,
		t.AccentHex, t.FGHex, t.AccentHex, sortName,
		t.AccentHex, t.FGHex, t.AccentHex, fillMark,
		t.AccentHex, t.FGHex,
		t.AccentHex, t.FGHex,
		pauseMark,
	))
}

func (a *app) procTitle() string {
	sortName := map[monitor.SortField]string{
		monitor.SortByCPU:  "CPU",
		monitor.SortByMem:  "MEM",
		monitor.SortByPID:  "PID",
		monitor.SortByName: "NAME",
	}[a.collector.GetSort()]
	return fmt.Sprintf(" PROCESSES  sort:%s ", sortName)
}

// fmtBytes formats a bytes-per-second rate as a human-readable string.
func fmtBytes(v float64) string {
	switch {
	case v >= 1e9:
		return fmt.Sprintf("%.1fG", v/1e9)
	case v >= 1e6:
		return fmt.Sprintf("%.1fM", v/1e6)
	case v >= 1e3:
		return fmt.Sprintf("%.1fK", v/1e3)
	default:
		return fmt.Sprintf("%.0fB", v)
	}
}
