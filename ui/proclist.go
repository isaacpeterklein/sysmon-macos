package ui

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/isaacklein0/sysmon/monitor"
)

// ProcListWidget is a sortable, colored process table.
type ProcListWidget struct {
	*tview.Table
	theme Theme
}

// NewProcListWidget creates the process list with a fixed header row.
func NewProcListWidget(t Theme) *ProcListWidget {
	table := tview.NewTable()
	table.SetFixed(1, 0)
	table.SetSelectable(true, false)
	table.SetBorders(false)
	table.SetBackgroundColor(t.BG)

	w := &ProcListWidget{Table: table, theme: t}
	w.writeHeader(monitor.SortByCPU)
	return w
}

// Update refreshes the table contents with the latest process list.
func (w *ProcListWidget) Update(procs []monitor.Process, sortBy monitor.SortField) {
	w.writeHeader(sortBy)

	// Remove stale rows (keep header).
	for row := w.GetRowCount() - 1; row >= 1; row-- {
		w.RemoveRow(row)
	}

	for i, p := range procs {
		row := i + 1

		var fg tcell.Color
		switch {
		case p.CPU >= 50:
			fg = w.theme.ProcHigh
		case p.CPU >= 15:
			fg = w.theme.ProcMid
		default:
			fg = w.theme.ProcLow
		}

		style := tcell.StyleDefault.Foreground(fg).Background(w.theme.BG)

		cells := []struct {
			text  string
			align int
			max   int
		}{
			{fmt.Sprintf("%6d", p.PID), tview.AlignRight, 7},
			{clip(p.Name, 22), tview.AlignLeft, 23},
			{fmt.Sprintf("%5.1f%% %s", p.CPU, bar(p.CPU, 100, 8)), tview.AlignLeft, 16},
			{fmt.Sprintf("%5.1f%% %s", p.MemPct, bar(p.MemPct, 100, 6)), tview.AlignLeft, 14},
			{fmtBytes(float64(p.RSS)), tview.AlignRight, 8},
			{clip(p.User, 12), tview.AlignLeft, 13},
		}

		for col, c := range cells {
			w.SetCell(row, col, tview.NewTableCell(c.text).
				SetStyle(style).
				SetAlign(c.align).
				SetMaxWidth(c.max))
		}
	}
}

// SetTheme re-colors the widget.
func (w *ProcListWidget) SetTheme(t Theme) {
	w.theme = t
	w.SetBackgroundColor(t.BG)
}

// writeHeader re-renders the header row, highlighting the active sort column.
func (w *ProcListWidget) writeHeader(sortBy monitor.SortField) {
	type col struct {
		label   string
		sf      monitor.SortField
		align   int
		maxW    int
		hasSF   bool
	}
	cols := []col{
		{"   PID", monitor.SortByPID, tview.AlignRight, 7, true},
		{"PROCESS             ", monitor.SortByName, tview.AlignLeft, 23, true},
		{"CPU%                ", monitor.SortByCPU, tview.AlignLeft, 16, true},
		{"MEM%          ", monitor.SortByMem, tview.AlignLeft, 14, true},
		{"     RSS", monitor.SortByCPU, tview.AlignRight, 8, false},
		{"USER        ", monitor.SortByCPU, tview.AlignLeft, 13, false},
	}

	for i, c := range cols {
		active := c.hasSF && c.sf == sortBy
		var style tcell.Style
		if active {
			style = tcell.StyleDefault.
				Foreground(w.theme.Accent).
				Background(w.theme.BG).
				Bold(true).
				Underline(true)
		} else {
			style = tcell.StyleDefault.
				Foreground(w.theme.Header).
				Background(w.theme.BG).
				Bold(true)
		}
		w.SetCell(0, i, tview.NewTableCell(c.label).
			SetStyle(style).
			SetAlign(c.align).
			SetMaxWidth(c.maxW).
			SetSelectable(false))
	}
}

// bar renders a mini horizontal bar of filled/empty blocks.
func bar(val, max float64, width int) string {
	filled := int(val / max * float64(width))
	if filled > width {
		filled = width
	}
	if filled < 0 {
		filled = 0
	}
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}

// clip truncates s to maxLen, appending … if needed.
func clip(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen-1]) + "…"
}

