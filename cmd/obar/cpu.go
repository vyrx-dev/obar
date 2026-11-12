package main

import (
	"fmt"
	"log"
	"sync"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/system"
	"github.com/vyrx-dev/obar/internal/theme"
)

const (
	cpuChartID = "cpu:chart"
	cpuGapID   = "cpu:gap"
	cpuLoadID  = "cpu:load"
)

// cpuTemperatureFailureOnce keeps a machine without a CPU sensor from logging
// once per tick while the card is open.
var cpuTemperatureFailureOnce sync.Once

// cpuSource is the part of internal/system the CPU card reads. Keeping it an
// interface lets a test prove that opening the card only reads the last
// published sample and the recorded trend, and never samples or ticks itself.
type cpuSource interface {
	CPUSnapshot() (system.Snapshot, system.CPUTrend)
}

// cpuCard renders the CPU menu: one aggregate percentage with its one-minute
// trend, and one detail row with the load average, the thread count and the
// package temperature. The percentage comes from the shared 2 s tick; the load
// average and the temperature are read on open and on that same tick only while
// the card is open, so a closed card reads nothing and owns no timer.
type cpuCard struct {
	system      cpuSource
	loadAverage func() (system.LoadAverage, error)
	temperature func() (int, error)
}

func (c cpuCard) build() (menu.Header, []menu.Item) {
	snapshot, trend := c.system.CPUSnapshot()

	load, loadOK := system.LoadAverage{}, false
	if c.loadAverage != nil {
		if value, err := c.loadAverage(); err == nil {
			load, loadOK = value, true
		}
	}
	celsius, temperatureOK := 0, false
	if c.temperature != nil {
		if value, err := c.temperature(); err == nil {
			celsius, temperatureOK = value, true
		} else {
			cpuTemperatureFailureOnce.Do(func() {
				log.Printf("obar: cpu temperature: %v", err)
			})
		}
	}

	// The hero graph is the card's heading, so there is no separate title row:
	// the first thing in the card is the figure the bar label summarises.
	hero := menu.Item{
		ID:          cpuChartID,
		Chart:       true,
		Label:       "cpu",
		Trailing:    cpuPercentLabel(snapshot.CPUPercent, snapshot.CPUOK),
		Samples:     trend.CPU,
		SampleAxis:  system.CPUHistorySamples,
		GraphHeight: theme.MenuChartGraphHeight,
		Critical:    cpuCritical(snapshot.CPUPercent, snapshot.CPUOK),
	}

	detail := cpuDetailRow(snapshot, load, loadOK, celsius, temperatureOK)
	return menu.Header{}, []menu.Item{
		hero,
		menu.Item{ID: cpuGapID, Spacer: true, Height: theme.MenuSectionGap},
		detail,
	}
}

func cpuPercentLabel(percent int, ok bool) string {
	if !ok {
		return "--"
	}
	return fmt.Sprintf("%d%%", percent)
}

// cpuCritical applies the bar module's own 92 % threshold.
func cpuCritical(percent int, ok bool) bool {
	return ok && percent >= theme.CPUCriticalUsage
}

// cpuDetailRow is the one quiet line under the graph: the load average and a
// small caption with the thread count and the package temperature. The caption
// turns critical with the temperature, and each segment is hidden when its
// source is unreadable.
func cpuDetailRow(snapshot system.Snapshot, load system.LoadAverage, loadOK bool, celsius int, temperatureOK bool) menu.Item {
	row := menu.Item{
		ID:     cpuLoadID,
		Note:   true,
		Label:  "load",
		Height: theme.MenuNoteCaptionRowHeight,
	}
	if loadOK {
		row.Trailing = formatLoadAverage(load)
	}
	if snapshot.CPUThreads > 0 {
		row.Caption = fmt.Sprintf("%d threads", snapshot.CPUThreads)
	}
	if temperatureOK {
		row.CaptionValue = fmt.Sprintf("%d°C", celsius)
		row.CaptionCritical = celsius >= theme.CPUTemperatureHigh
	}
	return row
}

// formatLoadAverage prints the 1, 5 and 15 minute averages slash-separated with
// no spaces, so the three figures stay clearly distinct on one line.
func formatLoadAverage(load system.LoadAverage) string {
	return fmt.Sprintf("%.2f/%.2f/%.2f", load.One, load.Five, load.Fifteen)
}
