package ui

import "github.com/gdamore/tcell/v2"

// Theme defines the full color palette for a visual style.
type Theme struct {
	Name      string
	BG        tcell.Color
	FG        tcell.Color
	Border    tcell.Color
	Title     tcell.Color
	TraceCPU  tcell.Color
	TraceRAM  tcell.Color
	TraceTemp tcell.Color
	Grid      tcell.Color
	Header    tcell.Color
	ProcHigh  tcell.Color // ≥50% CPU/mem
	ProcMid   tcell.Color // 15–50%
	ProcLow   tcell.Color // <15%
	Accent    tcell.Color
	DimFG     tcell.Color

	// Hex strings for tview markup (pre-computed)
	FGHex     string
	DimFGHex  string
	AccentHex string
	TitleHex  string
}

func rgb(r, g, b int32) tcell.Color { return tcell.NewRGBColor(r, g, b) }

func hex(r, g, b int32) string {
	return "#" + toHex(r) + toHex(g) + toHex(b)
}

func toHex(v int32) string {
	const digits = "0123456789abcdef"
	return string([]byte{digits[v>>4], digits[v&0xf]})
}

var allThemes = []Theme{
	{
		Name:      "PHOSPHOR",
		BG:        rgb(0, 8, 0),
		FG:        rgb(0, 220, 40),
		Border:    rgb(0, 110, 18),
		Title:     rgb(0, 255, 60),
		TraceCPU:  rgb(0, 255, 60),
		TraceRAM:  rgb(0, 200, 100),
		TraceTemp: rgb(100, 255, 100),
		Grid:      rgb(0, 40, 8),
		Header:    rgb(0, 180, 40),
		ProcHigh:  rgb(255, 60, 40),
		ProcMid:   rgb(255, 200, 0),
		ProcLow:   rgb(0, 200, 60),
		Accent:    rgb(60, 255, 120),
		DimFG:     rgb(0, 80, 16),
		FGHex:     hex(0, 220, 40),
		DimFGHex:  hex(0, 80, 16),
		AccentHex: hex(60, 255, 120),
		TitleHex:  hex(0, 255, 60),
	},
	{
		Name:      "AMBER",
		BG:        rgb(8, 4, 0),
		FG:        rgb(255, 176, 0),
		Border:    rgb(160, 90, 0),
		Title:     rgb(255, 210, 20),
		TraceCPU:  rgb(255, 210, 20),
		TraceRAM:  rgb(255, 140, 0),
		TraceTemp: rgb(255, 100, 0),
		Grid:      rgb(50, 25, 0),
		Header:    rgb(200, 140, 0),
		ProcHigh:  rgb(255, 60, 40),
		ProcMid:   rgb(255, 210, 20),
		ProcLow:   rgb(180, 120, 0),
		Accent:    rgb(255, 230, 80),
		DimFG:     rgb(100, 55, 0),
		FGHex:     hex(255, 176, 0),
		DimFGHex:  hex(100, 55, 0),
		AccentHex: hex(255, 230, 80),
		TitleHex:  hex(255, 210, 20),
	},
	{
		Name:      "MATRIX",
		BG:        tcell.ColorBlack,
		FG:        rgb(0, 255, 0),
		Border:    rgb(0, 160, 0),
		Title:     rgb(0, 255, 0),
		TraceCPU:  rgb(0, 255, 0),
		TraceRAM:  rgb(80, 255, 80),
		TraceTemp: rgb(0, 200, 0),
		Grid:      rgb(0, 30, 0),
		Header:    rgb(0, 200, 0),
		ProcHigh:  rgb(255, 50, 50),
		ProcMid:   rgb(255, 255, 0),
		ProcLow:   rgb(0, 200, 0),
		Accent:    rgb(180, 255, 180),
		DimFG:     rgb(0, 70, 0),
		FGHex:     hex(0, 255, 0),
		DimFGHex:  hex(0, 70, 0),
		AccentHex: hex(180, 255, 180),
		TitleHex:  hex(0, 255, 0),
	},
	{
		Name:      "CYBER",
		BG:        rgb(0, 4, 16),
		FG:        rgb(0, 220, 255),
		Border:    rgb(0, 100, 180),
		Title:     rgb(0, 255, 255),
		TraceCPU:  rgb(0, 255, 255),
		TraceRAM:  rgb(120, 60, 255),
		TraceTemp: rgb(255, 0, 200),
		Grid:      rgb(0, 25, 55),
		Header:    rgb(0, 180, 220),
		ProcHigh:  rgb(255, 0, 100),
		ProcMid:   rgb(255, 200, 0),
		ProcLow:   rgb(0, 200, 255),
		Accent:    rgb(200, 100, 255),
		DimFG:     rgb(0, 55, 100),
		FGHex:     hex(0, 220, 255),
		DimFGHex:  hex(0, 55, 100),
		AccentHex: hex(200, 100, 255),
		TitleHex:  hex(0, 255, 255),
	},
	{
		Name:      "BLOOD",
		BG:        rgb(8, 0, 0),
		FG:        rgb(200, 30, 30),
		Border:    rgb(130, 15, 15),
		Title:     rgb(255, 60, 60),
		TraceCPU:  rgb(255, 60, 60),
		TraceRAM:  rgb(255, 120, 0),
		TraceTemp: rgb(255, 200, 0),
		Grid:      rgb(35, 0, 0),
		Header:    rgb(200, 40, 40),
		ProcHigh:  rgb(255, 50, 50),
		ProcMid:   rgb(255, 150, 50),
		ProcLow:   rgb(160, 40, 40),
		Accent:    rgb(255, 100, 100),
		DimFG:     rgb(75, 0, 0),
		FGHex:     hex(200, 30, 30),
		DimFGHex:  hex(75, 0, 0),
		AccentHex: hex(255, 100, 100),
		TitleHex:  hex(255, 60, 60),
	},
}

// ThemeNames returns all available theme names (lowercase).
func ThemeNames() []string {
	names := make([]string, len(allThemes))
	for i, t := range allThemes {
		switch t.Name {
		case "PHOSPHOR":
			names[i] = "phosphor"
		case "AMBER":
			names[i] = "amber"
		case "MATRIX":
			names[i] = "matrix"
		case "CYBER":
			names[i] = "cyber"
		case "BLOOD":
			names[i] = "blood"
		}
	}
	return names
}

// GetTheme returns the theme matching name (case-insensitive), defaulting to phosphor.
func GetTheme(name string) (Theme, int) {
	for i, t := range allThemes {
		switch name {
		case "phosphor":
			if t.Name == "PHOSPHOR" {
				return t, i
			}
		case "amber":
			if t.Name == "AMBER" {
				return t, i
			}
		case "matrix":
			if t.Name == "MATRIX" {
				return t, i
			}
		case "cyber":
			if t.Name == "CYBER" {
				return t, i
			}
		case "blood":
			if t.Name == "BLOOD" {
				return t, i
			}
		}
	}
	return allThemes[0], 0
}

// ThemeByIndex returns the theme at the given index (wraps around).
func ThemeByIndex(idx int) Theme {
	return allThemes[idx%len(allThemes)]
}

// ThemeCount returns the number of available themes.
func ThemeCount() int { return len(allThemes) }
