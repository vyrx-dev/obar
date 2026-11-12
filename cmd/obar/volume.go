package main

import (
	"fmt"
	"image"
	"log"
	"strconv"
	"strings"
	"sync"

	"github.com/vyrx-dev/obar/internal/audio"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/tray"
)

// volumeSink is the part of internal/audio the card reads and commands. Keeping
// it an interface lets a test prove that opening the card reads snapshots and
// runs no state-changing command.
type volumeSink interface {
	Snapshot() (int, bool, bool)
	SourceSnapshot() (int, bool, bool)
	DeviceSnapshot() audio.Devices
	StreamSnapshot() audio.StreamList
	SetVolume(percent int)
	StepVolume(notches int)
	ToggleMute()
	SetSourceVolume(percent int)
	StepSourceVolume(notches int)
	ToggleSourceMute()
	SetStreamVolume(index, percent int)
	StepStreamVolume(index, notches int)
	SetStreamMute(index int, muted bool)
	SetDefaultDevice(name string, kind audio.DeviceKind)
}

// volumePage is the card's two-level shape: the main page owns level and mute,
// the picker pages only choose a default device.
type volumePage int

const (
	volumeMainPage volumePage = iota
	volumeOutputPage
	volumeInputPage
)

const (
	volumeOutputLevelID = "level:output"
	volumeInputLevelID  = "level:input"
	volumeOutputMuteID  = "mute:output"
	volumeInputMuteID   = "mute:input"
	volumePageOutputID  = "page:output"
	volumePageInputID   = "page:input"
	volumeBackID        = "page:back"
	volumeDividerID     = "page:divider"

	deviceSinkPrefix   = "device:sink:"
	deviceSourcePrefix = "device:source:"

	streamNamePrefix  = "apps:name:"
	streamLevelPrefix = "apps:level:"
	streamMutePrefix  = "apps:mute:"
)

// volumeActionKind is what a card row asks the main loop to do. The pointer
// callback only resolves the row; every command and page change runs on the
// main loop.
type volumeActionKind int

const (
	volumeActionNone volumeActionKind = iota
	volumeActionMuteOutput
	volumeActionMuteInput
	volumeActionStreamMute
	volumeActionPage
	volumeActionDevice
)

type volumeAction struct {
	kind        volumeActionKind
	page        volumePage
	name        string
	deviceKind  audio.DeviceKind
	stream      int
	streamMuted bool
}

// volumeCard renders the audio card. The main page is one output block and one
// input block; each block is a name row that opens its picker plus a compact
// level/mute row. It reads cached snapshots only, so opening it never runs a
// state-changing command.
type volumeCard struct {
	audio volumeSink
}

type volumeLevel struct {
	percent int
	muted   bool
	ok      bool
}

func (l volumeLevel) label() string {
	switch {
	case !l.ok:
		return "--"
	case l.muted:
		return "muted"
	default:
		return fmt.Sprintf("%d%%", l.percent)
	}
}

type widthSetter interface {
	SetWidth(width int32)
}

// prepareVolumeOpen restores the page width before Open. A picker page leaves
// the menu at its narrower width, so every reopen must set the main width again.
func prepareVolumeOpen(m widthSetter, page volumePage) {
	m.SetWidth(volumeWidth(page))
}

func volumeWidth(page volumePage) int32 {
	if page == volumeMainPage {
		return theme.VolumeMenuWidth
	}
	return theme.VolumePickerWidth
}

func (c volumeCard) build(page volumePage, scale int32, faces *render.FaceSet) (menu.Header, []menu.Item) {
	percent, muted, ok := c.audio.Snapshot()
	sourcePercent, sourceMuted, sourceOK := c.audio.SourceSnapshot()
	devices := c.audio.DeviceSnapshot()
	output := volumeLevel{percent: percent, muted: muted, ok: ok}
	input := volumeLevel{percent: sourcePercent, muted: sourceMuted, ok: sourceOK}

	switch page {
	case volumeOutputPage:
		// The device list identifies the picker; only a back row sits above it.
		return menu.Header{}, volumePickerRows(devices.Outputs, faces, "no output devices")
	case volumeInputPage:
		return menu.Header{}, volumePickerRows(devices.Inputs, faces, "no input devices")
	default:
		// No title: the speaker and microphone rows identify the card.
		return menu.Header{}, volumeMainRows(devices, c.audio.StreamSnapshot(), scale, faces, output, input)
	}
}

