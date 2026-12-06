package main

import (
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/battery"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/notify"
)

func batteryMeter(t *testing.T, items []menu.Item) menu.Item {
	t.Helper()
	for _, item := range items {
		if item.Meter {
			return item
		}
	}
	t.Fatalf("no meter row in %+v", items)
	return menu.Item{}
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
		2: "discharging",
		3: "empty",
		4: "full",
		5: "pending charge",
		6: "pending discharge",
		7: "battery",
	}
	for state, want := range tests {
		if got := batteryStateLabel(state); got != want {
			t.Errorf("batteryStateLabel(%d) = %q, want %q", state, got, want)
		}
	}
}

func TestBatteryStatusIcon(t *testing.T) {
	tests := []struct {
		percent int
		state   uint32
		want    rune
	}{
		{100, 2, '\uf240'},
		{88, 2, '\uf240'},
		{87, 2, '\uf241'},
		{63, 2, '\uf241'},
		{62, 2, '\uf242'},
		{38, 2, '\uf242'},
		{37, 2, '\uf243'},
		{13, 2, '\uf243'},
		{12, 2, '\uf244'},
		{0, 2, '\uf244'},
		{100, 1, '\uf0e7'},
		{5, 1, '\uf0e7'},
		{5, 5, '\uf0e7'},
	}
	for _, test := range tests {
		if got := batteryStatusIcon(test.percent, test.state); got != test.want {
			t.Errorf("batteryStatusIcon(%d, %d) = %U, want %U", test.percent, test.state, got, test.want)
		}
	}
}

