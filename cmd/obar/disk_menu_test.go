package main

import (
	"strings"
	"testing"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/system"
	"github.com/vyrx-dev/obar/internal/theme"
)

func diskMeterRows(items []menu.Item) []menu.Item {
	rows := make([]menu.Item, 0, len(items))
	for _, item := range items {
		if item.Meter {
			rows = append(rows, item)
		}
	}
	return rows
}

func TestDiskMenuHeaderAndEmptyState(t *testing.T) {
	header, items := diskMenuItems(nil)
	if header.Title != "disk" || header.Icon != diskMenuIcon {
		t.Fatalf("header = %+v, want the disk title and glyph", header)
	}
	if len(items) != 1 {
		t.Fatalf("empty items = %+v, want one quiet row", items)
	}
	row := items[0]
	if row.Label != "no storage mounts" || !row.Static || !row.Disabled || row.Height != 28 {
		t.Fatalf("empty row = %+v, want a quiet 28 px status line", row)
	}
	if row.Meter || row.Box {
		t.Fatalf("empty row = %+v, want no meter or box chrome", row)
	}
}

func TestDiskMenuLoadingState(t *testing.T) {
	header, items := diskMenuLoadingItems()
	if header.Title != "disk" || header.Icon != diskMenuIcon {
		t.Fatalf("header = %+v, want the disk title and glyph", header)
	}
	if len(items) != 1 {
		t.Fatalf("loading items = %+v, want one quiet row", items)
	}
	row := items[0]
	if row.Label != "reading disks…" || !row.Static || !row.Disabled || row.Height != 28 {
		t.Fatalf("loading row = %+v, want a quiet 28 px status line", row)
	}
}

func TestDiskMenuMeterRows(t *testing.T) {
	mounts := []system.DiskMount{
		{
			Mount:      "/",
			TotalBytes: 465 << 30,
			UsedBytes:  204 << 30,
			AvailBytes: 261 << 30,
			Percent:    50,
		},
		{
			Mount:      "/boot",
			TotalBytes: 512 << 20,
			UsedBytes:  400 << 20,
			AvailBytes: 112 << 20,
			Percent:    80,
			Warning:    true,
		},
		{
			Mount:      "/run/media/vyrx/Ext SSD",
			TotalBytes: 2 << 40,
			UsedBytes:  3 << 39,
			AvailBytes: 1 << 40,
			Percent:    75,
			Critical:   true,
		},
	}
	header, items := diskMenuItems(mounts)
	if header.Title != "disk" || header.Icon != diskMenuIcon {
		t.Fatalf("header = %+v, want the disk title and glyph", header)
	}
	rows := diskMeterRows(items)
	if len(rows) != len(mounts) {
		t.Fatalf("meter rows = %+v, want %d", rows, len(mounts))
	}

	root := rows[0]
	if root.Label != "/" {
		t.Errorf("root label = %q, want /", root.Label)
	}
	if want := "204G / 465G · 261G free"; root.Detail != want {
		t.Errorf("root detail = %q, want %q", root.Detail, want)
	}
	if root.Trailing != "50%" {
		t.Errorf("root trailing = %q, want 50%%", root.Trailing)
	}
	if root.Level != 50 {
		t.Errorf("root level = %d, want 50", root.Level)
	}
	if !root.Meter || !root.Static || !root.Box || !root.BoxStart || !root.BoxEnd {
		t.Errorf("root row = %+v, want a static read-only boxed meter", root)
	}
	if root.Height != 50 {
		t.Errorf("root height = %d, want 50", root.Height)
	}
	if root.DetailWarning || root.DetailCritical {
		t.Errorf("root flags = warning %v critical %v, want clean", root.DetailWarning, root.DetailCritical)
	}

	boot := rows[1]
	if boot.Label != "/boot" {
		t.Errorf("boot label = %q, want /boot", boot.Label)
	}
	if want := "400M / 512M · 112M free"; boot.Detail != want {
		t.Errorf("boot detail = %q, want %q", boot.Detail, want)
	}
	if !boot.DetailWarning || boot.DetailCritical {
		t.Errorf("boot flags = warning %v critical %v, want warning only", boot.DetailWarning, boot.DetailCritical)
	}

	removable := rows[2]
	if removable.Label != "Ext SSD" {
		t.Errorf("removable label = %q, want its basename", removable.Label)
	}
	if !removable.DetailCritical || removable.DetailWarning {
		t.Errorf("removable flags = warning %v critical %v, want critical only",
			removable.DetailWarning, removable.DetailCritical)
	}
	if want := "1.5T / 2T · 1T free"; removable.Detail != want {
		t.Errorf("removable detail = %q, want %q", removable.Detail, want)
	}
}

func TestDiskMenuSeparatesBoxesAndKeepsCardWithinCap(t *testing.T) {
	mounts := make([]system.DiskMount, 0, diskMenuLimit)
	for index := 0; index < diskMenuLimit; index++ {
		mounts = append(mounts, system.DiskMount{
			Mount:   "/",
			Percent: index,
		})
	}
	_, items := diskMenuItems(mounts)
	height := theme.MenuTitleHeight
	for _, item := range items {
		height += item.Height
	}
	if height > theme.DiskMenuMaxHeight {
		t.Fatalf("card content %d px exceeds the %d px cap", height, theme.DiskMenuMaxHeight)
	}
	rows := diskMeterRows(items)
	for index := 1; index < len(rows); index++ {
		// Every box closes before the next one opens, so the gap spacer sits
		// between two separate panes instead of inside one.
		previous := indexOfMeter(items, rows[index-1])
		current := indexOfMeter(items, rows[index])
		if current-previous != 2 {
			t.Fatalf("boxes %d and %d are %d rows apart, want one gap spacer",
				index-1, index, current-previous)
		}
		if !items[current-1].Spacer || items[current-1].Box {
			t.Fatalf("row between boxes = %+v, want an unboxed spacer", items[current-1])
		}
	}
}

func indexOfMeter(items []menu.Item, target menu.Item) int {
	for index, item := range items {
		if item.Meter && item.Label == target.Label && item.Level == target.Level {
			return index
		}
	}
	return -1
}

func TestDiskMountLabel(t *testing.T) {
	tests := map[string]string{
		"/":                       "/",
		"/boot":                   "/boot",
		"/run/media/vyrx/Ext SSD": "Ext SSD",
		"/mnt/backup":             "backup",
		"/mnt/backup/nested":      "nested",
		"/var/lib/libvirt/images": "/var/lib/libvirt/images",
		"/home":                   "/home",
	}
	for mount, want := range tests {
		if got := diskMountLabel(mount); got != want {
			t.Errorf("diskMountLabel(%q) = %q, want %q", mount, got, want)
		}
	}
}

func TestFormatDiskBytes(t *testing.T) {
	tests := map[uint64]string{
		0:         "0B",
		512:       "512B",
		1 << 10:   "1K",
		1536:      "1.5K",
		1 << 20:   "1M",
		20 << 30:  "20G",
		100 << 30: "100G",
		465 << 30: "465G",
		3 << 39:   "1.5T",
		2 << 40:   "2T",
	}
	for bytes, want := range tests {
		if got := formatDiskBytes(bytes); got != want {
			t.Errorf("formatDiskBytes(%d) = %q, want %q", bytes, got, want)
		}
	}
	if got := formatDiskBytes(1 << 30); strings.HasSuffix(got, ".0G") {
		t.Errorf("formatDiskBytes(1 GiB) = %q, want no trailing .0", got)
	}
}
