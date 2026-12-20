package main

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/audio"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

type fakeVolumeSink struct {
	percent       int
	muted         bool
	ok            bool
	sourcePercent int
	sourceMuted   bool
	sourceOK      bool
	devices       audio.Devices
	streams       audio.StreamList
	commands      []string
	deviceReads   int
	streamReads   int
}

func (f *fakeVolumeSink) Snapshot() (int, bool, bool) { return f.percent, f.muted, f.ok }
func (f *fakeVolumeSink) SourceSnapshot() (int, bool, bool) {
	return f.sourcePercent, f.sourceMuted, f.sourceOK
}
func (f *fakeVolumeSink) DeviceSnapshot() audio.Devices {
	f.deviceReads++
	return f.devices
}
func (f *fakeVolumeSink) StreamSnapshot() audio.StreamList {
	f.streamReads++
	return f.streams
}
func (f *fakeVolumeSink) SetStreamVolume(index, percent int) {
	f.commands = append(f.commands, "stream:set")
}
func (f *fakeVolumeSink) StepStreamVolume(index, notches int) {
	f.commands = append(f.commands, "stream:step")
}
func (f *fakeVolumeSink) SetStreamMute(index int, muted bool) {
	if muted {
		f.commands = append(f.commands, "stream:mute:1")
		return
	}
	f.commands = append(f.commands, "stream:mute:0")
}
func (f *fakeVolumeSink) SetVolume(percent int) {
	f.commands = append(f.commands, "volume:set")
}
func (f *fakeVolumeSink) StepVolume(notches int) {
	f.commands = append(f.commands, "volume:step")
}
func (f *fakeVolumeSink) ToggleMute() { f.commands = append(f.commands, "volume:mute") }
func (f *fakeVolumeSink) SetSourceVolume(percent int) {
	f.commands = append(f.commands, "source:set")
}
func (f *fakeVolumeSink) StepSourceVolume(notches int) {
	f.commands = append(f.commands, "source:step")
}
func (f *fakeVolumeSink) ToggleSourceMute() { f.commands = append(f.commands, "source:mute") }
func (f *fakeVolumeSink) SetDefaultDevice(name string, kind audio.DeviceKind) {
	if kind == audio.SourceDevice {
		f.commands = append(f.commands, "default:source:"+name)
		return
	}
	f.commands = append(f.commands, "default:sink:"+name)
}

func testDevices() audio.Devices {
	return audio.Devices{
		OK:            true,
		Attempted:     true,
		DefaultSink:   "pci-sink",
		DefaultSource: "usb-mic",
		Outputs: []audio.Device{
			{Name: "usb-sink", Label: "Audiocular Spark", Detail: "USB", IconName: "audio-card-analog", Bus: "usb", Kind: audio.SinkDevice},
			{Name: "pci-sink", Label: "ALC294 Analog", Detail: "Speakers", IconName: "audio-card-analog", Bus: "pci", Kind: audio.SinkDevice, Default: true},
		},
		Inputs: []audio.Device{
			{Name: "usb-mic", Label: "Audiocular Spark Mono", Detail: "USB", IconName: "audio-card-analog", Bus: "usb", Kind: audio.SourceDevice, Default: true},
			{Name: "pci-mic", Label: "ALC294 Analog", Detail: "Microphone", IconName: "audio-card-analog", Bus: "pci", Kind: audio.SourceDevice},
		},
	}
}

func testCard() (*volumeCard, *fakeVolumeSink) {
	sink := &fakeVolumeSink{
		percent:       85,
		ok:            true,
		sourcePercent: 40,
		sourceOK:      true,
		devices:       testDevices(),
		streams: audio.StreamList{OK: true, Attempted: true, Streams: []audio.Stream{
			{Index: 3177, Name: "Brave", MediaName: "Playback", Volume: 100},
		}},
	}
	return &volumeCard{audio: sink}, sink
}

