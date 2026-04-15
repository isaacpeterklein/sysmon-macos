package ui

import (
	"fmt"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// Braille Unicode block U+2800.
// Each character cell encodes a 2-column × 4-row sub-pixel grid.
//
// Dot layout (dot numbers 1–8, left column then right):
//
//	col0  col1
//	 1     4   ← row 0 (top)
//	 2     5   ← row 1
//	 3     6   ← row 2
//	 7     8   ← row 3 (bottom)
//
// Bit masks: dot1=0x01, dot2=0x02, dot3=0x04, dot4=0x08,
//
//	dot5=0x10, dot6=0x20, dot7=0x40, dot8=0x80
const brailleBase = 0x2800

// brailleMap[pixelRow][pixelCol] → bit mask for that sub-pixel dot.
var brailleMap = [4][2]byte{
	{0x01, 0x08}, // row 0: dots 1 & 4
	{0x02, 0x10}, // row 1: dots 2 & 5
	{0x04, 0x20}, // row 2: dots 3 & 6
	{0x40, 0x80}, // row 3: dots 7 & 8
}

// GraphWidget renders an oscilloscope-style braille graph with:
//   - Phosphor decay: older (left) columns rendered progressively dimmer.
//   - Optional filled-area mode (toggle with SetFilled).
//   - Optional second trace overlaid in a different color (e.g. net in/out).
//   - Optional auto-range Y axis (SetDynamic).
type GraphWidget struct {
	*tview.Box

	// Primary trace
	values []float64
	label  string // live-value overlay shown top-right

	// Secondary trace (optional, e.g. network upload vs download)
	values2 []float64
	label2  string
	color2  tcell.Color

	// Y-axis configuration
	maxVal  float64
	dynamic bool // if true, auto-range maxVal from current values each draw

	// Rendering modes
	filled bool // filled area under the trace

	// Colors
	color   tcell.Color
	gridCol tcell.Color
	bgCol   tcell.Color

	// Optional Y-axis label formatter (defaults to "%g")
	LabelFmt func(v float64) string
}

// NewGraphWidget creates a graph widget with the given fixed Y-axis maximum.
func NewGraphWidget(maxVal float64, color, gridCol, bgCol tcell.Color) *GraphWidget {
	return &GraphWidget{
		Box:     tview.NewBox(),
		maxVal:  maxVal,
		color:   color,
		gridCol: gridCol,
		bgCol:   bgCol,
	}
}

// ── Setters ──────────────────────────────────────────────────────────────────

func (g *GraphWidget) SetValues(vals []float64)  { g.values = vals }
func (g *GraphWidget) SetValues2(vals []float64) { g.values2 = vals }
func (g *GraphWidget) SetLabel(l string)         { g.label = l }
func (g *GraphWidget) SetLabel2(l string)        { g.label2 = l }
func (g *GraphWidget) SetColor2(c tcell.Color)   { g.color2 = c }
func (g *GraphWidget) SetFilled(f bool)          { g.filled = f }
func (g *GraphWidget) SetDynamic(d bool)         { g.dynamic = d }
func (g *GraphWidget) SetMaxVal(m float64)       { g.maxVal = m }

// SetColors updates all three color fields (for theme switching).
func (g *GraphWidget) SetColors(color, gridCol, bgCol tcell.Color) {
	g.color = color
	g.gridCol = gridCol
	g.bgCol = bgCol
}

// ── Drawing ───────────────────────────────────────────────────────────────────

// Draw implements tview.Primitive.
func (g *GraphWidget) Draw(screen tcell.Screen) {
	g.Box.DrawForSubclass(screen, g)
	ox, oy, w, h := g.GetInnerRect()
	if w <= 0 || h <= 0 {
		return
	}

	bgStyle := tcell.StyleDefault.Background(g.bgCol)

	// Clear inner area.
	for row := 0; row < h; row++ {
		for col := 0; col < w; col++ {
			screen.SetContent(ox+col, oy+row, ' ', nil, bgStyle)
		}
	}

	// Resolve effective Y-axis maximum.
	maxVal := g.maxVal
	if g.dynamic {
		maxVal = g.dynamicMax()
	}
	if maxVal <= 0 {
		maxVal = 1
	}

	// Grid lines at 25 %, 50 %, 75 %.
	gridStyle := tcell.StyleDefault.Foreground(g.gridCol).Background(g.bgCol)
	for _, pct := range []float64{0.25, 0.50, 0.75} {
		row := int((1.0-pct) * float64(h-1))
		lbl := g.fmtLabel(pct * maxVal)
		for col := 0; col < w; col++ {
			ch := '·'
			if col < len(lbl) {
				ch = rune(lbl[col])
			}
			screen.SetContent(ox+col, oy+row, ch, nil, gridStyle)
		}
	}

	// Render second trace first (behind the primary).
	if len(g.values2) >= 2 && g.color2 != 0 {
		g.renderTrace(screen, ox, oy, w, h, maxVal, g.values2, g.color2, false)
	}

	// Render primary trace.
	if len(g.values) >= 2 {
		g.renderTrace(screen, ox, oy, w, h, maxVal, g.values, g.color, g.filled)
	}

	// Live labels in top-right corner.
	if g.label2 != "" && g.color2 != 0 {
		lbl2Style := tcell.StyleDefault.Foreground(g.color2).Background(g.bgCol)
		lx := ox + w - len(g.label2) - 1
		if lx < ox {
			lx = ox
		}
		drawStr(screen, lx, oy+1, g.label2, lbl2Style)
	}
	if g.label != "" {
		lblStyle := tcell.StyleDefault.Foreground(g.color).Background(g.bgCol).Bold(true)
		lx := ox + w - len(g.label) - 1
		if lx < ox {
			lx = ox
		}
		drawStr(screen, lx, oy, g.label, lblStyle)
	}
}

// renderTrace draws a single trace onto the screen with phosphor decay.
//
// Phosphor decay: each character column's brightness scales quadratically
// from ~8 % (leftmost / oldest) to 100 % (rightmost / newest), simulating
// the fading persistence of a real CRT phosphor.
//
// Filled mode: draws a dim area fill from the signal line downward, then
// overlays the bright trace on top.
func (g *GraphWidget) renderTrace(
	screen tcell.Screen,
	ox, oy, w, h int,
	maxVal float64,
	values []float64,
	color tcell.Color,
	filled bool,
) {
	pxW := w * 2
	pxH := h * 4
	n := len(values)

	xOfIdx := func(i int) int {
		if n <= 1 {
			return 0
		}
		return i * (pxW - 1) / (n - 1)
	}
	pxYOf := func(val float64) int {
		v := val / maxVal
		if v < 0 {
			v = 0
		}
		if v > 1 {
			v = 1
		}
		py := int((1.0 - v) * float64(pxH-1))
		if py < 0 {
			py = 0
		}
		if py >= pxH {
			py = pxH - 1
		}
		return py
	}

	// colBits[charCol][charRow] accumulates braille dots for the signal trace.
	colBits := make([][]byte, w)
	for i := range colBits {
		colBits[i] = make([]byte, h)
	}
	setDot := func(px, py int) {
		cc, cr := px/2, py/4
		if cc < 0 || cc >= w || cr < 0 || cr >= h {
			return
		}
		colBits[cc][cr] |= brailleMap[py%4][px%2]
	}

	// fillColBits accumulates braille dots for the area fill.
	var fillColBits [][]byte
	if filled {
		fillColBits = make([][]byte, w)
		for i := range fillColBits {
			fillColBits[i] = make([]byte, h)
		}
		fillDot := func(px, py int) {
			cc, cr := px/2, py/4
			if cc < 0 || cc >= w || cr < 0 || cr >= h {
				return
			}
			fillColBits[cc][cr] |= brailleMap[py%4][px%2]
		}
		for i := 0; i < n; i++ {
			px := xOfIdx(i)
			sigPY := pxYOf(values[i])
			// Fill from one below the signal down to the bottom of the graph.
			for fillPY := sigPY + 1; fillPY < pxH; fillPY++ {
				fillDot(px, fillPY)
			}
		}
	}

	// Draw the signal trace using Bresenham lines between consecutive points.
	for i := 1; i < n; i++ {
		bresenham(xOfIdx(i-1), pxYOf(values[i-1]), xOfIdx(i), pxYOf(values[i]), setDot)
	}

	// Render each character column with its decay-adjusted brightness.
	for charCol := 0; charCol < w; charCol++ {
		// age: 0 = leftmost/oldest, 1 = rightmost/newest.
		age := float64(charCol) / float64(max(w-1, 1))
		// Quadratic curve: dim tail, bright leading edge.
		brightness := 0.08 + 0.92*age*age

		// Area fill at 25–30 % of the trace brightness.
		if filled && fillColBits != nil {
			fillBright := brightness * 0.28
			fillColor := scaleBrightness(color, fillBright)
			fillStyle := tcell.StyleDefault.Foreground(fillColor).Background(g.bgCol)
			for charRow := 0; charRow < h; charRow++ {
				if fillColBits[charCol][charRow] != 0 {
					screen.SetContent(ox+charCol, oy+charRow,
						rune(brailleBase+int(fillColBits[charCol][charRow])),
						nil, fillStyle)
				}
			}
		}

		// Signal trace on top of any fill.
		traceColor := scaleBrightness(color, brightness)
		traceStyle := tcell.StyleDefault.
			Foreground(traceColor).
			Background(g.bgCol).
			Bold(brightness > 0.65)

		for charRow := 0; charRow < h; charRow++ {
			if colBits[charCol][charRow] != 0 {
				screen.SetContent(ox+charCol, oy+charRow,
					rune(brailleBase+int(colBits[charCol][charRow])),
					nil, traceStyle)
			}
		}
	}
}

// dynamicMax returns the maximum value across values and values2, with 20 %
// headroom. Falls back to 1 if all values are zero.
func (g *GraphWidget) dynamicMax() float64 {
	m := 0.0
	for _, v := range g.values {
		if v > m {
			m = v
		}
	}
	for _, v := range g.values2 {
		if v > m {
			m = v
		}
	}
	if m == 0 {
		return 1
	}
	return m * 1.2
}

func (g *GraphWidget) fmtLabel(v float64) string {
	if g.LabelFmt != nil {
		return g.LabelFmt(v)
	}
	if v >= 1e9 {
		return fmt.Sprintf("%.1fG", v/1e9)
	}
	if v >= 1e6 {
		return fmt.Sprintf("%.1fM", v/1e6)
	}
	if v >= 1e3 {
		return fmt.Sprintf("%.1fK", v/1e3)
	}
	return fmt.Sprintf("%4.0f", v)
}

// ── Helpers ───────────────────────────────────────────────────────────────────

// scaleBrightness multiplies the RGB components of c by factor (0.0–1.0).
func scaleBrightness(c tcell.Color, factor float64) tcell.Color {
	v := int32(c) & 0xFFFFFF
	r := clampByte(float64((v>>16)&0xFF) * factor)
	g2 := clampByte(float64((v>>8)&0xFF) * factor)
	b := clampByte(float64(v&0xFF) * factor)
	return tcell.NewRGBColor(r, g2, b)
}

func clampByte(f float64) int32 {
	if f < 0 {
		return 0
	}
	if f > 255 {
		return 255
	}
	return int32(f)
}

// bresenham draws a line in braille pixel space using Bresenham's algorithm.
func bresenham(x0, y0, x1, y1 int, plot func(px, py int)) {
	dx, dy := x1-x0, y1-y0
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	err := dx - dy
	for {
		plot(x0, y0)
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
}

// drawStr writes a string to the screen at (x, y).
func drawStr(screen tcell.Screen, x, y int, s string, style tcell.Style) {
	for i, ch := range s {
		screen.SetContent(x+i, y, ch, nil, style)
	}
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