func TestBatteryMenuHeroAndProfileSegments(t *testing.T) {
	profiles := []string{"performance", "balanced", "power-saver"}
	items := batteryMenuItems(profiles, "balanced", 80, 1, true, writableThreshold(80), "")

	meter := batteryMeter(t, items)
	if meter.Label != string('\uf0e7')+"  charging" {
		t.Fatalf("meter label = %q", meter.Label)
	}
	if meter.Level != 80 || meter.Trailing != "80%" {
		t.Fatalf("meter value = %+v", meter)
	}
	if meter.DetailCritical || meter.DetailWarning {
		t.Fatalf("a healthy charge carries a warning tone: %+v", meter)
	}

	heading := batteryHeading(t, items, "power profile")
	if heading.Trailing != "" || heading.Height != 18 || !heading.Static {
		t.Fatalf("power profile heading = %+v, want no redundant trailing name", heading)
	}
	rows := batterySegmentRows(items)
	if len(rows) < 1 {
		t.Fatalf("no profile segment row in %+v", items)
	}
	row := rows[0]
	if row.Height != 30 || len(row.Segments) != 3 {
		t.Fatalf("profile segment row = %+v", row)
	}
	wantOrder := []string{"power-saver", "balanced", "performance"}
	for index, want := range wantOrder {
		segment := row.Segments[index]
		if segment.ID != want || segment.Icon != powerProfileIcon(want) || segment.Label != "" {
			t.Fatalf("profile segment %d = %+v, want %q icon-only", index, segment, want)
		}
		if active := want == "balanced"; segment.Active != active {
			t.Fatalf("profile segment %q active = %v, want %v", want, segment.Active, active)
		}
	}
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
	if heading.Trailing != "" || heading.Height != 18 || !heading.Static {
		t.Fatalf("charge limit heading = %+v, want no trailing when 80%% is highlighted", heading)
	}
	rows := batterySegmentRows(items)
	if len(rows) != 1 {
		t.Fatalf("threshold segment rows = %+v, want one", rows)
	}
	row := rows[0]
	if row.Height != 30 || len(row.Segments) != 3 {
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
	for _, segment := range batterySegmentRows(items)[0].Segments {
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
	if row.Height != 30 || len(row.Segments) != 2 {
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
	if heading.Trailing != "85% · read-only" || heading.Height != 18 {
		t.Fatalf("read-only heading = %+v", heading)
	}
	if rows := batterySegmentRows(items); len(rows) != 0 {
		t.Fatalf("read-only threshold drew segments: %+v", rows)
	}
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
	if !items[0].Spacer || items[0].Height != 6 {
		t.Fatalf("top spacer = %+v, want 6", items[0])
	}
	if !items[1].BoxStart || items[1].Height != 4 {
		t.Fatalf("hero box start = %+v, want 4", items[1])
	}
	if items[2].Meter != true || items[2].Height != 32 {
		t.Fatalf("meter = %+v, want 32", items[2])
	}
	if !items[3].BoxEnd || items[3].Height != 4 {
		t.Fatalf("hero box end = %+v, want 4", items[3])
	}
	if !items[4].Spacer || items[4].Height != 6 {
		t.Fatalf("hero gap = %+v, want 6", items[4])
	}
	if h := batteryHeading(t, items, "power profile"); h.Height != 18 {
		t.Fatalf("profile heading = %+v, want 18", h)
	}
	if rows := batterySegmentRows(items); len(rows) != 2 || rows[0].Height != 30 || rows[1].Height != 30 {
		t.Fatalf("segment rows = %+v, want profile+limit at 30", rows)
	}
	last := items[len(items)-1]
	if last.Label != "failed" || !last.DetailCritical || !last.Static || last.Height != 28 {
		t.Fatalf("error row = %+v, want 28", last)
	}
	if gap := items[len(items)-2]; !gap.Spacer || gap.Height != 4 {
		t.Fatalf("error gap = %+v, want 4", gap)
	}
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
}

func TestBatteryMenuErrorRow(t *testing.T) {
	items := batteryMenuItems(nil, "", 40, 2, true, writableThreshold(80), "charge limit needs permission")
	last := items[len(items)-1]
	if last.Label != "charge limit needs permission" || !last.Static || !last.DetailCritical {
		t.Fatalf("error row = %+v", last)
	}
}

func TestBatteryMenuWithoutBattery(t *testing.T) {
	items := batteryMenuItems([]string{"balanced"}, "balanced", 0, 0, false, battery.ChargeThreshold{}, "")
	if len(items) == 0 {
		t.Fatal("a profile-only desktop drew an empty card")
	}
	for _, item := range items {
		if item.Meter {
			t.Fatalf("a machine without a battery drew a meter: %+v", item)
		}
	}
	heading := batteryHeading(t, items, "power profile")
	if heading.Trailing != "" {
		t.Fatalf("profile heading = %+v, want no redundant trailing name", heading)
	}
}

func TestBatteryMenuWarningCriticalAndClamps(t *testing.T) {
	warning := batteryMeter(t, batteryMenuItems(nil, "", 20, 2, true, battery.ChargeThreshold{}, ""))
	if !warning.DetailWarning || warning.DetailCritical {
		t.Fatalf("warning meter = %+v", warning)
	}
	edge := batteryMeter(t, batteryMenuItems(nil, "", 25, 2, true, battery.ChargeThreshold{}, ""))
	if !edge.DetailWarning || edge.DetailCritical {
		t.Fatalf("warning edge meter = %+v", edge)
	}
	healthy := batteryMeter(t, batteryMenuItems(nil, "", 26, 2, true, battery.ChargeThreshold{}, ""))
	if healthy.DetailWarning || healthy.DetailCritical {
		t.Fatalf("healthy meter = %+v", healthy)
	}
	critical := batteryMeter(t, batteryMenuItems(nil, "", 10, 2, true, battery.ChargeThreshold{}, ""))
	if !critical.DetailCritical || critical.DetailWarning {
		t.Fatalf("critical meter = %+v", critical)
	}
	charging := batteryMeter(t, batteryMenuItems(nil, "", 20, 1, true, battery.ChargeThreshold{}, ""))
	if charging.DetailWarning || charging.DetailCritical {
		t.Fatalf("charging meter = %+v", charging)
	}

	low := batteryMeter(t, batteryMenuItems(nil, "", -5, 2, true, battery.ChargeThreshold{}, ""))
	if low.Level != 0 || low.Trailing != "0%" || !low.DetailCritical {
		t.Fatalf("low clamp meter = %+v", low)
	}
	high := batteryMeter(t, batteryMenuItems(nil, "", 150, 2, true, battery.ChargeThreshold{}, ""))
	if high.Level != 100 || high.Trailing != "100%" || high.DetailCritical || high.DetailWarning {
		t.Fatalf("high clamp meter = %+v", high)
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
