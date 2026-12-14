package main

import (
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/battery"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/notify"
	"github.com/vyrx-dev/obar/internal/theme"
)

// TestBatteryMenuCompactWidth pins the card at 280 px to match the memory card
// and fit the three icon power-mode cells and charge percentages.
func TestBatteryMenuCompactWidth(t *testing.T) {
	if theme.BatteryMenuWidth != 280 {
		t.Fatalf("BatteryMenuWidth = %d, want the 280 px card", theme.BatteryMenuWidth)
	}
}

// assertCleanBatterySpacers rejects zero-height holes and stacked gaps. The
// card's layout should move directly from one clean block to the next.
func assertCleanBatterySpacers(t *testing.T, items []menu.Item) {
	t.Helper()
	previousSpacer := false
	for index, item := range items {
		if item.Spacer {
			if item.Height <= 0 {
				t.Fatalf("empty spacer at %d in %+v", index, items)
			}
			if previousSpacer {
				t.Fatalf("stacked spacers at %d in %+v", index, items)
			}
		}
		previousSpacer = item.Spacer
	}
	if last := items[len(items)-1]; last.Spacer {
		t.Fatalf("trailing spacer in %+v", items)
	}
}

// batteryStatusRow returns the card's read-only charge summary and its index.
func batteryStatusRow(t *testing.T, items []menu.Item) (menu.Item, int) {
	t.Helper()
	for index, item := range items {
		if item.Static && item.Meter {
			return item, index
		}
	}
	t.Fatalf("no battery status row in %+v", items)
	return menu.Item{}, -1
}

func batteryHasSeparator(items []menu.Item) bool {
	for _, item := range items {
		if item.Separator {
			return true
		}
	}
	return false
}

func batteryHeading(t *testing.T, items []menu.Item, label string) menu.Item {
	t.Helper()
	for _, item := range items {
		if item.Heading && item.Label == label {
			return item
		}
	}
	t.Fatalf("no %q heading in %+v", label, items)
	return menu.Item{}
}

func batterySegmentRows(items []menu.Item) []menu.Item {
	var rows []menu.Item
	for _, item := range items {
		if len(item.Segments) > 0 {
			rows = append(rows, item)
		}
	}
	return rows
}

func batteryHasHeading(items []menu.Item, label string) bool {
	for _, item := range items {
		if item.Heading && item.Label == label {
			return true
		}
	}
	return false
}

func writableThreshold(end int) battery.ChargeThreshold {
	return battery.ChargeThreshold{
		Supported:     true,
		Enabled:       end < 100,
		End:           end,
		UPowerEnd:     end,
		UPowerMethod:  true,
		WritableSysfs: true,
		SysfsPath:     "/sys/class/power_supply/BAT0/charge_control_end_threshold",
	}
}

func upowerThreshold(end int, enabled bool) battery.ChargeThreshold {
	return battery.ChargeThreshold{
		Supported:    true,
		Enabled:      enabled,
		End:          end,
		UPowerEnd:    end,
		UPowerMethod: true,
	}
}

func TestBatteryStateLabel(t *testing.T) {
	tests := map[uint32]string{
		0: "battery",
		1: "charging",
		2: "on battery",
		3: "empty",
		4: "full",
		5: "paused",
		6: "waiting",
		7: "battery",
	}
	for state, want := range tests {
		if got := batteryStateLabel(state); got != want {
			t.Errorf("batteryStateLabel(%d) = %q, want %q", state, got, want)
		}
	}
}

