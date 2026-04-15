package ui

import (
	"fmt"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// Block elements U+2581–U+2588 (⅛ to full block).
// Index 0 → 0 % (space), indices 1–8 → progressively taller blocks.
const sparkBlocks = " ▁▂▃▄▅▆▇█"

// SparklineWidget renders a single row of per-core CPU usage as block
// characters, colored by load level.
type SparklineWidget struct {
	*tview.Box
	cores  []float64 // 0–100 per core
	theme  Theme
}

// NewSparklineWidget creates the per-core sparkline bar.
func NewSparklineWidget(t Theme) *SparklineWidget {
	s := &SparklineWidget{
		Box:   tview.NewBox(),
		theme: t,
	}
	return s
}

// SetCores updates the per-core usage slice.
func (s *SparklineWidget) SetCores(cores []float64) { s.cores = cores }

// SetTheme re-applies colors.
func (s *SparklineWidget) SetTheme(t Theme) { s.theme = t }

// Draw implements tview.Primitive.
func (s *SparklineWidget) Draw(screen tcell.Screen) {
	s.Box.DrawForSubclass(screen, s)
	ox, oy, w, h := s.GetInnerRect()
	if w <= 0 || h <= 0 || len(s.cores) == 0 {
		return
	}

	bgStyle := tcell.StyleDefault.Background(s.theme.BG)
	for col := 0; col < w; col++ {
		screen.SetContent(ox+col, oy, ' ', nil, bgStyle)
	}

	t := s.theme
	// Label prefix.
	prefix := "CORES "
	labelStyle := tcell.StyleDefault.Foreground(t.DimFG).Background(t.BG)
	for i, ch := range prefix {
		if ox+i >= ox+w {
			break
		}
		screen.SetContent(ox+i, oy, ch, nil, labelStyle)
	}

	col := ox + len(prefix)
	runes := []rune(sparkBlocks)

	for i, pct := range s.cores {
		if col >= ox+w {
			break
		}

		// Pick block character (0–8 index).
		idx := int(pct/100.0*8.0 + 0.5)
		if idx > 8 {
			idx = 8
		}
		if idx < 0 {
			idx = 0
		}
		ch := runes[idx]

		// Color by load.
		var fg tcell.Color
		switch {
		case pct >= 75:
			fg = t.ProcHigh
		case pct >= 40:
			fg = t.ProcMid
		case pct >= 10:
			fg = t.ProcLow
		default:
			fg = t.DimFG
		}

		style := tcell.StyleDefault.Foreground(fg).Background(t.BG)
		screen.SetContent(col, oy, ch, nil, style)
		col++

		// Separator between cores (skip after last).
		if i < len(s.cores)-1 && col < ox+w {
			screen.SetContent(col, oy, ' ', nil, bgStyle)
			col++
		}
	}

	// Right-aligned average.
	if len(s.cores) > 0 {
		avg := 0.0
		for _, v := range s.cores {
			avg += v
		}
		avg /= float64(len(s.cores))
		avgStr := fmt.Sprintf(" avg:%.0f%%", avg)
		ax := ox + w - len(avgStr)
		if ax > col {
			dimStyle := tcell.StyleDefault.Foreground(t.DimFG).Background(t.BG)
			for i, ch := range avgStr {
				screen.SetContent(ax+i, oy, ch, nil, dimStyle)
			}
		}
	}
}