func volumeMainRows(devices audio.Devices, streams audio.StreamList, scale int32, faces *render.FaceSet, output, input volumeLevel) []menu.Item {
	if !devices.OK {
		label := "audio unavailable"
		if !devices.Attempted {
			label = "loading…"
		}
		return []menu.Item{{
			ID:       "audio:unavailable",
			Label:    label,
			Height:   34,
			Disabled: true,
		}}
	}
	outputDevice := currentDevice(devices.Outputs)
	inputDevice := currentDevice(devices.Inputs)
	// Three TUI panes: output, input and apps. Everything up to the apps rows
	// is pinned, so only the app list scrolls.
	items := []menu.Item{
		pinned(boxStart("box:output:top")),
		pinned(boxRow(volumeNameRow(volumePageOutputID, "output", outputDevice, faces, '\U000F04C3'))),
		pinned(boxRow(volumeSliderRow(volumeOutputLevelID, volumeOutputMuteID, output, false))),
		pinned(boxEnd("box:output:bottom")),
		pinned(spacer("page:gap:input", theme.MenuSectionGap)),
		pinned(boxStart("box:input:top")),
		pinned(boxRow(volumeNameRow(volumePageInputID, "input", inputDevice, faces, '\U000F036C'))),
		pinned(boxRow(volumeSliderRow(volumeInputLevelID, volumeInputMuteID, input, true))),
		pinned(boxEnd("box:input:bottom")),
		pinned(spacer("page:gap:apps", theme.MenuSectionGap)),
		pinned(boxStart("box:apps:top")),
		pinned(boxRow(menu.Item{ID: "apps:section", Label: "apps", Section: true})),
	}
	// The card's own padding closes the top and the bottom; a page-level spacer
	// would double one side and leave the panes unevenly spaced.
	items = append(items, volumeStreamRows(streams, scale, faces)...)
	items = append(items, boxEnd("box:apps:bottom"))
	return items
}

func pinned(item menu.Item) menu.Item {
	item.Pinned = true
	return item
}

func boxRow(item menu.Item) menu.Item {
	item.Box = true
	return item
}

func boxStart(id string) menu.Item {
	return menu.Item{ID: id, Spacer: true, Box: true, BoxStart: true, Height: theme.MenuBoxPadding}
}

func boxEnd(id string) menu.Item {
	return menu.Item{ID: id, Spacer: true, Box: true, BoxEnd: true, Height: theme.MenuBoxPadding}
}

func spacer(id string, height int32) menu.Item {
	return menu.Item{ID: id, Spacer: true, Height: height}
}

// volumeStreamRows lists the application playback streams inside the apps
// pane. Each app owns one name/media line and one level row.
func volumeStreamRows(streams audio.StreamList, scale int32, faces *render.FaceSet) []menu.Item {
	if !streams.OK {
		label := "apps unavailable"
		if !streams.Attempted {
			label = "loading…"
		}
		return []menu.Item{boxRow(menu.Item{ID: "apps:unavailable", Label: label, Height: 34, Disabled: true})}
	}
	if len(streams.Streams) == 0 {
		return []menu.Item{boxRow(menu.Item{ID: "apps:empty", Label: "no apps playing", Height: 34, Disabled: true})}
	}
	var items []menu.Item
	for _, stream := range streams.Streams {
		items = append(items, boxRow(volumeStreamNameRow(stream, scale)), boxRow(volumeStreamSliderRow(stream)))
	}
	return items
}

