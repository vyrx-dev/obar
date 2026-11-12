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
	header, items := card.build(volumeMainPage, 1, nil)
	if len(sink.commands) != 0 {
		t.Fatalf("opening the card ran %v, want no state-changing command", sink.commands)
	}
	if sink.deviceReads != 1 {
		t.Fatalf("device reads on open = %d, want 1", sink.deviceReads)
	}
	if header.Title != "" {
		t.Fatalf("header = %+v, want no title", header)
	}
	if len(items) != 17 {
		t.Fatalf("main rows = %d, want 17: %+v", len(items), items)
	}
	if sink.streamReads != 1 {
		t.Fatalf("stream reads on open = %d, want 1", sink.streamReads)
	}
}

func TestVolumeMainPageBoxes(t *testing.T) {
	card, _ := testCard()
	_, items := card.build(volumeMainPage, 1, nil)

	if !items[0].Spacer || items[0].Box {
		t.Fatalf("top gap = %+v", items[0])
	}
	for _, index := range []int{2, 3, 7, 8, 12, 13, 14} {
		if !items[index].Box {
			t.Errorf("row %d is not inside a pane: %+v", index, items[index])
		}
	}
	for _, index := range []int{1, 4, 6, 9, 11, 15} {
		if !items[index].Spacer || !items[index].Box {
			t.Errorf("pane padding row %d = %+v", index, items[index])
		}
	}
	if !items[1].BoxStart || !items[4].BoxEnd || !items[6].BoxStart || !items[9].BoxEnd ||
		!items[11].BoxStart || !items[15].BoxEnd {
		t.Fatalf("pane borders = %+v", items)
	}

	outputName := items[2]
	if outputName.ID != volumePageOutputID || outputName.Label != "ALC294 Analog" ||
		outputName.Secondary != "· Speakers" ||
		!outputName.KeepOpen || !outputName.Submenu || !outputName.LargeIcon ||
		outputName.Suffix != "" || outputName.Height != theme.VolumeNameRowHeight ||
		outputName.Current {
		t.Fatalf("output name row = %+v", outputName)
	}
	if outputName.Icon != '\U000F04C3' {
		t.Fatalf("output glyph = %U, want the speaker", outputName.Icon)
	}
	outputSlider := items[3]
	if outputSlider.ID != volumeOutputLevelID || !outputSlider.Slider || outputSlider.Level != 85 ||
		outputSlider.Trailing != "85%" || outputSlider.ActionID != volumeOutputMuteID ||
		outputSlider.ActionIcon != '\U000F057E' || outputSlider.Height != theme.VolumeLevelRowHeight {
		t.Fatalf("output slider = %+v", outputSlider)
	}
	inputName := items[7]
	if inputName.ID != volumePageInputID || inputName.Label != "Audiocular Spark Mono" ||
		inputName.Secondary != "· USB" || inputName.Icon != '\U000F036C' || !inputName.Submenu {
		t.Fatalf("input name row = %+v", inputName)
	}
	inputSlider := items[8]
	if inputSlider.ID != volumeInputLevelID || inputSlider.Trailing != "40%" ||
		inputSlider.ActionID != volumeInputMuteID || inputSlider.ActionIcon != '\U000F036C' {
		t.Fatalf("input slider = %+v", inputSlider)
	}
	if !items[12].Section || items[12].Label != "apps" || !items[12].Pinned {
		t.Fatalf("apps section = %+v", items[12])
	}
	for index := 0; index <= 12; index++ {
		if !items[index].Pinned {
			t.Errorf("row %d is not pinned, so the app list would scroll it away", index)
		}
	}
	if items[13].Pinned || items[14].Pinned {
		t.Fatal("app rows must scroll with the list")
	}
	if !items[16].Spacer || items[16].Box {
		t.Fatalf("bottom gap = %+v", items[16])
	}
}

func TestVolumeAppRows(t *testing.T) {
	card, sink := testCard()
	_, items := card.build(volumeMainPage, 1, nil)

	name := items[13]
	if name.ID != streamNamePrefix+"3177" || name.Label != "Brave" ||
		name.Secondary != "· Playback" || !name.Dot || !name.Static ||
		name.Height != theme.VolumeAppNameRowHeight || name.Icon != '\U000F04C3' || !name.LargeIcon {
		t.Fatalf("app name row = %+v", name)
	}
	slider := items[14]
	if slider.ID != streamLevelPrefix+"3177" || !slider.Slider || slider.Level != 100 ||
		slider.Trailing != "100%" || slider.Height != theme.VolumeAppLevelRowHeight ||
		slider.ActionID != streamMutePrefix+"3177:1" || slider.ActionIcon != '\U000F057E' {
		t.Fatalf("app slider = %+v", slider)
	}

	sink.streams.Streams[0].Muted = true
	sink.streams.Streams[0].Volume = 40
	_, items = card.build(volumeMainPage, 1, nil)
	if items[13].Dot {
		t.Fatal("a muted app must not draw the playing dot")
	}
	if items[14].Trailing != "muted" || items[14].ActionID != streamMutePrefix+"3177:0" ||
		items[14].ActionIcon != '\U000F075F' || items[14].Level != 40 {
		t.Fatalf("muted app slider = %+v", items[14])
	}
}

