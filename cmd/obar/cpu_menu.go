package main

import (
	"fmt"
	"time"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/system"
	"github.com/vyrx-dev/obar/internal/theme"
)

const (
	// cpuSampleDelay is the one-shot warmup between the baseline and the second
	// /proc/<pid>/stat pass. It is not a recurring timer: after this sample the
	// open card rides the existing 2 s system tick.
	cpuSampleDelay = 200 * time.Millisecond

	// cpuMenuIcon is the Nerd Font CPU glyph drawn beside the meter's label.
	cpuMenuIcon rune = '\U000F061A'

	// cpuMenuCoresID names the optional per-core strip row.
	cpuMenuCoresID = "cpu:cores"

	// cpuUsageWarning sits below the bar's own 92 % critical tone: the number
	// and meter turn amber before the module itself would.
	cpuUsageWarning = 75
	// CPU package temperatures in degrees Celsius. 80 °C is a sustained-load
	// warning; 92 °C is the same critical threshold the bar uses for CPU usage.
	cpuTemperatureWarning  = 80
	cpuTemperatureCritical = 92
)

// cpuMenuItems builds the compact read-only CPU card: one borderless usage
// meter, an optional per-core strip, a load and temperature line, and the five
// busiest process names. Only the bounded usage share is a meter; every other
// value stays a bare, right-aligned number so it reads as a value rather than a
// progress control.
func cpuMenuItems(snap system.Snapshot, cores []int, load [3]float64, loadOK bool, tempC int, tempOK bool, procs []system.ProcCPU, sampling bool) []menu.Item {
	usage := "--"
	if snap.CPUOK {
		usage = fmt.Sprintf("%d%%", snap.CPUPercent)
	}
	items := []menu.Item{
		{Spacer: true, Height: 6},
		{
			Meter:          true,
			Static:         true,
			Height:         34,
			Label:          string(cpuMenuIcon) + "  cpu",
			Trailing:       usage,
			Level:          snap.CPUPercent,
			DetailWarning:  snap.CPUOK && snap.CPUPercent >= cpuUsageWarning && snap.CPUPercent < theme.CPUCriticalUsage,
			DetailCritical: snap.CPUOK && snap.CPUPercent >= theme.CPUCriticalUsage,
		},
	}

	// A single-core VM reads the same number twice, so the strip only appears
	// when there is more than one core to compare.
	if len(cores) > 1 {
		items = append(items, menu.Item{
			ID:       cpuMenuCoresID,
			Static:   true,
			Height:   24,
			CoreBars: cores,
		})
	}

	if loadOK || tempOK {
		label := "temperature"
		if loadOK {
			label = formatCPULoad(load)
		}
		stat := menu.Item{
			Static: true,
			Height: 22,
			Label:  label,
		}
		if tempOK {
			stat.Trailing = fmt.Sprintf("%d°C", tempC)
			stat.DetailWarning = tempC >= cpuTemperatureWarning && tempC < cpuTemperatureCritical
			stat.DetailCritical = tempC >= cpuTemperatureCritical
		}
		items = append(items, stat)
	}

	items = append(items,
		menu.Item{Separator: true, Height: 9},
		menu.Item{Heading: true, Static: true, Height: 20, Label: "top processes"},
	)
	switch {
	case sampling && len(procs) == 0:
		items = append(items, menu.Item{Static: true, Disabled: true, Height: 24, Label: "sampling..."})
	case len(procs) == 0:
		items = append(items, menu.Item{Static: true, Disabled: true, Height: 24, Label: "idle"})
	default:
		if len(procs) > 5 {
			procs = procs[:5]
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
	items = append(items, menu.Item{Spacer: true, Height: 6})
	return items
}

// formatCPULoad prints the 1/5/15-minute averages as one compact run of values,
// two spaces apart and without the "load" prefix the row does not need. A value
// at or above 100 drops to one decimal so an unusually loaded machine never
// collides with the right-aligned temperature at the card's 280 px width.
func formatCPULoad(load [3]float64) string {
	layout := "%.2f  %.2f  %.2f"
	for _, value := range load {
		if value >= 100 {
			layout = "%.1f  %.1f  %.1f"
			break
		}
	}
	return fmt.Sprintf(layout, load[0], load[1], load[2])
}