func TestVolumeCardBuildRunsNoCommand(t *testing.T) {
	card, sink := testCard()
	header, items := card.build(volumeMainPage, theme.BarBottom, 1, nil)
	if len(sink.commands) != 0 {
		t.Fatalf("opening the card ran %v, want no state-changing command", sink.commands)
	}
	if sink.deviceReads != 1 {
		t.Fatalf("device reads on open = %d, want 1", sink.deviceReads)
	}
	if header.Title != "" {
		t.Fatalf("header = %+v, want no title", header)
	}
	if len(items) != 8 {
		t.Fatalf("main rows = %d, want 8: %+v", len(items), items)
	}
	if sink.streamReads != 1 {
		t.Fatalf("stream reads on open = %d, want 1", sink.streamReads)
	}
}

func TestVolumeMainPageGroupsTheDeviceAndAppBoxes(t *testing.T) {
	card, _ := testCard()
	_, items := card.build(volumeMainPage, theme.BarBottom, 1, nil)

	for _, item := range items {
		if item.Box || item.BoxStart || item.BoxEnd {
			t.Fatalf("volume card still draws a heavy TUI pane: %+v", item)
		}
	}
	top := items[1]
	if !top.Split || !top.Pinned || top.Height != 0 {
		t.Fatalf("device row = %+v, want one Split row between two device boxes", top)
	}
	if top.Left.Label != "output" || top.Left.Name != "ALC294 Analog" ||
		top.Left.PickerID != volumePageOutputID || top.Left.Level != 85 ||
		top.Left.Percent != "85%" || top.Left.MuteIcon != '\U000F057E' ||
		top.Left.Detail != "" || top.Left.Disabled || top.Left.LevelDisabled {
		t.Fatalf("output column = %+v", top.Left)
	}
	if top.Right.Label != "input" || top.Right.Name != "Audiocular Spark Mono" ||
		top.Right.PickerID != volumePageInputID || top.Right.Level != 40 ||
		top.Right.Percent != "40%" || top.Right.MuteIcon != '\U000F036C' ||
		top.Right.Detail != "" || top.Right.Disabled || top.Right.LevelDisabled {
		t.Fatalf("input column = %+v", top.Right)
	}
	if !items[2].Spacer || items[2].Height != theme.MenuPanelGap || !items[2].Pinned {
		t.Fatalf("gap before the app box = %+v, want the %d px box gap", items[2], theme.MenuPanelGap)
	}
	applications := items[3]
	wantHeight := theme.MenuPanelPadY + theme.MenuSplitLabelHeight +
		theme.VolumeAppNameRowHeight + theme.VolumeAppLevelRowHeight
	if !applications.Spacer || !applications.StartsPanel || applications.Panel != "apps" ||
		applications.Height != theme.MenuPanelPadY || applications.PanelHeight != wantHeight {
		t.Fatalf("app box = %+v, want a %d px panel over its label and rows", applications, wantHeight)
	}
	if !items[4].Section || items[4].Label != "apps" || items[4].Panel != "apps" ||
		items[4].Height != theme.MenuSplitLabelHeight {
		t.Fatalf("apps section = %+v", items[4])
	}
	if items[len(items)-2].Panel != "apps" {
		t.Fatalf("app box should end on its last row: %+v", items[len(items)-2])
	}
	bottom := items[len(items)-1]
	if !bottom.Spacer || bottom.Height != theme.MenuBarSideInset || bottom.Pinned || bottom.Panel != "" {
		t.Fatalf("bottom gap = %+v, want a %d px unpinned card gap", bottom, theme.MenuBarSideInset)
	}
	if len(items) != 8 {
		t.Fatalf("main rows = %d: %+v", len(items), items)
	}
}