func TestBatteryMenuStatusRowAndProfileSegments(t *testing.T) {
	profiles := []string{"performance", "balanced", "power-saver"}
	items := batteryMenuItems(profiles, "balanced", 80, 1, true, writableThreshold(80), "")

	status, index := batteryStatusRow(t, items)
	if !status.Meter || !status.Static || status.Box || status.BoxStart || status.BoxEnd {
		t.Fatalf("the charge status is not a plain static meter: %+v", status)
	}
	if status.Icon != 0 || status.TightIcon || status.Label != "charging" || status.Trailing != "80%" || status.Level != 80 {
		t.Fatalf("status row = %+v, want charging, 80%%, level 80 and no icon", status)
	}
	if status.Height != theme.BatteryMenuStatusHeight || theme.BatteryMenuStatusHeight != 34 {
		t.Fatalf("status height = %d, want the 34 px meter summary", status.Height)
	}
	if status.DetailCritical || status.DetailWarning {
		t.Fatalf("a healthy charge carries a warning tone: %+v", status)
	}
	if index+1 >= len(items) || !items[index+1].Separator || items[index+1].Height != theme.BatteryMenuSeparatorHeight {
		t.Fatalf("no 13 px separator after the meter: %+v", items)
	}
	if theme.BatteryMenuSeparatorHeight != 13 {
		t.Fatalf("BatteryMenuSeparatorHeight = %d, want 13", theme.BatteryMenuSeparatorHeight)
	}

	heading := batteryHeading(t, items, "power mode")
	if heading.Trailing != "" || heading.Height != theme.BatteryMenuHeadingHeight || !heading.Static {
		t.Fatalf("power mode heading = %+v, want no duplicated selection at 20 px", heading)
	}
	if theme.BatteryMenuHeadingHeight != 20 || theme.BatteryMenuHeadingGap != 4 ||
		theme.BatteryMenuSegmentHeight != 32 || theme.BatteryMenuGroupGap != 10 {
		t.Fatalf("battery layout tokens = heading %d gap %d segment %d group %d",
			theme.BatteryMenuHeadingHeight, theme.BatteryMenuHeadingGap,
			theme.BatteryMenuSegmentHeight, theme.BatteryMenuGroupGap)
	}
	headingIndex := itemIndexByHeading(items, "power mode")
	if next := itemAfter(items, headingIndex); !next.Spacer || next.Height != theme.BatteryMenuHeadingGap {
		t.Fatalf("power mode heading gap = %+v, want %d px", next, theme.BatteryMenuHeadingGap)
	}
	rows := batterySegmentRows(items)
	if len(rows) < 1 {
		t.Fatalf("no profile segment row in %+v", items)
	}
	row := rows[0]
	if row.Height != theme.BatteryMenuSegmentHeight || len(row.Segments) != 3 {
		t.Fatalf("profile segment row = %+v", row)
	}
	wantOrder := []struct {
		id   string
		icon rune
	}{
		{"power-saver", powerProfileIcon("power-saver")},
		{"balanced", powerProfileIcon("balanced")},
		{"performance", powerProfileIcon("performance")},
	}
	for index, want := range wantOrder {
		segment := row.Segments[index]
		if segment.ID != want.id || segment.Icon != want.icon || segment.Label != "" {
			t.Fatalf("profile segment %d = %+v, want %q icon-only %U", index, segment, want.id, want.icon)
		}
		if want.icon == 0 {
			t.Fatalf("known profile %q has no icon", want.id)
		}
		if active := want.id == "balanced"; segment.Active != active {
			t.Fatalf("profile segment %q active = %v, want %v", want.id, segment.Active, active)
		}
	}

	subset := batteryMenuItems([]string{"performance", "power-saver"}, "power-saver", 0, 0, false, battery.ChargeThreshold{}, "")
	subsetRow := batterySegmentRows(subset)[0]
	if len(subsetRow.Segments) != 2 || subsetRow.Segments[0].ID != "power-saver" ||
		subsetRow.Segments[0].Icon != powerProfileIcon("power-saver") || subsetRow.Segments[0].Label != "" ||
		!subsetRow.Segments[0].Active ||
		subsetRow.Segments[1].ID != "performance" ||
		subsetRow.Segments[1].Icon != powerProfileIcon("performance") || subsetRow.Segments[1].Label != "" ||
		subsetRow.Segments[1].Active {
		t.Fatalf("known profile subset = %+v, want icon-only Saver then Performance", subsetRow.Segments)
	}
}

func itemIndexByHeading(items []menu.Item, label string) int {
	for index, item := range items {
		if item.Heading && item.Label == label {
			return index
		}
	}
	return -1
}

func TestBatteryMenuProfileOrderKeepsUnknownLast(t *testing.T) {
	segments := batteryProfileSegments([]string{"performance", "turbo", "power-saver", "balanced"}, "turbo")
	want := []string{"power-saver", "balanced", "performance", "turbo"}
	if len(segments) != len(want) {
		t.Fatalf("segments = %+v, want %v", segments, want)
	}
	for index, name := range want {
		if segments[index].ID != name {
			t.Fatalf("segment %d = %q, want %q", index, segments[index].ID, name)
		}
	}
	unknown := segments[len(segments)-1]
	if unknown.Icon != 0 || unknown.Label != "turbo" || !unknown.Active {
		t.Fatalf("unknown profile segment = %+v", unknown)
	}
}

