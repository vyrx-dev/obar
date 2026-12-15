package main

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/lastupdate"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/nixupdate"
	"github.com/vyrx-dev/obar/internal/theme"
)

func updateTestNow() time.Time {
	return time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
}

func updateTestNixDetail() nixupdate.Detail {
	return nixupdate.Detail{
		Status:          nixupdate.Status{Days: 0},
		Release:         "26.11",
		RunningRev:      "2786a2a",
		LockedRev:       "2786a2a",
		Generation:      3,
		GenerationCount: 3,
		LastRebuild:     time.Date(2026, 12, 5, 9, 30, 0, 0, time.UTC),
		LastUpdate:      time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC),
		Generations: []nixupdate.Generation{
			{Number: 3, Date: time.Date(2026, 12, 5, 9, 30, 0, 0, time.UTC), Current: true},
			{Number: 2, Date: time.Date(2026, 12, 1, 21, 0, 0, 0, time.UTC)},
			{Number: 1, Date: time.Date(2025, 11, 20, 18, 0, 0, 0, time.UTC)},
		},
		Inputs: []nixupdate.InputInfo{
			{Name: "home-manager", Rev: "aaaaaaa1111", LastModified: updateTestNow().Add(-2 * 24 * time.Hour), Days: 2},
		},
		TotalInputs: 6,
	}
}

func updateTestNixUniversal() lastupdate.Detail {
	nixDetail := updateTestNixDetail()
	return lastupdate.Detail{
		Status: lastupdate.Status{
			Days:       nixDetail.Status.Days,
			LastUpdate: nixDetail.LastUpdate,
			Distro:     lastupdate.Distro{ID: "nixos", Family: lastupdate.FamilyNixOS, DisplayName: "NixOS"},
		},
		Nix: &nixDetail,
	}
}

func updateRow(t *testing.T, items []menu.Item, id string) menu.Item {
	t.Helper()
	for _, item := range items {
		if item.ID == id {
			return item
		}
	}
	t.Fatalf("row %q not found in %+v", id, items)
	return menu.Item{}
}

func updateItemIndex(t *testing.T, items []menu.Item, id string) int {
	t.Helper()
	for index, item := range items {
		if item.ID == id {
			return index
		}
	}
	t.Fatalf("row %q not found in %+v", id, items)
	return -1
}

func TestUpdateMenuNixIdentityAndDate(t *testing.T) {
	header, items := updateMenuItems(updateTestNixUniversal(), updateTestNow())
	if header != (menu.Header{}) {
		t.Fatalf("header = %+v, want the battery-style empty header", header)
	}
	if len(items) < 2 || !items[0].Spacer || items[0].Height != 6 || !items[0].Pinned {
		t.Fatalf("items do not start with the pinned 6 px breath: %+v", items)
	}
	if last := items[len(items)-1]; !last.Spacer || last.Height != 6 || last.Pinned {
		t.Fatalf("items do not end with the scrolling 6 px breath: %+v", last)
	}

	identity := updateRow(t, items, updateDistroID)
	if identity.Label != "NixOS 26.11" || identity.Trailing != "" {
		t.Fatalf("identity row = %+v", identity)
	}
	if identity.Height != 24 || !identity.Static || !identity.Pinned || !identity.TightIcon {
		t.Fatalf("identity geometry = %+v", identity)
	}
	if identity.Icon != '\uf2dc' {
		t.Fatalf("identity icon = %U, want the snowflake beside the label", identity.Icon)
	}
	if identity.Box || identity.BoxStart || identity.BoxEnd {
		t.Fatalf("identity row kept a box or rail: %+v", identity)
	}

	date := updateRow(t, items, updateLastID)
	if date.Label != "nixpkgs revision" || date.Trailing != "Dec 7, 2026" {
		t.Fatalf("date row = %+v, want the exact running nixpkgs revision date", date)
	}
	if date.Height != 20 || !date.Static || !date.Pinned {
		t.Fatalf("date row geometry = %+v", date)
	}
	if date.DetailWarning || date.DetailCritical {
		t.Fatalf("today date row carries %+v", date)
	}
}

func TestUpdateMenuNixDropsTheFlakeInputSection(t *testing.T) {
	_, items := updateMenuItems(updateTestNixUniversal(), updateTestNow())
	for _, item := range items {
		if strings.Contains(item.ID, "input") || strings.Contains(strings.ToLower(item.Label), "flake inputs") {
			t.Fatalf("removed flake-input section came back: %+v", item)
		}
	}
}

