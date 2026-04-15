package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/isaacklein0/sysmon/ui"
)

const version = "1.0.0"

func main() {
	themeFlag := flag.String("theme", "phosphor", "Visual theme: phosphor, amber, matrix, cyber, blood")
	intervalFlag := flag.Int("interval", 1000, "Update interval in milliseconds (min 200)")
	procsFlag := flag.Int("procs", 20, "Number of processes to display")
	verFlag := flag.Bool("version", false, "Print version and exit")
	flag.Parse()

	if *verFlag {
		fmt.Printf("sysmon v%s\n", version)
		os.Exit(0)
	}

	if *intervalFlag < 200 {
		*intervalFlag = 200
	}
	if *procsFlag < 1 {
		*procsFlag = 1
	}

	cfg := ui.Config{
		Theme:    *themeFlag,
		Interval: *intervalFlag,
		MaxProcs: *procsFlag,
	}

	if err := ui.Run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "fatal:", err)
		os.Exit(1)
	}
}