func TestBatteryMenuWritableThresholdSegments(t *testing.T) {
	items := batteryMenuItems(nil, "", 55, 2, true, writableThreshold(80), "")
	heading := batteryHeading(t, items, "charge limit")
	if heading.Trailing != "" || heading.Height != theme.BatteryMenuHeadingHeight || !heading.Static {
		t.Fatalf("charge limit heading = %+v, want no trailing when 80%% is highlighted", heading)
	}
	headingIndex := itemIndexByHeading(items, "charge limit")
	if next := itemAfter(items, headingIndex); !next.Spacer || next.Height != theme.BatteryMenuHeadingGap {
		t.Fatalf("charge limit heading gap = %+v, want %d px", next, theme.BatteryMenuHeadingGap)
	}
	rows := batterySegmentRows(items)
	if len(rows) != 1 {
		t.Fatalf("threshold segment rows = %+v, want one", rows)
	}
	row := rows[0]
	if row.Height != theme.BatteryMenuSegmentHeight || len(row.Segments) != 3 {
		t.Fatalf("threshold segment row = %+v", row)
	}
	want := []struct {
		id     string
		label  string
		active bool
	}{
		{batteryThreshold60ID, "60%", false},
		{batteryThreshold80ID, "80%", true},
		{batteryThreshold100ID, "100%", false},
	}
	for index, expected := range want {
		segment := row.Segments[index]
		if segment.ID != expected.id || segment.Label != expected.label || segment.Icon != 0 || segment.Active != expected.active {
			t.Fatalf("threshold segment %d = %+v, want %+v", index, segment, expected)
		}
	}

	full := batteryMenuItems(nil, "", 55, 2, true, writableThreshold(100), "")
	fullRow := batterySegmentRows(full)[0]
	if fullRow.Segments[2].Active != true || fullRow.Segments[0].Active || fullRow.Segments[1].Active {
		t.Fatalf("full charge segments = %+v", fullRow.Segments)
	}
	if heading := batteryHeading(t, full, "charge limit"); heading.Trailing != "" {
		t.Fatalf("full charge heading trailing = %q, want empty when 100%% is highlighted", heading.Trailing)
	}
}

func TestBatteryMenuCustomThresholdMarksNoPreset(t *testing.T) {
	items := batteryMenuItems(nil, "", 55, 2, true, writableThreshold(75), "")
	heading := batteryHeading(t, items, "charge limit")
	if heading.Trailing != "75%" {
		t.Fatalf("custom threshold heading trailing = %q, want 75%%", heading.Trailing)
	}
	row := batterySegmentRows(items)[0]
	if len(row.Segments) != 3 {
		t.Fatalf("custom threshold segments = %+v", row.Segments)
	}
	for _, segment := range row.Segments {
		if segment.Active {
			t.Fatalf("custom 75%% marked a preset: %+v", segment)
		}
	}
}

func TestBatteryMenuUpowerOnlySegments(t *testing.T) {
	items := batteryMenuItems(nil, "", 40, 2, true, upowerThreshold(80, true), "")
	heading := batteryHeading(t, items, "charge limit")
	if heading.Trailing != "" {
		t.Fatalf("UPower heading trailing = %q, want empty when percentage buttons highlight state", heading.Trailing)
	}
	row := batterySegmentRows(items)[0]
	if row.Height != theme.BatteryMenuSegmentHeight || len(row.Segments) != 2 {
		t.Fatalf("UPower segment row = %+v", row)
	}
	on := row.Segments[0]
	if on.ID != batteryThresholdEnableID || on.Icon != batteryThresholdIcon || on.Label != "80%" || !on.Active {
		t.Fatalf("UPower on segment = %+v", on)
	}
	off := row.Segments[1]
	if off.ID != batteryThresholdDisableID || off.Icon != batteryLimitOffIcon || off.Label != "100%" || off.Active {
		t.Fatalf("UPower off segment = %+v", off)
	}

	disabled := batteryMenuItems(nil, "", 40, 2, true, upowerThreshold(80, false), "")
	disabledRow := batterySegmentRows(disabled)[0]
	if disabledRow.Segments[1].Active != true || disabledRow.Segments[0].Active {
		t.Fatalf("disabled UPower segments = %+v", disabledRow.Segments)
	}
	if heading := batteryHeading(t, disabled, "charge limit"); heading.Trailing != "" {
		t.Fatalf("disabled UPower heading trailing = %q, want empty when 100%% is highlighted", heading.Trailing)
	}
}

