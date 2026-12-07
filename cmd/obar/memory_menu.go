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
	memoryMenuHeroID          = "memory:hero"
	memoryMenuSwapID          = "memory:swap"
	memoryMenuSeparatorID     = "memory:separator"
	memoryMenuProcessesID     = "memory:processes"
	memoryMenuProcessRowID    = "memory:process:%d"
	memoryMenuBottomGapID     = "memory:gap:bottom"
	memoryHeroWarningPercent  = 80
	memoryHeroCriticalPercent = 92
	memorySwapWarningPercent  = 50
	memorySwapCriticalPercent = 80
)

// memoryMenuItems builds the read-only memory card as a borderless stack, like
// the battery card: no title bar, no boxed meter, one quiet swap line only
// while swap is in use, and a plain process list with bare right-aligned sizes.
func memoryMenuItems(detail system.MemoryDetail, ok bool) (menu.Header, []menu.Item) {
	label, trailing := string(memoryMenuIcon)+"  memory unavailable", "--"
	if ok {
		label = string(memoryMenuIcon) + "  " +
			fmt.Sprintf("%s / %s", formatMemBytes(detail.UsedBytes), formatMemBytes(detail.TotalBytes))
		trailing = fmt.Sprintf("%d%%", detail.Percent)
	}

	items := []menu.Item{
		spacer(memoryMenuTopGapID, 6),
		{
			ID:             memoryMenuHeroID,
			Meter:          true,
			Static:         true,
			Height:         34,
			Label:          label,
			Trailing:       trailing,
			Level:          detail.Percent,
			DetailWarning:  ok && detail.Percent >= memoryHeroWarningPercent && detail.Percent < memoryHeroCriticalPercent,
			DetailCritical: ok && detail.Percent >= memoryHeroCriticalPercent,
		},
	}

	if ok && detail.SwapTotalBytes > 0 && detail.SwapUsedBytes > 0 {
		items = append(items, menu.Item{
			ID:     memoryMenuSwapID,
			Static: true,
			Height: 22,
			Label: fmt.Sprintf("swap · %s / %s",
				formatMemBytes(detail.SwapUsedBytes), formatMemBytes(detail.SwapTotalBytes)),
			Trailing:       fmt.Sprintf("%d%%", detail.SwapPercent),
			DetailWarning:  detail.SwapPercent >= memorySwapWarningPercent && detail.SwapPercent < memorySwapCriticalPercent,
			DetailCritical: detail.SwapPercent >= memorySwapCriticalPercent,
		})
	}

	if len(detail.Top) > 0 {
		items = append(items,
			menu.Item{ID: memoryMenuSeparatorID, Separator: true, Height: 9},
			menu.Item{
				ID:      memoryMenuProcessesID,
				Label:   "top processes",
				Heading: true,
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
				Height:   24,
			})
		}
	}

	items = append(items, spacer(memoryMenuBottomGapID, 6))
	return menu.Header{}, items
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
