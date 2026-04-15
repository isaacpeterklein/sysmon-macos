package monitor

import (
	"os/exec"
	"strconv"
	"strings"
)

// tryOSXCPUTemp attempts to read the CPU die temperature from the
// osx-cpu-temp CLI tool (install via: brew install osx-cpu-temp).
// Returns (celsius, true) on success, (0, false) if unavailable.
func tryOSXCPUTemp() (float64, bool) {
	out, err := exec.Command("osx-cpu-temp").Output()
	if err != nil {
		return 0, false
	}
	// Output is "56.2°C\n" – strip the unit and parse.
	s := strings.TrimSpace(string(out))
	s = strings.TrimSuffix(s, "°C")
	s = strings.TrimSuffix(s, " °C")
	s = strings.TrimSpace(s)
	temp, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return temp, true
}