// currentDevice prefers the default and falls back to the first available node,
// so a missing default still gives the name row something to show.
func currentDevice(devices []audio.Device) *audio.Device {
	for index := range devices {
		if devices[index].Default {
			return &devices[index]
		}
	}
	if len(devices) > 0 {
		return &devices[0]
	}
	return nil
}

func volumeNameRow(pageID, section string, device *audio.Device, faces *render.FaceSet, fallbackGlyph rune) menu.Item {
	row := menu.Item{
		ID:             pageID,
		Height:         theme.VolumeNameRowHeight,
		KeepOpen:       true,
		MiddleEllipsis: true,
		LargeIcon:      true,
	}
	if device == nil {
		row.Label = "no " + section + " devices"
		row.Icon = fallbackGlyph
		row.Disabled = true
		return row
	}
	glyph, fallback := deviceGlyph(*device, faces)
	row.Label = device.Label
	if glyph == 0 && fallback != "" {
		row.Label = fallback + " " + row.Label
	}
	row.Icon = glyph
	if device.Detail != "" {
		row.Secondary = "· " + device.Detail
	}
	row.Submenu = true
	return row
}

func volumeStreamNameRow(stream audio.Stream, scale int32) menu.Item {
	secondary := stream.MediaName
	if secondary != "" {
		secondary = "· " + secondary
	}
	row := menu.Item{
		ID:        streamNamePrefix + strconv.Itoa(stream.Index),
		Label:     stream.Name,
		Secondary: secondary,
		Icon:      '\U000F04C3',
		LargeIcon: true,
		Dot:       !stream.Muted,
		Height:    theme.VolumeAppNameRowHeight,
		Static:    true,
	}
	if icon := streamIcon(stream, scale); icon != nil {
		row.Image = icon
	}
	return row
}

func volumeStreamSliderRow(stream audio.Stream) menu.Item {
	glyph := '\U000F057E'
	label := fmt.Sprintf("%d%%", stream.Volume)
	target := true
	if stream.Muted {
		glyph = '\U000F075F'
		label = "muted"
		target = false
	}
	return menu.Item{
		ID:            streamLevelPrefix + strconv.Itoa(stream.Index),
		Slider:        true,
		SliderPercent: true,
		Level:         stream.Volume,
		ActionID:      streamMutePrefix + strconv.Itoa(stream.Index) + ":" + boolString(target),
		ActionIcon:    glyph,
		Trailing:      label,
		Height:        theme.VolumeAppLevelRowHeight,
	}
}

// appIconAliases maps the names PipeWire reports to the icon names the themes
// actually ship. Spotify is the common case: it reports application.name
// "spotify" and the Nix wrapper binary ".spotify-wrapped", while the icon is
// spotify-client.
var appIconAliases = map[string][]string{
	"spotify":  {"spotify-client"},
	"brave":    {"brave-browser"},
	"chromium": {"chromium-browser"},
	"code":     {"vscode"},
}

// streamIcon prefers the application's own icon, then its binary and
// application name, and falls back to the generic glyph. Every lookup goes
// through the tray icon cache at a fixed 16 px.
func streamIcon(stream audio.Stream, scale int32) *image.NRGBA {
	size := int32(16)
	if scale > 1 {
		size *= scale
	}
	for _, name := range streamIconNames(stream) {
		if icon, _ := tray.NamedIcon(name, size); icon != nil {
			return icon
		}
	}
	logMissingAppIcon(stream.Name)
	return nil
}

func streamIconNames(stream audio.Stream) []string {
	var names []string
	add := func(name string) {
		name = normalizeAppIconName(name)
		if name == "" {
			return
		}
		for _, existing := range names {
			if existing == name {
				return
			}
		}
		names = append(names, name)
	}
	add(stream.IconName)
	add(stream.Binary)
	add(stream.Name)
	for _, base := range append([]string(nil), names...) {
		for _, alias := range appIconAliases[strings.ToLower(base)] {
			add(alias)
		}
	}
	return names
}

