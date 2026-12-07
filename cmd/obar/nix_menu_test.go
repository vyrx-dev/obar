package main

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/nixupdate"
)

func nixTestNow() time.Time {
	return time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
}

func nixTestDetail() nixupdate.Detail {
	now := nixTestNow()
	return nixupdate.Detail{
		Status:          nixupdate.Status{Days: 0},
		Release:         "26.11",
		RunningRev:      "2786a2a",
		LockedRev:       "2786a2a",
		Generation:      3,
		GenerationCount: 5,
		LastRebuild:     time.Date(2026, 12, 5, 9, 30, 0, 0, time.UTC),
		Inputs: []nixupdate.InputInfo{
			{Name: "home-manager", Rev: "aaaaaaa1111", LastModified: now.Add(-2 * 24 * time.Hour), Days: 2},
			{Name: "disko", Rev: "bbbbbbb2222", LastModified: now.Add(-8 * 24 * time.Hour), Days: 8},
			{Name: "sops-nix", Rev: "ccccccc3333", LastModified: now.Add(-20 * 24 * time.Hour), Days: 20},
			{Name: "nix-index-database", Rev: "ddddddd4444", LastModified: now.Add(-1 * 24 * time.Hour), Days: 1},
			{Name: "impermanence", Rev: "eeeeeee5555", LastModified: now.Add(-30 * 24 * time.Hour), Days: 30},
		},
		TotalInputs: 6,
	}
}

func nixRow(t *testing.T, items []menu.Item, id string) menu.Item {
	t.Helper()
	for _, item := range items {
		if item.ID == id {
			return item
		}
	}
	t.Fatalf("row %q not found in %+v", id, items)
	return menu.Item{}
}

func TestNixMenuHero(t *testing.T) {
	header, items := nixMenuItems(nixTestDetail(), nixTestNow())
	if header != (menu.Header{}) {
		t.Fatalf("header = %+v, want the battery-style empty header", header)
	}
	if len(items) < 2 || !items[0].Spacer || items[0].Height != 6 {
		t.Fatalf("items do not start with the 6 px breath: %+v", items)
	}
	if last := items[len(items)-1]; !last.Spacer || last.Height != 6 {
		t.Fatalf("items do not end with the 6 px breath: %+v", last)
	}

	release := nixRow(t, items, nixHeroReleaseID)
	if release.Label != "NixOS 26.11" || release.Trailing != "gen #3" {
		t.Fatalf("release row = %+v", release)
	}
	if release.Height != 24 || !release.Static || !release.Box || !release.BoxStart {
		t.Fatalf("release row geometry = %+v", release)
	}
	if release.Icon != nixMenuIcon || !release.TightIcon {
		t.Fatalf("release row icon = %U tight:%v, want the snowflake beside the label", release.Icon, release.TightIcon)
	}
	if !release.BoxAccent {
		t.Fatal("a current OK system lost its accent rail")
	}

	days := nixRow(t, items, nixHeroDaysID)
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

func TestNixMenuDayTextAndClasses(t *testing.T) {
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
			detail := nixTestDetail()
			detail.Status = tc.status
			if tc.status.Missing {
				detail.RunningRev = ""
			}
			_, items := nixMenuItems(detail, nixTestNow())

			days := nixRow(t, items, nixHeroDaysID)
			if days.Label != tc.label || days.Trailing != tc.want {
				t.Fatalf("days row = %q/%q, want %q/%q", days.Label, days.Trailing, tc.label, tc.want)
			}
			if days.DetailWarning != tc.warning || days.DetailCritical != tc.critical {
				t.Fatalf("classes = warning:%v critical:%v, want warning:%v critical:%v",
					days.DetailWarning, days.DetailCritical, tc.warning, tc.critical)
			}
			release := nixRow(t, items, nixHeroReleaseID)
			if release.BoxAccent != tc.wantAccent {
				t.Fatalf("accent = %v, want %v", release.BoxAccent, tc.wantAccent)
			}
		})
	}
}