func TestVolumeContentInsetKeepsTheBottomBand(t *testing.T) {
	// The card keeps 8 px above the device boxes and the shared 10 px band
	// under the app box in both placements, so a top bar does not mirror it.
	// Only the first item can lose a pixel to the 1 px border, so a 7 px spacer
	// plus that border makes the outer 8 px; the bottom edge already includes
	// its border in the gap.
	card, _ := testCard()
	border := theme.MenuBorderWidth
	screen := theme.MenuScreenSideInset - border
	for _, test := range []struct {
		name     string
		position theme.BarPosition
		top      int32
		bottom   int32
		outerTop int32
		outerBot int32
	}{
		{"bottom bar", theme.BarBottom, screen, theme.MenuBarSideInset, screen + border, theme.MenuBarSideInset},
		{"top bar", theme.BarTop, screen, theme.MenuBarSideInset, screen + border, theme.MenuBarSideInset},
	} {
		_, items := card.build(volumeMainPage, test.position, 1, nil)
		pad := items[0]
		if !pad.Spacer || !pad.Pinned || pad.Height != test.top {
			t.Fatalf("%s top content inset = %+v, want a %d px pinned spacer", test.name, pad, test.top)
		}
		if !items[1].Split || !items[1].Pinned {
			t.Fatalf("%s device boxes after the top inset = %+v", test.name, items[1])
		}
		bottom := items[len(items)-1]
		if !bottom.Spacer || bottom.Pinned || bottom.Height != test.bottom {
			t.Fatalf("%s bottom content inset = %+v, want a %d px card gap", test.name, bottom, test.bottom)
		}
		if got := test.top + border; got != test.outerTop {
			t.Fatalf("%s outer top inset = %d, want %d", test.name, got, test.outerTop)
		}
		if test.bottom != test.outerBot {
			t.Fatalf("%s outer bottom inset = %d, want %d", test.name, test.bottom, test.outerBot)
		}
		for _, item := range items {
			if item.Spacer && item.ID == "page:gap:top" && item.Height != test.top {
				t.Fatalf("%s only one top inset is allowed: %+v", test.name, items)
			}
		}
	}
}

func TestVolumeAppRows(t *testing.T) {
	card, sink := testCard()
	_, items := card.build(volumeMainPage, theme.BarBottom, 1, nil)
	if items[5].Label != "Brave" || items[6].Level != 100 {
		t.Fatalf("app rows = %+v / %+v", items[5], items[6])
	}
	sink.streams.Streams[0].Muted = true
	sink.streams.Streams[0].Volume = 40
	_, items = card.build(volumeMainPage, theme.BarBottom, 1, nil)
	if items[6].Trailing != "muted" || items[6].ActionIcon != '\U000F075F' {
		t.Fatalf("muted app slider = %+v", items[6])
	}
}

func TestVolumeAppEmptyAndUnavailable(t *testing.T) {
	card, sink := testCard()
	sink.streams = audio.StreamList{OK: true, Attempted: true}
	_, items := card.build(volumeMainPage, theme.BarBottom, 1, nil)
	if items[5].Label != "no apps playing" || !items[5].Disabled || items[5].Panel != "apps" {
		t.Fatalf("empty apps row = %+v", items[5])
	}
	if items[len(items)-1].Height != theme.MenuBarSideInset {
		t.Fatalf("empty app list lost its bottom gap: %+v", items)
	}
	sink.streams = audio.StreamList{Attempted: true}
	_, items = card.build(volumeMainPage, theme.BarBottom, 1, nil)
	if items[5].Label != "apps unavailable" {
		t.Fatalf("unavailable apps row = %+v", items[5])
	}
	sink.streams = audio.StreamList{}
	_, items = card.build(volumeMainPage, theme.BarBottom, 1, nil)
	if items[5].Label != "loading…" {
		t.Fatalf("loading apps row = %+v", items[5])
	}
}

func TestVolumeMainPageMutedAndMissing(t *testing.T) {
	card, sink := testCard()
	sink.muted = true
	sink.sourceMuted = true
	_, items := card.build(volumeMainPage, theme.BarBottom, 1, nil)
	if items[1].Left.MuteIcon != '\U000F075F' || items[1].Left.Percent != "muted" {
		t.Fatalf("muted output column = %+v", items[1].Left)
	}
	if items[1].Right.MuteIcon != '\U000F036D' || items[1].Right.Percent != "muted" {
		t.Fatalf("muted input column = %+v", items[1].Right)
	}
	sink.ok = false
	sink.devices = audio.Devices{Attempted: true}
	_, items = card.build(volumeMainPage, theme.BarBottom, 1, nil)
	if len(items) != 1 || items[0].Label != "audio unavailable" {
		t.Fatalf("unavailable rows = %+v", items)
	}
	sink.devices = audio.Devices{}
	if _, loading := card.build(volumeMainPage, theme.BarBottom, 1, nil); len(loading) != 1 || loading[0].Label != "loading…" {
		t.Fatalf("loading rows = %+v", loading)
	}
}