func TestBatteryMenuUpowerUnknownEndKeepsBinarySegments(t *testing.T) {
	unknown := battery.ChargeThreshold{Supported: true, UPowerMethod: true, Enabled: true}
	items := batteryMenuItems(nil, "", 40, 2, true, unknown, "")
	if heading := batteryHeading(t, items, "charge limit"); heading.Trailing != "on" {
		t.Fatalf("unknown UPower end heading = %q, want on", heading.Trailing)
	}
	row := batterySegmentRows(items)[0]
	if len(row.Segments) != 2 {
		t.Fatalf("unknown UPower segments = %+v", row.Segments)
	}
	if row.Segments[0].ID != batteryThresholdEnableID || row.Segments[0].Label != "limit" {
		t.Fatalf("unknown UPower limit segment = %+v", row.Segments[0])
	}
	if row.Segments[1].ID != batteryThresholdDisableID || row.Segments[1].Label != "full" {
		t.Fatalf("unknown UPower full segment = %+v", row.Segments[1])
	}
	for _, segment := range row.Segments {
		if segment.ID == batteryThresholdPrefix+"80" || segment.Label == "80%" {
			t.Fatalf("unknown UPower end invented 80%%: %+v", segment)
		}
	}
}

func TestBatteryMenuReadOnlyThresholdShowsHeadingOnly(t *testing.T) {
	readOnly := battery.ChargeThreshold{Supported: true, Enabled: true, End: 85}
	items := batteryMenuItems(nil, "", 70, 2, true, readOnly, "")
	heading := batteryHeading(t, items, "charge limit")
	if heading.Trailing != "85% · read-only" || heading.Height != theme.BatteryMenuHeadingHeight {
		t.Fatalf("read-only heading = %+v", heading)
	}
	if rows := batterySegmentRows(items); len(rows) != 0 {
		t.Fatalf("read-only threshold drew segments: %+v", rows)
	}
	headingIndex := itemIndexByHeading(items, "charge limit")
	if next := itemAfter(items, headingIndex); next.Spacer {
		t.Fatalf("read-only heading gained a dangling control gap: %+v", items)
	}
	assertCleanBatterySpacers(t, items)
	for _, item := range items {
		if item.Slider {
			t.Fatalf("read-only threshold drew a slider: %+v", item)
		}
	}

	off := batteryMenuItems(nil, "", 70, 2, true, battery.ChargeThreshold{Supported: true, End: 100}, "")
	if heading := batteryHeading(t, off, "charge limit"); heading.Trailing != "100% · read-only" {
		t.Fatalf("read-only full trailing = %q", heading.Trailing)
	}
}

func TestBatteryMenuCompactHeights(t *testing.T) {
	items := batteryMenuItems([]string{"balanced"}, "balanced", 80, 2, true, writableThreshold(80), "failed")
	if len(items) != 12 {
		t.Fatalf("card length = %d, want 12: %+v", len(items), items)
	}
	if !items[0].Spacer || items[0].Height != 6 {
		t.Fatalf("top spacer = %+v, want 6", items[0])
	}
	if status := items[1]; !status.Static || status.Height != theme.BatteryMenuStatusHeight || !status.Meter || status.Box {
		t.Fatalf("status row = %+v, want a 34 px borderless static meter", status)
	}
	if separator := items[2]; !separator.Separator || separator.Height != theme.BatteryMenuSeparatorHeight {
		t.Fatalf("control separator = %+v, want 13 px disk-style divider", separator)
	}
	if heading := items[3]; !heading.Heading || heading.Label != "power mode" || heading.Trailing != "" || heading.Height != theme.BatteryMenuHeadingHeight {
		t.Fatalf("profile heading = %+v, want power mode with no trailing selection", heading)
	}
	if gap := items[4]; !gap.Spacer || gap.Height != theme.BatteryMenuHeadingGap {
		t.Fatalf("profile heading gap = %+v, want %d", gap, theme.BatteryMenuHeadingGap)
	}
	if row := items[5]; len(row.Segments) != 1 || row.Height != theme.BatteryMenuSegmentHeight ||
		row.Segments[0].ID != "balanced" || row.Segments[0].Icon != powerProfileIcon("balanced") ||
		row.Segments[0].Label != "" || !row.Segments[0].Active {
		t.Fatalf("profile segments = %+v, want one active icon-only balanced cell at %d",
			row, theme.BatteryMenuSegmentHeight)
	}
	if spacer := items[6]; !spacer.Spacer || spacer.Height != theme.BatteryMenuGroupGap {
		t.Fatalf("profile/threshold gap = %+v, want %d", spacer, theme.BatteryMenuGroupGap)
	}
	if heading := items[7]; !heading.Heading || heading.Label != "charge limit" || heading.Height != theme.BatteryMenuHeadingHeight {
		t.Fatalf("charge limit heading = %+v, want %d", heading, theme.BatteryMenuHeadingHeight)
	}
	if gap := items[8]; !gap.Spacer || gap.Height != theme.BatteryMenuHeadingGap {
		t.Fatalf("charge limit heading gap = %+v, want %d", gap, theme.BatteryMenuHeadingGap)
	}
	if row := items[9]; len(row.Segments) != 3 || row.Height != theme.BatteryMenuSegmentHeight {
		t.Fatalf("charge limit segments = %+v, want %d", row, theme.BatteryMenuSegmentHeight)
	}
	if gap := items[10]; !gap.Spacer || gap.Height != 4 {
		t.Fatalf("error gap = %+v, want 4", gap)
	}
	last := items[11]
	if last.Label != "failed" || !last.DetailCritical || !last.Static || last.Height != 28 {
		t.Fatalf("error row = %+v, want 28", last)
	}
	assertCleanBatterySpacers(t, items)
}