func TestNixMenuGenerationAndPending(t *testing.T) {
	detail := nixTestDetail()
	detail.Status = nixupdate.Status{Days: 19, RebuildPending: true}
	detail.LockedRev = "abcdef1"
	_, items := nixMenuItems(detail, nixTestNow())

	generations := nixRow(t, items, nixGenerationID)
	if generations.Label != "generations" || generations.Trailing != "5 kept · Dec 5" {
		t.Fatalf("generation row = %+v", generations)
	}
	if generations.Height != 24 || !generations.Static {
		t.Fatalf("generation row geometry = %+v", generations)
	}

	pending := nixRow(t, items, nixHeroPendingID)
	if pending.Label != "rebuild pending" || pending.Trailing != "locked abcdef1" {
		t.Fatalf("pending row = %+v", pending)
	}
	if pending.Height != 20 || !pending.Static || !pending.Box || !pending.BoxEnd || !pending.DetailWarning {
		t.Fatalf("pending row geometry = %+v", pending)
	}
	if pending.DetailCritical {
		t.Fatal("pending row is critical, want warning only")
	}

	// Without a generation count the metadata line is absent.
	bare := nixTestDetail()
	bare.GenerationCount = 0
	_, bareItems := nixMenuItems(bare, nixTestNow())
	for _, item := range bareItems {
		if item.ID == nixGenerationID {
			t.Fatal("generation row drawn without a generation count")
		}
	}
}

func TestNixMenuInputsOldestFirstCapped(t *testing.T) {
	_, items := nixMenuItems(nixTestDetail(), nixTestNow())

	heading := nixRow(t, items, nixInputsHeadID)
	if heading.Label != "flake inputs" || heading.Trailing != "6 total" {
		t.Fatalf("heading = %+v", heading)
	}
	if heading.Section || !heading.Heading || !heading.Static || heading.Height != 20 {
		t.Fatalf("heading geometry = %+v", heading)
	}

	var names []string
	for _, item := range items {
		if strings.HasPrefix(item.ID, "nix:input:") {
			names = append(names, item.Label)
		}
	}
	want := []string{"home-manager", "disko", "sops-nix", "nix-index-database"}
	if len(names) != len(want) {
		t.Fatalf("input rows = %v, want %v", names, want)
	}
	for index := range want {
		if names[index] != want[index] {
			t.Fatalf("input rows = %v, want %v", names, want)
		}
	}

	// nixInputAge uses the timestamp: the two-day input reads "2d".
	if got := nixRow(t, items, "nix:input:home-manager"); got.Trailing != "2d" || got.Height != 24 {
		t.Fatalf("home-manager row = %+v", got)
	}

	// Four inputs or fewer do not repeat the count that is already visible.
	small := nixTestDetail()
	small.Inputs = small.Inputs[:2]
	small.TotalInputs = 3
	_, smallItems := nixMenuItems(small, nixTestNow())
	if got := nixRow(t, smallItems, nixInputsHeadID); got.Trailing != "" {
		t.Fatalf("small heading trailing = %q, want empty", got.Trailing)
	}

	// No inputs: no section at all.
	empty := nixTestDetail()
	empty.Inputs = nil
	_, emptyItems := nixMenuItems(empty, nixTestNow())
	for _, item := range emptyItems {
		if item.ID == nixInputsHeadID {
			t.Fatal("input heading drawn without inputs")
		}
	}
}

func TestNixMenuIsReadOnly(t *testing.T) {
	_, items := nixMenuItems(nixTestDetail(), nixTestNow())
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

func TestNixMenuMissingHasNoGenerationOrInputs(t *testing.T) {
	detail := nixupdate.Detail{Status: nixupdate.Status{Missing: true}}
	header, items := nixMenuItems(detail, nixTestNow())
	if header != (menu.Header{}) {
		t.Fatalf("header = %+v, want the battery-style empty header", header)
	}
	release := nixRow(t, items, nixHeroReleaseID)
	if release.Label != "NixOS" || release.Trailing != "" || release.BoxAccent {
		t.Fatalf("missing release row = %+v", release)
	}
	days := nixRow(t, items, nixHeroDaysID)
	if days.Label != "flake.lock" || days.Trailing != "missing" || !days.DetailCritical {
		t.Fatalf("missing days row = %+v", days)
	}
	for _, item := range items {
		if item.ID == nixGenerationID || item.ID == nixInputsHeadID {
			t.Fatalf("missing system drew %+v", item)
		}
	}
	// Only the two hero rows carry content; the rest is breathing room.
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
