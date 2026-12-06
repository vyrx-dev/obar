package main

import (
	"fmt"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/system"
)

// memoryMenuIcon is the CaskaydiaCove Nerd Font memory chip glyph.
const memoryMenuIcon rune = '\U000F035B'

const (
	memoryMenuTopGapID        = "memory:gap:top"
	memoryMenuHeroTopID       = "memory:hero:top"
	memoryMenuHeroID          = "memory:hero"
	memoryMenuSwapID          = "memory:swap"
	memoryMenuHeroBottomID    = "memory:hero:bottom"
	memoryMenuSectionGapID    = "memory:gap:section"
	memoryMenuProcessesID     = "memory:processes"
	memoryMenuProcessRowID    = "memory:process:%d"
	memoryHeroWarningPercent  = 80
	memoryHeroCriticalPercent = 92
	memorySwapWarningPercent  = 50
	memorySwapCriticalPercent = 80
)

// memoryMenuItems builds the read-only memory card. Only capacity is a bounded
// meter; swap is one quiet line and only while it is actually in use, and the
// process list stays text with bare right-aligned sizes.
func memoryMenuItems(detail system.MemoryDetail, ok bool) (menu.Header, []menu.Item) {
	header := menu.Header{Icon: memoryMenuIcon, Title: "memory"}

	level := 0
	label, trailing := "memory unavailable", "--"
	if ok {
		level = clampMemoryPercent(detail.Percent)
		label = fmt.Sprintf("%s / %s", formatMemBytes(detail.UsedBytes), formatMemBytes(detail.TotalBytes))
		trailing = fmt.Sprintf("%d%%", level)
	}

	items := []menu.Item{
		spacer(memoryMenuTopGapID, 6),
		{ID: memoryMenuHeroTopID, Spacer: true, Height: 4, Box: true, BoxStart: true},
		{
			ID:             memoryMenuHeroID,
			Meter:          true,
			Static:         true,
			Height:         34,
			Label:          label,
			Trailing:       trailing,
			Level:          level,
			DetailWarning:  ok && detail.Percent >= memoryHeroWarningPercent && detail.Percent < memoryHeroCriticalPercent,
			DetailCritical: ok && detail.Percent >= memoryHeroCriticalPercent,
			Box:            true,
		},
	}

	if ok && detail.SwapTotalBytes > 0 && detail.SwapUsedBytes > 0 {
		swapPercent := clampMemoryPercent(detail.SwapPercent)
		items = append(items, menu.Item{
			ID:     memoryMenuSwapID,
			Static: true,
			Height: 22,
			Label: fmt.Sprintf("swap · %s / %s",
				formatMemBytes(detail.SwapUsedBytes), formatMemBytes(detail.SwapTotalBytes)),
			Trailing:       fmt.Sprintf("%d%%", swapPercent),
			DetailWarning:  detail.SwapPercent >= memorySwapWarningPercent && detail.SwapPercent < memorySwapCriticalPercent,
			DetailCritical: detail.SwapPercent >= memorySwapCriticalPercent,
			Box:            true,
		})
	}

	items = append(items, menu.Item{
		ID: memoryMenuHeroBottomID, Spacer: true, Height: 4, Box: true, BoxEnd: true,
	})

	if len(detail.Top) > 0 {
		items = append(items,
			spacer(memoryMenuSectionGapID, 8),
			menu.Item{
				ID:      memoryMenuProcessesID,
				Label:   "top processes",
				Section: true,
				Static:  true,
				Height:  20,
			})
		for index, process := range detail.Top {
			if index >= 3 {
				break
			}
			items = append(items, menu.Item{
				ID:       fmt.Sprintf(memoryMenuProcessRowID, index),
				Label:    process.Name,
				Trailing: formatMemBytes(process.Bytes),
				Static:   true,
				Height:   22,
			})
		}
	}

	return header, items
}

// formatMemBytes is the card's bare size: one decimal in GiB once a value is a
// full GiB, whole MiB below that. It carries no padding of its own so the
// trailing column stays right-aligned.
func formatMemBytes(bytes uint64) string {
	const (
		mib = uint64(1024 * 1024)
		gib = uint64(1024 * 1024 * 1024)
	)
	if bytes >= gib {
		return fmt.Sprintf("%.1f GiB", float64(bytes)/float64(gib))
	}
	return fmt.Sprintf("%d MiB", bytes/mib)
}

// clampMemoryPercent keeps a meter level inside the 0..100 range menu.Item
// documents, so a malformed reading can never stretch the track.
func clampMemoryPercent(percent int) int {
	if percent < 0 {
		return 0
	}
	if percent > 100 {
		return 100
	}
	return percent
}