// TestBatteryMenuStatusRowWithoutControlsHasNoDivider keeps the read-only card
// to one calm row when there is nothing interactive under it.
func TestBatteryMenuStatusRowWithoutControlsHasNoDivider(t *testing.T) {
	items := batteryMenuItems(nil, "", 70, 2, true, battery.ChargeThreshold{}, "")
	if len(items) != 2 {
		t.Fatalf("status-only card = %+v, want spacer and row", items)
	}
	if batteryHasSeparator(items) {
		t.Fatalf("status-only card drew a divider: %+v", items)
	}
	status, _ := batteryStatusRow(t, items)
	if status.Height != theme.BatteryMenuStatusHeight || status.Box {
		t.Fatalf("status-only card summary = %+v, want the 34 px borderless meter", status)
	}
	assertCleanBatterySpacers(t, items)
}

func TestBatteryMenuHidesUnsupportedThreshold(t *testing.T) {
	items := batteryMenuItems(nil, "", 55, 2, true, battery.ChargeThreshold{}, "")
	if batteryHasHeading(items, "charge limit") {
		t.Fatalf("unsupported hardware drew a charge limit section: %+v", items)
	}
	for _, item := range items {
		if len(item.Segments) > 0 || item.Slider {
			t.Fatalf("unsupported hardware drew a threshold control: %+v", item)
		}
	}
	if batteryHasSeparator(items) {
		t.Fatalf("status-only card drew a dangling separator: %+v", items)
	}
}

func TestBatteryMenuErrorRow(t *testing.T) {
	items := batteryMenuItems(nil, "", 40, 2, true, writableThreshold(80), "charge limit needs permission")
	last := items[len(items)-1]
	if last.Label != "charge limit needs permission" || !last.Static || !last.DetailCritical {
		t.Fatalf("error row = %+v", last)
	}
}

// TestBatteryMenuProfileErrorUsesSingleSpacer: without charge-limit controls
// the profile section must not add its own intergroup gap, so the error block's
// 4 px spacer is the only separation.
func TestBatteryMenuProfileErrorUsesSingleSpacer(t *testing.T) {
	items := batteryMenuItems([]string{"balanced"}, "balanced", 80, 2, true, battery.ChargeThreshold{}, "failed")
	if len(items) != 8 {
		t.Fatalf("card length = %d, want 8: %+v", len(items), items)
	}
	if gap := items[6]; !gap.Spacer || gap.Height != 4 {
		t.Fatalf("error gap = %+v, want the single 4 px spacer", gap)
	}
	if errorRow := items[7]; errorRow.Label != "failed" || !errorRow.DetailCritical || !errorRow.Static {
		t.Fatalf("error row = %+v", errorRow)
	}
	for _, item := range items {
		if item.Spacer && item.Height == theme.BatteryMenuGroupGap {
			t.Fatalf("a profile error kept the intergroup gap: %+v", items)
		}
	}
	assertCleanBatterySpacers(t, items)
}

func TestBatteryMenuWithoutBattery(t *testing.T) {
	items := batteryMenuItems([]string{"balanced"}, "balanced", 0, 0, false, battery.ChargeThreshold{}, "")
	if len(items) == 0 {
		t.Fatal("a profile-only desktop drew an empty card")
	}
	for _, item := range items {
		if item.Meter || item.Box || item.Separator || (item.Static && item.Icon != 0) {
			t.Fatalf("a machine without a battery drew a charge status: %+v", item)
		}
	}
	heading := batteryHeading(t, items, "power mode")
	if heading.Trailing != "" {
		t.Fatalf("profile heading = %+v, want no trailing selection", heading)
	}
	headingIndex := itemIndexByHeading(items, "power mode")
	if next := itemAfter(items, headingIndex); !next.Spacer || next.Height != theme.BatteryMenuHeadingGap {
		t.Fatalf("power mode heading gap = %+v, want %d px", next, theme.BatteryMenuHeadingGap)
	}
	assertCleanBatterySpacers(t, items)
}

