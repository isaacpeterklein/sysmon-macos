package monitor

import (
	"os/exec"
	"strconv"
	"strings"
)

// collectBattery reads battery status from pmset (macOS built-in).
// Returns an empty BatteryStat{HasBattery: false} on desktop Macs or errors.
func collectBattery() BatteryStat {
	out, err := exec.Command("pmset", "-g", "batt").Output()
	if err != nil {
		return BatteryStat{}
	}
	return parsePmset(string(out))
}

// parsePmset parses the output of `pmset -g batt`.
// Typical output:
//
//	Now drawing from 'Battery Power'
//	 -InternalBattery-0 (id=8781579)	72%; discharging; 2:15 remaining present: true
func parsePmset(s string) BatteryStat {
	for _, line := range strings.Split(s, "\n") {
		if !strings.Contains(line, "InternalBattery") {
			continue
		}

		stat := BatteryStat{HasBattery: true}

		// Split on the tab that separates the battery identifier from the data.
		parts := strings.SplitN(line, "\t", 2)
		if len(parts) < 2 {
			return stat
		}
		info := parts[1]

		// Strip the trailing " present: true / false" fragment.
		if idx := strings.Index(info, " present:"); idx >= 0 {
			info = info[:idx]
		}

		fields := strings.Split(info, ";")
		for i, f := range fields {
			f = strings.TrimSpace(f)
			switch i {
			case 0: // "95%"
				f = strings.TrimSuffix(f, "%")
				if pct, err := strconv.ParseFloat(f, 64); err == nil {
					stat.Percent = pct
				}
			case 1: // "charging" | "discharging" | "charged"
				stat.Charging = strings.Contains(f, "charg") // true for both "charging" and "charged"
			case 2: // "2:15 remaining" | "(no estimate)"
				f = strings.TrimSuffix(f, " remaining")
				f = strings.Trim(f, "()")
				stat.TimeLeft = f
			}
		}
		return stat
	}
	return BatteryStat{}
}
