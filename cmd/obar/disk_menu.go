package main

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/system"
	"github.com/vyrx-dev/obar/internal/theme"
)

// The disk card is a calm, read-only summary: one root hero meter, a /boot
// warning only when it matters, and the largest home folders. The folder scan
// is the only slow part, so its result is cached and refreshed at a 60 s floor.
const (
	diskMenuLimit         = 6
	diskFolderLimit       = 6
	diskFolderScanTimeout = 1500 * time.Millisecond
	diskFolderCacheTTL    = 60 * time.Second

	// diskMenuIcon is the CaskaydiaCove Nerd Font disk mark.
	diskMenuIcon rune = '\U000F01BC'
	// The hero meter gives two text lines plus the segmented track room to
	// breathe; folder rows stay one tight line.
	diskStatusHeight int32 = 52
	diskRowHeight    int32 = 24
	diskCardGap      int32 = 6
	// diskSegmentMinShare keeps a folder below one percent of the whole disk
	// off the meter: its slice would be a sub-pixel sliver even though the
	// folder still earns a clean row in the list below.
	diskSegmentMinShare = 1.0
)

// diskMeterPlan is the hero meter's breakdown. Segments follow the folder list
// order (largest first) and colors names the folders that received a slice, so
// the rows below can carry the exact matching dot.
type diskMeterPlan struct {
	segments []menu.MeterSegment
	colors   map[string]color.RGBA
}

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
	plan := diskStoragePlan(folders, root.UsedBytes, root.TotalBytes)
	items := make([]menu.Item, 0, len(folders)+6)
	items = append(items,
		menu.Item{Spacer: true, Height: diskCardGap},
		menu.Item{
			Static:         true,
			Meter:          true,
			Height:         diskStatusHeight,
			Label:          string(diskMenuIcon) + "  " + fmt.Sprintf("%s / %s", formatDiskBytes(root.UsedBytes), formatDiskBytes(root.TotalBytes)),
			Detail:         fmt.Sprintf("%s free", formatDiskBytes(root.AvailBytes)),
			Trailing:       fmt.Sprintf("%d%%", root.Percent),
			Level:          root.Percent,
			DetailWarning:  root.Warning,
			DetailCritical: root.Critical,
			MeterSegments:  plan.segments,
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
			hasDots := len(plan.colors) > 0
			for _, folder := range folders {
				row := menu.Item{
					Static:   true,
					Height:   diskRowHeight,
					Label:    folder.Name,
					Trailing: formatDiskBytes(folder.Bytes),
				}
				if dot, ok := plan.colors[folder.Name]; ok {
					row.LeadingDot = dot
				} else if hasDots {
					row.LeadingDotSlot = true
				}
				items = append(items, row)
			}
		}
	}
	items = append(items, menu.Item{Spacer: true, Height: diskCardGap})
	return menu.Header{}, items
}

// diskStoragePlan turns the cached folder sizes into the hero meter's slices.
// Folder slices take the calm theme colours in list order; used space the scan
// cannot attribute becomes one neutral "other used" slice, and the free space
// is simply the dark track left over.
//
// The folder total is defensively clamped to the filesystem's used bytes: on
// btrfs, reflinks, snapshots and compression can make the per-folder block
// totals exceed the mount's own used figure, and a breakdown that claims more
// than the disk holds is worse than a quiet one.
func diskStoragePlan(folders []system.DiskFolder, used, total uint64) diskMeterPlan {
	if used == 0 || total == 0 {
		return diskMeterPlan{}
	}
	plan := diskMeterPlan{colors: make(map[string]color.RGBA)}
	folderSum := uint64(0)
	for _, folder := range folders {
		if len(plan.segments) >= len(theme.DiskSegmentColors) {
			break
		}
		if folder.Bytes == 0 {
			continue
		}
		share := float64(folder.Bytes) / float64(total) * 100
		if share < diskSegmentMinShare {
			continue
		}
		segmentColor := theme.DiskSegmentColors[len(plan.segments)]
		plan.segments = append(plan.segments, menu.MeterSegment{
			Percent: share,
			Color:   segmentColor,
		})
		plan.colors[folder.Name] = segmentColor
		folderSum = diskByteSum(folderSum, folder.Bytes)
	}
	if folderSum > used {
		scale := float64(used) / float64(folderSum)
		for index := range plan.segments {
			plan.segments[index].Percent *= scale
		}
		folderSum = used
	}
	if other := used - folderSum; other > 0 {
		plan.segments = append(plan.segments, menu.MeterSegment{
			Percent: float64(other) / float64(total) * 100,
			Color:   theme.DiskOtherFill,
		})
	}
	return plan
}

// diskByteSum adds two byte counts without wrapping, so a pathological folder
// total pins at the maximum instead of looking small.
func diskByteSum(total, add uint64) uint64 {
	if add > ^uint64(0)-total {
		return ^uint64(0)
	}
	return total + add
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
