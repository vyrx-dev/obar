package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/system"
)

// The disk card is a calm, read-only summary: one root row, a /boot warning
// only when it matters, and the largest home folders. The folder scan is the
// only slow part, so its result is cached and refreshed at a 60 s floor.
const (
	diskMenuLimit         = 6
	diskFolderLimit       = 5
	diskFolderScanTimeout = 1500 * time.Millisecond
	diskFolderCacheTTL    = 60 * time.Second

	// diskMenuIcon is the CaskaydiaCove Nerd Font disk mark.
	diskMenuIcon rune = '\U000F01BC'
	// The root summary gives two text lines room to breathe; folder rows stay
	// one tight line.
	diskStatusHeight int32 = 42
	diskRowHeight    int32 = 24
	diskCardGap      int32 = 6
)

// diskMenuItems builds the card. An empty mount list is a quiet status row.
// The header is empty on purpose: the card opens straight into its content,
// like the battery card.
func diskMenuItems(mounts []system.DiskMount, folders []system.DiskFolder, scanning bool) (menu.Header, []menu.Item) {
	if len(mounts) == 0 {
		return menu.Header{}, []menu.Item{
			{Spacer: true, Height: diskCardGap},
			{Static: true, Disabled: true, Height: 28, Label: "no storage mounts"},
			{Spacer: true, Height: diskCardGap},
		}
	}
	root := diskRootMount(mounts)
	items := make([]menu.Item, 0, len(folders)+6)
	items = append(items,
		menu.Item{Spacer: true, Height: diskCardGap},
		menu.Item{
			Static:         true,
			TightIcon:      true,
			Height:         diskStatusHeight,
			Icon:           diskMenuIcon,
			Label:          fmt.Sprintf("%s / %s", formatDiskBytes(root.UsedBytes), formatDiskBytes(root.TotalBytes)),
			Detail:         fmt.Sprintf("%s free", formatDiskBytes(root.AvailBytes)),
			Trailing:       fmt.Sprintf("%d%%", root.Percent),
			DetailWarning:  root.Warning,
			DetailCritical: root.Critical,
		},
	)
	// A healthy boot partition is not worth a row; only the low-space warning
	// earns one, because a full /boot breaks the next NixOS rebuild.
	if boot, ok := diskBootMount(mounts); ok && (boot.Warning || boot.Critical) {
		items = append(items, menu.Item{
			Static:         true,
			Height:         diskRowHeight,
			Label:          "/boot low",
			Trailing:       fmt.Sprintf("%s free", formatDiskBytes(boot.AvailBytes)),
			DetailWarning:  boot.Warning,
			DetailCritical: boot.Critical,
		})
	}
	if scanning || len(folders) > 0 {
		items = append(items,
			menu.Item{Separator: true, Height: 9},
			menu.Item{Heading: true, Static: true, Height: 20, Label: "folders"},
		)
		if scanning {
			items = append(items, menu.Item{
				Static:   true,
				Disabled: true,
				Height:   diskRowHeight,
				Label:    "scanning…",
			})
		} else {
			for _, folder := range folders {
				items = append(items, menu.Item{
					Static:   true,
					Height:   diskRowHeight,
					Label:    folder.Name,
					Trailing: formatDiskBytes(folder.Bytes),
				})
			}
		}
	}
	items = append(items, menu.Item{Spacer: true, Height: diskCardGap})
	return menu.Header{}, items
}

// diskMenuLoadingItems is the first-open state while the background probe is
// still reading the mount table. A later SetItems replaces it.
func diskMenuLoadingItems() (menu.Header, []menu.Item) {
	return menu.Header{}, []menu.Item{
		{Spacer: true, Height: diskCardGap},
		{Static: true, Disabled: true, Height: 28, Label: "reading disks…"},
		{Spacer: true, Height: diskCardGap},
	}
}

// diskRootMount picks the root filesystem. ReadDiskMounts already sorts it
// first; the scan keeps every mount so the fallback matters only on an odd
// system without a root row.
func diskRootMount(mounts []system.DiskMount) system.DiskMount {
	for _, mount := range mounts {
		if mount.Mount == "/" {
			return mount
		}
	}
	return mounts[0]
}

func diskBootMount(mounts []system.DiskMount) (system.DiskMount, bool) {
	for _, mount := range mounts {
		if mount.Mount == "/boot" {
			return mount, true
		}
	}
	return system.DiskMount{}, false
}

// formatDiskBytes prints a compact binary unit for the root and folder rows:
// 412G, 1.5T, 980M. Values of 100 units and above drop the decimal so the line
// stays short.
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
