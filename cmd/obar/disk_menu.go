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
// warning only when it matters, optional settings.diskPaths mount meters, and
// the measured folders. The folder scan is the only slow part, so its result
// is cached and refreshed at a 60 s floor.
const (
	diskMenuLimit         = 6
	diskFolderLimit       = 6
	diskFolderScanTimeout = 1500 * time.Millisecond
	diskFolderCacheTTL    = 60 * time.Second

	// diskMenuIcon is the CaskaydiaCove Nerd Font disk mark.
	diskMenuIcon rune = '\U000F01BC'
	// The hero meter is one compact text line plus the segmented track: the
	// bar module just above the card already shows the percentage, so the row
	// does not repeat it on a second line.
	diskStatusHeight int32 = 34
	diskRowHeight    int32 = 24
	// A custom mount point keeps the wider two-line row: its path labels the
	// row and its used / total / free detail explains it, so several fit
	// without boxing the card.
	diskMountRowHeight int32 = 48
	diskCardGap        int32 = 6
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
func diskMenuItems(mounts, extraMounts []system.DiskMount, folders []system.DiskFolder, scanning bool) (menu.Header, []menu.Item) {
	if len(mounts) == 0 {
		return menu.Header{}, []menu.Item{
			{Spacer: true, Height: diskCardGap},
			{Static: true, Disabled: true, Height: 28, Label: "no storage mounts"},
			{Spacer: true, Height: diskCardGap},
		}
	}
	root := diskRootMount(mounts)
	plan := diskStoragePlan(folders, root)
	items := make([]menu.Item, 0, len(folders)+6)
	items = append(items,
		menu.Item{Spacer: true, Height: diskCardGap},
		menu.Item{
			Static:         true,
			Meter:          true,
			Height:         diskStatusHeight,
			Label:          string(diskMenuIcon) + "  " + fmt.Sprintf("%s / %s", formatDiskBytes(root.UsedBytes), formatDiskBytes(root.TotalBytes)),
			Trailing:       fmt.Sprintf("%s free", formatDiskBytes(root.AvailBytes)),
			Level:          root.Percent,
			DetailWarning:  root.Warning,
			DetailCritical: root.Critical,
			MeterSegments:  plan.segments,
		},
	)
	// A configured mount point earns its own compact meter, below the root and
	// above the folder list. No arbitrary count: the card scrolls when needed.
	for _, mount := range extraMounts {
		items = append(items, menu.Item{
			Static:         true,
			Meter:          true,
			Height:         diskMountRowHeight,
			Label:          mount.Mount,
			Detail:         fmt.Sprintf("%s / %s · %s free", formatDiskBytes(mount.UsedBytes), formatDiskBytes(mount.TotalBytes), formatDiskBytes(mount.AvailBytes)),
			Trailing:       fmt.Sprintf("%d%%", mount.Percent),
			Level:          mount.Percent,
			DetailWarning:  mount.Warning,
			DetailCritical: mount.Critical,
		})
	}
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
// Two defensiveness rules keep the breakdown honest:
//   - Folders measured on another filesystem (a separate /home partition, an
//     external ~/Games drive) never contribute to the root pool's slices,
//     though they still earn a row in the folder list. Pool membership comes
//     from the backing device, because btrfs subvolumes of one pool report a
//     different statfs id each.
//   - A nested custom directory (both ~/work and ~/work/app configured) is
//     listed once but counted once: only the top-level folder receives a meter
//     slice, so the same bytes never appear twice on the bar.
//   - On btrfs, reflinks, snapshots and compression can make the per-folder
//     block totals exceed the mount's own used figure. The folder weights are
//     normalized against used space first, and only then does the one-percent
//     cutoff decide which folders keep a colour.
func diskStoragePlan(folders []system.DiskFolder, root system.DiskMount) diskMeterPlan {
	used, total := root.UsedBytes, root.TotalBytes
	if used == 0 || total == 0 {
		return diskMeterPlan{}
	}
	usable := make([]system.DiskFolder, 0, len(folders))
	for _, folder := range folders {
		if folder.Bytes == 0 {
			continue
		}
		if !diskFolderOnRootPool(folder, root) {
			continue
		}
		usable = append(usable, folder)
	}
	usable = diskTopLevelFolders(usable)
	rawSum := uint64(0)
	for _, folder := range usable {
		rawSum = diskByteSum(rawSum, folder.Bytes)
	}
	factor := 1.0
	if rawSum > used {
		factor = float64(used) / float64(rawSum)
	}
	plan := diskMeterPlan{colors: make(map[string]color.RGBA)}
	keptBytes := 0.0
	for _, folder := range usable {
		if len(plan.segments) >= len(theme.DiskSegmentColors) {
			break
		}
		effective := float64(folder.Bytes) * factor
		share := effective / float64(total) * 100
		if share < diskSegmentMinShare {
			continue
		}
		segmentColor := theme.DiskSegmentColors[len(plan.segments)]
		plan.segments = append(plan.segments, menu.MeterSegment{
			Percent: share,
			Color:   segmentColor,
		})
		plan.colors[folder.Name] = segmentColor
		keptBytes += effective
	}
	if keptBytes > float64(used) {
		keptBytes = float64(used)
	}
	if other := float64(used) - keptBytes; other > 0 {
		plan.segments = append(plan.segments, menu.MeterSegment{
			Percent: other / float64(total) * 100,
			Color:   theme.DiskOtherFill,
		})
	}
	return plan
}

// diskFolderOnRootPool reports whether a folder's bytes belong to the root
// mount's storage pool. The backing device is authoritative when both rows
// carry one: btrfs subvolumes share the device yet report distinct statfs ids,
// so the id alone would drop every home folder on a NixOS root. Systems that
// expose no device fall back to the filesystem id, which keeps a separate /home
// partition or an external drive out of the root meter.
func diskFolderOnRootPool(folder system.DiskFolder, root system.DiskMount) bool {
	if root.Source != "" && folder.Source != "" {
		return folder.Source == root.Source
	}
	return !(root.HasFSID && folder.HasFSID && folder.FSID != root.FSID)
}

// diskTopLevelFolders drops any folder whose resolved path is a strict
// descendant of another eligible folder. The nested folder keeps its row in the
// list, but its bytes must not be counted a second time on the root meter.
func diskTopLevelFolders(folders []system.DiskFolder) []system.DiskFolder {
	if len(folders) < 2 {
		return folders
	}
	top := make([]system.DiskFolder, 0, len(folders))
	for _, folder := range folders {
		path := diskFolderAncestryPath(folder)
		nested := false
		for _, other := range folders {
			otherPath := diskFolderAncestryPath(other)
			if path == "" || otherPath == "" || path == otherPath {
				continue
			}
			if strings.HasPrefix(path, otherPath+"/") {
				nested = true
				break
			}
		}
		if !nested {
			top = append(top, folder)
		}
	}
	return top
}

// diskFolderAncestryPath prefers the canonical target so a symlink alias and
// its target never both count toward the same nested bytes.
func diskFolderAncestryPath(folder system.DiskFolder) string {
	if folder.ResolvedPath != "" {
		return folder.ResolvedPath
	}
	return folder.Path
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