func TestVolumePanelsWithoutDevices(t *testing.T) {
	card, sink := testCard()
	sink.devices = audio.Devices{OK: true, Attempted: true}
	_, items := card.build(volumeMainPage, theme.BarBottom, 1, nil)
	left, right := items[1].Left, items[1].Right
	if left.Name != "no output devices" || left.PickerID != "" || !left.Disabled || !left.LevelDisabled {
		t.Fatalf("missing output column = %+v", left)
	}
	if right.Name != "no input devices" || right.PickerID != "" || !right.Disabled || !right.LevelDisabled {
		t.Fatalf("missing input column = %+v", right)
	}
}

func TestVolumeOutputPicker(t *testing.T) {
	card, _ := testCard()
	header, items := card.build(volumeOutputPage, theme.BarBottom, 1, nil)
	if header.Title != "" {
		t.Fatalf("picker header = %+v, want no heading", header)
	}
	if len(items) != 4 {
		t.Fatalf("picker rows = %d: %+v", len(items), items)
	}
	back := items[0]
	if back.ID != volumeBackID || back.Label != "‹  output" || !back.KeepOpen ||
		back.Height != theme.VolumeBackRowHeight {
		t.Fatalf("header/back row = %+v", back)
	}
	if !items[1].Spacer || items[1].Box {
		t.Fatalf("picker gap = %+v", items[1])
	}
	current := items[2]
	if current.ID != deviceSinkPrefix+"pci-sink" || current.Current || current.Suffix != "" ||
		!current.ActiveMark || current.Box || current.BoxStart || current.BoxEnd ||
		current.EndMark != "" || current.Detail != "" || current.Secondary != "· Speakers" ||
		current.Height != theme.VolumePickerRowHeight || !current.LargeIcon {
		t.Fatalf("current picker row = %+v", current)
	}
	other := items[3]
	if other.ID != deviceSinkPrefix+"usb-sink" || other.Current || other.EndMark != "" ||
		other.ActiveMark || other.Box || other.BoxStart || other.BoxEnd ||
		other.Detail != "" || other.Secondary != "· USB" ||
		other.Icon != '\U000F04C3' || !other.MiddleEllipsis {
		t.Fatalf("other picker row = %+v", other)
	}
}

func TestVolumeInputPickerAndEmpty(t *testing.T) {
	card, sink := testCard()
	header, items := card.build(volumeInputPage, theme.BarBottom, 1, nil)
	if header.Title != "" || len(items) != 4 {
		t.Fatalf("input picker = %+v / %+v", header, items)
	}
	if items[0].Label != "‹  input" {
		t.Fatalf("input header row = %+v", items[0])
	}
	if items[2].ID != deviceSourcePrefix+"usb-mic" || items[2].Current ||
		items[2].Label != "Audiocular Spark Mono" || !items[2].ActiveMark ||
		items[2].Box || items[2].BoxStart || items[2].BoxEnd ||
		items[2].EndMark != "" || items[2].Suffix != "" || items[2].Secondary != "· USB" {
		t.Fatalf("current input picker row = %+v", items[2])
	}
	if items[3].ID != deviceSourcePrefix+"pci-mic" || items[3].ActiveMark ||
		items[3].Box || items[3].BoxStart || items[3].BoxEnd ||
		items[3].EndMark != "" {
		t.Fatalf("other input picker row = %+v", items[3])
	}

	sink.devices = audio.Devices{OK: true, Attempted: true}
	_, items = card.build(volumeInputPage, theme.BarBottom, 1, nil)
	if len(items) != 3 || items[2].Label != "no input devices" || !items[2].Disabled {
		t.Fatalf("empty picker rows = %+v", items)
	}
}