// normalizeAppIconName drops the leading dot and wrapper suffixes Nix adds to
// application binaries, so ".spotify-wrapped" still finds "spotify-client".
func normalizeAppIconName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.TrimPrefix(name, ".")
	name = strings.TrimSuffix(name, "-wrapped")
	name = strings.TrimSuffix(name, ".bin")
	return name
}

var missingAppIcons struct {
	sync.Mutex
	seen map[string]bool
}

func logMissingAppIcon(name string) {
	missingAppIcons.Lock()
	defer missingAppIcons.Unlock()
	if missingAppIcons.seen == nil {
		missingAppIcons.seen = make(map[string]bool)
	}
	if missingAppIcons.seen[name] {
		return
	}
	missingAppIcons.seen[name] = true
	log.Printf("obar: audio: no icon for %q; using the generic glyph", name)
}

func boolString(value bool) string {
	if value {
		return "1"
	}
	return "0"
}

func parseStreamIndex(id, prefix string) (int, bool) {
	if !strings.HasPrefix(id, prefix) {
		return 0, false
	}
	index, err := strconv.Atoi(strings.TrimPrefix(id, prefix))
	if err != nil {
		return 0, false
	}
	return index, true
}

func parseStreamMuteID(id string) (index int, muted bool, ok bool) {
	if !strings.HasPrefix(id, streamMutePrefix) {
		return 0, false, false
	}
	parts := strings.Split(strings.TrimPrefix(id, streamMutePrefix), ":")
	if len(parts) != 2 {
		return 0, false, false
	}
	index, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, false, false
	}
	switch parts[1] {
	case "1":
		return index, true, true
	case "0":
		return index, false, true
	}
	return 0, false, false
}

func volumeSliderRow(id, muteID string, level volumeLevel, source bool) menu.Item {
	glyph := '\U000F057E'
	if source {
		glyph = '\U000F036C'
	}
	if level.muted {
		if source {
			glyph = '\U000F036D'
		} else {
			glyph = '\U000F075F'
		}
	}
	sliderLevel := level.percent
	if !level.ok {
		sliderLevel = 0
	}
	return menu.Item{
		ID:            id,
		Slider:        true,
		SliderPercent: true,
		Level:         sliderLevel,
		ActionID:      muteID,
		ActionIcon:    glyph,
		Trailing:      level.label(),
		Height:        theme.VolumeLevelRowHeight,
		Disabled:      !level.ok,
	}
}

func volumePickerRows(devices []audio.Device, faces *render.FaceSet, empty string) []menu.Item {
	// A nested page shows only the icon-only back chevron; the icon column and
	// the shared 36 px row are the same as the media player picker's.
	items := []menu.Item{
		{
			ID:        volumeBackID,
			Icon:      '\uf060',
			LargeIcon: true,
			Height:    theme.MenuBackRowHeight,
			KeepOpen:  true,
			NoFill:    true,
		},
		boxStart("picker:box:top"),
	}
	if len(devices) == 0 {
		items = append(items, boxRow(menu.Item{ID: "picker:empty", Label: empty, Height: 34, Disabled: true}))
	} else {
		// The current default comes first; it is marked only by a right-aligned
		// tick, never by a persistent row highlight.
		for _, device := range devices {
			if device.Default {
				items = append(items, boxRow(volumePickerRow(device, faces)))
			}
		}
		for _, device := range devices {
			if !device.Default {
				items = append(items, boxRow(volumePickerRow(device, faces)))
			}
		}
	}
	return append(items, boxEnd("picker:box:bottom"))
}

func volumePickerRow(device audio.Device, faces *render.FaceSet) menu.Item {
	glyph, fallback := deviceGlyph(device, faces)
	label := device.Label
	if glyph == 0 && fallback != "" {
		label = fallback + " " + label
	}
	secondary := ""
	if device.Detail != "" {
		secondary = "· " + device.Detail
	}
	row := menu.Item{
		ID:             deviceRowID(device),
		Label:          label,
		Secondary:      secondary,
		Icon:           glyph,
		Height:         theme.VolumePickerRowHeight,
		KeepOpen:       true,
		MiddleEllipsis: true,
		LargeIcon:      true,
	}
	if device.Default {
		row.EndMark = "\uf00c"
	}
	return row
}