func TestUpdateMenuNixDateTones(t *testing.T) {
	cases := []struct {
		name     string
		status   nixupdate.Status
		warning  bool
		critical bool
	}{
		{"today", nixupdate.Status{Days: 0}, false, false},
		{"six days", nixupdate.Status{Days: 6}, false, false},
		{"warning edge", nixupdate.Status{Days: 7}, true, false},
		{"critical edge", nixupdate.Status{Days: 14}, false, true},
		{"missing", nixupdate.Status{Missing: true}, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			detail := updateTestNixUniversal()
			detail.Nix.Status = tc.status
			_, items := updateMenuItems(detail, updateTestNow())

			date := updateRow(t, items, updateLastID)
			if date.DetailWarning != tc.warning || date.DetailCritical != tc.critical {
				t.Fatalf("classes = warning:%v critical:%v, want warning:%v critical:%v",
					date.DetailWarning, date.DetailCritical, tc.warning, tc.critical)
			}
		})
	}
}

func TestUpdateMenuNixPendingAndGenerations(t *testing.T) {
	detail := updateTestNixUniversal()
	detail.Nix.Status = nixupdate.Status{Days: 19, RebuildPending: true}
	detail.Nix.LockedRev = "abcdef1"
	_, items := updateMenuItems(detail, updateTestNow())

	pending := updateRow(t, items, updateHeroPendingID)
	if pending.Label != "rebuild pending" || pending.Trailing != "●" {
		t.Fatalf("pending row = %+v", pending)
	}
	if pending.Height != 20 || !pending.Static || !pending.Pinned || !pending.DetailWarning {
		t.Fatalf("pending row geometry = %+v", pending)
	}
	if pending.DetailCritical {
		t.Fatal("pending row is critical, want warning only")
	}

	heading := updateRow(t, items, updateGenerationID)
	if heading.Label != "generations" || heading.Trailing != "3" {
		t.Fatalf("generation heading = %+v", heading)
	}
	if heading.Height != 20 || !heading.Static || !heading.Pinned || !heading.Heading {
		t.Fatalf("generation heading geometry = %+v", heading)
	}

	separator := false
	for _, item := range items {
		if item.Separator && item.Height == 9 && item.Pinned {
			separator = true
		}
	}
	if !separator {
		t.Fatal("the pinned header is not followed by the 9 px hairline")
	}

	first := updateRow(t, items, updateGenerationRowIDPrefix+"3")
	if first.Label != "#3  current" || first.Trailing != "Dec 5" {
		t.Fatalf("current generation row = %+v", first)
	}
	if first.Height != 22 || !first.Static || first.Pinned || first.Disabled {
		t.Fatalf("current generation geometry = %+v", first)
	}
	if first.LeadingDot != theme.ActiveGreen || !first.LeadingDotSlot {
		t.Fatalf("current generation dot = %+v", first.LeadingDot)
	}
	older := updateRow(t, items, updateGenerationRowIDPrefix+"2")
	if older.Label != "#2" || older.Trailing != "Dec 1" || !older.Disabled ||
		older.LeadingDot.A != 0 || !older.LeadingDotSlot {
		t.Fatalf("older generation row = %+v", older)
	}
	crossYear := updateRow(t, items, updateGenerationRowIDPrefix+"1")
	if crossYear.Label != "#1" || crossYear.Trailing != "Nov 20, 2025" {
		t.Fatalf("cross-year generation row = %+v", crossYear)
	}

	order := []string{
		updateGenerationRowIDPrefix + "3",
		updateGenerationRowIDPrefix + "2",
		updateGenerationRowIDPrefix + "1",
	}
	previous := -1
	for _, id := range order {
		index := updateItemIndex(t, items, id)
		if index <= previous {
			t.Fatalf("generation rows are not newest-first: %+v", items)
		}
		previous = index
	}
}

func TestUpdateMenuNixPendingIsConditional(t *testing.T) {
	detail := updateTestNixUniversal()
	_, items := updateMenuItems(detail, updateTestNow())
	for _, item := range items {
		if item.ID == updateHeroPendingID {
			t.Fatalf("pending row drawn without a pending rebuild: %+v", item)
		}
	}
}

func TestUpdateMenuNixGenerationListIsOptional(t *testing.T) {
	detail := updateTestNixUniversal()
	detail.Nix.Generations = nil
	detail.Nix.GenerationCount = 0
	_, items := updateMenuItems(detail, updateTestNow())
	for _, item := range items {
		if item.ID == updateGenerationID || strings.HasPrefix(item.ID, updateGenerationRowIDPrefix) {
			t.Fatalf("generation rows drawn without generations: %+v", item)
		}
	}
}

