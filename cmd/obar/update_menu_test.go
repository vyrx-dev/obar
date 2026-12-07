package main

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/lastupdate"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/nixupdate"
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
		GenerationCount: 5,
		LastRebuild:     time.Date(2026, 12, 5, 9, 30, 0, 0, time.UTC),
		LastUpdate:      time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC),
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

func TestUpdateMenuNixHero(t *testing.T) {
	header, items := updateMenuItems(updateTestNixUniversal(), updateTestNow())
	if header != (menu.Header{}) {
		t.Fatalf("header = %+v, want the battery-style empty header", header)
	}
	if len(items) < 2 || !items[0].Spacer || items[0].Height != 6 {
		t.Fatalf("items do not start with the 6 px breath: %+v", items)
	}
	if last := items[len(items)-1]; !last.Spacer || last.Height != 6 {
		t.Fatalf("items do not end with the 6 px breath: %+v", last)
	}

	release := updateRow(t, items, updateHeroReleaseID)
	if release.Label != "NixOS 26.11" || release.Trailing != "gen #3" {
		t.Fatalf("release row = %+v", release)
	}
	if release.Height != 24 || !release.Static || !release.Box || !release.BoxStart {
		t.Fatalf("release row geometry = %+v", release)
	}
	if release.Icon != '\uf2dc' || !release.TightIcon {
		t.Fatalf("release row icon = %U tight:%v, want the snowflake beside the label", release.Icon, release.TightIcon)
	}
	if !release.BoxAccent {
		t.Fatal("a current OK system lost its accent rail")
	}

	days := updateRow(t, items, updateHeroDaysID)
	if days.Label != "nixpkgs 2786a2a" || days.Trailing != "today" {
		t.Fatalf("days row = %+v", days)
	}
	if days.Height != 20 || !days.Static || !days.Box || !days.BoxEnd {
		t.Fatalf("days row geometry = %+v", days)
	}
	if days.DetailWarning || days.DetailCritical {
		t.Fatalf("today row carries %+v", days)
	}
	separator := false
	for _, item := range items {
		if item.Separator && item.Height == 9 {
			separator = true
		}
	}
	if !separator {
		t.Fatal("the hero box is not followed by the 9 px hairline")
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

func TestUpdateMenuNixDayTextAndClasses(t *testing.T) {
	cases := []struct {
		name       string
		status     nixupdate.Status
		want       string
		warning    bool
		critical   bool
		wantAccent bool
		label      string
	}{
		{"today", nixupdate.Status{Days: 0}, "today", false, false, true, "nixpkgs 2786a2a"},
		{"yesterday", nixupdate.Status{Days: 1}, "1d ago", false, false, true, "nixpkgs 2786a2a"},
		{"warning edge", nixupdate.Status{Days: 7}, "7d ago", true, false, false, "nixpkgs 2786a2a"},
		{"critical edge", nixupdate.Status{Days: 14}, "14d ago", false, true, false, "nixpkgs 2786a2a"},
		{"missing", nixupdate.Status{Missing: true}, "missing", false, true, false, "flake.lock"},
		{"pending", nixupdate.Status{Days: 2, RebuildPending: true}, "2d ago", false, false, false, "nixpkgs 2786a2a"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			detail := updateTestNixUniversal()
			detail.Nix.Status = tc.status
			detail.Status.Days = tc.status.Days
			detail.Status.Missing = tc.status.Missing
			if tc.status.Missing {
				detail.Nix.RunningRev = ""
			}
			_, items := updateMenuItems(detail, updateTestNow())

			days := updateRow(t, items, updateHeroDaysID)
			if days.Label != tc.label || days.Trailing != tc.want {
				t.Fatalf("days row = %q/%q, want %q/%q", days.Label, days.Trailing, tc.label, tc.want)
			}
			if days.DetailWarning != tc.warning || days.DetailCritical != tc.critical {
				t.Fatalf("classes = warning:%v critical:%v, want warning:%v critical:%v",
					days.DetailWarning, days.DetailCritical, tc.warning, tc.critical)
			}
			release := updateRow(t, items, updateHeroReleaseID)
			if release.BoxAccent != tc.wantAccent {
				t.Fatalf("accent = %v, want %v", release.BoxAccent, tc.wantAccent)
			}
		})
	}
}

func TestUpdateMenuNixGenerationAndPending(t *testing.T) {
	detail := updateTestNixUniversal()
	detail.Nix.Status = nixupdate.Status{Days: 19, RebuildPending: true}
	detail.Nix.LockedRev = "abcdef1"
	_, items := updateMenuItems(detail, updateTestNow())

	generations := updateRow(t, items, updateGenerationID)
	if generations.Label != "generations" || generations.Trailing != "5 kept · Dec 5" {
		t.Fatalf("generation row = %+v", generations)
	}
	if generations.Height != 24 || !generations.Static {
		t.Fatalf("generation row geometry = %+v", generations)
	}

	pending := updateRow(t, items, updateHeroPendingID)
	if pending.Label != "rebuild pending" || pending.Trailing != "locked abcdef1" {
		t.Fatalf("pending row = %+v", pending)
	}
	if pending.Height != 20 || !pending.Static || !pending.Box || !pending.BoxEnd || !pending.DetailWarning {
		t.Fatalf("pending row geometry = %+v", pending)
	}
	if pending.DetailCritical {
		t.Fatal("pending row is critical, want warning only")
	}

	bare := updateTestNixUniversal()
	bare.Nix.GenerationCount = 0
	_, bareItems := updateMenuItems(bare, updateTestNow())
	for _, item := range bareItems {
		if item.ID == updateGenerationID {
			t.Fatal("generation row drawn without a generation count")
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
	release := updateRow(t, items, updateHeroReleaseID)
	if release.Label != "NixOS" || release.Trailing != "" || release.BoxAccent {
		t.Fatalf("missing release row = %+v", release)
	}
	days := updateRow(t, items, updateHeroDaysID)
	if days.Label != "flake.lock" || days.Trailing != "missing" || !days.DetailCritical {
		t.Fatalf("missing days row = %+v", days)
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
		t.Fatalf("content rows = %d, want only the two hero rows", content)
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
	if identity.Label != "Arch Linux" || identity.Trailing != "3d ago" {
		t.Fatalf("identity row = %+v", identity)
	}
	if identity.Height != 28 || !identity.Static || !identity.TightIcon || identity.Icon != '\uf303' {
		t.Fatalf("identity geometry = %+v", identity)
	}
	if identity.DetailWarning || identity.DetailCritical {
		t.Fatalf("three-day row carries %+v", identity)
	}

	lastRow := updateRow(t, items, updateLastID)
	if lastRow.Label != "last updated" || lastRow.Trailing != "Dec 4, 2026" {
		t.Fatalf("last row = %+v", lastRow)
	}
	if lastRow.Height != 22 || !lastRow.Static {
		t.Fatalf("last row geometry = %+v", lastRow)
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
			LastUpdate: time.Now().Add(-time.Duration(tc.days) * 24 * time.Hour),
			Distro:     lastupdate.Distro{ID: "ubuntu", Family: lastupdate.FamilyApt, DisplayName: "Ubuntu"},
		}}
		_, items := updateMenuItems(detail, updateTestNow())
		identity := updateRow(t, items, updateDistroID)
		if identity.DetailWarning != tc.warning || identity.DetailCritical != tc.critical {
			t.Fatalf("%d days tones = warning:%v critical:%v, want %v/%v",
				tc.days, identity.DetailWarning, identity.DetailCritical, tc.warning, tc.critical)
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
	if identity.Label != "Void Linux" || identity.Trailing != "--" {
		t.Fatalf("unavailable identity = %+v", identity)
	}
	if identity.Icon != '\uf32e' {
		t.Fatalf("void icon = %U, want the verified void glyph", identity.Icon)
	}
	if identity.DetailWarning || identity.DetailCritical {
		t.Fatalf("unavailable age should stay quiet: %+v", identity)
	}
	lastRow := updateRow(t, items, updateLastID)
	if lastRow.Label != "last update unavailable" || lastRow.Trailing != "" {
		t.Fatalf("unavailable last row = %+v", lastRow)
	}
}
