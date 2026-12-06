package main

import (
	"fmt"
	"path"
	"strings"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/system"
)

// The disk card is read-only: it shows one bounded meter per real storage
// mount and nothing else. The cap matches the card's six-row maximum; reading
// six mounts costs one /proc/mounts parse and six statfs calls.
const (
	diskMenuLimit = 6
	// diskMenuIcon is the CaskaydiaCove Nerd Font disk mark.
	diskMenuIcon rune = '\U000F01BC'
	// A meter box is 50 px: two text lines and the 6 px track with its gap.
	diskMeterHeight int32 = 50
	diskMountGap    int32 = 6
)

// diskMenuItems builds the card for one on-demand snapshot. An empty list is a
// single quiet row rather than a blank card.
func diskMenuItems(mounts []system.DiskMount) (menu.Header, []menu.Item) {
	header := menu.Header{Title: "disk", Icon: diskMenuIcon}
	if len(mounts) == 0 {
		return header, []menu.Item{{
			Static:   true,
			Disabled: true,
			Height:   28,
			Label:    "no storage mounts",
		}}
	}
	items := make([]menu.Item, 0, len(mounts)*2+2)
	items = append(items, menu.Item{Spacer: true, Height: diskMountGap})
	for index, mount := range mounts {
		if index > 0 {
			items = append(items, menu.Item{Spacer: true, Height: diskMountGap})
		}
		items = append(items, menu.Item{
			Meter:          true,
			Static:         true,
			Box:            true,
			BoxStart:       true,
			BoxEnd:         true,
			Height:         diskMeterHeight,
			Label:          diskMountLabel(mount.Mount),
			Detail:         diskMountDetail(mount),
			Trailing:       fmt.Sprintf("%d%%", mount.Percent),
			Level:          mount.Percent,
			DetailWarning:  mount.Warning,
			DetailCritical: mount.Critical,
		})
	}
	items = append(items, menu.Item{Spacer: true, Height: diskMountGap})
	return header, items
}

// diskMenuLoadingItems is the first-open state while the background probe is
// still reading /proc/mounts. A later SetItems replaces it with real rows.
func diskMenuLoadingItems() (menu.Header, []menu.Item) {
	return menu.Header{Title: "disk", Icon: diskMenuIcon}, []menu.Item{{
		Static:   true,
		Disabled: true,
		Height:   28,
		Label:    "reading disks…",
	}}
}

// diskMountDetail is the exact usage line under the mount label, matching the
// bar's percent while showing the bytes behind it.
func diskMountDetail(mount system.DiskMount) string {
	return fmt.Sprintf("%s / %s · %s free",
		formatDiskBytes(mount.UsedBytes),
		formatDiskBytes(mount.TotalBytes),
		formatDiskBytes(mount.AvailBytes))
}

// diskMountLabel keeps the two mount points the owner acts on verbatim and
// shortens removable and auxiliary mounts to their last path element.
func diskMountLabel(mount string) string {
	if mount == "/" || mount == "/boot" {
		return mount
	}
	if strings.HasPrefix(mount, "/run/media/") || strings.HasPrefix(mount, "/mnt/") {
		if base := path.Base(mount); base != "/" && base != "." {
			return base
		}
	}
	return mount
}

// formatDiskBytes prints a compact binary unit for the meter line: 412G,
// 1.5T, 980M. Values of 100 units and above drop the decimal so the line stays
// short.
func formatDiskBytes(bytes uint64) string {
	const (
		kib = uint64(1) << 10
		mib = uint64(1) << 20
		gib = uint64(1) << 30
		tib = uint64(1) << 40
	)
	switch {
	case bytes >= tib:
		return formatDiskUnit(float64(bytes)/float64(tib), "T")
	case bytes >= gib:
		return formatDiskUnit(float64(bytes)/float64(gib), "G")
	case bytes >= mib:
		return formatDiskUnit(float64(bytes)/float64(mib), "M")
	case bytes >= kib:
		return formatDiskUnit(float64(bytes)/float64(kib), "K")
	default:
		return fmt.Sprintf("%dB", bytes)
	}
}

func formatDiskUnit(value float64, unit string) string {
	text := fmt.Sprintf("%.1f", value)
	if value >= 100 {
		text = fmt.Sprintf("%.0f", value)
	}
	return strings.TrimSuffix(text, ".0") + unit
}