func TestUpdateMenuNixIsReadOnly(t *testing.T) {
	_, items := updateMenuItems(updateTestNixUniversal(), updateTestNow())
	for _, item := range items {
		if item.Spacer || item.Separator {
			continue
		}
		if !item.Static {
			t.Fatalf("row %q is not static", item.ID)
		}
		if item.ActionID != "" || item.ActionIcon != 0 || item.ActionLabel != "" ||
			item.CornerID != "" || item.Footer || len(item.Segments) > 0 ||
			item.Slider || item.Meter || item.Track || item.Transport ||
			item.Progress || item.Notification {
			t.Fatalf("row %q exposes an action: %+v", item.ID, item)
		}
	}
}

func TestUpdateMenuNixMissingHasNoGeneration(t *testing.T) {
	detail := updateTestNixUniversal()
	detail.Nix = &nixupdate.Detail{Status: nixupdate.Status{Missing: true}}
	header, items := updateMenuItems(detail, updateTestNow())
	if header != (menu.Header{}) {
		t.Fatalf("header = %+v, want the battery-style empty header", header)
	}
	identity := updateRow(t, items, updateDistroID)
	if identity.Label != "NixOS" || identity.Trailing != "" {
		t.Fatalf("missing identity row = %+v", identity)
	}
	date := updateRow(t, items, updateLastID)
	if date.Label != "nixpkgs" || date.Trailing != "unavailable" || !date.DetailCritical {
		t.Fatalf("missing date row = %+v", date)
	}
	for _, item := range items {
		if item.ID == updateGenerationID {
			t.Fatalf("missing system drew %+v", item)
		}
	}
	content := 0
	for _, item := range items {
		if !item.Spacer && !item.Separator {
			content++
		}
	}
	if content != 2 {
		t.Fatalf("content rows = %d, want only the two header rows", content)
	}
}

func TestUpdateMenuNixDateLabels(t *testing.T) {
	date := time.Date(2026, 11, 27, 8, 0, 0, 0, time.UTC)
	cases := []struct {
		name     string
		detail   nixupdate.Detail
		label    string
		trailing string
	}{
		{
			name:     "running revision",
			detail:   nixupdate.Detail{Status: nixupdate.Status{Days: 10}, Release: "26.11", RunningRev: "bbbbbbb", LastUpdate: date},
			label:    "nixpkgs revision",
			trailing: "Nov 27, 2026",
		},
		{
			name:     "lock only",
			detail:   nixupdate.Detail{Status: nixupdate.Status{Days: 4}, Release: "26.11", LockedRev: "aaaaaaa", LastUpdate: date},
			label:    "locked nixpkgs",
			trailing: "Nov 27, 2026",
		},
		{
			name:     "lock mtime fallback",
			detail:   nixupdate.Detail{Status: nixupdate.Status{Days: 4}, Release: "26.11", LastUpdate: date, UsingLockMtime: true},
			label:    "flake.lock modified",
			trailing: "Nov 27, 2026",
		},
		{
			name:     "missing",
			detail:   nixupdate.Detail{Status: nixupdate.Status{Missing: true}},
			label:    "nixpkgs",
			trailing: "unavailable",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, items := updateMenuItems(lastupdate.Detail{Status: lastupdate.Status{
				Days:       tc.detail.Status.Days,
				Missing:    tc.detail.Status.Missing,
				LastUpdate: tc.detail.LastUpdate,
				Distro:     lastupdate.Distro{ID: "nixos", Family: lastupdate.FamilyNixOS, DisplayName: "NixOS"},
			}, Nix: &tc.detail}, updateTestNow())
			row := updateRow(t, items, updateLastID)
			if row.Label != tc.label || row.Trailing != tc.trailing {
				t.Fatalf("date row = %+v, want label %q trailing %q", row, tc.label, tc.trailing)
			}
			if tc.detail.Status.Missing != row.DetailCritical {
				t.Fatalf("missing critical = %v, want %v", row.DetailCritical, tc.detail.Status.Missing)
			}
		})
	}
}

func TestUpdateMenuNixShowsRevisionDateSeparatelyFromGenerationDates(t *testing.T) {
	_, items := updateMenuItems(updateTestNixUniversal(), updateTestNow())
	revision := updateRow(t, items, updateLastID)
	generation := updateRow(t, items, updateGenerationRowIDPrefix+"3")
	if revision.Trailing != "Dec 7, 2026" || generation.Trailing != "Dec 5" {
		t.Fatalf("revision date = %q, generation date = %q, want distinct exact dates",
			revision.Trailing, generation.Trailing)
	}
}