func TestVolumeCardResolve(t *testing.T) {
	card, _ := testCard()
	tests := []struct {
		item menu.Item
		want volumeAction
	}{
		{menu.Item{ID: volumeOutputMuteID}, volumeAction{kind: volumeActionMuteOutput}},
		{menu.Item{ID: volumeInputMuteID}, volumeAction{kind: volumeActionMuteInput}},
		{menu.Item{ID: volumePageOutputID}, volumeAction{kind: volumeActionPage, page: volumeOutputPage}},
		{menu.Item{ID: volumePageInputID}, volumeAction{kind: volumeActionPage, page: volumeInputPage}},
		{menu.Item{ID: volumeBackID}, volumeAction{kind: volumeActionPage, page: volumeMainPage}},
		{menu.Item{ID: deviceSinkPrefix + "usb-sink"}, volumeAction{kind: volumeActionDevice, name: "usb-sink", deviceKind: audio.SinkDevice}},
		{menu.Item{ID: deviceSourcePrefix + "pci-mic"}, volumeAction{kind: volumeActionDevice, name: "pci-mic", deviceKind: audio.SourceDevice}},
		{menu.Item{ID: streamMutePrefix + "3177:1"}, volumeAction{kind: volumeActionStreamMute, stream: 3177, streamMuted: true}},
		{menu.Item{ID: streamMutePrefix + "3177:0"}, volumeAction{kind: volumeActionStreamMute, stream: 3177, streamMuted: false}},
		{menu.Item{ID: "audio:unavailable"}, volumeAction{}},
	}
	for _, test := range tests {
		if got := card.resolve(test.item); got != test.want {
			t.Errorf("resolve(%q) = %+v, want %+v", test.item.ID, got, test.want)
		}
	}
}

func TestVolumeLevelRoutingUsesSourceForInput(t *testing.T) {
	card, sink := testCard()
	card.setLevel(volumeInputLevelID, 55)
	card.setLevel(volumeOutputLevelID, 56)
	card.stepLevel(volumeInputLevelID, -1)
	card.stepLevel(volumeOutputLevelID, 1)
	card.setLevel(streamLevelPrefix+"3177", 70)
	card.stepLevel(streamLevelPrefix+"3177", 1)
	want := []string{"source:set", "volume:set", "source:step", "volume:step", "stream:set", "stream:step"}
	if len(sink.commands) != len(want) {
		t.Fatalf("commands = %v, want %v", sink.commands, want)
	}
	for index := range want {
		if sink.commands[index] != want[index] {
			t.Fatalf("commands = %v, want %v", sink.commands, want)
		}
	}
}

func TestDeviceGlyphCandidates(t *testing.T) {
	cases := []struct {
		device audio.Device
		glyph  rune
		text   string
	}{
		{audio.Device{Kind: audio.SinkDevice, Label: "USB DAC", Bus: "usb"}, '\U000F04C3', "spk"},
		{audio.Device{Kind: audio.SinkDevice, Label: "HDMI Output"}, '\U000F0841', "hdmi"},
		{audio.Device{Kind: audio.SinkDevice, Label: "Headphones", IconName: "audio-headphones"}, '\U000F02CB', "hp"},
		{audio.Device{Kind: audio.SinkDevice, Label: "Gaming Headset"}, '\U000F02CE', "hp"},
		{audio.Device{Kind: audio.SinkDevice, Label: "BT Speaker", Bus: "bluetooth"}, '\U000F04C3', "spk"},
		{audio.Device{Kind: audio.SinkDevice, Label: "Internal", Bus: "pci"}, '\U000F04C3', "spk"},
		{audio.Device{Kind: audio.SourceDevice, Label: "Mic", Bus: "pci"}, '\U000F036C', "mic"},
		{audio.Device{Kind: audio.SourceDevice, Label: "BT Mic", Bus: "bluetooth"}, '\U000F036C', "mic"},
	}
	for _, test := range cases {
		glyph, text := deviceGlyphCandidate(test.device)
		if glyph != test.glyph || text != test.text {
			t.Errorf("candidate(%q) = %U/%q, want %U/%q", test.device.Label, glyph, text, test.glyph, test.text)
		}
	}
}