// TestBatteryProfileControlsFallBackToRows: an unknown daemon profile keeps
// the existing stacked rows with full labels and ActiveMark on the current.
func TestBatteryProfileControlsFallBackToRows(t *testing.T) {
	items := batteryProfileControls([]string{"performance", "turbo", "balanced"}, "turbo")
	if len(items) != 3 {
		t.Fatalf("controls = %+v, want one row per profile", items)
	}
	want := []struct {
		id         string
		label      string
		icon       rune
		activeMark bool
	}{
		{"balanced", "Balanced", powerProfileIcon("balanced"), false},
		{"performance", "Performance", powerProfileIcon("performance"), false},
		{"turbo", "turbo", 0, true},
	}
	for index, expected := range want {
		row := items[index]
		if row.ID != expected.id || row.Label != expected.label || row.Icon != expected.icon ||
			row.ActiveMark != expected.activeMark || row.Current || row.Height != 28 || !row.KeepOpen {
			t.Fatalf("profile row %d = %+v, want %+v", index, row, expected)
		}
		if len(row.Segments) != 0 {
			t.Fatalf("profile row %d kept a segment control", index)
		}
	}

	known := batteryProfileControls([]string{"performance", "balanced", "power-saver"}, "balanced")
	if len(known) != 1 || known[0].Height != theme.BatteryMenuSegmentHeight || len(known[0].Segments) != 3 {
		t.Fatalf("known profiles = %+v, want one icon segment row", known)
	}
	for index, profile := range batteryProfileOrder {
		segment := known[0].Segments[index]
		if segment.ID != profile || segment.Icon != powerProfileIcon(profile) || segment.Label != "" {
			t.Fatalf("known profile segment %d = %+v, want %q icon-only", index, segment, profile)
		}
	}
}

// TestBatteryMenuNoOrphanSections checks every capability mix settles to a
// clean block: a separator only between a meter and controls, no heading
// without its control (a read-only cap carries its value in the heading
// trailing instead), no dangling control gap, and no empty spacers.
func TestBatteryMenuNoOrphanSections(t *testing.T) {
	cases := []struct {
		name  string
		items []menu.Item
	}{
		{"battery only", batteryMenuItems(nil, "", 50, 2, true, battery.ChargeThreshold{}, "")},
		{"profiles only", batteryMenuItems([]string{"balanced"}, "balanced", 0, 0, false, battery.ChargeThreshold{}, "")},
		{"profiles only fallback", batteryMenuItems([]string{"balanced", "turbo"}, "turbo", 0, 0, false, battery.ChargeThreshold{}, "")},
		{"read-only threshold", batteryMenuItems(nil, "", 50, 2, true, battery.ChargeThreshold{Supported: true, Enabled: true, End: 85}, "")},
		{"profiles and threshold", batteryMenuItems([]string{"balanced"}, "balanced", 50, 2, true, writableThreshold(80), "")},
		{"profiles fallback and threshold", batteryMenuItems([]string{"balanced", "turbo"}, "turbo", 50, 2, true, writableThreshold(80), "")},
		{"error only", batteryMenuItems(nil, "", 0, 0, false, battery.ChargeThreshold{}, "failed")},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if len(test.items) == 0 {
				t.Fatal("empty card")
			}
			assertCleanBatterySpacers(t, test.items)
			for index, item := range test.items {
				if item.Separator {
					if item.Height != theme.BatteryMenuSeparatorHeight {
						t.Fatalf("separator height at %d = %d, want %d", index, item.Height, theme.BatteryMenuSeparatorHeight)
					}
					if index == 0 || !test.items[index-1].Meter {
						t.Fatalf("dangling separator at %d in %+v", index, test.items)
					}
					next := itemAfter(test.items, index)
					if !next.Heading {
						t.Fatalf("separator at %d is not followed by a control heading: %+v", index, test.items)
					}
				}
				if !item.Heading {
					continue
				}
				next := itemAfter(test.items, index)
				if next.Spacer {
					if next.Height != theme.BatteryMenuHeadingGap {
						t.Fatalf("heading %q gap = %+v, want %d px", item.Label, next, theme.BatteryMenuHeadingGap)
					}
					next = itemAfter(test.items, index+1)
					if len(next.Segments) == 0 {
						t.Fatalf("heading %q has a gap but no segmented control: %+v", item.Label, test.items)
					}
				}
				switch {
				case len(next.Segments) > 0:
					// The control follows its heading.
				case next.ID != "" || next.Label != "":
					// The stacked profile fallback follows its heading without
					// an extra heading gap.
					if next.Spacer {
						t.Fatalf("fallback after %q kept a control gap: %+v", item.Label, test.items)
					}
				case item.Trailing == "":
					t.Fatalf("heading %q has no control and no value: %+v", item.Label, test.items)
				}
			}
		})
	}
}