func TestUpdateMenuCompactKnownDate(t *testing.T) {
	last := time.Date(2026, 12, 4, 18, 0, 0, 0, time.UTC)
	detail := lastupdate.Detail{Status: lastupdate.Status{
		Days:       3,
		LastUpdate: last,
		Distro:     lastupdate.Distro{ID: "arch", Family: lastupdate.FamilyArch, DisplayName: "Arch Linux"},
	}}
	header, items := updateMenuItems(detail, updateTestNow())
	if header != (menu.Header{}) {
		t.Fatalf("header = %+v, want the compact empty header", header)
	}
	if len(items) != 4 || !items[0].Spacer || items[0].Height != 6 ||
		!items[3].Spacer || items[3].Height != 6 {
		t.Fatalf("compact card geometry = %+v", items)
	}

	identity := updateRow(t, items, updateDistroID)
	if identity.Label != "Arch Linux" || identity.Trailing != "" {
		t.Fatalf("identity row = %+v", identity)
	}
	if identity.Height != 24 || !identity.Static || identity.Pinned || !identity.TightIcon ||
		identity.Icon != '\uf303' {
		t.Fatalf("identity geometry = %+v", identity)
	}
	if identity.DetailWarning || identity.DetailCritical {
		t.Fatalf("three-day row carries %+v", identity)
	}

	lastRow := updateRow(t, items, updateLastID)
	if lastRow.Label != "last updated" || lastRow.Trailing != "Dec 4, 2026" {
		t.Fatalf("last row = %+v", lastRow)
	}
	if lastRow.Height != 20 || !lastRow.Static {
		t.Fatalf("last row geometry = %+v", lastRow)
	}
	if lastRow.DetailWarning || lastRow.DetailCritical {
		t.Fatalf("three-day date row carries %+v", lastRow)
	}
}

func TestUpdateMenuCompactTones(t *testing.T) {
	cases := []struct {
		days     int
		warning  bool
		critical bool
	}{
		{6, false, false},
		{7, true, false},
		{14, false, true},
	}
	for _, tc := range cases {
		detail := lastupdate.Detail{Status: lastupdate.Status{
			Days:       tc.days,
			LastUpdate: updateTestNow().Add(-time.Duration(tc.days) * 24 * time.Hour),
			Distro:     lastupdate.Distro{ID: "ubuntu", Family: lastupdate.FamilyApt, DisplayName: "Ubuntu"},
		}}
		_, items := updateMenuItems(detail, updateTestNow())
		date := updateRow(t, items, updateLastID)
		if date.DetailWarning != tc.warning || date.DetailCritical != tc.critical {
			t.Fatalf("%d days tones = warning:%v critical:%v, want %v/%v",
				tc.days, date.DetailWarning, date.DetailCritical, tc.warning, tc.critical)
		}
	}
}

func TestUpdateMenuCompactUnavailable(t *testing.T) {
	detail := lastupdate.Detail{Status: lastupdate.Status{
		Missing: true,
		Distro:  lastupdate.Distro{ID: "void", Family: lastupdate.FamilyVoid, DisplayName: "Void Linux"},
	}}
	_, items := updateMenuItems(detail, updateTestNow())
	identity := updateRow(t, items, updateDistroID)
	if identity.Label != "Void Linux" || identity.Trailing != "" {
		t.Fatalf("unavailable identity = %+v", identity)
	}
	if identity.Icon != '\uf32e' {
		t.Fatalf("void icon = %U, want the verified void glyph", identity.Icon)
	}
	date := updateRow(t, items, updateLastID)
	if date.Label != "last update unavailable" || date.Trailing != "" {
		t.Fatalf("unavailable date row = %+v", date)
	}
	if date.DetailWarning || date.DetailCritical {
		t.Fatalf("unavailable date should stay quiet: %+v", date)
	}
}

// TestUpdateMenuNeverRepeatsRelativeAge keeps the card free of the "4d ago"
// suffix the bar module already shows.
func TestUpdateMenuNeverRepeatsRelativeAge(t *testing.T) {
	universal := updateTestNixUniversal()
	for _, detail := range []lastupdate.Detail{universal, {Status: lastupdate.Status{
		Days:       9,
		LastUpdate: updateTestNow().Add(-9 * 24 * time.Hour),
		Distro:     lastupdate.Distro{ID: "fedora", Family: lastupdate.FamilyFedora, DisplayName: "Fedora"},
	}}} {
		_, items := updateMenuItems(detail, updateTestNow())
		for _, item := range items {
			for _, text := range []string{item.Label, item.Trailing, item.Detail} {
				lower := strings.ToLower(text)
				if strings.Contains(lower, "ago") || strings.Contains(lower, "today") || lower == "--" {
					t.Fatalf("row %q repeats the relative age: %+v", item.ID, item)
				}
			}
		}
	}
}
