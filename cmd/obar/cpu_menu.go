package main

import (
	"fmt"
	"time"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/system"
	"github.com/vyrx-dev/obar/internal/theme"
)

const (
	// cpuSampleDelay is the one-shot warmup before the second /proc/<pid>/stat
	// pass. It is not a recurring timer: after this sample the open card rides
	// the existing 2 s system tick.
	cpuSampleDelay = 200 * time.Millisecond

	// cpuMenuIcon is the Nerd Font CPU glyph used by the card header.
	cpuMenuIcon rune = '\U000F061A'

	// cpuUsageWarning sits below the bar's own 92 % critical tone: the number
	// and meter turn amber before the module itself would.
	cpuUsageWarning = 75
	// CPU package temperatures in degrees Celsius. 80 °C is a sustained-load
	// warning; 92 °C is the same critical threshold the bar uses for CPU usage.
	cpuTemperatureWarning  = 80
	cpuTemperatureCritical = 92
)

// cpuMenuHeader is the compact top row shared by the CPU card and its tests.
func cpuMenuHeader() menu.Header {
	return menu.Header{Title: "cpu", Icon: cpuMenuIcon}
}

// cpuMenuItems builds the read-only CPU card: one bounded usage meter, a load
// and temperature line, and the three busiest process names. Only the usage
// share is a meter; the load, temperature and process values stay bare,
// right-aligned numbers so they read as values rather than progress.
func cpuMenuItems(snap system.Snapshot, load [3]float64, loadOK bool, tempC int, tempOK bool, procs []system.ProcCPU, sampling bool) []menu.Item {
	usage := "--"
	if snap.CPUOK {
		usage = fmt.Sprintf("%d%%", snap.CPUPercent)
	}
	hero := menu.Item{
		Meter:          true,
		Static:         true,
		Box:            true,
		BoxStart:       true,
		Height:         34,
		Label:          "usage",
		Trailing:       usage,
		Level:          snap.CPUPercent,
		DetailWarning:  snap.CPUOK && snap.CPUPercent >= cpuUsageWarning && snap.CPUPercent < theme.CPUCriticalUsage,
		DetailCritical: snap.CPUOK && snap.CPUPercent >= theme.CPUCriticalUsage,
	}
	items := []menu.Item{hero}

	if loadOK || tempOK {
		label := "temperature"
		if loadOK {
			label = fmt.Sprintf("load %.2f · %.2f · %.2f", load[0], load[1], load[2])
		}
		stat := menu.Item{
			Static: true,
			Box:    true,
			BoxEnd: true,
			Height: 22,
			Label:  label,
		}
		if tempOK {
			stat.Trailing = fmt.Sprintf("%d°C", tempC)
			stat.DetailWarning = tempC >= cpuTemperatureWarning && tempC < cpuTemperatureCritical
			stat.DetailCritical = tempC >= cpuTemperatureCritical
		}
		items = append(items, stat)
	} else {
		// With no load or temperature line the meter is the whole hero box, so
		// the panel still closes on the only row it has.
		items[0].BoxEnd = true
	}

	items = append(items, menu.Item{Section: true, Static: true, Height: 20, Label: "top processes"})
	switch {
	case sampling && len(procs) == 0:
		items = append(items, menu.Item{Static: true, Disabled: true, Height: 22, Label: "sampling..."})
	case len(procs) == 0:
		items = append(items, menu.Item{Static: true, Disabled: true, Height: 22, Label: "idle"})
	default:
		if len(procs) > 3 {
			procs = procs[:3]
		}
		for _, proc := range procs {
			items = append(items, menu.Item{
				Static:   true,
				Height:   22,
				Label:    proc.Name,
				Trailing: fmt.Sprintf("%d%%", proc.Percent),
			})
		}
	}
	return items
}