// itemAfter returns the next item, or an empty Item at the end of the list.
func itemAfter(items []menu.Item, index int) menu.Item {
	if index+1 >= len(items) {
		return menu.Item{}
	}
	return items[index+1]
}

func TestBatteryMenuWarningCriticalAndClamps(t *testing.T) {
	warning, _ := batteryStatusRow(t, batteryMenuItems(nil, "", 20, 2, true, battery.ChargeThreshold{}, ""))
	if !warning.DetailWarning || warning.DetailCritical {
		t.Fatalf("warning status = %+v", warning)
	}
	if warning.Label != "on battery" || warning.Trailing != "20%" || warning.Level != 20 {
		t.Fatalf("warning status text = %+v", warning)
	}
	edge, _ := batteryStatusRow(t, batteryMenuItems(nil, "", 25, 2, true, battery.ChargeThreshold{}, ""))
	if !edge.DetailWarning || edge.DetailCritical {
		t.Fatalf("warning edge status = %+v", edge)
	}
	healthy, _ := batteryStatusRow(t, batteryMenuItems(nil, "", 26, 2, true, battery.ChargeThreshold{}, ""))
	if healthy.DetailWarning || healthy.DetailCritical {
		t.Fatalf("healthy status = %+v", healthy)
	}
	critical, _ := batteryStatusRow(t, batteryMenuItems(nil, "", 10, 2, true, battery.ChargeThreshold{}, ""))
	if !critical.DetailCritical || critical.DetailWarning {
		t.Fatalf("critical status = %+v", critical)
	}
	charging, _ := batteryStatusRow(t, batteryMenuItems(nil, "", 20, 1, true, battery.ChargeThreshold{}, ""))
	if charging.DetailWarning || charging.DetailCritical {
		t.Fatalf("charging status = %+v", charging)
	}
	if charging.Label != "charging" || charging.Trailing != "20%" || charging.Level != 20 {
		t.Fatalf("charging status = %+v, want charging/20%%/level 20", charging)
	}

	low, _ := batteryStatusRow(t, batteryMenuItems(nil, "", -5, 2, true, battery.ChargeThreshold{}, ""))
	if low.Label != "on battery" || low.Trailing != "0%" || low.Level != 0 || !low.DetailCritical {
		t.Fatalf("low clamp status = %+v", low)
	}
	high, _ := batteryStatusRow(t, batteryMenuItems(nil, "", 150, 2, true, battery.ChargeThreshold{}, ""))
	if high.Label != "on battery" || high.Trailing != "100%" || high.Level != 100 || high.DetailCritical || high.DetailWarning {
		t.Fatalf("high clamp status = %+v", high)
	}
}

func TestBatteryThresholdChoiceIDs(t *testing.T) {
	for _, percent := range []int{20, 60, 80, 100} {
		got, ok := batteryThresholdChoice(batteryThresholdPrefix + itoa(percent))
		if !ok || got != percent {
			t.Fatalf("batteryThresholdChoice(%d) = %d/%v", percent, got, ok)
		}
	}
	for _, id := range []string{"battery:threshold", batteryThresholdPrefix + "19", batteryThresholdPrefix + "101", batteryThresholdPrefix + "x", batteryThresholdEnableID, batteryThresholdDisableID, "battery:back"} {
		if got, ok := batteryThresholdChoice(id); ok || got != 0 {
			t.Fatalf("batteryThresholdChoice(%q) = %d/%v, want rejection", id, got, ok)
		}
	}
}

func TestResolveBatteryAction(t *testing.T) {
	cases := []struct {
		id     string
		kind   batteryActionKind
		value  string
		amount int
	}{
		{"balanced", batteryActionProfile, "balanced", 0},
		{"turbo", batteryActionProfile, "turbo", 0},
		{batteryThresholdPrefix + "80", batteryActionThreshold, "", 80},
		{batteryThresholdEnableID, batteryActionThresholdEnabled, "", 0},
		{batteryThresholdDisableID, batteryActionThresholdEnabled, "", 0},
		{"", batteryActionNone, "", 0},
	}
	for _, test := range cases {
		action := resolveBatteryAction(menu.Item{ID: test.id})
		if action.kind != test.kind || action.profile != test.value || action.percent != test.amount {
			t.Fatalf("resolveBatteryAction(%q) = %+v, want %+v", test.id, action, test)
		}
		if test.kind == batteryActionThresholdEnabled {
			want := test.id == batteryThresholdEnableID
			if action.enabled != want {
				t.Fatalf("resolveBatteryAction(%q).enabled = %v, want %v", test.id, action.enabled, want)
			}
		}
	}
}