func TestDeviceGlyphFallsBackToText(t *testing.T) {
	device := audio.Device{Kind: audio.SinkDevice, Label: "USB DAC", Bus: "usb"}
	glyph, fallback := deviceGlyph(device, &render.FaceSet{})
	if glyph != 0 || fallback != "spk" {
		t.Fatalf("missing glyph = %U/%q, want 0/spk", glyph, fallback)
	}
	row := volumePickerRow(device, &render.FaceSet{})
	if row.Icon != 0 || row.Label != "spk USB DAC" {
		t.Fatalf("fallback row = %+v", row)
	}
}

func TestStreamIconNamesResolveSpotify(t *testing.T) {
	names := streamIconNames(audio.Stream{Name: "spotify", Binary: ".spotify-wrapped"})
	want := map[string]bool{"spotify": false, "spotify-client": false}
	for _, name := range names {
		if _, ok := want[name]; ok {
			want[name] = true
		}
	}
	for name, found := range want {
		if !found {
			t.Fatalf("stream icon names %v missing %q", names, name)
		}
	}
	if got := normalizeAppIconName(".spotify-wrapped"); got != "spotify" {
		t.Fatalf("normalize = %q", got)
	}
}

type fakeWidthSetter struct {
	width int32
}

func (f *fakeWidthSetter) SetWidth(width int32) { f.width = width }

func TestPrepareVolumeOpenRestoresWidth(t *testing.T) {
	setter := &fakeWidthSetter{width: theme.VolumePickerWidth}
	prepareVolumeOpen(setter, volumeMainPage)
	if setter.width != theme.VolumeMenuWidth {
		t.Fatalf("main width = %d, want %d", setter.width, theme.VolumeMenuWidth)
	}
	prepareVolumeOpen(setter, volumeOutputPage)
	if setter.width != theme.VolumePickerWidth {
		t.Fatalf("picker width = %d, want %d", setter.width, theme.VolumePickerWidth)
	}
}

func TestVolumePageWidths(t *testing.T) {
	if got := volumeWidth(volumeMainPage); got != theme.VolumeMenuWidth {
		t.Fatalf("main width = %d", got)
	}
	for _, page := range []volumePage{volumeOutputPage, volumeInputPage} {
		if got := volumeWidth(page); got != theme.VolumePickerWidth {
			t.Fatalf("picker width = %d", got)
		}
	}
	if theme.VolumePickerWidth < 360 || theme.VolumePickerWidth > 380 {
		t.Fatalf("picker width %d outside the reviewed range", theme.VolumePickerWidth)
	}
}

func TestDeviceRowIDsRoundTrip(t *testing.T) {
	for _, test := range []struct {
		id   string
		name string
		kind audio.DeviceKind
	}{
		{deviceSinkPrefix + "alsa_output.pci-0000_04_00.6.analog-stereo", "alsa_output.pci-0000_04_00.6.analog-stereo", audio.SinkDevice},
		{deviceSourcePrefix + "alsa_input.usb-mic.mono-fallback", "alsa_input.usb-mic.mono-fallback", audio.SourceDevice},
	} {
		name, kind, ok := parseDeviceRowID(test.id)
		if !ok || name != test.name || kind != test.kind {
			t.Fatalf("parseDeviceRowID(%q) = %q/%v/%v", test.id, name, kind, ok)
		}
	}
	if _, _, ok := parseDeviceRowID("audio:unavailable"); ok {
		t.Fatal("a non-device row parsed as a device")
	}
}

func TestVolumeDisplayChanges(t *testing.T) {
	icon := volumeDisplayFrom(32, false, true, false)
	if icon != volumeDisplayFrom(31, false, true, false) || icon == volumeDisplayFrom(33, false, true, false) {
		t.Fatal("icon display did not follow volume thresholds")
	}
	text := volumeDisplayFrom(32, false, true, true)
	if text == volumeDisplayFrom(31, false, true, true) || text == volumeDisplayFrom(32, true, true, true) || text == volumeDisplayFrom(32, false, false, true) {
		t.Fatal("text display missed a level, mute or availability change")
	}
	if volumeDisplayFrom(31, true, true, true) != volumeDisplayFrom(32, true, true, true) {
		t.Fatal("muted text changed with volume")
	}
}