func deviceRowID(device audio.Device) string {
	if device.Kind == audio.SourceDevice {
		return deviceSourcePrefix + device.Name
	}
	return deviceSinkPrefix + device.Name
}

func parseDeviceRowID(id string) (name string, kind audio.DeviceKind, ok bool) {
	switch {
	case strings.HasPrefix(id, deviceSinkPrefix):
		return strings.TrimPrefix(id, deviceSinkPrefix), audio.SinkDevice, true
	case strings.HasPrefix(id, deviceSourcePrefix):
		return strings.TrimPrefix(id, deviceSourcePrefix), audio.SourceDevice, true
	}
	return "", audio.SinkDevice, false
}

// resolve turns a selected row into the action the main loop runs. Mute and
// picker navigation are separate so the caller can execute a command without
// rebuilding the page, while a page or device choice goes through the loop.
func (c volumeCard) resolve(item menu.Item) volumeAction {
	switch item.ID {
	case volumeOutputMuteID:
		return volumeAction{kind: volumeActionMuteOutput}
	case volumeInputMuteID:
		return volumeAction{kind: volumeActionMuteInput}
	case volumePageOutputID:
		return volumeAction{kind: volumeActionPage, page: volumeOutputPage}
	case volumePageInputID:
		return volumeAction{kind: volumeActionPage, page: volumeInputPage}
	case volumeBackID:
		return volumeAction{kind: volumeActionPage, page: volumeMainPage}
	}
	if index, muted, ok := parseStreamMuteID(item.ID); ok {
		return volumeAction{kind: volumeActionStreamMute, stream: index, streamMuted: muted}
	}
	if name, kind, ok := parseDeviceRowID(item.ID); ok {
		return volumeAction{kind: volumeActionDevice, name: name, deviceKind: kind}
	}
	return volumeAction{}
}

func (c volumeCard) setLevel(id string, percent int) {
	if index, ok := parseStreamIndex(id, streamLevelPrefix); ok {
		c.audio.SetStreamVolume(index, percent)
		return
	}
	if id == volumeInputLevelID {
		c.audio.SetSourceVolume(percent)
		return
	}
	c.audio.SetVolume(percent)
}

func (c volumeCard) stepLevel(id string, notches int) {
	// A wheel notch towards the start (negative) is louder, matching the bar.
	step := -notches
	if index, ok := parseStreamIndex(id, streamLevelPrefix); ok {
		c.audio.StepStreamVolume(index, step)
		return
	}
	if id == volumeInputLevelID {
		c.audio.StepSourceVolume(step)
		return
	}
	c.audio.StepVolume(step)
}

// deviceGlyphCandidate maps a device to the verified Nerd Font glyph and the
// text fallback used when the installed font has no such codepoint.
func deviceGlyphCandidate(device audio.Device) (rune, string) {
	if device.Kind == audio.SourceDevice {
		return '\U000F036C', "mic"
	}
	name := strings.ToLower(device.IconName + " " + device.Label)
	switch {
	case strings.Contains(name, "headset"):
		return '\U000F02CE', "hp"
	case strings.Contains(name, "headphone"):
		return '\U000F02CB', "hp"
	case strings.Contains(name, "hdmi") || strings.Contains(name, "display"):
		return '\U000F0841', "hdmi"
	default:
		return '\U000F04C3', "spk"
	}
}

func deviceGlyph(device audio.Device, faces *render.FaceSet) (rune, string) {
	glyph, fallback := deviceGlyphCandidate(device)
	if faces != nil && !faces.HasRune(glyph) {
		return 0, fallback
	}
	return glyph, fallback
}