func TestBatteryThresholdFailureMessages(t *testing.T) {
	if got := batteryThresholdFailure(nil); got != "" {
		t.Fatalf("nil error message = %q", got)
	}
	if got := batteryThresholdFailure(battery.ErrThresholdUnsupported); got != "charge limit not supported" {
		t.Fatalf("unsupported message = %q", got)
	}
	if got := batteryThresholdFailure(assertError("org.freedesktop.DBus.Error.NotAuthorized: not permitted")); got != "charge limit needs permission" {
		t.Fatalf("permission message = %q", got)
	}
	if got := batteryThresholdFailure(assertError("input/output error")); got != "could not set charge limit" {
		t.Fatalf("generic message = %q", got)
	}
}

// assertError is a tiny error type for message-only checks.
type assertError string

func (e assertError) Error() string { return string(e) }

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	digits := make([]byte, 0, 3)
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	return string(digits)
}

func TestPowerProfileNotificationSuccessNoOpAndFailure(t *testing.T) {
	type posted struct {
		replaces uint32
		content  notify.Content
	}
	var calls []posted
	nextID := uint32(10)
	notifier := localNotifier{
		add: func(replaces uint32, content notify.Content, _ time.Time) uint32 {
			calls = append(calls, posted{replaces: replaces, content: content})
			nextID++
			return nextID
		},
		sync: func() {},
	}

	id, ok := notifyPowerProfileChanged(notifier, 0, "balanced", "power-saver", nil)
	if !ok || id != 11 || len(calls) != 1 {
		t.Fatalf("success notification = %d/%v calls=%d", id, ok, len(calls))
	}
	content := calls[0].content
	if content.AppName != "OBAR" || content.Summary != "Power profile" ||
		len(content.Body) != 1 || content.Body[0] != "balanced" ||
		content.Urgency != notify.UrgencyNormal || content.ExpireTimeout != 3000 {
		t.Fatalf("power notification content = %+v", content)
	}

	if id, ok := notifyPowerProfileChanged(notifier, id, "balanced", "balanced", nil); ok || id != 11 {
		t.Fatalf("no-op notification = %d/%v", id, ok)
	}
	if id, ok := notifyPowerProfileChanged(notifier, id, "performance", "balanced", assertError("switch failed")); ok || id != 11 {
		t.Fatalf("failed notification = %d/%v", id, ok)
	}
	if len(calls) != 1 {
		t.Fatalf("no-op/failure posted extra calls: %+v", calls)
	}

	id, ok = notifyPowerProfileChanged(notifier, id, "performance", "balanced", nil)
	if !ok || len(calls) != 2 || calls[1].replaces != 11 {
		t.Fatalf("replacement notification = %d/%v calls=%+v", id, ok, calls)
	}
}

func TestBatteryThresholdQueueKeepsOnlyLatest(t *testing.T) {
	var queue batteryThresholdQueue
	queue.offer(batteryAction{kind: batteryActionThreshold, percent: 60})
	queue.offer(batteryAction{kind: batteryActionThreshold, percent: 80})
	queue.offer(batteryAction{kind: batteryActionThreshold, percent: 100})
	action, ok := queue.take()
	if !ok || action.kind != batteryActionThreshold || action.percent != 100 {
		t.Fatalf("queue take = %+v/%v, want the latest 100", action, ok)
	}
	if action, ok := queue.take(); ok || action.kind != batteryActionNone {
		t.Fatalf("empty queue take = %+v/%v, want zero/false", action, ok)
	}
}

func TestSendLatestBatteryActionNeverLosesFinalTarget(t *testing.T) {
	ch := make(chan batteryAction, 4)
	for _, percent := range []int{60, 70, 80, 90} {
		ch <- batteryAction{kind: batteryActionThreshold, percent: percent}
	}
	sendLatestBatteryAction(ch, batteryAction{kind: batteryActionThreshold, percent: 100})
	got := batteryAction{}
	for {
		select {
		case action := <-ch:
			got = action
		default:
			if got.kind != batteryActionThreshold || got.percent != 100 {
				t.Fatalf("drained latest = %+v, want 100", got)
			}
			return
		}
	}
}