func TestVolumeAppEmptyAndUnavailable(t *testing.T) {
	card, sink := testCard()
	sink.streams = audio.StreamList{OK: true, Attempted: true}
	_, items := card.build(volumeMainPage, 1, nil)
	if items[13].Label != "no apps playing" || !items[13].Disabled || !items[13].Box {
		t.Fatalf("empty apps row = %+v", items[13])
	}

	sink.streams = audio.StreamList{Attempted: true}
	_, items = card.build(volumeMainPage, 1, nil)
	if items[13].Label != "apps unavailable" || !items[13].Disabled {
		t.Fatalf("unavailable apps row = %+v", items[13])
	}

	sink.streams = audio.StreamList{}
	_, items = card.build(volumeMainPage, 1, nil)
	if items[13].Label != "loading…" {
		t.Fatalf("loading apps row = %+v", items[13])
	}
}

func TestVolumeMainPageMutedAndMissing(t *testing.T) {
	card, sink := testCard()
	sink.muted = true
	sink.sourceMuted = true
	_, items := card.build(volumeMainPage, 1, nil)
	if items[3].ActionIcon != '\U000F075F' || items[3].Trailing != "muted" {
		t.Fatalf("muted output slider = %+v", items[3])
	}
	if items[8].ActionIcon != '\U000F036D' || items[8].Trailing != "muted" {
		t.Fatalf("muted input slider = %+v", items[8])
	}

	sink.ok = false
	sink.devices = audio.Devices{Attempted: true}
	_, items = card.build(volumeMainPage, 1, nil)
	if len(items) != 1 || items[0].Label != "audio unavailable" || !items[0].Disabled {
		t.Fatalf("unavailable rows = %+v", items)
	}

	sink.devices = audio.Devices{}
	if _, loading := card.build(volumeMainPage, 1, nil); len(loading) != 1 || loading[0].Label != "loading…" {
		t.Fatalf("loading rows = %+v", loading)
	}
}

func TestVolumeOutputPicker(t *testing.T) {
	card, _ := testCard()
	header, items := card.build(volumeOutputPage, 1, nil)
	if header.Title != "" {
		t.Fatalf("picker header = %+v, want no heading", header)
	}
	if len(items) != 7 {
		t.Fatalf("picker rows = %d: %+v", len(items), items)
	}
	back := items[0]
	if back.ID != volumeBackID || back.Label != "‹  output" || !back.KeepOpen ||
		back.Height != theme.VolumeBackRowHeight {
		t.Fatalf("header/back row = %+v", back)
	}
	if !items[1].Spacer {
		t.Fatalf("picker gap = %+v", items[1])
	}
	if !items[2].BoxStart || !items[5].BoxEnd {
		t.Fatalf("picker pane = %+v", items)
	}
	current := items[3]
	if current.ID != deviceSinkPrefix+"pci-sink" || current.Current || current.Suffix != "" ||
		current.EndMark != "\uf00c" || current.Detail != "" || current.Secondary != "· Speakers" ||
		current.Height != theme.VolumePickerRowHeight || !current.LargeIcon || !current.Box {
		t.Fatalf("current picker row = %+v", current)
	}
	other := items[4]
	if other.ID != deviceSinkPrefix+"usb-sink" || other.Current || other.EndMark != "" ||
		other.Detail != "" || other.Secondary != "· USB" ||
		other.Icon != '\U000F04C3' || !other.MiddleEllipsis || !other.Box {
		t.Fatalf("other picker row = %+v", other)
	}
	if !items[6].Spacer {
		t.Fatalf("picker bottom gap = %+v", items[6])
	}
}

func TestVolumeInputPickerAndEmpty(t *testing.T) {
	card, sink := testCard()
	header, items := card.build(volumeInputPage, 1, nil)
	if header.Title != "" || len(items) != 7 {
		t.Fatalf("input picker = %+v / %+v", header, items)
	}
	if items[0].Label != "‹  input" {
		t.Fatalf("input header row = %+v", items[0])
	}
	if items[3].ID != deviceSourcePrefix+"usb-mic" || items[3].Current ||
		items[3].Label != "Audiocular Spark Mono" || items[3].EndMark != "\uf00c" ||
		items[3].Suffix != "" || items[3].Secondary != "· USB" {
		t.Fatalf("current input picker row = %+v", items[3])
	}

	sink.devices = audio.Devices{OK: true, Attempted: true}
	_, items = card.build(volumeInputPage, 1, nil)
	if len(items) != 6 || items[3].Label != "no input devices" || !items[3].Disabled {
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
