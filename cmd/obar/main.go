package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/vyrx-dev/obar/internal/aiusage"
	"github.com/vyrx-dev/obar/internal/artwork"
	"github.com/vyrx-dev/obar/internal/audio"
	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/battery"
	"github.com/vyrx-dev/obar/internal/bluetooth"
	"github.com/vyrx-dev/obar/internal/brightness"
	"github.com/vyrx-dev/obar/internal/clock"
	"github.com/vyrx-dev/obar/internal/deps"
	"github.com/vyrx-dev/obar/internal/github"
	"github.com/vyrx-dev/obar/internal/ipc"
	"github.com/vyrx-dev/obar/internal/lastupdate"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/modules"
	"github.com/vyrx-dev/obar/internal/mpris"
	"github.com/vyrx-dev/obar/internal/network"
	"github.com/vyrx-dev/obar/internal/notify"
	"github.com/vyrx-dev/obar/internal/osd"
	"github.com/vyrx-dev/obar/internal/powerprofile"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/system"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/timer"
	"github.com/vyrx-dev/obar/internal/tray"
	"github.com/vyrx-dev/obar/internal/wallpaper"
	"github.com/vyrx-dev/obar/internal/wl"
	workspacesauto "github.com/vyrx-dev/obar/internal/workspaces/auto"
)

// version is overridden at release build time via -ldflags "-X main.version=...".
var version = "0.1.0"

// recordingFailureOnce keeps a missing or failing recording command or stop
// call from logging one line per click.
var recordingFailureOnce sync.Once

// recordingStopInFlight prevents rapid clicks on the recording dot from
// stacking concurrent stop loops.
var recordingStopInFlight atomic.Bool

// recordingStop and recordingActive are seams for tests; production probes
// live /proc state and uses the native stop helper.
var (
	recordingStop   = system.StopRecording
	recordingActive = system.IsRecording
)

// errNoMediaPlayer is the clean `--menu media` failure when nothing is shown.
var errNoMediaPlayer = errors.New("no player")

// osdBrightnessLevel and osdVolumeLevel make the OSD source explicit at every
// caller: brightness comes from sysfs or the IPC command, and every volume
// path reports the volume source with its mute state.
func osdBrightnessLevel(percent int) osd.Level {
	return osd.Level{Percent: percent, Source: osd.SourceBrightness}
}

func osdVolumeLevel(percent int, muted bool) osd.Level {
	return osd.Level{Percent: percent, Muted: muted, Source: osd.SourceVolume}
}

// notifyNamedIcon resolves a freedesktop icon name for the notification server.
// tray.NamedIcon's second return value reports "missing" rather than "found",
// so it is inverted here into the resolver's (icon, ok) convention; wiring
// tray.NamedIcon directly would make every real icon look like a miss.
func notifyNamedIcon(name string, size int32) (*image.NRGBA, bool) {
	icon, _ := tray.NamedIcon(name, size)
	return icon, icon != nil
}

// stopOrRunRecording revalidates live recorder presence and then stops active
// owned recorders natively unless the user supplied OBAR_RECORD_CMD, in which
// case that command runs instead. The recording probe observes the result
// independently.
func stopOrRunRecording() {
	if !recordingStopInFlight.CompareAndSwap(false, true) {
		return
	}
	defer recordingStopInFlight.Store(false)

	active, err := recordingActive()
	if err != nil {
		recordingFailureOnce.Do(func() {
			log.Printf("obar: screen recording: %v", err)
		})
		return
	}
	if !active {
		return
	}

	if err := system.StopOrRunRecording(context.Background(), recordingStop); err != nil {
		recordingFailureOnce.Do(func() {
			log.Printf("obar: screen recording: %v", err)
		})
	}
}

// A missing sink shows a placeholder. Only unmuted text mode displays
// the exact percentage, while icon mode changes at the renderer's thresholds.
type volumeDisplayState struct {
	icon    rune
	percent int
}

func volumeDisplayFrom(percent int, muted, ok, text bool) volumeDisplayState {
	if !ok {
		return volumeDisplayState{}
	}
	state := volumeDisplayState{icon: modules.VolumeIconFor(percent, muted)}
	if text && !muted {
		state.percent = percent
	}
	return state
}

// systemDisplayState is only what the bar actually paints from the system
// snapshot. The 2 s tick still runs every other scheduled read, but an
// unchanged display state skips the repaint and its compositor commit.
type systemDisplayState struct {
	cpuPercent  int
	cpuOK       bool
	memLabel    string
	memOK       bool
	diskPercent int
	diskOK      bool
	recording   bool
}

// enabledSystemModules records which system modules the bar actually draws,
// so a disabled module's readings are zeroed out and cannot invalidate the
// repaint gate. A module is effectively icon-only only when every active bar
// can render its glyph.
type enabledSystemModules struct {
	cpu            bool
	memory         bool
	disk           bool
	recording      bool
	cpuIconOnly    bool
	memoryIconOnly bool
	diskIconOnly   bool
}

// moduleIconOnly reports whether display selects icon-only mode for id and
// every active bar can draw its glyph. With no active bars, or any bar missing
// the glyph, the draw path falls back to the text label, so numeric detail
// must stay in the repaint gate.
func moduleIconOnly(display *moduleDisplayState, id string, faces []*render.FaceSet) bool {
	if display == nil || display.mode(id) != modules.ModeIcon || len(faces) == 0 {
		return false
	}
	for _, faceSet := range faces {
		if !modules.HasGlyph(faceSet, id) {
			return false
		}
	}
	return true
}

// enabledSystemModulesFrom derives the enabled set and effective icon-only
// state from the bar layout, display modes and active bar faces.
func enabledSystemModulesFrom(layout bar.Layout, display *moduleDisplayState, faces []*render.FaceSet) enabledSystemModules {
	var enabled enabledSystemModules
	for _, section := range [][]bar.ModuleID{layout.Left, layout.Center, layout.Right} {
		for _, id := range section {
			switch id {
			case bar.ModuleCPU:
				enabled.cpu = true
			case bar.ModuleMemory:
				enabled.memory = true
			case bar.ModuleDisk:
				enabled.disk = true
			case bar.ModuleRecording:
				enabled.recording = true
			}
		}
	}
	if enabled.cpu {
		enabled.cpuIconOnly = moduleIconOnly(display, "cpu", faces)
	}
	if enabled.memory {
		enabled.memoryIconOnly = moduleIconOnly(display, "memory", faces)
	}
	if enabled.disk {
		enabled.diskIconOnly = moduleIconOnly(display, "disk", faces)
	}
	return enabled
}

// systemDisplayFrom projects a snapshot onto the modules the bar draws.
// Disabled modules are zeroed out, an unavailable reading normalises its
// numeric value to 0, and effectively icon-only CPU/memory/disk ignore detail
// they never paint: CPU only tracks its critical threshold, memory and disk
// ignore numeric drift entirely. Icon+text and text modes keep the formatted
// value's detail.
func systemDisplayFrom(s system.Snapshot, enabled enabledSystemModules) systemDisplayState {
	var state systemDisplayState
	if enabled.cpu && s.CPUOK {
		state.cpuOK = true
		if enabled.cpuIconOnly {
			if s.CPUPercent >= theme.CPUCriticalUsage {
				state.cpuPercent = theme.CPUCriticalUsage
			}
		} else {
			state.cpuPercent = s.CPUPercent
		}
	}
	if enabled.memory && s.MemoryOK {
		state.memOK = true
		if !enabled.memoryIconOnly {
			state.memLabel = fmt.Sprintf("%.1f", s.MemoryGiB)
		}
	}
	if enabled.disk && s.DiskOK {
		state.diskOK = true
		if !enabled.diskIconOnly {
			state.diskPercent = s.DiskPercent
		}
	}
	if enabled.recording {
		state.recording = s.Recording
	}
	return state
}

// systemDisplayStateFor projects a snapshot through the current display modes
// and active bar glyph availability.
func systemDisplayStateFor(snapshot system.Snapshot, layout bar.Layout, display *moduleDisplayState, faces []*render.FaceSet) systemDisplayState {
	return systemDisplayFrom(snapshot, enabledSystemModulesFrom(layout, display, faces))
}

// systemDisplayGate tracks the last painted system display projection and
// invalidates its baseline whenever display modes or active bars change so a
// pending worker update is never compared against an unrendered snapshot.
type systemDisplayGate struct {
	last systemDisplayState
	have bool
}

func (g *systemDisplayGate) reset() {
	g.have = false
}

func (g *systemDisplayGate) shouldRepaint(next systemDisplayState) bool {
	repaint := !g.have || next != g.last
	g.last = next
	g.have = true
	return repaint
}

// activeBarFaces returns the face sets of every active bar so glyph
// availability is checked across all outputs.
func activeBarFaces(bars map[*wl.Output]*bar.Bar) []*render.FaceSet {
	faces := make([]*render.FaceSet, 0, len(bars))
	for _, b := range bars {
		faces = append(faces, b.Faces())
	}
	return faces
}

// wifiRefreshID is the header's scan button. Network ids are access point
// object paths, so this cannot collide with one.
const (
	wifiRefreshID   = "wifi:refresh"
	wifiRefreshIcon = '\U000F0450'
)

// wifiSignalIcon maps the access point's strength onto a four-step Nerd Font
// signal glyph.
func wifiSignalIcon(strength uint8) rune {
	switch {
	case strength >= 75:
		return '\U000F0928'
	case strength >= 50:
		return '\U000F0925'
	case strength >= 25:
		return '\U000F0922'
	default:
		return '\U000F091F'
	}
}

// wifiBandLabel names the access point's frequency band, or returns an empty
// string for an unknown frequency.
func wifiBandLabel(freq uint32) string {
	switch {
	case freq >= 5925:
		return "6 GHz"
	case freq >= 4900:
		return "5 GHz"
	case freq >= 2400:
		return "2.4 GHz"
	default:
		return ""
	}
}

// wifiConnectionMeta is the quiet line under the connected network: band, IP
// and signal joined by the card's dot separator.
func wifiConnectionMeta(current network.WiFiNetwork) string {
	parts := make([]string, 0, 3)
	for _, part := range []string{wifiBandLabel(current.Frequency), current.IP, current.Signal()} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, " · ")
}

// wifiConnectedRow is one unboxed 46 px active-network row: the signal glyph,
// the ellipsized SSID with its sage active check mark, a quiet band/IP/signal line,
// and the disconnect and forget buttons. The row body is informational (no ID,
// no hover band), so a click on the name never disconnects the network; the
// icon buttons still report their own actions.
func wifiConnectedRow(current network.WiFiNetwork) menu.Item {
	row := menu.Item{
		Icon:        wifiSignalIcon(current.Strength),
		LargeIcon:   true,
		Label:       current.SSID,
		ActiveMark:  true,
		Detail:      wifiConnectionMeta(current),
		DetailQuiet: true,
		Height:      46,
		Pinned:      true,
		KeepOpen:    true,
		NoHover:     true,
		ActionID:    network.WiFiDisconnectID,
		ActionIcon:  '\uf011',
	}
	if current.SavedPath != "" {
		row.ActionID2 = network.WiFiForgetID
		row.ActionIcon2 = network.WiFiForgetIcon
	}
	return row
}

// wifiMenuItems builds one card: the header with the radio switch and scan
// button, an unboxed active-network row, then the available list with an
// explicit section heading.
func wifiMenuItems(snapshot network.WiFiSnapshot) (menu.Header, []menu.Item) {
	header := menu.Header{
		Title:    "wifi",
		Icon:     '\uf1eb',
		ActionID: network.WiFiToggleID,
		Switch:   true,
		SwitchOn: snapshot.Enabled,
		// The switch reports its progress in the card, so it keeps it open.
		SwitchKeepOpen:      true,
		ExtraActionID:       wifiRefreshID,
		ExtraActionIcon:     wifiRefreshIcon,
		ExtraActionSpin:     snapshot.Scanning,
		ExtraActionDisabled: !snapshot.Ready || !snapshot.Device || !snapshot.Enabled || snapshot.Scanning,
	}
	header.ActionDisabled = !snapshot.Ready ||
		snapshot.Problem == network.WiFiProblemNoManager ||
		snapshot.Problem == network.WiFiProblemNoDevice ||
		snapshot.Problem == network.WiFiProblemScan

	var items []menu.Item
	active := false
	for _, current := range snapshot.Networks {
		if !current.Active {
			continue
		}
		if !active {
			// 4 px after the header, 2 px between active rows.
			items = append(items, menu.Item{Spacer: true, Height: 4, Pinned: true})
			active = true
		} else {
			items = append(items, menu.Item{Spacer: true, Height: 2, Pinned: true})
		}
		items = append(items, wifiConnectedRow(current))
	}

	var available []network.WiFiNetwork
	for _, candidate := range snapshot.Networks {
		if !candidate.Active {
			available = append(available, candidate)
		}
	}
	if len(available) > 0 {
		if len(items) > 0 {
			items = append(items, menu.Item{Spacer: true, Height: 6})
		}
		items = append(items, menu.Item{Heading: true, Label: "available", Height: 22, Static: true})
		for _, candidate := range available {
			saved := ""
			if candidate.SavedPath != "" {
				saved = "saved"
			}
			items = append(items, menu.Item{
				ID:             string(candidate.APPath),
				Icon:           wifiSignalIcon(candidate.Strength),
				TightIcon:      true,
				Label:          candidate.SSID,
				QuietSecondary: saved,
				Trailing:       candidate.Signal(),
				TrailingLock:   candidate.Secured(),
				Height:         40,
				KeepOpen:       !candidate.CanActivate(),
			})
		}
	}

	if snapshot.Problem != "" {
		items = append(items, menu.Item{ID: "problem", Label: snapshot.Problem, Height: 42, Disabled: true})
	} else if !snapshot.Ready {
		items = append(items, menu.Item{ID: "scanning", Label: "scanning…", Height: 42, Disabled: true})
	} else if len(available) == 0 {
		items = append(items, menu.Item{ID: "empty", Label: "no other networks", Height: 42, Disabled: true})
	}
	return header, items
}

// powerProfileIcon maps the three semantic profiles to verified Nerd Font
// glyphs: gauge, balance scale and leaf.
func powerProfileIcon(name string) rune {
	switch name {
	case "performance":
		return '\uf0e4'
	case "balanced":
		return '\uf24e'
	case "power-saver":
		return '\uf06c'
	default:
		return 0
	}
}

// powerProfileLabel is the daemon profile name as the card's full human name,
// used by the stacked fallback rows. An unknown daemon profile keeps its own
// name rather than inventing one.
func powerProfileLabel(name string) string {
	switch name {
	case "power-saver":
		return "Power Saver"
	case "balanced":
		return "Balanced"
	case "performance":
		return "Performance"
	default:
		return name
	}
}

// batteryStateLabel is UPower's Device.State as the card's status word, in
// plain human language rather than the daemon's transitional names.
func batteryStateLabel(state uint32) string {
	switch state {
	case 1:
		return "charging"
	case 2:
		return "on battery"
	case 3:
		return "empty"
	case 4:
		return "full"
	case 5:
		return "paused"
	case 6:
		// UPower's pending-discharge state: a rare dual-battery wait that
		// reads as plain "waiting" on the card.
		return "waiting"
	default:
		return "battery"
	}
}

const (
	batteryThresholdPrefix         = "battery:threshold:"
	batteryThreshold60ID           = batteryThresholdPrefix + "60"
	batteryThreshold80ID           = batteryThresholdPrefix + "80"
	batteryThreshold100ID          = batteryThresholdPrefix + "100"
	batteryThresholdEnableID       = batteryThresholdPrefix + "enable"
	batteryThresholdDisableID      = batteryThresholdPrefix + "disable"
	batteryThresholdIcon      rune = '\uf132'
	batteryLimitOffIcon       rune = '\uf0e7'
)

// batteryActionKind is what a battery card segment asks the main loop to do.
// The pointer callback only resolves the cell; external commands run on the
// main loop, like Volume's device picker.
type batteryActionKind int

const (
	batteryActionNone batteryActionKind = iota
	batteryActionProfile
	batteryActionThreshold
	batteryActionThresholdEnabled
)

type batteryAction struct {
	kind    batteryActionKind
	profile string
	percent int
	enabled bool
}

// resolveBatteryAction maps a clicked segment to the work the main loop
// performs. Every battery segment that is not a charge-limit choice is a power
// profile, so an unknown profile name from power-profiles-daemon still works.
func resolveBatteryAction(item menu.Item) batteryAction {
	if item.ID == "" {
		return batteryAction{}
	}
	switch item.ID {
	case batteryThresholdEnableID:
		return batteryAction{kind: batteryActionThresholdEnabled, enabled: true}
	case batteryThresholdDisableID:
		return batteryAction{kind: batteryActionThresholdEnabled, enabled: false}
	}
	if percent, ok := batteryThresholdChoice(item.ID); ok {
		return batteryAction{kind: batteryActionThreshold, percent: percent}
	}
	return batteryAction{kind: batteryActionProfile, profile: item.ID}
}

// batteryThresholdChoice parses a threshold option row ID ("battery:threshold:80").
func batteryThresholdChoice(id string) (int, bool) {
	if !strings.HasPrefix(id, batteryThresholdPrefix) {
		return 0, false
	}
	percent, err := strconv.Atoi(strings.TrimPrefix(id, batteryThresholdPrefix))
	if err != nil || percent < 20 || percent > 100 {
		return 0, false
	}
	return percent, true
}

// batteryProfileOrder lists the known profiles from lowest to highest power.
var batteryProfileOrder = []string{"power-saver", "balanced", "performance"}

// orderedBatteryProfiles returns the known profiles in power order, then any
// extra names in the order the daemon reported them.
func orderedBatteryProfiles(profiles []string) []string {
	present := make(map[string]bool, len(profiles))
	for _, name := range profiles {
		present[name] = true
	}
	ordered := make([]string, 0, len(profiles))
	seen := make(map[string]bool, len(profiles))
	for _, name := range batteryProfileOrder {
		if present[name] && !seen[name] {
			ordered = append(ordered, name)
			seen[name] = true
		}
	}
	for _, name := range profiles {
		if !seen[name] {
			ordered = append(ordered, name)
			seen[name] = true
		}
	}
	return ordered
}

// batteryProfileSegments builds the profile control. The known modes are
// icon-only cells in power-saver, balanced, performance order; a profile the
// daemon reports outside those modes keeps its own name here and triggers the
// stacked fallback.
func batteryProfileSegments(profiles []string, current string) []menu.Segment {
	ordered := orderedBatteryProfiles(profiles)
	segments := make([]menu.Segment, 0, len(ordered))
	for _, name := range ordered {
		segment := menu.Segment{ID: name, Icon: powerProfileIcon(name), Active: name == current}
		if segment.Icon == 0 {
			segment.Label = name
		}
		segments = append(segments, segment)
	}
	return segments
}

// batteryProfileControls keeps the known profiles as one icon segmented
// control. A daemon profile outside the known modes keeps the existing stacked
// rows with full labels and the neutral ActiveMark on the current profile.
func batteryProfileControls(profiles []string, current string) []menu.Item {
	segments := batteryProfileSegments(profiles, current)
	knownOnly := true
	for _, segment := range segments {
		if segment.Icon == 0 {
			knownOnly = false
			break
		}
	}
	if knownOnly {
		return []menu.Item{{Segments: segments, Height: theme.BatteryMenuSegmentHeight}}
	}
	rows := make([]menu.Item, 0, len(segments))
	for _, segment := range segments {
		rows = append(rows, menu.Item{
			ID:         segment.ID,
			Label:      powerProfileLabel(segment.ID),
			Icon:       segment.Icon,
			ActiveMark: segment.Active,
			Height:     28,
			KeepOpen:   true,
		})
	}
	return rows
}

// batteryThresholdTrailing is the heading's right-aligned value. It stays
// truthful when UPower exposes only a boolean limiter with no end percentage.
func batteryThresholdTrailing(threshold battery.ChargeThreshold) string {
	readOnly := !threshold.WritableSysfs && !threshold.UPowerMethod
	suffix := ""
	if readOnly {
		suffix = " · read-only"
	}
	if threshold.UPowerMethod && !threshold.WritableSysfs &&
		(threshold.UPowerEnd <= 0 || threshold.UPowerEnd >= 100) {
		if threshold.Enabled {
			if threshold.End > 0 && threshold.End < 100 {
				return fmt.Sprintf("%d%%", threshold.End) + suffix
			}
			return "on" + suffix
		}
		return "off" + suffix
	}
	value := "100%"
	if threshold.Enabled {
		if threshold.End > 0 && threshold.End < 100 {
			value = fmt.Sprintf("%d%%", threshold.End)
		} else if threshold.End <= 0 {
			value = "on"
		}
	}
	return value + suffix
}

// batteryThresholdShowsPercentageChoice reports whether the interactive
// segments already display the active percentage. In that case the heading stays
// clean; custom values, read-only caps and binary limit/full controls still need
// the truthful trailing text.
func batteryThresholdShowsPercentageChoice(threshold battery.ChargeThreshold) bool {
	if threshold.WritableSysfs {
		if !threshold.Enabled || threshold.End >= 100 {
			return true
		}
		return threshold.End == 60 || threshold.End == 80
	}
	if threshold.UPowerMethod {
		return threshold.UPowerEnd > 0 && threshold.UPowerEnd < 100
	}
	return false
}

// batteryThresholdSegments builds the direct one-click charge-limit control.
// A writable sysfs attribute gets the three presets; a UPower-only system gets
// its actual on/off switch.
func batteryThresholdSegments(threshold battery.ChargeThreshold) []menu.Segment {
	if threshold.WritableSysfs {
		return []menu.Segment{
			{ID: batteryThreshold60ID, Label: "60%", Active: threshold.Enabled && threshold.End == 60},
			{ID: batteryThreshold80ID, Label: "80%", Active: threshold.Enabled && threshold.End == 80},
			{ID: batteryThreshold100ID, Label: "100%", Active: !threshold.Enabled || threshold.End >= 100},
		}
	}
	if threshold.UPowerMethod {
		if threshold.UPowerEnd > 0 && threshold.UPowerEnd < 100 {
			return []menu.Segment{
				{ID: batteryThresholdEnableID, Icon: batteryThresholdIcon, Label: fmt.Sprintf("%d%%", threshold.UPowerEnd), Active: threshold.Enabled},
				{ID: batteryThresholdDisableID, Icon: batteryLimitOffIcon, Label: "100%", Active: !threshold.Enabled},
			}
		}
		// The end percentage is unknown: boolean labels are truthful, where a
		// fabricated "80%" would not be.
		return []menu.Segment{
			{ID: batteryThresholdEnableID, Icon: batteryThresholdIcon, Label: "limit", Active: threshold.Enabled},
			{ID: batteryThresholdDisableID, Icon: batteryLimitOffIcon, Label: "full", Active: !threshold.Enabled},
		}
	}
	return nil
}

// batteryMenuItems is the compact single card: a calm read-only charge row, a
// hairline separator when controls follow, direct power-profile and
// charge-limit segmented controls, and at most one critical error line.
func batteryMenuItems(profiles []string, current string, percent int, state uint32, hasBattery bool, threshold battery.ChargeThreshold, errorText string) []menu.Item {
	hasProfile := len(profiles) > 0
	hasThreshold := threshold.Supported
	items := []menu.Item{{Spacer: true, Height: 6}}
	if hasBattery {
		if percent < 0 {
			percent = 0
		}
		if percent > 100 {
			percent = 100
		}
		charging := state == 1 || state == 5
		items = append(items, menu.Item{
			Meter:          true,
			Static:         true,
			Height:         theme.BatteryMenuStatusHeight,
			Label:          batteryStateLabel(state),
			Trailing:       fmt.Sprintf("%d%%", percent),
			Level:          percent,
			DetailCritical: percent <= 10,
			DetailWarning:  !charging && percent > 10 && percent <= 25,
		})
	}
	if hasBattery && (hasProfile || hasThreshold) {
		items = append(items, menu.Item{Separator: true, Height: theme.MenuSeparatorHeight})
	}
	if hasProfile {
		items = append(items, menu.Item{
			Heading: true,
			Label:   "power mode",
			Height:  theme.BatteryMenuHeadingHeight,
			Static:  true,
		})
		items = append(items, batteryProfileControls(profiles, current)...)
	}
	if hasProfile && hasThreshold {
		items = append(items, menu.Item{Spacer: true, Height: theme.BatteryMenuGroupGap})
	}
	if hasThreshold {
		trailing := ""
		if !batteryThresholdShowsPercentageChoice(threshold) {
			trailing = batteryThresholdTrailing(threshold)
		}
		items = append(items, menu.Item{
			Heading:  true,
			Label:    "charge limit",
			Trailing: trailing,
			Height:   theme.BatteryMenuHeadingHeight,
			Static:   true,
		})
		if segments := batteryThresholdSegments(threshold); len(segments) > 0 {
			items = append(items, menu.Item{Segments: segments, Height: theme.BatteryMenuSegmentHeight})
		}
	}
	if errorText != "" {
		if hasBattery || hasProfile || hasThreshold {
			items = append(items, menu.Item{Spacer: true, Height: 4})
		}
		items = append(items, menu.Item{Label: errorText, DetailCritical: true, Static: true, Height: 28})
	} else if !hasBattery && !hasProfile && !hasThreshold {
		items = append(items, menu.Item{Label: "No battery or power controls", QuietLabel: true, Static: true, Height: 28})
	}
	return items
}

// batteryThresholdFailure turns a charge-limit error into the card's one
// concise critical line, keeping a permission failure distinct from a generic
// write failure.
func batteryThresholdFailure(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, battery.ErrThresholdUnsupported) {
		return "charge limit not supported"
	}
	text := strings.ToLower(err.Error())
	for _, marker := range []string{"not authorized", "not permitted", "permission", "access denied", "polkit", "authentication"} {
		if strings.Contains(text, marker) {
			return "charge limit needs permission"
		}
	}
	return "could not set charge limit"
}

// localNotifier is the one bridge between main-loop events and the existing
// notification manager. It reuses the daemon model and sync path instead of
// introducing a second notification system.
type localNotifier struct {
	add  func(uint32, notify.Content, time.Time) uint32
	sync func()
}

func (n localNotifier) post(replacesID uint32, content notify.Content) uint32 {
	if n.add == nil {
		return replacesID
	}
	id := n.add(replacesID, content, time.Now())
	if n.sync != nil {
		n.sync()
	}
	return id
}

func powerProfileNotification(name string) notify.Content {
	return notify.Content{
		AppName:       "OBAR",
		Summary:       "Power profile",
		Body:          []string{name},
		Urgency:       notify.UrgencyNormal,
		ExpireTimeout: 3000,
	}
}

func wallpaperNotification(path string) notify.Content {
	return notify.Content{
		AppName:       "OBAR",
		Summary:       "Wallpaper applied",
		Body:          []string{filepath.Base(path)},
		Urgency:       notify.UrgencyNormal,
		ExpireTimeout: 3000,
	}
}

// notifyPowerProfileChanged replaces the power-profile toast only after a real,
// successful switch. Failure and no-op clicks never post.
func notifyPowerProfileChanged(n localNotifier, replacesID uint32, name, previous string, err error) (uint32, bool) {
	if err != nil || name == "" || name == previous {
		return replacesID, false
	}
	return n.post(replacesID, powerProfileNotification(name)), true
}

// notifyWallpaperApplied posts one replacement wallpaper toast after a
// successful apply. Failure and startup restoration never call it.
func notifyWallpaperApplied(n localNotifier, replacesID uint32, path string, err error) (uint32, bool) {
	if err != nil || path == "" {
		return replacesID, false
	}
	return n.post(replacesID, wallpaperNotification(path)), true
}

// notifyWallpaperChange adds the changed check shared by picker and IPC paths.
func notifyWallpaperChange(n localNotifier, replacesID uint32, path string, changed bool, err error) (uint32, bool) {
	if err != nil || !changed {
		return replacesID, false
	}
	return notifyWallpaperApplied(n, replacesID, path, nil)
}

// batteryThresholdQueue holds only the newest target requested while one
// charge write is already in flight.
type batteryThresholdQueue struct {
	action batteryAction
	has    bool
}

func (q *batteryThresholdQueue) offer(action batteryAction) {
	q.action = action
	q.has = true
}

func (q *batteryThresholdQueue) take() (batteryAction, bool) {
	if !q.has {
		return batteryAction{}, false
	}
	action := q.action
	q.action = batteryAction{}
	q.has = false
	return action, true
}

// sendLatestBatteryAction drains a full coalescing channel before sending the
// newest threshold target, so rapid clicks can never lose the final choice.
func sendLatestBatteryAction(ch chan batteryAction, action batteryAction) {
	for {
		select {
		case <-ch:
			continue
		default:
		}
		break
	}
	select {
	case ch <- action:
	default:
	}
}

const trayMenuBackID = "menu:back"

// bluetoothFailures keeps each distinct Bluetooth failure to one log line.
var bluetoothFailures sync.Map

// logBluetoothOnce logs one line per distinct Bluetooth error. A bus that is
// missing for the whole session must not log on every card open.
func logBluetoothOnce(err error) {
	if err == nil {
		return
	}
	if _, seen := bluetoothFailures.LoadOrStore(err.Error(), struct{}{}); seen {
		return
	}
	log.Printf("obar: bluetooth: %v", err)
}

// bluetoothFailureMessage is the one critical line a failed card action leaves
// behind, chosen by the action's verb.
func bluetoothFailureMessage(verb string) string {
	switch verb {
	case "radio":
		return "could not switch the radio"
	case "scan":
		return "could not scan"
	case "scan-stop":
		return "could not stop scan"
	case "pair":
		return "pairing failed"
	case "connect":
		return "connection failed"
	case "disconnect":
		return "could not disconnect"
	case "forget":
		return "could not forget the device"
	default:
		return "bluetooth action failed"
	}
}

// onlyDismissedCard reports whether an empty-background press only closed an
// open card. Such a press is consumed so it cannot also arm a bar drag.
func onlyDismissedCard(battery, wifi, tray, volume, media, bluetooth, calendar, ai, layout, wallpaperPicker bool, extra ...bool) bool {
	if battery || wifi || tray || volume || media || bluetooth || calendar || ai || layout || wallpaperPicker {
		return true
	}
	for _, open := range extra {
		if open {
			return true
		}
	}
	return false
}

// trayMenuRows maps one dbusmenu level onto generic rows. nested adds the
// inline Back row at the top of a submenu page. loading draws a disabled wait
// row while a lazy provider fills the submenu, and an empty nested page says so
// instead of silently presenting the parent. Every actionable row keeps the
// card open until the main loop has queued its Event on the still-connected
// session; the main loop then closes the card.
func trayMenuRows(nodes []tray.MenuItem, nested, loading bool) []menu.Item {
	items := make([]menu.Item, 0, len(nodes)+1)
	if nested {
		items = append(items, menu.Item{ID: trayMenuBackID, Label: "‹ Back", KeepOpen: true})
	}
	if nested && len(nodes) == 0 {
		switch {
		case loading:
			items = append(items, menu.Item{ID: "menu:loading", Label: "loading…", Disabled: true})
		default:
			items = append(items, menu.Item{ID: "menu:empty", Label: "no items", Disabled: true})
		}
		return items
	}
	for _, node := range nodes {
		if node.Separator {
			items = append(items, menu.Item{ID: tray.MenuRowID(node.ID), Separator: true})
			continue
		}
		item := menu.Item{
			ID:       tray.MenuRowID(node.ID),
			Label:    node.Label,
			Disabled: !node.Enabled,
			KeepOpen: true,
		}
		if node.Submenu {
			item.Submenu = true
		}
		switch node.ToggleType {
		case "checkmark":
			item.Check = true
			item.ToggleOn = node.ToggleState == 1
			item.Indeterminate = node.ToggleState == 2
		case "radio":
			item.Radio = true
			item.ToggleOn = node.ToggleState == 1
			item.Indeterminate = node.ToggleState == 2
		}
		items = append(items, item)
	}
	return items
}

func resolveWallpaperRoots(flags []string, configuredDir string) []string {
	if len(flags) > 0 {
		return wallpaper.Resolve(flags)
	}
	if dir := strings.TrimSpace(configuredDir); dir != "" {
		return wallpaper.Resolve([]string{dir})
	}
	return wallpaper.Resolve(nil)
}

func main() {
	startedAt := time.Now()

	showVersion := flag.Bool("version", false, "print version and exit")
	setup := flag.Bool("setup", false, "check enabled modules and shared tools without changing configuration")
	all := flag.Bool("all", false, "include disabled modules with --setup")
	openDocumentation := flag.Bool("wiki", false, "open the documentation wiki at "+wikiURL+" in your default browser")
	openSupportPage := flag.Bool("support", false, "open the Ko-fi support page at "+supportURL+" in your default browser")
	position := flag.String("position", "bottom", "screen edge for the bar: bottom or top")
	opacity := flag.String("opacity", "", "override surface opacity: opaque or dim")
	margin := flag.Int("margin", 0, "gap in logical pixels another bar leaves between obar and its screen edge")
	trayShowPassive := flag.Bool("tray-show-passive", false, "show tray items whose StatusNotifierItem status is Passive")
	githubEnabled := flag.Bool("github", true, "show the read-only GitHub notifications module when gh is available")
	var wallpaperDirFlags wallpaperDirs
	flag.Var(&wallpaperDirFlags, "wallpaper-dir", "directory to scan for wallpapers (repeatable; overrides wallpaper.dir in config.toml)")
	wall := registerWallpaperFlags(flag.CommandLine)
	menuCommand := registerMenuFlags(flag.CommandLine)
	barCommand := registerBarFlags(flag.CommandLine)
	notifyCommand := registerNotifyFlags(flag.CommandLine)
	osdCommand := flag.String("osd", "", "show a bar OSD: brightness <percent 0..100>")
	flag.Usage = writeUsage
	flag.Parse()
	osdSet, positionFlagged := false, false
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "position":
			positionFlagged = true
		case "osd":
			osdSet = true
		}
	})
	if *showVersion {
		fmt.Println("obar", version)
		return
	}
	opacityValue, err := parseOpacityFlag(*opacity)
	if err != nil {
		fmt.Fprintf(os.Stderr, "obar: %v\n", err)
		os.Exit(2)
	}
	opacityFlagged := opacityValue != ""
	if conflict := commandConflict(menuCommand.set, barCommand.set, wall.set, notifyCommand.set, *openDocumentation, *openSupportPage, osdSet, *setup); conflict != "" {
		fmt.Fprintf(os.Stderr, "obar: %s\n", conflict)
		os.Exit(2)
	}
	if conflict := opacityConflict(opacityFlagged, menuCommand.set, barCommand.set, wall.set, notifyCommand.set, osdSet, *setup); conflict != "" {
		fmt.Fprintf(os.Stderr, "obar: %s\n", conflict)
		os.Exit(2)
	}
	if *all && !*setup {
		fmt.Fprintln(os.Stderr, "obar: --all requires --setup")
		os.Exit(2)
	}
	if *setup {
		if err := setupCommand(os.Stdout, flag.Args(), *all, *githubEnabled); err != nil {
			fmt.Fprintf(os.Stderr, "obar: %v\n", err)
			os.Exit(2)
		}
		return
	}
	if *openDocumentation || *openSupportPage {
		name, target := "wiki", wikiURL
		if *openSupportPage {
			name, target = "support", supportURL
		}
		if args := flag.Args(); len(args) > 0 {
			section, ok := wikiSection(args[0])
			if !*openDocumentation || !ok || len(args) > 1 {
				fmt.Fprintf(os.Stderr, "obar: unexpected argument %q\n", strings.Join(args, " "))
				os.Exit(2)
			}
			target += section
		}
		if err := openExternalURL(target); err != nil {
			fmt.Fprintf(os.Stderr, "obar: %s: open %s: %v\n", name, target, err)
			os.Exit(1)
		}
		return
	}
	if menuCommand.set {
		name, list, err := menuCommandFromArgs(menuCommand, flag.Args())
		if err != nil {
			fmt.Fprintf(os.Stderr, "obar: menu: %v\n", err)
			os.Exit(1)
		}
		if list {
			fmt.Println("cards:")
			printMenuNames(os.Stdout)
			return
		}
		path, err := commandSocketPath()
		if err != nil {
			fmt.Fprintf(os.Stderr, "obar: menu: %v\n", err)
			os.Exit(1)
		}
		os.Exit(runMenuCommand(path, name, os.Stdout, os.Stderr))
	}
	if barCommand.set {
		action, err := barCommandFromArgs(barCommand, flag.Args())
		if err != nil {
			fmt.Fprintf(os.Stderr, "obar: bar: %v\n", err)
			os.Exit(1)
		}
		path, err := commandSocketPath()
		if err != nil {
			fmt.Fprintf(os.Stderr, "obar: bar: %v\n", err)
			os.Exit(1)
		}
		os.Exit(runBarCommand(path, action, os.Stdout, os.Stderr))
	}
	if notifyCommand.set {
		command, arg, list, err := notifyCommandFromArgs(notifyCommand, flag.Args())
		if err != nil {
			fmt.Fprintf(os.Stderr, "obar: notify: %v\n", err)
			os.Exit(1)
		}
		if list {
			printNotifyCommands(os.Stdout)
			return
		}
		path, err := commandSocketPath()
		if err != nil {
			fmt.Fprintf(os.Stderr, "obar: notify: %v\n", err)
			os.Exit(1)
		}
		os.Exit(runNotifyCommand(path, command, arg, os.Stdout, os.Stderr))
	}
	if wall.set {
		verb, arg, err := wallpaperCommandFromArgs(wall, flag.Args())
		if err != nil {
			fmt.Fprintf(os.Stderr, "obar: wallpaper: %v\n", err)
			os.Exit(2)
		}
		path, err := wallpaperCommandPath()
		if err != nil {
			fmt.Fprintf(os.Stderr, "obar: wallpaper: %v\n", err)
			os.Exit(1)
		}
		os.Exit(runWallpaperCommand(path, verb, arg, os.Stdout, os.Stderr))
	}
	if osdSet {
		percent, err := osdCommandFromArgs(append([]string{*osdCommand}, flag.Args()...))
		if err != nil {
			fmt.Fprintf(os.Stderr, "obar: osd: %v\n", err)
			os.Exit(2)
		}
		path, err := commandSocketPath()
		if err != nil {
			fmt.Fprintf(os.Stderr, "obar: osd: %v\n", err)
			os.Exit(1)
		}
		os.Exit(runOSDCommand(path, percent, os.Stdout, os.Stderr))
	}
	if *margin < 0 {
		log.Fatalf("obar: -margin must not be negative, got %d", *margin)
	}
	flagPosition := theme.BarBottom
	switch *position {
	case "bottom":
	case "top":
		flagPosition = theme.BarTop
	default:
		log.Fatalf("obar: -position must be top or bottom, got %q", *position)
	}

	instanceSocket, instancePathErr := commandSocketPath()
	if instancePathErr != nil {
		log.Printf("obar: session lock: %v", instancePathErr)
	} else if instanceLock, lockErr := ipc.AcquireInstance(instanceSocket); errors.Is(lockErr, ipc.ErrAlreadyRunning) {
		fmt.Fprintf(os.Stderr, "obar: another instance is already running\n")
		os.Exit(1)
	} else if lockErr != nil {
		log.Printf("obar: session lock: %v", lockErr)
	} else {
		defer instanceLock.Close()
	}

	// Register the directory watch before the startup read so an edit that
	// lands between Load and the event loop is never missed. The watcher only
	// posts a wakeup; every read and runtime change stays on the main loop.
	settingsUpdates, stopSettingsWatch, watchErr := settings.Watch()
	if watchErr != nil {
		log.Printf("obar: settings watch: %v", watchErr)
		stopSettingsWatch = func() {}
	}
	defer stopSettingsWatch()

	// The persisted view is read before the first frame. An explicit -position
	// still wins for this session and is not written back; a later settled
	// drag, tray, opacity or media press writes the new choice.
	loadedSettings, settingsErr, seedErr := settings.LoadAndSeed()
	if settingsErr != nil {
		log.Printf("obar: settings: %v", settingsErr)
	}
	if seedErr != nil {
		log.Printf("obar: settings: %v", seedErr)
	}
	timerProgress := loadedSettings.TimerProgress
	barState, effectivePosition, effectiveOpacity := initialBarState(loadedSettings, positionFlagged, flagPosition, opacityFlagged, opacityValue)
	osdOverlayPos := overlayPosition(loadedSettings.OSDPosition)
	notifyOverlayPos := overlayPosition(loadedSettings.NotifyPosition)
	borderRadius := int32(0)
	if loadedSettings.BorderRadius != nil {
		borderRadius = int32(*loadedSettings.BorderRadius)
		theme.SetBorderRadius(borderRadius)
	}
	trayDrawer = barState.Drawer
	mediaCompact = barState.Compact
	workspaceStyle = workspaceStyleFromName(barState.Style)
	if effectiveOpacity == settings.SurfaceOpacityDimmed {
		theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityDimmed))
	} else {
		theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityOpaque))
	}
	barStateSaves := newSaveSequencer(func(state barStateValue) error {
		return settings.SaveViewState(state.positionName(), state.trayModeName(), state.surfaceOpacityName(), state.Compact, state.workspaceStyleName())
	}, func(err error) {
		log.Printf("obar: bar state setting: %v", err)
	})
	barPlacement := theme.BarPlacement{
		Position: effectivePosition,
		Height:   theme.BarHeight,
		Margin:   int32(*margin),
	}

	// The CLI socket is display-scoped. A duplicate bar on the same display
	// already exited 1 when AcquireInstance failed; recoverable listener setup
	// failures log once so the bar still runs without IPC.
	ipcDisplay := filepath.Base(os.Getenv("WAYLAND_DISPLAY"))
	var ipcCommands <-chan ipcRequest
	closeIPC := func() {}
	if ipcPath, err := wallpaperCommandPath(); err != nil {
		log.Printf("obar: ipc: %v", err)
	} else if commands, closer, err := listenIPC(ipcPath, ipcDisplay); err != nil {
		log.Printf("obar: ipc: %v", err)
	} else {
		ipcCommands, closeIPC = commands, closer
	}
	defer closeIPC()

	client, err := wl.Connect()
	if err != nil {
		stopSettingsWatch()
		log.Fatalf("obar: %v", err)
	}
	defer client.Close()

	// The OSD is one lazy overlay layer per output; nothing is created at
	// startup and the group owns no timer until it shows. facesFor is filled
	// in below, before the first output or capsule can be created.
	var facesFor func(scale int32) (*render.FaceSet, error)
	osdGroup := osd.NewGroup(func(output *wl.Output, info wl.OutputInfo, placement theme.OverlayPlacement, level osd.Level) (osd.Surface, error) {
		faces, err := facesFor(info.Scale)
		if err != nil {
			return nil, err
		}
		return osd.NewLayer(client, output, info, placement, level, faces)
	}, theme.OverlayPlacement{Bar: barPlacement, Position: osdOverlayPos})
	defer osdGroup.Close()

	// Resolve the effective layout before any optional backend starts. A
	// module disabled in config.toml must not create its client, open a bus
	// connection or run a startup probe.
	layoutModules := settings.DefaultModules()
	barLayout := bar.LayoutFromModules(layoutModules)
	if settingsErr == nil {
		layoutModules = loadedSettings.Modules
		barLayout = bar.LayoutFromModules(layoutModules)
	}
	demand := moduleDemand{enabled: bar.EnabledModules(barLayout)}

	workspaceSource := workspacesauto.Open(client)
	defer func() { _ = workspaceSource.Close() }()
	resumeUpdates := clock.WatchResume()
	var clockClient *clock.Clock
	var clockUpdates <-chan struct{}
	var batteryClient *battery.Client
	var batteryUpdates <-chan struct{}
	audioClient := audio.New()
	defer audioClient.Close()
	var brightnessClient *brightness.Client
	defer func() {
		if brightnessClient != nil {
			brightnessClient.Close()
		}
	}()
	var updateClient *lastupdate.Client
	var updatesUpdates <-chan struct{}
	lastAppliedSampling := systemSamplingFor(demand)
	systemClient := system.NewWithSampling(lastAppliedSampling)
	defer systemClient.Close()
	var networkClient *network.Client
	var networkUpdates <-chan struct{}
	var bluetoothClient *bluetooth.Client
	var bluetoothUpdates <-chan struct{}
	var mediaClient *mpris.Client
	var mediaUpdates <-chan struct{}
	var mediaReselections <-chan struct{}
	aiClient := aiusage.New()
	aiAvailable := false
	aiAvailabilityChecked := false
	ai := aiCard{unavailable: true}
	ensureAIAvailable := func() bool {
		if !aiAvailabilityChecked {
			aiAvailabilityChecked = true
			aiAvailable = aiClient.Available()
			ai.unavailable = !aiAvailable
			if !aiAvailable {
				log.Printf("obar: ai-usagebar unavailable; ai --")
			}
		}
		return aiAvailable
	}
	var aiLabel atomic.Pointer[aiLabelValue]
	aiLabel.Store(&aiLabelValue{LongPercent: -1})
	// GitHub is read-only and fully optional. gh is checked once for PATH and
	// once for an authenticated account only while the module is wanted; the
	// module stays hidden otherwise.
	ghClient := github.New()
	gh := githubCard{}
	ghEnabledFlag := *githubEnabled
	ghAvailable := false
	ghAvailabilityChecked := false
	ghAuthenticated := false
	ensureGitHubAvailable := func() bool {
		if !ghEnabledFlag {
			return false
		}
		if !ghAvailabilityChecked {
			ghAvailabilityChecked = true
			ghAvailable = ghClient.Available()
			if !ghAvailable {
				log.Printf("obar: github: gh unavailable; module hidden")
			}
		}
		return ghAvailable
	}
	type githubAuthResult struct {
		authenticated bool
		generation    uint64
	}
	githubAuthResults := make(chan githubAuthResult, 1)
	var ghLabel atomic.Pointer[githubLabelValue]
	ghLabel.Store(&githubLabelValue{})
	displayState := newModuleDisplayState(nil, nil)
	moduleDisplaySaves := newSaveSequencer(func(save moduleDisplaySave) error {
		return settings.SaveModuleDisplay(save.text, save.labels)
	}, func(err error) {
		log.Printf("obar: module display setting: %v", err)
	})
	layoutSaves := newSaveSequencer(settings.SaveModules, func(err error) {
		log.Printf("obar: layout setting: %v", err)
	})
	mediaPreferred := ""
	if settingsErr == nil {
		mediaPreferred = loadedSettings.MediaPlayer
		displayState = newModuleDisplayState(loadedSettings.TextModules, loadedSettings.LabelModules)
	}
	var trayClient *tray.Client
	var trayUpdates <-chan struct{}
	wallpaperDir := wallpaper.DefaultConfigDir()
	if settingsErr == nil && loadedSettings.WallpaperDir != "" {
		wallpaperDir = loadedSettings.WallpaperDir
	}
	wallpaperRoots := resolveWallpaperRoots(wallpaperDirFlags, wallpaperDir)
	// A missing directory may have been created since startup or reload.
	ensureWallpaperRoots := func() {
		if len(wallpaperRoots) == 0 {
			wallpaperRoots = resolveWallpaperRoots(wallpaperDirFlags, wallpaperDir)
		}
	}
	wallpaperCache := wallpaper.NewCache()
	wallpaperManager := wallpaper.NewManager()
	defer wallpaperManager.Close()
	wallpaperStatePath, statePathErr := wallpaper.StatePath()
	if statePathErr != nil {
		log.Printf("obar: wallpaper state: %v", statePathErr)
	}
	wallpaperAppliedTracker := newWallpaperApplyTracker(wallpaper.LoadState(wallpaperStatePath).Path)
	previewTool := wallpaper.NewPreviewTool()
	if previewTool == nil {
		log.Printf("obar: wallpaper: magick/convert unavailable; only sources up to 8 MP are previewed in-process")
	}
	warmCtx, warmCancel := context.WithCancel(context.Background())
	defer warmCancel()

	pointer, err := wl.NewPointer(client)
	if err != nil {
		log.Printf("obar: pointer input: %v", err)
	}
	keyboard, err := wl.NewKeyboard(client)
	if err != nil {
		log.Printf("obar: keyboard input: %v", err)
	}
	defer pointer.Close()
	defer keyboard.Close()

	bars := make(map[*wl.Output]*bar.Bar)
	var systemDisplay systemDisplayGate
	// resetSystemDisplayBaseline invalidates the cached repaint baseline after
	// display modes or active bar glyph availability change so a pending worker
	// update cannot be swallowed by comparing against a snapshot read after the
	// bar already painted.
	resetSystemDisplayBaseline := func() {
		systemDisplay.reset()
	}

	// Reconcile is filled in once every card and backend variable exists; the
	// open/close paths and the event loop all funnel through it.
	var reconcileDemand func()
	var requestAIUsage func(fromOpen bool)
	var requestGitHubNotifications func(fromOpen, manual bool)
	var requestGitHubProfile func(manual bool)
	// barHidden is the session-only `obar --bar hide` state; new bars inherit
	// it on hot-plug. interactionGate keeps one menu or bar request in flight.
	var barHidden bool
	interactionGate := &commandGate{}
	// The CLI falls back to the last bar the pointer entered when the workspace
	// backend reports no focused output; the dispatch goroutine writes it, the
	// main loop reads.
	var lastPointerOutput atomic.Value
	// focusedBar resolves the bar a CLI command acts on with the same rule as
	// `--wall` and the OSD: the workspace backend's focused output, then the
	// last bar the pointer entered, then the first connector.
	focusedBar := func() (*bar.Bar, string, bool) {
		names := make([]string, 0, len(bars))
		byName := make(map[string]*bar.Bar, len(bars))
		for _, b := range bars {
			name := b.Output().Snapshot().DisplayName
			if name == "" {
				continue
			}
			names = append(names, name)
			byName[name] = b
		}
		focused, _ := workspaceSource.FocusedOutput()
		lastEntered, _ := lastPointerOutput.Load().(string)
		name, ok := selectWallpaperOutput(names, focused, lastEntered)
		if !ok {
			return nil, "", false
		}
		return byName[name], name, true
	}
	// The tray mode is session-only and shared by every output: flip it once,
	// then let each bar repaint from the same value.
	applyTrayMode := func() {
		for _, b := range bars {
			b.SetTrayDrawer(trayDrawer)
		}
	}
	batteryMenus := make(map[*bar.Bar]*menu.Menu)
	memoryMenus := make(map[*bar.Bar]*menu.Menu)
	wifiMenus := make(map[*bar.Bar]*menu.Menu)
	bluetoothMenus := make(map[*bar.Bar]*menu.Menu)
	diskMenus := make(map[*bar.Bar]*menu.Menu)
	trayMenus := make(map[*bar.Bar]*menu.Menu)
	volumeMenus := make(map[*bar.Bar]*menu.Menu)
	mediaMenus := make(map[*bar.Bar]*menu.Menu)
	cpuMenus := make(map[*bar.Bar]*menu.Menu)
	calendarMenus := make(map[*bar.Bar]*menu.Menu)
	timerMenus := make(map[*bar.Bar]*menu.Menu)
	aiMenus := make(map[*bar.Bar]*menu.Menu)
	updateMenus := make(map[*bar.Bar]*menu.Menu)
	githubMenus := make(map[*bar.Bar]*menu.Menu)
	notifyHistoryMenus := make(map[*bar.Bar]*menu.Menu)
	layoutMenus := make(map[*bar.Bar]*menu.Menu)
	wallpaperMenus := make(map[*bar.Bar]*menu.Menu)
	var closingWallpapers closingWallpaperPickers
	var notifyHistoryMenu *menu.Menu

	// The toggle updates every output immediately and persists off the dispatch
	// path. A failed write keeps the in-memory state and logs once.
	toggleModuleDisplay := func(id string, isLabel bool) {
		var text, labels []string
		if isLabel {
			text, labels = displayState.toggleLabel(id)
		} else {
			text, labels = displayState.toggleText(id)
		}
		for _, b := range bars {
			b.SetModuleModes(text, labels)
			b.Invalidate()
		}
		resetSystemDisplayBaseline()
		moduleDisplaySaves.persist(moduleDisplaySave{text: text, labels: labels})
	}

	type pointerKind int
	const (
		pointerPress pointerKind = iota
		pointerMotion
		pointerRelease
		pointerCancel
	)
	type pointerEvent struct {
		kind    pointerKind
		bar     *bar.Bar
		x, y    int32
		pressID uint64
		button  uint32
		target  clickTarget
	}
	type profilesResult struct {
		generation uint64
		profiles   []string
		current    string
		err        error
	}
	// The pointer handler runs on the dispatch goroutine; it only posts events
	// here so a powerprofilesctl call, a wpctl call or a terminal spawn can
	// never block input. All menu and drag bookkeeping stays on the main
	// goroutine. One ordered queue keeps a motion, its press and its release in
	// order; motion is dropped when the queue is full, while a press or release
	// waits for the main loop, which never blocks on external work.
	pointerEvents := make(chan pointerEvent, 1024)
	dragHolds := make(chan uint64, 4)
	escapeCancels := make(chan struct{}, 1)
	barScrolls := make(chan barScroll, 8)
	osdHides := make(chan uint64, 1)
	osdVolumeReady := make(chan struct{}, 1)
	osdBrightnessStarts := make(chan struct{}, 1)
	setupStarts := make(chan struct{}, 1)
	brightnessUpdates := make(chan int, 8)
	profilesResults := make(chan profilesResult, 4)
	type profileSetResult struct {
		name     string
		previous string
		err      error
	}
	profileSet := make(chan profileSetResult, 4)
	type batteryThresholdResult struct {
		err error
	}
	batteryThresholdResults := make(chan batteryThresholdResult, 4)
	batteryActions := make(chan batteryAction, 8)
	batteryThresholdActions := make(chan batteryAction, 4)
	type wifiUpdate struct {
		generation uint64
		snapshot   network.WiFiSnapshot
	}
	wifiUpdates := make(chan wifiUpdate, 4)
	type wifiForget struct {
		network network.WiFiNetwork
	}
	wifiForgets := make(chan wifiForget, 4)
	wifiForgetResults := make(chan error, 4)
	type wifiActivation struct {
		network network.WiFiNetwork
		err     error
	}
	wifiActivations := make(chan wifiActivation, 4)
	type bluetoothResult struct {
		path     dbus.ObjectPath
		verb     string
		err      error
		manual   bool
		countsOp bool
	}
	bluetoothResults := make(chan bluetoothResult, 16)
	bluetoothSelects := make(chan menu.Item, 8)
	bluetoothForgetConfirms := make(chan dbus.ObjectPath, 4)
	bluetoothAgentRequests := make(chan bluetooth.Request, 4)
	type bluetoothAgentOpen struct {
		menu  *menu.Menu
		bar   *bar.Bar
		agent *bluetooth.Agent
		err   error
		epoch uint64
	}
	bluetoothAgentOpens := make(chan bluetoothAgentOpen, 4)
	bluetoothNotices := make(chan bluetooth.Notice, 4)
	bluetoothPending := make(map[dbus.ObjectPath]string)
	var bluetoothOpsInFlight int
	menuCloses := make(chan struct{}, 4)
	type diskProbeResult struct {
		epoch          uint64
		mounts         []system.DiskMount
		hasMounts      bool
		extraMounts    []system.DiskMount
		hasExtraMounts bool
		folders        []system.DiskFolder
		hasFolders     bool
		foldersScanned bool
		done           bool
	}
	// One disk probe is in flight at a time, so a burst of opens never starts
	// a second /proc/mounts read or folder walk. The mounts stage is sent
	// before the (slower) folder stage; the buffered reply never blocks the
	// worker, and the main loop drops replies from an older card generation.
	diskMountResults := make(chan diskProbeResult, 2)
	type memoryDetailResult struct {
		epoch  uint64
		detail system.MemoryDetail
		err    error
	}
	memoryDetailResults := make(chan memoryDetailResult, 4)
	type notifyCenterAction struct {
		id     string
		delete bool
	}
	notifyCenterActions := make(chan notifyCenterAction, 8)
	mediaCommands := make(chan mediaCommand, 4)
	mediaSeeks := make(chan int, 4)
	mediaPages := make(chan mediaPage, 4)
	mediaPlayerChoices := make(chan string, 4)
	type mediaPositionResult struct {
		generation uint64
		position   time.Duration
		ok         bool
	}
	mediaPositions := make(chan mediaPositionResult, 4)
	type mediaSeekResult struct {
		trackID string
		target  time.Duration
		err     error
	}
	mediaSeekResults := make(chan mediaSeekResult, 4)
	wallpaperScans := make(chan wallpaperScanResult, 8)
	wallpaperThumbs := make(chan wallpaperThumbResult)
	wallpaperApplies := make(chan wallpaperApplyResult, 4)
	wallpaperApplyIntents := make(chan wallpaperApplyIntent, 4)
	wallpaperCommandResults := make(chan wallpaperCommandResult, 4)
	wallpaperWarmStarts := make(chan struct{}, 1)
	wallpaperRestoreStarts := make(chan struct{}, 1)
	wallpaperWorker := newWallpaperPreviewWorker(func(ctx context.Context, need menu.WallpaperNeed) (*image.NRGBA, error) {
		return decodeWallpaperThumbnail(ctx, wallpaperCache, previewTool, need)
	}, wallpaperThumbs)
	type promptSubmit struct {
		menu     *menu.Menu
		token    uint64
		target   network.WiFiNetwork
		password string
	}
	type promptResult struct {
		menu  *menu.Menu
		token uint64
		err   error
	}
	promptSubmits := make(chan promptSubmit, 4)
	promptResults := make(chan promptResult, 4)
	type trayMenuOpen struct {
		generation uint64
		epoch      uint64
		bar        *bar.Bar
		target     tray.Target
		x, y       int32
		iconRight  int32
		session    *tray.MenuSession
	}
	trayMenuOpens := make(chan trayMenuOpen, 4)
	trayMenuUpdates := make(chan *tray.MenuSession, 4)
	type trayMenuChoice struct {
		epoch uint64
		back  bool
		id    int32
	}
	trayMenuChoices := make(chan trayMenuChoice, 8)
	// menuEpoch invalidates a tray menu read whose fallback would otherwise
	// cover a card the owner opened while that read was in flight.
	var menuEpoch atomic.Uint64

	drag := bar.NewDrag(func(seq uint64) {
		select {
		case dragHolds <- seq:
		default:
		}
	})
	doubleClick := bar.NewDoubleClick()

	// Native notifications own org.freedesktop.Notifications on the session
	// bus and draw one lazy overlay strip per output. The D-Bus goroutine only
	// mutates the model and posts one wakeup here; every surface and signal is
	// handled on the main loop below.
	notifyUpdates := make(chan struct{}, 1)
	notifyEvents := make(chan notify.Event, 64)
	postNotifyUpdate := func() {
		select {
		case notifyUpdates <- struct{}{}:
		default:
		}
	}
	postNotifyEvent := func(event notify.Event) {
		if event.Kind == notify.EventPress {
			notifyEvents <- event
			return
		}
		select {
		case notifyEvents <- event:
		default:
		}
	}
	notifyServer := notify.NewServer(version, postNotifyUpdate, notifyNamedIcon)
	defer notifyServer.Close()
	notifyManager := notifyServer.Manager()
	notifyGroup := notify.NewGroup(func(output *wl.Output, info wl.OutputInfo, placement theme.OverlayPlacement, state *notify.StripState) (notify.Surface, error) {
		return notify.NewStrip(client, pointer, postNotifyEvent, output, info, placement, state)
	}, theme.OverlayPlacement{Bar: barPlacement, Position: notifyOverlayPos})
	defer notifyGroup.Close()
	notifyGroup.SetHoverResetHandler(func() {
		notifyManager.SetHovered(0)
	})
	// refreshNotifyCenter rebuilds the open Notification Center in place. Any
	// model change funnels through syncAllNotifications, so the card, the strip
	// and the queued D-Bus signals never disagree.
	refreshNotifyCenter := func() {
		if notifyHistoryMenu == nil || !notifyHistoryMenu.IsOpen() {
			return
		}
		header, items := notifyCenterItems(notifyManager.CenterEntries(), notifyManager.DND(), time.Now())
		notifyHistoryMenu.SetItems(header, items)
	}
	syncAllNotifications := func() {
		syncNotifications(notifyManager, notifyServer, notifyGroup, bars)
		refreshNotifyCenter()
	}
	localNotify := localNotifier{add: notifyManager.Add, sync: syncAllNotifications}

	// repaintAllSurfaces redraws every bar, every card the session has created,
	// a visible OSD and any visible toast after the global surface opacity or
	// border radius changes. Cards that are opened later read the same atomics
	// at paint time.
	repaintAllSurfaces := func() {
		menus := opacityMenuList(batteryMenus, memoryMenus, wifiMenus, bluetoothMenus, diskMenus, trayMenus,
			volumeMenus, mediaMenus, cpuMenus, calendarMenus, timerMenus, aiMenus, updateMenus, githubMenus,
			notifyHistoryMenus, layoutMenus, wallpaperMenus)
		for _, b := range bars {
			if b != nil {
				b.Invalidate()
			}
		}
		for _, m := range menus {
			if m != nil {
				m.Invalidate()
			}
		}
		osdGroup.Repaint()
		notifyGroup.Repaint()
	}

	osdGroup.SetOnHide(func(sequence uint64) {
		postOSDHide(osdHides, sequence)
	})
	volumeTrigger := &osd.Trigger{}
	lastSinkPercent, lastSinkMuted, lastSinkOK := audioClient.Snapshot()
	volumeBurst := osd.NewBurst(theme.OSDCoalesceDelay)
	defer volumeBurst.Stop()

	var batteryMenu *menu.Menu
	var batteryMenuBar *bar.Bar
	var profilesCache []string
	var currentProfile string
	var profilesCachedAt time.Time
	const profileListTTL = 60 * time.Second
	var refreshInFlight bool
	var profileListGen uint64
	var profileListInFlightGen uint64
	var batteryThreshold battery.ChargeThreshold
	var batteryError string
	var batteryProfileBusy bool
	var batteryThresholdBusy bool
	var batteryThresholdQueued batteryThresholdQueue
	var powerProfileNotifyID uint32
	var wallpaperNotifyID uint32
	var audioOutputToastID uint32
	var audioInputToastID uint32

	var memoryMenu *menu.Menu
	var memoryMenuBar *bar.Bar
	// The card owns the only memory-detail read. The epoch invalidates a
	// result that lands after the card closed or another open replaced it.
	var memoryMenuEpoch uint64
	var memoryRefreshInFlight bool
	var memoryDetail system.MemoryDetail
	var memoryDetailOK bool

	var wifiMenu *menu.Menu
	var wifiMenuBar *bar.Bar
	var wifiSession *network.WiFiSession
	var wifiSnapshot network.WiFiSnapshot
	var wifiGeneration uint64

	var bluetoothMenu *menu.Menu
	var bluetoothMenuBar *bar.Bar
	var bluetoothAgent *bluetooth.Agent
	var bluetoothAgentDone chan struct{}
	var bluetoothSnapshot bluetooth.Snapshot
	var bluetoothError string
	var bluetoothShowUnnamed bool
	// bluetoothScanTimer is the one-shot bound on obar's own discovery session.
	// It exists only while that session is owned and the card is open; a
	// closed, switched-away or powered-off card holds none. bluetoothLastAutoScan
	// spaces automatic scans without any background timer, and bluetoothScanned
	// keeps the found rows listed after the bounded session stops.
	var bluetoothScanTimer *time.Timer
	var bluetoothScanTimerC <-chan time.Time
	var bluetoothLastAutoScan time.Time
	var bluetoothScanned bool

	var diskMenu *menu.Menu
	var diskMenuBar *bar.Bar
	// diskMounts and diskFolders are the last completed probe, kept so
	// reopening the card shows real numbers while a new read runs. The probe
	// values belong to the main goroutine; the worker only sends them over
	// diskMountResults. Folders change slowly, so they get a cache floor.
	var diskMounts []system.DiskMount
	var diskMountsLoaded bool
	var diskExtraMounts []system.DiskMount
	var diskFolders []system.DiskFolder
	var diskFoldersLoaded bool
	var diskFoldersCachedAt time.Time
	var diskCustomCache system.DiskFolderCache
	var diskMenuEpoch uint64
	var diskRefreshInFlight bool
	var diskRefreshQueued bool
	diskPaths := loadedSettings.DiskPaths

	var trayMenu *menu.Menu
	var trayMenuBar *bar.Bar
	var trayMenuTarget tray.Target
	var trayMenuSession *tray.MenuSession
	var trayMenuPath []int32
	var trayMenuLoading bool
	var trayOpenGeneration atomic.Uint64

	var volumeMenu *menu.Menu
	var volumeMenuBar *bar.Bar
	var volumePage volumePage
	volume := volumeCard{audio: audioClient}
	volumeChoices := make(chan volumeAction, 4)

	var mediaMenu *menu.Menu
	var mediaMenuBar *bar.Bar
	media := mediaCard{}
	var mediaTrack mpris.NowPlaying
	var mediaPositionState mediaPosition
	var mediaPositionGeneration uint64
	var mediaCurrentPage = mediaMainPage
	var mediaPendingMain bool
	var mediaReady bool
	var mediaPendingOpen bool
	var mediaPendingBar *bar.Bar
	var mediaPendingReply chan<- string
	var mediaPendingVerb string
	var mediaPendingDeadline time.Time
	replyPendingMedia := func(err error) {
		if mediaPendingReply == nil {
			return
		}
		msg := menuReply(mediaPendingVerb)
		if err != nil {
			msg = "error " + err.Error()
		}
		select {
		case mediaPendingReply <- msg:
		default:
		}
		mediaPendingReply, mediaPendingVerb, mediaPendingDeadline = nil, "", time.Time{}
	}
	var mediaReadyCancel chan struct{}
	mediaReadyUpdates := make(chan *mpris.Client, 1)
	var mediaSettingFailureOnce sync.Once
	mediaArt := newMediaArtState(artwork.NewLoader())
	mediaActionResults := make(chan error, 4)

	var cpuMenu *menu.Menu
	var cpuMenuBar *bar.Bar
	// cpuSample is the last successful process-table sample the open card
	// compares against. cpuRefreshInFlight keeps at most one worker reading
	// /proc, loadavg or hwmon at a time; cpuSampleEpoch invalidates a result
	// from an earlier open. Every field is touched only on the main goroutine.
	var cpuSample system.ProcCPUSample
	var cpuSampleValid bool
	var cpuSampling bool
	var cpuRefreshInFlight bool
	var cpuSampleEpoch uint64
	// cpuWarmupCancel closes when the CPU card goes away, so the one-shot
	// 200 ms warm-up sleep returns immediately instead of running a second
	// /proc scan for a closed card.
	var cpuWarmupCancel chan struct{}
	type cpuSampleResult struct {
		epoch       uint64
		load        [3]float64
		loadOK      bool
		tempC       int
		tempOK      bool
		cores       []int
		procs       []system.ProcCPU
		lastSample  system.ProcCPUSample
		sampleValid bool
		err         error
	}
	cpuSamples := make(chan cpuSampleResult, 1)
	var cpuSampleFailureOnce sync.Once

	var calendarMenu *menu.Menu
	var calendarMenuBar *bar.Bar

	// One countdown controller feeds the timer card and every output's bottom
	// progress line. A nil clock uses CLOCK_BOOTTIME so Linux suspend time
	// counts against the deadline.
	timerCtrl := timer.New(nil)
	var timerLine atomic.Pointer[bar.TimerLine]
	var timerMenu *menu.Menu
	var timerMenuBar *bar.Bar
	var timerMenuError string
	var timerMenuShown timer.Snapshot
	var timerMenuShownValid bool
	// timerHintActive mirrors the parse hint so the menu's onChange callback can
	// enqueue one clear when an edit follows an error, without reading the main
	// loop's string from the keyboard thread.
	var timerHintActive atomic.Bool
	var timerWake *time.Timer
	var timerWakeC <-chan time.Time
	type timerActionEvent struct {
		id         string
		input      string
		isInput    bool
		clearError bool
	}
	timerActions := make(chan timerActionEvent, 8)

	var aiMenu *menu.Menu
	var aiMenuBar *bar.Bar
	var aiUsageInFlight bool
	var aiRequestCancel context.CancelFunc
	var aiRequestGeneration uint64
	var aiLastSuccess time.Time
	var aiLastAttempt time.Time
	var aiPanelOrder []string
	var updateMenu *menu.Menu
	var updateMenuBar *bar.Bar

	var githubMenu *menu.Menu
	var githubMenuBar *bar.Bar
	var githubInFlight bool
	var githubLastSuccess time.Time
	var githubLastAttempt time.Time
	var githubProfileInFlight bool
	var githubProfileAttempt time.Time
	var githubProfileSuccess time.Time
	var githubTab = githubTabNotifications
	var githubMarkReadInFlight bool
	var githubLastManual time.Time
	var githubRateLimitedUntil time.Time
	var githubCtx context.Context
	var githubCancel context.CancelFunc
	var githubGeneration uint64
	var githubAuthInFlight bool
	var githubAuthChecked bool
	githubPollInterval := githubMinPollInterval
	githubToastURLs := make(map[uint32]string)
	var githubToastOrder []uint32

	var layoutMenu *menu.Menu

	var wallpaperMenu *menu.Menu
	var wallpaperMenuBar *bar.Bar
	var wallpaperGeneration uint64
	var wallpaperFiles []wallpaper.File
	var wallpaperScanCancel context.CancelFunc
	// wallpaperPickerOpen pauses the startup cache warm while a picker is up,
	// so the picker's own child never queues behind the backfill.
	wallpaperPickerOpen := wallpaper.NewPauseGate()
	var wallpaperScanFailureOnce sync.Once
	var wallpaperSkipOnce sync.Once
	var wallpaperApplyFailureOnce sync.Once
	var wallpaperThumbFailureOnce sync.Once
	wallpaperApplyGate := newWallpaperApplyGate()
	var notifyCommandBusy atomic.Bool
	type aiUsageResult struct {
		report     aiusage.Report
		err        error
		generation uint64
	}
	aiUsageResults := make(chan aiUsageResult, 4)
	aiRefreshes := make(chan struct{}, 1)

	type githubNotificationsResult struct {
		result     github.NotificationResult
		err        error
		manual     bool
		generation uint64
	}
	githubNotifications := make(chan githubNotificationsResult, 4)
	type githubProfileResult struct {
		snapshot   github.ActivitySnapshot
		err        error
		manual     bool
		generation uint64
	}
	githubProfiles := make(chan githubProfileResult, 4)
	type githubMarkReadResult struct {
		err        error
		generation uint64
	}
	githubMarkReads := make(chan githubMarkReadResult, 4)
	type githubThreadReadResult struct {
		threadID   string
		err        error
		generation uint64
	}
	githubThreadReads := make(chan githubThreadReadResult, 16)

	// applyBackendsToBars hands every existing output the current optional
	// client set. A nil client hides its module immediately; a newly started
	// one repaints from the same values the next frame.
	applyBackendsToBars := func() {
		backends := bar.Backends{
			Battery:   batteryClient,
			Updates:   updateClient,
			Network:   networkClient,
			Bluetooth: bluetoothClient,
			Media:     mediaClient,
			Tray:      trayClient,
		}
		for _, b := range bars {
			b.SetBackends(backends)
		}
	}

	lifecycle := moduleLifecycle{}

	startClock := func() {
		if clockClient != nil {
			return
		}
		clockClient = clock.New()
		clockUpdates = clockClient.Updates()
		lifecycle.setRunning(bar.ModuleClock, true)
	}
	stopClock := func() {
		if clockClient == nil {
			return
		}
		c := clockClient
		clockClient, clockUpdates = nil, nil
		lifecycle.setRunning(bar.ModuleClock, false)
		c.Close()
	}
	startBattery := func() {
		if batteryClient != nil {
			return
		}
		batteryClient = battery.New()
		batteryUpdates = batteryClient.Updates()
		lifecycle.setRunning(bar.ModuleBattery, true)
		applyBackendsToBars()
	}
	stopBattery := func() {
		if batteryClient == nil {
			return
		}
		c := batteryClient
		batteryClient, batteryUpdates = nil, nil
		lifecycle.setRunning(bar.ModuleBattery, false)
		applyBackendsToBars()
		c.Close()
	}
	startUpdates := func() {
		if updateClient != nil {
			return
		}
		updateClient = lastupdate.New()
		updatesUpdates = updateClient.Updates()
		lifecycle.setRunning(bar.ModuleUpdates, true)
		applyBackendsToBars()
	}
	stopUpdates := func() {
		if updateClient == nil {
			return
		}
		c := updateClient
		updateClient, updatesUpdates = nil, nil
		lifecycle.setRunning(bar.ModuleUpdates, false)
		applyBackendsToBars()
		c.Close()
	}
	startNetwork := func() {
		if networkClient != nil {
			return
		}
		networkClient = network.New()
		networkUpdates = networkClient.Updates()
		lifecycle.setRunning(bar.ModuleWiFi, true)
		applyBackendsToBars()
	}
	stopNetwork := func() {
		if networkClient == nil {
			return
		}
		c := networkClient
		networkClient, networkUpdates = nil, nil
		lifecycle.setRunning(bar.ModuleWiFi, false)
		applyBackendsToBars()
		c.Close()
	}
	startBluetooth := func() {
		if bluetoothClient != nil {
			return
		}
		bluetoothClient = bluetooth.New()
		bluetoothUpdates = bluetoothClient.Updates()
		lifecycle.setRunning(bar.ModuleBluetooth, true)
		applyBackendsToBars()
	}
	stopBluetooth := func() {
		if bluetoothClient == nil {
			return
		}
		c := bluetoothClient
		bluetoothClient, bluetoothUpdates = nil, nil
		lifecycle.setRunning(bar.ModuleBluetooth, false)
		applyBackendsToBars()
		c.Close()
	}
	startMedia := func() {
		if mediaClient != nil {
			return
		}
		client := mpris.New()
		mediaClient = client
		media.media = client
		mediaReady = false
		if mediaPreferred != "" {
			client.Select(mediaPreferred)
		}
		mediaUpdates = client.Updates()
		mediaReselections = client.Reselections()
		cancel := make(chan struct{})
		mediaReadyCancel = cancel
		lifecycle.setRunning(bar.ModuleMedia, true)
		applyBackendsToBars()
		go func() {
			select {
			case <-client.Ready():
				select {
				case mediaReadyUpdates <- client:
				case <-cancel:
				}
			case <-cancel:
			}
		}()
	}
	stopMedia := func() {
		if mediaReadyCancel != nil {
			close(mediaReadyCancel)
			mediaReadyCancel = nil
		}
		replyPendingMedia(errors.New("cancelled"))
		if mediaClient == nil {
			mediaPendingOpen, mediaPendingBar = false, nil
			return
		}
		c := mediaClient
		mediaClient, mediaUpdates, mediaReselections = nil, nil, nil
		media.media = nil
		mediaReady = false
		mediaPendingOpen, mediaPendingBar = false, nil
		lifecycle.setRunning(bar.ModuleMedia, false)
		applyBackendsToBars()
		c.Close()
	}
	startTray := func() {
		if trayClient != nil {
			return
		}
		client := tray.New(*trayShowPassive)
		trayClient = client
		trayUpdates = client.Updates()
		lifecycle.setRunning(bar.ModuleTray, true)
		applyBackendsToBars()
	}
	stopTray := func() {
		if trayClient == nil {
			return
		}
		client := trayClient
		trayClient, trayUpdates = nil, nil
		trayOpenGeneration.Add(1)
		lifecycle.setRunning(bar.ModuleTray, false)
		applyBackendsToBars()
		client.Close()
	}
	// startGitHub creates one shared request context and runs the lazy auth
	// check. Periodic reads use the same context, so disabling the module
	// cancels every subprocess instead of letting one land on a hidden bar.
	startGitHub := func() {
		if !ensureGitHubAvailable() {
			return
		}
		if githubCtx == nil {
			githubCtx, githubCancel = context.WithCancel(context.Background())
			githubGeneration++
		}
		if ghAuthenticated {
			requestGitHubNotifications(true, false)
			requestGitHubProfile(false)
			return
		}
		if githubAuthChecked || githubAuthInFlight {
			return
		}
		githubAuthInFlight = true
		generation := githubGeneration
		ctx := githubCtx
		go func() {
			githubAuthResults <- githubAuthResult{
				authenticated: ghClient.Authenticated(ctx),
				generation:    generation,
			}
		}()
	}
	stopGitHub := func() {
		if githubCancel != nil {
			githubCancel()
			githubCancel = nil
			githubCtx = nil
			githubGeneration++
		}
		githubAuthInFlight = false
		githubInFlight = false
		githubProfileInFlight = false
		githubMarkReadInFlight = false
	}
	var githubActive, aiActive bool
	cancelAIRequest := func() {
		if aiRequestCancel != nil {
			aiRequestCancel()
			aiRequestCancel = nil
		}
		aiRequestGeneration++
		aiUsageInFlight = false
	}

	menuOpen := func(m *menu.Menu) bool { return m != nil && m.IsOpen() }
	cardDemand := func() moduleSet {
		var cards moduleSet
		cards[bar.ModuleClock] = menuOpen(calendarMenu)
		cards[bar.ModuleBattery] = menuOpen(batteryMenu)
		cards[bar.ModuleMemory] = menuOpen(memoryMenu)
		cards[bar.ModuleDisk] = menuOpen(diskMenu)
		cards[bar.ModuleCPU] = menuOpen(cpuMenu)
		cards[bar.ModuleAI] = menuOpen(aiMenu)
		cards[bar.ModuleUpdates] = menuOpen(updateMenu)
		cards[bar.ModuleGitHub] = menuOpen(githubMenu)
		cards[bar.ModuleWiFi] = menuOpen(wifiMenu)
		cards[bar.ModuleBluetooth] = menuOpen(bluetoothMenu) || bluetoothOpsInFlight > 0
		cards[bar.ModuleMedia] = menuOpen(mediaMenu) || mediaPendingOpen
		cards[bar.ModuleTray] = menuOpen(trayMenu)
		return cards
	}

	optionalBackends := [...]struct {
		id          bar.ModuleID
		start, stop func()
	}{
		{bar.ModuleClock, startClock, stopClock},
		{bar.ModuleUpdates, startUpdates, stopUpdates},
		{bar.ModuleBattery, startBattery, stopBattery},
		{bar.ModuleWiFi, startNetwork, stopNetwork},
		{bar.ModuleBluetooth, startBluetooth, stopBluetooth},
		{bar.ModuleMedia, startMedia, stopMedia},
		{bar.ModuleTray, startTray, stopTray},
	}
	reconcileDemand = func() {
		demand.cards = cardDemand()

		if demand.wants(bar.ModuleAI) {
			ensureAIAvailable()
		}
		if demand.wants(bar.ModuleGitHub) {
			ensureGitHubAvailable()
		}

		var desired moduleSet
		for _, backend := range optionalBackends {
			desired[backend.id] = demand.wants(backend.id)
		}
		start, stop := lifecycle.plan(desired)
		for _, backend := range optionalBackends {
			if stop[backend.id] {
				backend.stop()
			}
		}
		for _, backend := range optionalBackends {
			if start[backend.id] {
				backend.start()
			}
		}

		if demand.wants(bar.ModuleAI) {
			if !aiActive {
				aiActive = true
				if requestAIUsage != nil {
					requestAIUsage(false)
				}
			}
		} else if aiActive {
			aiActive = false
			cancelAIRequest()
		}
		if demand.wants(bar.ModuleGitHub) {
			if !githubActive {
				githubActive = true
				startGitHub()
			}
		} else if githubActive {
			githubActive = false
			stopGitHub()
		}
	}
	defer func() {
		for _, backend := range optionalBackends {
			backend.stop()
		}
		stopGitHub()
	}()

	stopWiFiSession := func() {
		wifiGeneration++
		if wifiSession != nil {
			wifiSession.Close()
			wifiSession = nil
		}
	}
	// Individual closes update demand immediately. A batch waits until all
	// card resources and pending opens have been cleared.
	closingMenus := false
	reconcileAfterClose := func() {
		if !closingMenus {
			reconcileDemand()
		}
	}
	closeBatteryMenu := func() {
		m := batteryMenu
		batteryMenu, batteryMenuBar = nil, nil
		batteryError = ""
		batteryThresholdQueued = batteryThresholdQueue{}
		if m != nil {
			m.Close()
		}
		reconcileAfterClose()
	}
	closeMemoryMenu := func() {
		m := memoryMenu
		memoryMenu, memoryMenuBar = nil, nil
		// Any read in flight belongs to the card that just closed.
		memoryMenuEpoch++
		if m != nil {
			m.Close()
		}
		reconcileAfterClose()
	}
	closeWiFiMenu := func() {
		m := wifiMenu
		wifiMenu, wifiMenuBar = nil, nil
		if m != nil {
			m.Close()
		}
		stopWiFiSession()
		reconcileAfterClose()
	}
	closeDiskMenu := func() {
		m := diskMenu
		diskMenu, diskMenuBar = nil, nil
		// A probe still running belongs to the card that just closed; its
		// reply must not repaint a newer one.
		diskMenuEpoch++
		diskRefreshQueued = false
		if m != nil {
			m.Close()
		}
		reconcileAfterClose()
	}
	closeTrayMenu := func() {
		card, session := trayMenu, trayMenuSession
		bar := trayMenuBar
		trayMenu, trayMenuBar, trayMenuSession, trayMenuPath = nil, nil, nil, nil
		trayMenuTarget = tray.Target{}
		trayMenuLoading = false
		trayOpenGeneration.Add(1)
		if card != nil {
			card.Close()
		}
		if session != nil {
			session.Close()
		}
		if bar != nil {
			bar.SetTrayHoldOpen(false)
		}
		reconcileAfterClose()
	}
	closeVolumeMenu := func() {
		m := volumeMenu
		volumeMenu, volumeMenuBar = nil, nil
		volumePage = volumeMainPage
		audioClient.WatchCard(false)
		if m != nil {
			m.Close()
		}
	}
	closeMediaMenu := func() {
		m := mediaMenu
		mediaMenu, mediaMenuBar = nil, nil
		// A position read still in flight belongs to the closed card.
		mediaPositionGeneration++
		mediaPositionState = mediaPosition{}
		mediaTrack = mpris.NowPlaying{}
		mediaCurrentPage, mediaPendingMain = mediaMainPage, false
		mediaArt.Release()
		if m != nil {
			m.Close()
		}
		reconcileAfterClose()
	}
	// resetCPUSample invalidates a warmup sample in flight and drops the
	// baseline, so a closed card leaves no process-table state behind.
	resetCPUSample := func() {
		if cpuWarmupCancel != nil {
			close(cpuWarmupCancel)
			cpuWarmupCancel = nil
		}
		cpuSampleEpoch++
		cpuSample = system.ProcCPUSample{}
		cpuSampleValid = false
		cpuSampling = false
		cpuRefreshInFlight = false
	}
	closeCPUMenu := func() {
		m := cpuMenu
		cpuMenu, cpuMenuBar = nil, nil
		resetCPUSample()
		if m != nil {
			m.Close()
		}
		reconcileAfterClose()
	}
	closeCalendarMenu := func() {
		m := calendarMenu
		calendarMenu, calendarMenuBar = nil, nil
		if m != nil {
			m.Close()
		}
		reconcileAfterClose()
	}
	closeTimerMenu := func() {
		m := timerMenu
		timerMenu, timerMenuBar = nil, nil
		timerMenuError = ""
		timerMenuShownValid = false
		timerHintActive.Store(false)
		if m != nil {
			m.Close()
		}
	}
	closeAIMenu := func() {
		m := aiMenu
		aiMenu, aiMenuBar = nil, nil
		if m != nil {
			m.Close()
		}
		reconcileAfterClose()
	}
	closeUpdateMenu := func() {
		m := updateMenu
		updateMenu, updateMenuBar = nil, nil
		if m != nil {
			m.Close()
		}
		reconcileAfterClose()
	}
	closeGitHubMenu := func() {
		m := githubMenu
		githubMenu, githubMenuBar = nil, nil
		if m != nil {
			m.Close()
		}
		reconcileAfterClose()
	}
	closeNotifyHistoryMenu := func() {
		m := notifyHistoryMenu
		notifyHistoryMenu = nil
		if m != nil {
			m.Close()
		}
	}
	closeLayoutMenu := func() {
		m := layoutMenu
		layoutMenu = nil
		if m != nil {
			m.Close()
		}
	}
	// closeLayoutMenuOn closes the editor open on one output. It is the toggle's
	// close half: the same call cancels a held drag through Menu.Close.
	closeLayoutMenuOn := func(b *bar.Bar) {
		m := layoutMenus[b]
		if m == nil || !m.IsOpen() {
			return
		}
		m.Close()
		if layoutMenu == m {
			layoutMenu = nil
		}
	}
	// forward-declared so the picker opener and the shared close path can refer
	// to each other without moving either above the menu maps.
	var closeMenus func()
	closeWallpaperMenu := func() {
		m := wallpaperMenu
		bar := wallpaperMenuBar
		wallpaperMenu, wallpaperMenuBar = nil, nil
		drainWallpaperApplyIntents(wallpaperApplyIntents)
		wallpaperPickerOpen.SetPaused(false)
		wallpaperGeneration++
		wallpaperWorker.setGeneration(wallpaperGeneration)
		if wallpaperScanCancel != nil {
			wallpaperScanCancel()
			wallpaperScanCancel = nil
		}
		wallpaperFiles = nil
		wallpaperCache.ClearMemory()
		if bar != nil {
			delete(wallpaperMenus, bar)
		}
		if m != nil {
			if bar != nil {
				closingWallpapers.add(bar, m)
			}
			// The picker is not reused. Close runs the slide-out and its
			// settled hook destroys the surfaces afterwards, so the card is
			// never cut off mid-transition.
			m.Close()
		}
	}
	// openWallpaperMenu opens one picker on the clicked output, resolves the
	// scan lazily and keeps the bar up when the directory or a preview fails.
	openWallpaperMenu := func(b *bar.Bar) {
		if bars[b.Output()] != b {
			return
		}
		closeMenus()
		wallpaperGeneration++
		generation := wallpaperGeneration
		wallpaperWorker.setGeneration(generation)
		wallpaperFiles = nil
		m := wallpaperMenus[b]
		if m == nil {
			m = menu.New(client, b.Output(), b.Scale(), b.Placement(), b.Faces(), pointer, keyboard, nil,
				func() {
					select {
					case menuCloses <- struct{}{}:
					default:
					}
				})
			m.SetMaxHeight(theme.MenuMaxCardHeight)
			m.SetCloseSettled(closingWallpapers.onSettled(b, m))
			wallpaperMenus[b] = m
		}
		onApply := func(path string) {
			// The picker callback runs on the Wayland dispatch goroutine; hand
			// the intent to the main loop without ever stalling dispatch.
			select {
			case wallpaperApplyIntents <- wallpaperApplyIntent{generation: generation, picker: m, path: path}:
			default:
			}
		}
		onVisible := func(need menu.WallpaperNeed) {
			wallpaperWorker.request(generation, need)
		}
		ensureWallpaperRoots()
		rememberedPath := wallpaperAppliedTracker.path
		if statePath := wallpaperStatePath; statePath != "" {
			rememberedPath = wallpaperAppliedTracker.resolvedOpenPath(wallpaper.LoadState(statePath).Path)
		}
		if len(wallpaperRoots) == 0 {
			err := m.OpenWallpaperPicker(nil, "wallpaper directory missing", false, randomWallpaperIndex, onApply, onVisible, rememberedPath)
			if err != nil {
				log.Printf("obar: wallpaper picker: %v", err)
				m.Close()
				return
			}
			wallpaperScanFailureOnce.Do(func() {
				log.Printf("obar: wallpaper: no directory in the scan list")
			})
			wallpaperMenu, wallpaperMenuBar = m, b
			wallpaperPickerOpen.SetPaused(true)
			return
		}
		err := m.OpenWallpaperPicker(nil, "no wallpapers found", true, randomWallpaperIndex, onApply, onVisible, rememberedPath)
		if err != nil {
			log.Printf("obar: wallpaper picker: %v", err)
			m.Close()
			return
		}
		wallpaperMenu, wallpaperMenuBar = m, b
		wallpaperPickerOpen.SetPaused(true)
		ctx, cancel := context.WithCancel(context.Background())
		wallpaperScanCancel = cancel
		go deliverWallpaperScan(ctx, wallpaperRoots, generation, wallpaperScans)
	}
	// stopBluetoothAgent unregisters the card-scoped agent and stops the two
	// forwarding goroutines. A nil agent or channel is a no-op.
	stopBluetoothAgent := func() {
		if bluetoothAgent != nil {
			bluetoothAgent.Close()
			bluetoothAgent = nil
		}
		if bluetoothAgentDone != nil {
			close(bluetoothAgentDone)
			bluetoothAgentDone = nil
		}
	}
	// startBluetoothAgentForwarders moves the agent's requests and notices onto
	// the main select, so no D-Bus work runs in the pointer callback.
	startBluetoothAgentForwarders := func(agent *bluetooth.Agent) {
		done := make(chan struct{})
		bluetoothAgentDone = done
		go func() {
			for {
				select {
				case request := <-agent.Requests():
					select {
					case bluetoothAgentRequests <- request:
					case <-done:
						return
					}
				case <-done:
					return
				}
			}
		}()
		go func() {
			for {
				select {
				case notice := <-agent.Notices():
					select {
					case bluetoothNotices <- notice:
					case <-done:
						return
					}
				case <-done:
					return
				}
			}
		}()
	}
	var bluetoothScanOps bluetoothScanQueue
	// stopBluetoothScan releases an obar-owned scan through the FIFO queue so a
	// rapid open/close can never execute StopDiscovery before StartDiscovery.
	// Failures route back to the main loop so manual stops show inline errors
	// and still-owned sessions re-arm the 15 s bound instead of leaking.
	stopBluetoothScan := func(manual bool) {
		bt := bluetoothClient
		if bt == nil {
			return
		}
		bluetoothScanOps.enqueue(func(_ uint64, _ func() uint64) {
			err := bt.StopDiscovery()
			if errors.Is(err, bluetooth.ErrUnavailable) {
				err = nil
			}
			select {
			case bluetoothResults <- bluetoothResult{verb: "scan-stop", err: err, manual: manual}:
			default:
			}
		})
	}
	// stopBluetoothScanTimer drops the one-shot 15 s bound without touching the
	// session. Every close, menu switch, output removal and manual stop calls it
	// so no timer survives an idle or closed card.
	stopBluetoothScanTimer := func() {
		if bluetoothScanTimer != nil {
			bluetoothScanTimer.Stop()
			bluetoothScanTimer = nil
		}
		bluetoothScanTimerC = nil
	}
	// stopBluetoothDiscovery cancels the bound and releases obar's session.
	stopBluetoothDiscovery := func(manual bool) {
		stopBluetoothScanTimer()
		stopBluetoothScan(manual)
	}
	// syncBluetoothScanTimer owns the session's bound: a live owned session on
	// an open card arms one 15 s timer, and every other state holds none.
	syncBluetoothScanTimer := func() {
		if bluetoothSnapshot.ScanOwned && bluetoothMenu != nil && bluetoothMenu.IsOpen() {
			if bluetoothScanTimer == nil {
				bluetoothScanTimer = time.NewTimer(bluetoothDiscoveryTimeout)
				bluetoothScanTimerC = bluetoothScanTimer.C
			}
			return
		}
		stopBluetoothScanTimer()
	}
	// startBluetoothDiscovery opens one bounded, obar-owned session through the
	// FIFO queue. If a newer stop was queued before this op runs, the stale
	// start is skipped without touching BlueZ.
	startBluetoothDiscovery := func(manual bool) {
		stopBluetoothScanTimer()
		bt := bluetoothClient
		if bt == nil {
			return
		}
		bluetoothScanOps.enqueue(func(gen uint64, latestGen func() uint64) {
			if latestGen() != gen {
				return
			}
			err := bt.StartDiscovery()
			select {
			case bluetoothResults <- bluetoothResult{verb: "scan", err: err, manual: manual}:
			default:
			}
		})
	}
	// maybeAutoStartBluetoothDiscovery is the automatic scan gate. It runs when
	// the card opens and when the radio's powered confirmation arrives, and does
	// nothing while audio plays, another client scans, the radio is off, or the
	// 30 s cooldown is still running.
	maybeAutoStartBluetoothDiscovery := func() {
		if bluetoothMenu == nil || !bluetoothMenu.IsOpen() {
			return
		}
		now := time.Now()
		if !bluetoothAutoScanAllowed(bluetoothSnapshot, bluetoothLastAutoScan, now) {
			return
		}
		bluetoothLastAutoScan = now
		bluetoothScanned = true
		startBluetoothDiscovery(false)
	}
	// cancelBluetoothPairings aborts the pairings still waiting for an agent
	// reply. Only the pairing entries count; a radio, scan, connect or forget
	// action owns its own outcome.
	cancelBluetoothPairings := func() {
		bt := bluetoothClient
		if bt == nil {
			return
		}
		var pairing []dbus.ObjectPath
		for path, busyText := range bluetoothPending {
			if busyText == "pairing…" {
				pairing = append(pairing, path)
			}
		}
		if len(pairing) == 0 {
			return
		}
		go func() {
			for _, path := range pairing {
				bt.CancelPairing(path)
			}
		}()
	}
	closeBluetoothMenu := func() {
		m := bluetoothMenu
		bluetoothMenu, bluetoothMenuBar = nil, nil
		bluetoothError = ""
		cancelBluetoothPairings()
		bluetoothPending = make(map[dbus.ObjectPath]string)
		bluetoothShowUnnamed = false
		bluetoothScanned = false
		stopBluetoothAgent()
		stopBluetoothDiscovery(false)
		if m != nil {
			m.Close()
		}
		reconcileAfterClose()
	}
	closeMenuBatch := func(all bool) {
		closingMenus = true
		for _, entry := range [...]struct {
			current *menu.Menu
			close   func()
		}{
			{batteryMenu, closeBatteryMenu},
			{memoryMenu, closeMemoryMenu},
			{wifiMenu, closeWiFiMenu},
			{bluetoothMenu, closeBluetoothMenu},
			{diskMenu, closeDiskMenu},
			{trayMenu, closeTrayMenu},
			{volumeMenu, closeVolumeMenu},
			{mediaMenu, closeMediaMenu},
			{cpuMenu, closeCPUMenu},
			{calendarMenu, closeCalendarMenu},
			{timerMenu, closeTimerMenu},
			{aiMenu, closeAIMenu},
			{updateMenu, closeUpdateMenu},
			{githubMenu, closeGitHubMenu},
			{notifyHistoryMenu, closeNotifyHistoryMenu},
			{layoutMenu, closeLayoutMenu},
			{wallpaperMenu, closeWallpaperMenu},
		} {
			if all || (entry.current != nil && !entry.current.IsOpen()) {
				entry.close()
			}
		}
		closingMenus = false
	}
	closeMenus = func() {
		menuEpoch.Add(1)
		closeMenuBatch(true)
		if mediaPendingOpen {
			mediaPendingOpen, mediaPendingBar = false, nil
			replyPendingMedia(errors.New("cancelled"))
		}
		reconcileDemand()
	}
	// syncTimerPresentation is assigned once the timer closures exist below;
	// a layout change that adds or removes the clock updates the line and wake
	// cadence without restarting the timer controller.
	var syncTimerPresentation func()
	// applyLayoutModules gives every output the same new order and refreshes
	// the open editor rows. The caller writes the file once, off the dispatch.
	applyLayoutModules := func(modules []settings.Module, entries []menu.LayoutEntry) {
		clockEnabled := demand.enabled[bar.ModuleClock]
		layoutModules = modules
		barLayout = bar.LayoutFromModules(modules)
		demand.enabled = bar.EnabledModules(barLayout)
		resetSystemDisplayBaseline()
		targets := make([]layoutTarget, 0, len(bars))
		for _, b := range bars {
			targets = append(targets, b)
		}
		applyLayoutToTargets(barLayout, targets)
		if layoutMenu != nil && layoutMenu.IsOpen() {
			layoutMenu.SetLayoutEntries(entries)
		}
		reconcileDemand()
		if syncTimerPresentation != nil && clockEnabled != demand.enabled[bar.ModuleClock] {
			syncTimerPresentation()
		}
	}
	settleLayoutNow := func(entries []menu.LayoutEntry) {
		modules, changed := settleLayoutEntries(entries, layoutModules,
			func(modules []settings.Module) { applyLayoutModules(modules, entries) },
			func(modules []settings.Module) { layoutSaves.persist(modules) })
		if changed {
			layoutModules = modules
		} else if layoutMenu != nil && layoutMenu.IsOpen() {
			// A settled order identical to the current one writes nothing but
			// still refreshes the open rows, so a coalesced pending change
			// cannot leave the panel showing an older state.
			layoutMenu.SetLayoutEntries(entries)
		}
	}
	// The editor runs on the pointer dispatch; the settled change crosses to
	// the main loop like every other card action so only the main goroutine
	// touches the shared layout and bar set. The input path never blocks: one
	// pending change is replaced by the newer settled order, and the main loop
	// always applies and writes the last one.
	layoutChanges := make(chan layoutChange, 1)
	settleLayout := func(entries []menu.LayoutEntry) {
		sendLatestLayout(layoutChanges, layoutChange{entries: entries})
	}
	openLayoutMenu := func(b *bar.Bar) {
		if bars[b.Output()] != b {
			return
		}
		closeMenus()
		m := layoutMenus[b]
		if m == nil {
			m = menu.New(client, b.Output(), b.Scale(), b.Placement(), b.Faces(), pointer, keyboard, nil,
				func() {
					select {
					case menuCloses <- struct{}{}:
					default:
					}
				})
			m.SetWidth(theme.LayoutMenuWidth)
			m.SetMaxHeight(theme.LayoutMenuMaxHeight)
			m.SetBarInset(theme.MenuBarSideInset)
			layoutMenus[b] = m
		}
		entries := layoutEntriesFromModules(layoutModules)
		if err := m.OpenLayoutPanel(entries, settleLayout); err != nil {
			log.Printf("obar: layout editor: %v", err)
			m.Close()
			return
		}
		layoutMenu = m
	}
	startWiFiSession := func() {
		stopWiFiSession()
		session := network.OpenWiFi()
		wifiSession = session
		wifiSnapshot = network.WiFiSnapshot{}
		generation := wifiGeneration
		// Forwarding from a goroutine keeps a slow bus read off the Wayland
		// dispatch and out of the main select.
		go func() {
			for {
				select {
				case snapshot := <-session.Updates():
					select {
					case wifiUpdates <- wifiUpdate{generation: generation, snapshot: snapshot}:
					case <-session.Finished():
						return
					}
				case <-session.Finished():
					return
				}
			}
		}()
	}
	handleWiFiSelect := func(item menu.Item) {
		if item.ID == wifiRefreshID {
			if wifiSession != nil {
				wifiSession.Refresh()
			}
			return
		}
		if item.ID == network.WiFiDisconnectID {
			go func() {
				if err := network.DisconnectWiFi(); err != nil {
					log.Printf("obar: wifi disconnect: %v", err)
				}
			}()
			return
		}
		if item.ID == network.WiFiForgetID {
			for _, candidate := range wifiSnapshot.Networks {
				if !candidate.Active || candidate.SavedPath == "" {
					continue
				}
				target := candidate
				if wifiMenu != nil {
					wifiMenu.ShowConfirm("forget this network?", "forget", func() {
						select {
						case wifiForgets <- wifiForget{network: target}:
						default:
						}
					})
				}
				return
			}
			return
		}
		if item.ID == network.WiFiToggleID {
			enabled := !wifiSnapshot.Enabled
			go func() {
				if err := network.SetWiFiEnabled(enabled); err != nil {
					log.Printf("obar: wifi radio: %v", err)
				}
			}()
			return
		}
		for _, candidate := range wifiSnapshot.Networks {
			if string(candidate.APPath) != item.ID {
				continue
			}
			if candidate.Active {
				return
			}
			if !candidate.CanActivate() {
				if m := wifiMenu; m != nil {
					target := candidate
					m.ShowPrompt(string(target.APPath), target.SSID, func(password string) {
						select {
						case promptSubmits <- promptSubmit{menu: m, token: m.PromptToken(), target: target, password: password}:
						default:
						}
					})
				}
				return
			}
			target := candidate
			go func() {
				select {
				case wifiActivations <- wifiActivation{network: target, err: network.ActivateWiFi(target)}:
				default:
				}
			}()
			return
		}
	}
	openWiFiMenu := func(b *bar.Bar) {
		if bars[b.Output()] != b {
			return
		}
		defer reconcileDemand()
		closeMenus()
		menuEpoch.Add(1)
		m := wifiMenus[b]
		if m == nil {
			m = menu.New(client, b.Output(), b.Scale(), b.Placement(), b.Faces(), pointer, keyboard,
				handleWiFiSelect,
				func() {
					// The card closed itself (outside click, Escape, row
					// choice); tear the scan subscription down on the main
					// loop so no D-Bus work runs in the pointer callback.
					select {
					case menuCloses <- struct{}{}:
					default:
					}
				})
			m.SetWidth(theme.WifiMenuWidth)
			m.SetMaxHeight(theme.WifiMenuMaxHeight)
			m.SetBarInset(theme.MenuBarSideInset)
			m.SetBoxFill(theme.MenuBoxFill)
			wifiMenus[b] = m
		}
		header, items := wifiMenuItems(wifiSnapshot)
		m.SetAnchor(moduleCardAnchor(b, bar.ModuleWiFi))
		if err := m.Open(header, items); err != nil {
			log.Printf("obar: wifi menu: %v", err)
			m.Close()
			return
		}
		wifiMenu, wifiMenuBar = m, b
		if wifiSession == nil {
			startWiFiSession()
		}
	}
	handleWiFiClick := func(b *bar.Bar) {
		if wifiMenu != nil && wifiMenuBar == b && wifiMenu.IsOpen() {
			closeWiFiMenu()
			return
		}
		closeMenus()
		openWiFiMenu(b)
	}
	refreshBluetoothMenu := func() {
		if bluetoothMenu == nil || !bluetoothMenu.IsOpen() {
			return
		}
		header, items := bluetoothMenuItems(bluetoothSnapshot, bluetoothPending, bluetoothError, bluetoothShowUnnamed, bluetoothScanned)
		bluetoothMenu.SetItems(header, items)
	}
	runBluetoothAction := func(path dbus.ObjectPath, busyText, verb string, action func() error) {
		bluetoothPending[path] = busyText
		bluetoothOpsInFlight++
		bluetoothError = ""
		refreshBluetoothMenu()
		reconcileDemand()
		go func() {
			err := action()
			bluetoothResults <- bluetoothResult{path: path, verb: verb, err: err, countsOp: true}
		}()
	}
	handleBluetoothSelect := func(item menu.Item) {
		bt := bluetoothClient
		if bt == nil {
			return
		}
		switch {
		case item.ID == bluetoothToggleID:
			powered := !bluetoothSnapshot.Powered
			runBluetoothAction(bt.AdapterPath(), "switching…", "radio", func() error {
				return bt.SetPowered(powered)
			})
		case item.ID == bluetoothRefreshID:
			// Refresh discovery from the header button. The spinner already
			// reports the scan, and another client's scan is left alone.
			switch bluetoothManualScan(bluetoothSnapshot) {
			case bluetoothScanStop:
				bluetoothError = ""
				refreshBluetoothMenu()
				stopBluetoothDiscovery(true)
			case bluetoothScanStart:
				bluetoothError = ""
				bluetoothScanned = true
				refreshBluetoothMenu()
				startBluetoothDiscovery(true)
			}
		case item.ID == bluetoothUnnamedID:
			// Expanding or collapsing only changes which available rows are
			// drawn; no device lookup and no D-Bus work. KeepOpen keeps the
			// card up for the new list.
			bluetoothShowUnnamed = !bluetoothShowUnnamed
			refreshBluetoothMenu()
		case strings.HasPrefix(item.ID, bluetoothForgetPrefix):
			path := dbus.ObjectPath(strings.TrimPrefix(item.ID, bluetoothForgetPrefix))
			for _, device := range bluetoothSnapshot.Devices {
				if device.Path != path {
					continue
				}
				if !device.Known() {
					return
				}
				if bluetoothMenu != nil {
					bluetoothMenu.ShowConfirm("forget this device?", "forget", func() {
						select {
						case bluetoothForgetConfirms <- path:
						default:
						}
					})
				}
				return
			}
		default:
			device, ok := bluetoothClickDevice(bluetoothSnapshot, item.ID)
			if !ok {
				return
			}
			path := device.Path
			switch {
			case device.Connected:
				runBluetoothAction(path, "disconnecting…", "disconnect", func() error {
					return bt.Disconnect(path)
				})
			case device.Known():
				runBluetoothAction(path, "connecting…", "connect", func() error {
					return bt.Connect(path)
				})
			default:
				runBluetoothAction(path, "pairing…", "pair", func() error {
					if err := bt.Pair(path); err != nil {
						return err
					}
					// Trusting a freshly paired device is what keeps the
					// device usable later; a failure there is not fatal.
					if err := bt.SetTrusted(path, true); err != nil {
						logBluetoothOnce(err)
					}
					return bt.Connect(path)
				})
			}
		}
	}
	openBluetoothMenu := func(b *bar.Bar) {
		if bars[b.Output()] != b {
			return
		}
		defer reconcileDemand()
		closeMenus()
		startBluetooth()
		menuEpoch.Add(1)
		m := bluetoothMenus[b]
		if m == nil {
			m = menu.New(client, b.Output(), b.Scale(), b.Placement(), b.Faces(), pointer, keyboard,
				func(item menu.Item) {
					select {
					case bluetoothSelects <- item:
					default:
					}
				},
				func() {
					// The card closed itself; tear the agent down on the
					// main loop so no D-Bus work runs in the pointer
					// callback.
					select {
					case menuCloses <- struct{}{}:
					default:
					}
				})
			m.SetWidth(theme.BluetoothMenuWidth)
			m.SetMaxHeight(theme.BluetoothMenuMaxHeight)
			m.SetBarInset(theme.MenuBarSideInset)
			m.SetBoxFill(theme.MenuBoxFill)
			bluetoothMenus[b] = m
		}
		bluetoothSnapshot = bluetoothClient.Snapshot()
		bluetoothShowUnnamed = false
		bluetoothScanned = bluetoothSnapshot.Discovering
		header, items := bluetoothMenuItems(bluetoothSnapshot, bluetoothPending, bluetoothError, bluetoothShowUnnamed, bluetoothScanned)
		m.SetAnchor(moduleCardAnchor(b, bar.ModuleBluetooth))
		if err := m.Open(header, items); err != nil {
			log.Printf("obar: bluetooth menu: %v", err)
			m.Close()
			return
		}
		bluetoothMenu, bluetoothMenuBar = m, b
		syncBluetoothScanTimer()
		maybeAutoStartBluetoothDiscovery()
		// Registering the agent connects to the system bus and calls BlueZ,
		// so it runs off the dispatch; the result lands in the main select.
		epoch := menuEpoch.Load()
		go func() {
			agent, err := bluetooth.OpenAgent()
			select {
			case bluetoothAgentOpens <- bluetoothAgentOpen{menu: m, bar: b, agent: agent, err: err, epoch: epoch}:
			default:
				if agent != nil {
					agent.Close()
				}
			}
		}()
	}
	handleBluetoothClick := func(b *bar.Bar) {
		if bluetoothMenu != nil && bluetoothMenuBar == b && bluetoothMenu.IsOpen() {
			closeBluetoothMenu()
			return
		}
		closeMenus()
		openBluetoothMenu(b)
	}
	// startDiskProbe reads /proc/mounts and statfs off the main loop, then
	// walks the configured settings.diskPaths unless the cached scan is still
	// fresh. Only one probe is in flight, so repeated opens never stack work.
	startDiskProbe := func() {
		diskRefreshInFlight = true
		epoch := diskMenuEpoch
		scanFolders := !diskFoldersLoaded || time.Since(diskFoldersCachedAt) >= diskFolderCacheTTL
		customPaths := diskPaths
		go func() {
			mounts := system.ReadDiskMounts(diskMenuLimit)
			var extraMounts []system.DiskMount
			var folders []system.DiskFolder
			hasFolders := false
			if !scanFolders {
				// The folder floor is warm, but the custom cache validates its
				// own resolved path list: a drive mounted over a previously
				// scanned directory refreshes here and must reach the card so
				// the same path never appears as both meter and folder.
				extraMounts, folders = system.ReadCustomDiskEntries(customPaths, mounts, &diskCustomCache, time.Now())
				hasFolders = true
			}
			diskMountResults <- diskProbeResult{
				epoch:          epoch,
				mounts:         mounts,
				hasMounts:      true,
				extraMounts:    extraMounts,
				hasExtraMounts: true,
				folders:        folders,
				hasFolders:     hasFolders,
				done:           !scanFolders,
			}
			if !scanFolders {
				return
			}
			// settings.diskPaths is the single source of truth: the probe never
			// guesses a home folder list. An explicit empty array returns nil
			// at once, so the card hides the whole folder section.
			extraMounts, folders = system.ReadCustomDiskEntries(customPaths, mounts, &diskCustomCache, time.Now())
			diskMountResults <- diskProbeResult{
				epoch:          epoch,
				extraMounts:    extraMounts,
				hasExtraMounts: true,
				folders:        folders,
				hasFolders:     true,
				foldersScanned: true,
				done:           true,
			}
		}()
	}
	requestDiskProbe := func() {
		diskMenuEpoch++
		if diskRefreshInFlight {
			// The running probe predates this open; queue exactly one retry
			// for the new generation when its reply lands.
			diskRefreshQueued = true
			return
		}
		startDiskProbe()
	}
	// openDiskMenu shows the cached mounts (or a quiet loading row) at once and
	// lets the probe update the card through diskMountResults, so the event
	// loop never waits on the read.
	openDiskMenu := func(b *bar.Bar) error {
		if bars[b.Output()] != b {
			return nil
		}
		defer reconcileDemand()
		closeMenus()
		m := diskMenus[b]
		if m == nil {
			m = menu.New(client, b.Output(), b.Scale(), b.Placement(), b.Faces(), pointer, keyboard, nil,
				func() {
					select {
					case menuCloses <- struct{}{}:
					default:
					}
				})
			m.SetWidth(theme.DiskMenuWidth)
			m.SetMaxHeight(theme.DiskMenuMaxHeight)
			m.SetBarInset(theme.MenuBarSideInset)
			m.SetBoxFill(theme.MenuBoxFill)
			diskMenus[b] = m
		}
		header, items := diskMenuLoadingItems()
		if diskMountsLoaded {
			header, items = diskMenuItems(diskMounts, diskExtraMounts, diskFolders, len(diskPaths) > 0 && !diskFoldersLoaded)
		}
		m.SetAnchor(moduleCardAnchor(b, bar.ModuleDisk))
		if err := m.Open(header, items); err != nil {
			log.Printf("obar: disk menu: %v", err)
			m.Close()
			return err
		}
		diskMenu, diskMenuBar = m, b
		requestDiskProbe()
		return nil
	}
	handleDiskClick := func(b *bar.Bar) {
		if diskMenu != nil && diskMenuBar == b && diskMenu.IsOpen() {
			closeDiskMenu()
			return
		}
		closeMenus()
		_ = openDiskMenu(b)
	}
	openVolumeMenu := func(b *bar.Bar) {
		if bars[b.Output()] != b {
			return
		}
		// One popup only; this is the guard even if a caller forgot.
		closeMenus()
		m := volumeMenus[b]
		if m == nil {
			card := volume
			m = menu.New(client, b.Output(), b.Scale(), b.Placement(), b.Faces(), pointer, keyboard,
				func(item menu.Item) {
					action := card.resolve(item)
					switch action.kind {
					case volumeActionMuteOutput:
						audioClient.ToggleMute()
					case volumeActionMuteInput:
						audioClient.ToggleSourceMute()
					case volumeActionStreamMute:
						audioClient.SetStreamMute(action.stream, action.streamMuted)
					case volumeActionPage, volumeActionDevice:
						select {
						case volumeChoices <- action:
						default:
						}
					}
				},
				func() {
					// The card closed itself; the main loop drops its
					// reference and stops device watching on the next
					// iteration.
					select {
					case menuCloses <- struct{}{}:
					default:
					}
				})
			m.SetWidth(theme.VolumeMenuWidth)
			m.SetIconColumn(theme.VolumeIconColumn)
			m.SetMaxHeight(theme.VolumeMenuMaxHeight)
			m.SetLevelHandler(func(id string, percent int) { card.setLevel(id, percent) })
			m.SetLevelStepHandler(func(id string, notches int) { card.stepLevel(id, notches) })
			volumeMenus[b] = m
		}
		volumePage = volumeMainPage
		// A previous picker page may have left the menu at its 370 px width;
		// restore the page's width on every open before it positions itself.
		prepareVolumeOpen(m, volumePage)
		m.ResetScroll()
		header, items := volume.build(volumePage, b.Placement().Position, b.Scale(), b.Faces())
		m.SetAnchor(moduleCardAnchor(b, bar.ModuleVolume))
		if err := m.Open(header, items); err != nil {
			log.Printf("obar: volume menu: %v", err)
			m.Close()
			return
		}
		volumeMenu, volumeMenuBar = m, b
		// One device read on open, then structural pactl events while it is
		// visible. Closing stops both.
		audioClient.WatchCard(true)
	}
	refreshVolumeMenu := func() {
		if volumeMenu == nil || !volumeMenu.IsOpen() || volumeMenuBar == nil {
			return
		}
		header, items := volume.build(volumePage, volumeMenuBar.Placement().Position, volumeMenuBar.Scale(), volumeMenuBar.Faces())
		volumeMenu.SetItems(header, items)
	}
	handleVolumeClick := func(b *bar.Bar) {
		if volumeMenu != nil && volumeMenuBar == b && volumeMenu.IsOpen() {
			closeVolumeMenu()
			return
		}
		closeMenus()
		openVolumeMenu(b)
	}
	// requestMediaPosition reads the selected player's Position off the
	// dispatch path. Only an open card asks for it, so a closed card sends no
	// D-Bus call at all.
	requestMediaPosition := func() {
		mc := mediaClient
		if mc == nil || mediaMenu == nil || !mediaMenu.IsOpen() || mediaMenuBar == nil {
			return
		}
		mediaPositionGeneration++
		generation := mediaPositionGeneration
		go func() {
			position, ok := mc.Position()
			select {
			case mediaPositions <- mediaPositionResult{generation: generation, position: position, ok: ok}:
			default:
			}
		}()
	}
	// requestMediaArt reconciles the current cover off the dispatch path. The
	// coordinator keys requests by track generation, canonical URI and physical
	// thumbnail size, reuses same-remote covers and keeps the shared loader's
	// positive cache and failure cooldown.
	requestMediaArt := func(track mpris.NowPlaying, scale int32, visible bool) {
		mediaArt.Request(track, scale, visible)
	}
	refreshMediaMenu := func() {
		if mediaMenu == nil || !mediaMenu.IsOpen() || mediaMenuBar == nil {
			return
		}
		if mediaCurrentPage == mediaPlayersPage {
			// A position or art result must not replace the open picker; hide
			// and cancel main-page artwork work while the picker is up.
			requestMediaArt(mediaTrack, mediaMenuBar.Scale(), mediaCurrentPage == mediaMainPage)
			mediaMenu.SetItems(menu.Header{}, mediaPlayerRows(mediaClient.Players(), mediaPreferred))
			return
		}
		track, ok := mediaClient.NowPlaying()
		if !ok {
			// The player stopped or exited while the card was open.
			closeMediaMenu()
			return
		}
		previous := mediaTrack
		mediaTrack = track
		if mediaTrackChanged(previous, track) {
			// A new track makes the old sample meaningless; the position read
			// that follows this refresh fills the bar in.
			mediaPositionState = mediaPosition{length: track.Length, playing: track.Playing}
		} else {
			if !mediaPositionState.playing && track.Playing {
				// Time spent paused must not be added to the first playing
				// sample after a resume.
				mediaPositionState.sampledAt = time.Now()
			}
			mediaPositionState.playing = track.Playing
			mediaPositionState.length = track.Length
		}
		requestMediaArt(track, mediaMenuBar.Scale(), mediaCurrentPage == mediaMainPage)
		header, items := media.build(mediaPositionState, mediaMenuBar.Placement().Position, mediaArt.Art(), time.Now())
		mediaMenu.SetItems(header, items)
	}
	showMediaPage := func(page mediaPage) {
		if mediaMenu == nil || !mediaMenu.IsOpen() || mediaMenuBar == nil {
			return
		}
		mediaCurrentPage = page
		mediaMenu.ResetScroll()
		if page == mediaPlayersPage {
			requestMediaArt(mediaTrack, mediaMenuBar.Scale(), mediaCurrentPage == mediaMainPage)
			mediaMenu.SetPage(menu.Header{}, mediaPlayerRows(mediaClient.Players(), mediaPreferred), theme.MediaMenuWidth)
			return
		}
		track, ok := mediaClient.NowPlaying()
		if !ok {
			closeMediaMenu()
			return
		}
		previous := mediaTrack
		mediaTrack = track
		if mediaTrackChanged(previous, track) {
			mediaPositionState = mediaPosition{length: track.Length, playing: track.Playing}
			requestMediaPosition()
		}
		requestMediaArt(track, mediaMenuBar.Scale(), mediaCurrentPage == mediaMainPage)
		header, items := media.build(mediaPositionState, mediaMenuBar.Placement().Position, mediaArt.Art(), time.Now())
		mediaMenu.SetPage(header, items, theme.MediaMenuWidth)
	}
	handleMediaSelect := func(item menu.Item) {
		switch item.ID {
		case mediaPlayersID:
			select {
			case mediaPages <- mediaPlayersPage:
			default:
			}
			return
		case mediaBackID:
			select {
			case mediaPages <- mediaMainPage:
			default:
			}
			return
		}
		if key, ok := mediaPlayerSelectionKey(item.ID); ok {
			select {
			case mediaPlayerChoices <- key:
			default:
			}
			return
		}
		command, ok := mediaCommandForID(item.ID)
		if !ok {
			return
		}
		select {
		case mediaCommands <- command:
		default:
		}
	}
	handleMediaSeek := func(_ string, percent int) {
		select {
		case mediaSeeks <- percent:
		default:
		}
	}
	// showMediaMenu opens the card for an already selected track. Callers have
	// closed any other card; the initial open and the deferred lazy-discovery
	// open share this path so neither restarts the client.
	showMediaMenu := func(b *bar.Bar, track mpris.NowPlaying) error {
		menuEpoch.Add(1)
		m := mediaMenus[b]
		if m == nil {
			m = menu.New(client, b.Output(), b.Scale(), b.Placement(), b.Faces(), pointer, keyboard,
				handleMediaSelect,
				func() {
					select {
					case menuCloses <- struct{}{}:
					default:
					}
				})
			m.SetWidth(theme.MediaMenuWidth)
			m.SetBackground(theme.BarBackground)
			m.SetSeekHandler(handleMediaSeek)
			mediaMenus[b] = m
		}
		mediaCurrentPage = mediaMainPage
		mediaTrack = track
		mediaPositionState = mediaPosition{length: track.Length, playing: track.Playing}
		requestMediaArt(track, b.Scale(), mediaCurrentPage == mediaMainPage)
		header, items := media.build(mediaPositionState, b.Placement().Position, mediaArt.Art(), time.Now())
		m.SetAnchor(moduleCardAnchor(b, bar.ModuleMedia))
		if err := m.Open(header, items); err != nil {
			log.Printf("obar: media menu: %v", err)
			m.Close()
			mediaArt.Release()
			return err
		}
		mediaMenu, mediaMenuBar = m, b
		requestMediaPosition()
		return nil
	}
	openMediaMenu := func(b *bar.Bar, reply chan<- string, verb string) (error, bool) {
		if bars[b.Output()] != b {
			return errors.New("no bar for output"), false
		}
		defer reconcileDemand()
		closeMenus()
		startMedia()
		if !mediaReady {
			mediaPendingOpen, mediaPendingBar = true, b
			mediaPendingReply, mediaPendingVerb = reply, verb
			if reply != nil {
				mediaPendingDeadline = time.Now().Add(ipcReplyTimeout)
			} else {
				mediaPendingDeadline = time.Time{}
			}
			return nil, true
		}
		track, err := selectedMedia(mediaClient)
		if err != nil {
			// No player or a stopped one: a click does nothing rather than
			// opening an empty card, and `--menu media` reports it.
			return err, false
		}
		return showMediaMenu(b, track), false
	}
	handleMediaClick := func(b *bar.Bar) {
		if mediaMenu != nil && mediaMenuBar == b && mediaMenu.IsOpen() {
			closeMediaMenu()
			return
		}
		closeMenus()
		_, _ = openMediaMenu(b, nil, "")
	}
	// startCPUInitialRefresh reads the baseline and, after the one-shot warmup,
	// the second process sample entirely off the main loop. The card is already
	// on screen showing "sampling...", so a large process table never delays a
	// pointer, IPC or Wayland event.
	startCPUInitialRefresh := func() {
		cpuRefreshInFlight = true
		epoch := cpuSampleEpoch
		if cpuWarmupCancel != nil {
			close(cpuWarmupCancel)
		}
		cancel := make(chan struct{})
		cpuWarmupCancel = cancel
		go func() {
			baseline, firstErr := system.SampleProcCPU()
			load, loadOK := system.ReadLoadAvg()
			tempC, tempOK := system.ReadCPUTemp()
			result := cpuSampleResult{
				epoch:  epoch,
				load:   load,
				loadOK: loadOK,
				tempC:  tempC,
				tempOK: tempOK,
				err:    firstErr,
			}
			if firstErr == nil {
				timer := time.NewTimer(cpuSampleDelay)
				select {
				case <-cancel:
					timer.Stop()
					return
				case <-timer.C:
				}
				// The card may have closed as the timer fired; skip the
				// second /proc pass instead of scanning for nobody.
				select {
				case <-cancel:
					return
				default:
				}
				second, secondErr := system.SampleProcCPU()
				result.err = secondErr
				if secondErr == nil {
					result.procs = system.TopCPUProcesses(baseline, second, 5)
					result.cores = system.CoreCPUUsage(baseline, second)
					result.lastSample = second
					result.sampleValid = true
				}
			}
			select {
			case <-cancel:
				return
			default:
			}
			cpuSamples <- result
		}()
	}
	// startCPUTickRefresh takes one fresh sample against the last successful
	// baseline, then reads load and temperature. The main loop only starts it
	// and never blocks on /proc or hwmon.
	startCPUTickRefresh := func(prev system.ProcCPUSample, prevValid bool) {
		cpuRefreshInFlight = true
		epoch := cpuSampleEpoch
		go func() {
			next, sampleErr := system.SampleProcCPU()
			load, loadOK := system.ReadLoadAvg()
			tempC, tempOK := system.ReadCPUTemp()
			result := cpuSampleResult{
				epoch:  epoch,
				load:   load,
				loadOK: loadOK,
				tempC:  tempC,
				tempOK: tempOK,
				err:    sampleErr,
			}
			if sampleErr == nil {
				if prevValid {
					result.procs = system.TopCPUProcesses(prev, next, 5)
					result.cores = system.CoreCPUUsage(prev, next)
				}
				result.lastSample = next
				result.sampleValid = true
			}
			cpuSamples <- result
		}()
	}
	// openCPUMenu opens immediately from the cached aggregate snapshot and
	// leaves every detail read to the background worker.
	openCPUMenu := func(b *bar.Bar) error {
		if bars[b.Output()] != b {
			return errors.New("no bar for output")
		}
		defer reconcileDemand()
		closeMenus()
		menuEpoch.Add(1)
		m := cpuMenus[b]
		if m == nil {
			m = menu.New(client, b.Output(), b.Scale(), b.Placement(), b.Faces(), pointer, keyboard, nil,
				func() {
					select {
					case menuCloses <- struct{}{}:
					default:
					}
				})
			m.SetWidth(theme.CPUMenuWidth)
			m.SetMaxHeight(theme.CPUMenuMaxHeight)
			m.SetBarInset(theme.MenuBarSideInset)
			m.SetBoxFill(theme.MenuBoxFill)
			cpuMenus[b] = m
		}
		cpuSample = system.ProcCPUSample{}
		cpuSampleValid = false
		cpuSampling = true
		cpuRefreshInFlight = false
		items := cpuMenuItems(systemClient.Snapshot(), nil, [3]float64{}, false, 0, false, nil, true)
		m.SetAnchor(moduleCardAnchor(b, bar.ModuleCPU))
		if err := m.Open(menu.Header{}, items); err != nil {
			log.Printf("obar: cpu menu: %v", err)
			m.Close()
			resetCPUSample()
			return err
		}
		cpuMenu, cpuMenuBar = m, b
		startCPUInitialRefresh()
		return nil
	}
	handleCPUClick := func(b *bar.Bar) {
		if cpuMenu != nil && cpuMenuBar == b && cpuMenu.IsOpen() {
			closeCPUMenu()
			return
		}
		_ = openCPUMenu(b)
	}
	openCalendarMenu := func(b *bar.Bar) {
		if bars[b.Output()] != b {
			return
		}
		defer reconcileDemand()
		closeMenus()
		m := calendarMenus[b]
		if m == nil {
			m = menu.New(client, b.Output(), b.Scale(), b.Placement(), b.Faces(), pointer, keyboard, nil, func() {
				select {
				case menuCloses <- struct{}{}:
				default:
				}
			})
			m.SetBarInset(theme.MenuBarSideInset)
			calendarMenus[b] = m
		}
		now := time.Now()
		calendarMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		onMonth := func(delta int) {
			if calendarMenu != m || !m.IsOpen() {
				return
			}
			if delta == 0 {
				// Clicking the month title returns to the current month.
				today := time.Now()
				calendarMonth = time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
			} else {
				calendarMonth = calendarMonth.AddDate(0, delta, 0)
			}
			m.SetCalendarMonth(calendarMonth)
		}
		m.SetAnchor(moduleCardAnchor(b, bar.ModuleClock))
		if err := m.OpenCalendar(calendarMonth, onMonth); err != nil {
			log.Printf("obar: clock calendar: %v", err)
			m.Close()
			return
		}
		calendarMenu, calendarMenuBar = m, b
	}
	handleCalendarClick := func(b *bar.Bar) {
		if calendarMenu != nil && calendarMenuBar == b && calendarMenu.IsOpen() {
			closeCalendarMenu()
			return
		}
		closeMenus()
		openCalendarMenu(b)
	}
	// requestMemoryDetail starts the card's single /proc read off the main
	// loop. A closed card never owns a worker, and a read already in flight is
	// allowed to finish and be discarded by its epoch.
	requestMemoryDetail := func() {
		if memoryRefreshInFlight {
			return
		}
		memoryRefreshInFlight = true
		epoch := memoryMenuEpoch
		go func() {
			detail, err := system.ReadMemoryDetail(5)
			memoryDetailResults <- memoryDetailResult{epoch: epoch, detail: detail, err: err}
		}()
	}
	// refreshMemoryMenu re-reads /proc only while the card is open, so a closed
	// memory card owns no scan and no timer beyond the shared system tick.
	refreshMemoryMenu := func() {
		if memoryMenu == nil || !memoryMenu.IsOpen() {
			return
		}
		requestMemoryDetail()
	}
	openMemoryMenu := func(b *bar.Bar) error {
		if bars[b.Output()] != b {
			return nil
		}
		defer reconcileDemand()
		closeMenus()
		menuEpoch.Add(1)
		memoryMenuEpoch++
		m := memoryMenus[b]
		if m == nil {
			m = menu.New(client, b.Output(), b.Scale(), b.Placement(), b.Faces(), pointer, keyboard, nil,
				func() {
					select {
					case menuCloses <- struct{}{}:
					default:
					}
				})
			m.SetWidth(theme.MemoryMenuWidth)
			m.SetMaxHeight(theme.MemoryMenuMaxHeight)
			m.SetBarInset(theme.MenuBarSideInset)
			m.SetBoxFill(theme.MenuBoxFill)
			memoryMenus[b] = m
		}
		// Open instantly from the last reading (or the quiet placeholder on the
		// first open); the worker below fills in the current numbers.
		header, items := memoryMenuItems(memoryDetail, memoryDetailOK)
		m.SetAnchor(moduleCardAnchor(b, bar.ModuleMemory))
		if err := m.Open(header, items); err != nil {
			log.Printf("obar: memory menu: %v", err)
			m.Close()
			return err
		}
		memoryMenu, memoryMenuBar = m, b
		requestMemoryDetail()
		return nil
	}
	handleMemoryClick := func(b *bar.Bar) {
		if memoryMenu != nil && memoryMenuBar == b && memoryMenu.IsOpen() {
			closeMemoryMenu()
			return
		}
		closeMenus()
		_ = openMemoryMenu(b)
	}
	// updateAILabel publishes the bar snapshot every output draws. It runs only
	// on the main goroutine after a report change.
	updateAILabel := func() {
		percent, longPercent, ok := aiBarLabel(ai.report)
		aiLabel.Store(&aiLabelValue{Percent: percent, LongPercent: longPercent, OK: ok})
	}
	// refreshAIMenu repaints the open card from the shared state. spinning
	// drives the footer refresh ring while one read is in flight.
	refreshAIMenu := func() {
		if aiMenu == nil || !aiMenu.IsOpen() || aiMenuBar == nil {
			return
		}
		view := ai.view(time.Now(), aiPanelOrder, aiUsageInFlight)
		header, items := aiMenuItems(view)
		aiMenu.SetItems(header, items)
	}
	// requestAIUsage runs one usage read at a time off the dispatch path. The
	// 5-minute tick, the card open and the footer action funnel through it.
	requestAIUsage = func(fromOpen bool) {
		if !demand.wants(bar.ModuleAI) || aiUsageInFlight {
			return
		}
		if !ensureAIAvailable() {
			return
		}
		now := time.Now()
		if fromOpen && !aiShouldRefreshOnOpen(aiLastSuccess, aiLastAttempt, now) {
			return
		}
		aiUsageInFlight = true
		aiLastAttempt = now
		aiRequestGeneration++
		generation := aiRequestGeneration
		ctx, cancel := context.WithCancel(context.Background())
		aiRequestCancel = cancel
		refreshAIMenu()
		go func() {
			report, err := aiClient.Usage(ctx)
			aiUsageResults <- aiUsageResult{report: report, err: err, generation: generation}
		}()
	}
	handleAISelect := func(item menu.Item) {
		if item.ID == aiRefreshID {
			select {
			case aiRefreshes <- struct{}{}:
			default:
			}
		}
	}
	openAIMenu := func(b *bar.Bar) {
		if bars[b.Output()] != b {
			return
		}
		defer reconcileDemand()
		closeMenus()
		ensureAIAvailable()
		menuEpoch.Add(1)
		m := aiMenus[b]
		if m == nil {
			m = menu.New(client, b.Output(), b.Scale(), b.Placement(), b.Faces(), pointer, keyboard,
				handleAISelect,
				func() {
					// The card closed itself; the main loop drops its
					// reference and the refresh work that follows the tick.
					select {
					case menuCloses <- struct{}{}:
					default:
					}
				})
			m.SetWidth(theme.AIMenuWidth)
			m.SetMaxHeight(theme.AIMenuMaxHeight)
			m.SetBarInset(0)
			m.SetTextIndent(26)
			m.SetBoxInset(12)
			m.SetBoxFill(theme.MenuBoxFill)
			aiMenus[b] = m
		}
		// Freeze the panel order for this open: the automatic account first,
		// then the remaining ready accounts in report order.
		aiPanelOrder = aiInitialOrder(ai.report)
		view := ai.view(time.Now(), aiPanelOrder, aiUsageInFlight)
		header, items := aiMenuItems(view)
		m.SetAnchor(moduleCardAnchor(b, bar.ModuleAI))
		if err := m.Open(header, items); err != nil {
			log.Printf("obar: ai menu: %v", err)
			m.Close()
			return
		}
		aiMenu, aiMenuBar = m, b
		requestAIUsage(true)
	}
	openNotifyHistory := func(b *bar.Bar) (bool, error) {
		if bars[b.Output()] != b {
			return false, errors.New("no such output")
		}
		m := notifyHistoryMenus[b]
		if m != nil && m.IsOpen() {
			m.Close()
			notifyHistoryMenu = nil
			return false, nil
		}
		closeMenus()
		if m == nil {
			m = menu.New(client, b.Output(), b.Scale(), b.Placement(), b.Faces(), pointer, keyboard,
				func(item menu.Item) {
					select {
					case notifyCenterActions <- notifyCenterAction{id: item.ID}:
					default:
					}
				},
				func() {
					select {
					case menuCloses <- struct{}{}:
					default:
					}
				})
			m.SetWidth(theme.NotifyHistoryWidth)
			m.SetMaxHeight(theme.NotifyHistoryMaxHeight)
			m.SetBarInset(theme.MenuBarSideInset)
			m.SetNotificationDelete(func(rowID string) {
				select {
				case notifyCenterActions <- notifyCenterAction{id: rowID, delete: true}:
				default:
				}
			})
			notifyHistoryMenus[b] = m
		}
		header, items := notifyCenterItems(notifyManager.CenterEntries(), notifyManager.DND(), time.Now())
		m.SetAnchor(moduleCardAnchor(b, bar.ModuleClock))
		if err := m.Open(header, items); err != nil {
			log.Printf("obar: notification history: %v", err)
			m.Close()
			return false, err
		}
		notifyHistoryMenu = m
		return true, nil
	}
	handleAIClick := func(b *bar.Bar) {
		if aiMenu != nil && aiMenuBar == b && aiMenu.IsOpen() {
			closeAIMenu()
			return
		}
		closeMenus()
		openAIMenu(b)
	}
	// refreshUpdateMenu repaints the open card from a fresh on-demand Detail read.
	// A closed card owns no reads, no timers and no buffers.
	refreshUpdateMenu := func() {
		if updateMenu == nil || !updateMenu.IsOpen() || updateClient == nil || updateMenuBar == nil {
			return
		}
		now := time.Now()
		header, items := updateMenuItems(updateClient.Detail(now), now, updateMenuBar.Faces())
		updateMenu.SetItems(header, items)
	}
	openUpdateMenu := func(b *bar.Bar) error {
		if bars[b.Output()] != b {
			return errors.New("no such output")
		}
		defer reconcileDemand()
		closeMenus()
		startUpdates()
		menuEpoch.Add(1)
		m := updateMenus[b]
		if m == nil {
			m = menu.New(client, b.Output(), b.Scale(), b.Placement(), b.Faces(), pointer, keyboard,
				nil,
				func() {
					// The card closed itself; the main loop drops its
					// reference.
					select {
					case menuCloses <- struct{}{}:
					default:
					}
				})
			m.SetWidth(theme.NixMenuWidth)
			m.SetMaxHeight(theme.NixMenuMaxHeight)
			m.SetBarInset(theme.MenuBarSideInset)
			m.SetBoxFill(theme.MenuBoxFill)
			updateMenus[b] = m
		}
		now := time.Now()
		header, items := updateMenuItems(updateClient.Detail(now), now, b.Faces())
		m.SetAnchor(moduleCardAnchor(b, bar.ModuleUpdates))
		if err := m.Open(header, items); err != nil {
			log.Printf("obar: update menu: %v", err)
			m.Close()
			return err
		}
		updateMenu, updateMenuBar = m, b
		return nil
	}
	handleUpdateClick := func(b *bar.Bar) {
		if updateMenu != nil && updateMenuBar == b && updateMenu.IsOpen() {
			closeUpdateMenu()
			return
		}
		closeMenus()
		openUpdateMenu(b)
	}
	// updateGitHubLabel publishes the bar snapshot every output draws. It runs
	// only on the main goroutine after an auth or notifications change.
	updateGitHubLabel := func() {
		count, ok := githubBarLabel(gh)
		ghLabel.Store(&githubLabelValue{
			Count:   count,
			OK:      ok,
			Visible: ghEnabledFlag && ghAvailable && ghAuthenticated,
		})
	}
	githubView := func() githubCardView {
		view := gh.view(time.Now(), ghEnabledFlag, ghAvailable, ghAuthenticated)
		view.tab = githubTab
		if githubTab == githubTabNotifications {
			view.spinning = githubInFlight
		} else {
			view.spinning = githubProfileInFlight
		}
		view.markingRead = githubMarkReadInFlight
		view.rateLimitedUntil = githubRateLimitedUntil
		return view
	}
	refreshGitHubMenu := func() {
		if githubMenu == nil || !githubMenu.IsOpen() {
			return
		}
		header, items := githubMenuItems(githubView())
		githubMenu.SetItems(header, items)
	}
	// requestGitHubNotifications runs one notifications read at a time. The
	// 120 s tick, the card open and the manual refresh all funnel through it.
	requestGitHubNotifications = func(fromOpen, manual bool) {
		if !demand.wants(bar.ModuleGitHub) || !ensureGitHubAvailable() || !ghAuthenticated {
			return
		}
		now := time.Now()
		if !githubReadGate(githubInFlight, githubRateLimitedUntil, githubLastManual, now, manual) {
			return
		}
		if fromOpen && !githubOpenRefreshDue(githubLastSuccess, githubLastAttempt, now, githubOpenFloor(githubPollInterval)) {
			return
		}
		githubInFlight = true
		githubLastAttempt = now
		generation := githubGeneration
		ctx := githubCtx
		if ctx == nil {
			ctx = context.Background()
		}
		condition := github.Condition{ETag: gh.etag, LastModified: gh.lastModified}
		refreshGitHubMenu()
		go func() {
			result, err := ghClient.Notifications(ctx, condition)
			githubNotifications <- githubNotificationsResult{result: result, err: err, manual: manual, generation: generation}
		}()
	}
	// requestGitHubProfile reads the combined Activity snapshot lazily on the
	// Activity tab, at most once every 30 minutes unless the manual button asks.
	requestGitHubProfile = func(manual bool) {
		if !demand.wants(bar.ModuleGitHub) || !ensureGitHubAvailable() || !ghAuthenticated {
			return
		}
		now := time.Now()
		if !githubReadGate(githubProfileInFlight, githubRateLimitedUntil, githubLastManual, now, manual) {
			return
		}
		if !manual && !githubProfileDue(githubProfileAttempt, githubProfileSuccess, now) {
			return
		}
		githubProfileInFlight = true
		githubProfileAttempt = now
		generation := githubGeneration
		ctx := githubCtx
		if ctx == nil {
			ctx = context.Background()
		}
		refreshGitHubMenu()
		go func() {
			snapshot, err := ghClient.Activity(ctx)
			githubProfiles <- githubProfileResult{snapshot: snapshot, err: err, manual: manual, generation: generation}
		}()
	}
	// postGitHubActivityToasts shows at most one short toast per new follower,
	// star, or other-user PR/issue update. The first profile read is a silent
	// baseline, so no toast is posted while the feed is seeded.
	postGitHubActivityToasts := func(events []githubActivity, now time.Time) {
		if !ghEnabledFlag || !ghAvailable || !ghAuthenticated || len(events) == 0 {
			return
		}
		if len(events) > githubToastBurst {
			events = events[:githubToastBurst]
		}
		posted := false
		for _, event := range events {
			content, ok := githubToastNotification(event)
			page := event.URL
			if !ok {
				continue
			}
			id := notifyManager.Add(0, content, now)
			if id == 0 {
				continue
			}
			githubToastURLs[id] = page
			githubToastOrder = append(githubToastOrder, id)
			posted = true
		}
		for len(githubToastOrder) > 64 {
			oldest := githubToastOrder[0]
			githubToastOrder = githubToastOrder[1:]
			delete(githubToastURLs, oldest)
		}
		if posted {
			syncAllNotifications()
		}
	}
	startGitHubMarkRead := func() {
		if !demand.wants(bar.ModuleGitHub) || !ghEnabledFlag || !ghAvailable || !ghAuthenticated || githubMarkReadInFlight {
			return
		}
		if githubRateLimited(githubRateLimitedUntil, time.Now()) {
			return
		}
		githubMarkReadInFlight = true
		gh.markReadErr = nil
		generation := githubGeneration
		ctx := githubCtx
		if ctx == nil {
			ctx = context.Background()
		}
		refreshGitHubMenu()
		go func() {
			githubMarkReads <- githubMarkReadResult{
				err:        ghClient.MarkAllRead(ctx),
				generation: generation,
			}
		}()
	}
	// startGitHubMarkThreadRead clears one notification locally first so the
	// card and bar update immediately, then confirms it with a PATCH when the
	// client is available and not rate limited.
	startGitHubMarkThreadRead := func(threadID string) {
		if threadID == "" {
			return
		}
		applyGitHubThreadRead(&gh, threadID)
		updateGitHubLabel()
		refreshGitHubMenu()
		if !ghEnabledFlag || !ghAvailable || !ghAuthenticated {
			return
		}
		if githubRateLimited(githubRateLimitedUntil, time.Now()) {
			return
		}
		generation := githubGeneration
		ctx := githubCtx
		if ctx == nil {
			ctx = context.Background()
		}
		go func() {
			githubThreadReads <- githubThreadReadResult{
				threadID:   threadID,
				err:        ghClient.MarkThreadRead(ctx, threadID),
				generation: generation,
			}
		}()
	}
	handleGitHubSelect := func(item menu.Item) {
		if tab, ok := githubTabForID(item.ID); ok {
			githubTab = tab
			if githubMenu != nil {
				githubMenu.ResetScroll()
			}
			refreshGitHubMenu()
			if tab == githubTabNotifications {
				requestGitHubNotifications(true, false)
			} else {
				requestGitHubProfile(false)
			}
			return
		}
		switch item.ID {
		case githubRefreshID:
			if githubTab == githubTabNotifications {
				requestGitHubNotifications(false, true)
			} else {
				requestGitHubProfile(true)
			}
		case githubMarkReadID:
			startGitHubMarkRead()
		case githubClearWorkID:
			if applyGitHubActivityCleared(&gh, githubScopeWork, time.Now()) {
				if githubMenu != nil {
					githubMenu.ResetScroll()
				}
				refreshGitHubMenu()
			}
		case githubClearSocialID:
			if applyGitHubActivityCleared(&gh, githubScopeSocial, time.Now()) {
				if githubMenu != nil {
					githubMenu.ResetScroll()
				}
				refreshGitHubMenu()
			}
		default:
			if threadID, ok := githubMarkThreadTarget(item.ID); ok {
				startGitHubMarkThreadRead(threadID)
				return
			}
			if threadID, page, ok := githubThreadTarget(gh.threads, item.ID); ok {
				openGitHubPage(page)
				startGitHubMarkThreadRead(threadID)
				return
			}
			if page, ok := githubActivityURL(gh.activity, item.ID); ok {
				openGitHubPage(page)
			}
		}
	}
	openGitHubMenu := func(b *bar.Bar) {
		if bars[b.Output()] != b {
			return
		}
		defer reconcileDemand()
		closeMenus()
		ensureGitHubAvailable()
		menuEpoch.Add(1)
		githubTab = githubTabNotifications
		m := githubMenus[b]
		if m == nil {
			m = menu.New(client, b.Output(), b.Scale(), b.Placement(), b.Faces(), pointer, keyboard,
				handleGitHubSelect,
				func() {
					select {
					case menuCloses <- struct{}{}:
					default:
					}
				})
			m.SetWidth(theme.GitHubMenuWidth)
			m.SetMaxHeight(theme.GitHubMenuMaxHeight)
			m.SetBarInset(theme.MenuBarSideInset)
			githubMenus[b] = m
		}
		header, items := githubMenuItems(githubView())
		m.SetAnchor(moduleCardAnchor(b, bar.ModuleGitHub))
		if err := m.Open(header, items); err != nil {
			log.Printf("obar: github menu: %v", err)
			m.Close()
			return
		}
		githubMenu, githubMenuBar = m, b
		requestGitHubNotifications(true, false)
	}
	handleGitHubClick := func(b *bar.Bar) {
		if githubMenu != nil && githubMenuBar == b && githubMenu.IsOpen() {
			closeGitHubMenu()
			return
		}
		closeMenus()
		openGitHubMenu(b)
	}
	buildTrayPage := func(session *tray.MenuSession, path []int32, loading bool) ([]menu.Item, bool) {
		nodes, ok := session.Page(path)
		if !ok {
			return nil, false
		}
		return trayMenuRows(nodes, len(path) > 0, loading), true
	}
	// showTrayPage draws the current path. navigation resets the list to the
	// top because a new page must not inherit the previous page's offset; an
	// update keeps the scroll position. A missing parent (removed by an app
	// update) falls back to the root, and a card with no rows at all closes.
	showTrayPage := func(navigation bool) {
		if trayMenu == nil || trayMenuSession == nil {
			return
		}
		items, ok := buildTrayPage(trayMenuSession, trayMenuPath, trayMenuLoading)
		if !ok {
			trayMenuPath, trayMenuLoading = nil, false
			items, _ = buildTrayPage(trayMenuSession, nil, false)
			navigation = true
		}
		if len(items) == 0 {
			closeTrayMenu()
			return
		}
		if navigation {
			trayMenu.ResetScroll()
		}
		trayMenu.SetItems(menu.Header{}, items)
	}
	handleTraySelect := func(item menu.Item) {
		choice := trayMenuChoice{epoch: menuEpoch.Load(), back: item.ID == trayMenuBackID}
		if !choice.back {
			id, ok := tray.ParseMenuRowID(item.ID)
			if !ok {
				return
			}
			choice.id = id
		}
		select {
		case trayMenuChoices <- choice:
		default:
		}
	}
	forwardTrayUpdates := func(session *tray.MenuSession) {
		for {
			select {
			case <-session.Updates():
				select {
				case trayMenuUpdates <- session:
				default:
				}
			case <-session.Finished():
				return
			}
		}
	}
	requestTrayMenu := func(b *bar.Bar, target tray.Target, x, y, iconRight int32) {
		client := trayClient
		if client == nil || b == nil {
			return
		}
		menuEpoch.Add(1)
		epoch := menuEpoch.Load()
		generation := trayOpenGeneration.Add(1)
		go func() {
			session := client.OpenMenu(target, x, y, func() bool {
				return menuEpoch.Load() == epoch && trayOpenGeneration.Load() == generation
			})
			trayMenuOpens <- trayMenuOpen{
				generation: generation,
				epoch:      epoch,
				bar:        b,
				target:     target,
				x:          x,
				y:          y,
				iconRight:  iconRight,
				session:    session,
			}
		}()
	}
	destroyBarMenus := func(b *bar.Bar) {
		destroy := func(m *menu.Menu) {
			if m != nil {
				m.Destroy()
			}
		}

		batteryCard := batteryMenus[b]
		delete(batteryMenus, b)
		if batteryMenu == batteryCard {
			batteryMenu, batteryMenuBar = nil, nil
		}
		destroy(batteryCard)

		memoryCard := memoryMenus[b]
		delete(memoryMenus, b)
		if memoryMenu == memoryCard {
			memoryMenu, memoryMenuBar = nil, nil
		}
		destroy(memoryCard)

		wifiCard := wifiMenus[b]
		delete(wifiMenus, b)
		if wifiMenu == wifiCard {
			wifiMenu, wifiMenuBar = nil, nil
			stopWiFiSession()
		}
		destroy(wifiCard)

		bluetoothCard := bluetoothMenus[b]
		delete(bluetoothMenus, b)
		if bluetoothMenu == bluetoothCard {
			bluetoothMenu, bluetoothMenuBar = nil, nil
			bluetoothError = ""
			cancelBluetoothPairings()
			bluetoothPending = make(map[dbus.ObjectPath]string)
			bluetoothShowUnnamed = false
			bluetoothScanned = false
			stopBluetoothAgent()
			stopBluetoothDiscovery(false)
		}
		destroy(bluetoothCard)

		diskCard := diskMenus[b]
		delete(diskMenus, b)
		if diskMenu == diskCard {
			diskMenu, diskMenuBar = nil, nil
			// A probe for the removed output must never repaint a card on
			// another bar.
			diskMenuEpoch++
			diskRefreshQueued = false
		}
		destroy(diskCard)

		trayCard := trayMenus[b]
		delete(trayMenus, b)
		if trayMenu == trayCard {
			session := trayMenuSession
			trayMenu, trayMenuBar, trayMenuSession, trayMenuPath = nil, nil, nil, nil
			trayMenuTarget = tray.Target{}
			trayMenuLoading = false
			trayOpenGeneration.Add(1)
			b.SetTrayHoldOpen(false)
			if session != nil {
				session.Close()
			}
		}
		destroy(trayCard)

		volumeCard := volumeMenus[b]
		delete(volumeMenus, b)
		if volumeMenu == volumeCard {
			volumeMenu, volumeMenuBar = nil, nil
			volumePage = volumeMainPage
			audioClient.WatchCard(false)
		}
		destroy(volumeCard)

		mediaCard := mediaMenus[b]
		delete(mediaMenus, b)
		if mediaPendingBar == b {
			mediaPendingOpen, mediaPendingBar = false, nil
			replyPendingMedia(errors.New("output removed"))
		}
		if mediaMenu == mediaCard {
			mediaMenu, mediaMenuBar = nil, nil
			mediaPositionGeneration++
			mediaPositionState = mediaPosition{}
			mediaTrack = mpris.NowPlaying{}
			mediaArt.Release()
		}
		destroy(mediaCard)

		cpuCard := cpuMenus[b]
		delete(cpuMenus, b)
		if cpuMenu == cpuCard {
			cpuMenu, cpuMenuBar = nil, nil
			resetCPUSample()
		}
		destroy(cpuCard)

		calendarCard := calendarMenus[b]
		delete(calendarMenus, b)
		if calendarMenu == calendarCard {
			calendarMenu, calendarMenuBar = nil, nil
		}
		destroy(calendarCard)

		timerCard := timerMenus[b]
		delete(timerMenus, b)
		if timerMenu == timerCard {
			timerMenu, timerMenuBar = nil, nil
			timerMenuError = ""
			timerMenuShownValid = false
			timerHintActive.Store(false)
		}
		destroy(timerCard)

		aiCard := aiMenus[b]
		delete(aiMenus, b)
		if aiMenu == aiCard {
			aiMenu, aiMenuBar = nil, nil
		}
		destroy(aiCard)

		updateCard := updateMenus[b]
		delete(updateMenus, b)
		if updateMenu == updateCard {
			updateMenu, updateMenuBar = nil, nil
		}
		destroy(updateCard)

		githubCard := githubMenus[b]
		delete(githubMenus, b)
		if githubMenu == githubCard {
			githubMenu, githubMenuBar = nil, nil
		}
		destroy(githubCard)

		notifyCard := notifyHistoryMenus[b]
		delete(notifyHistoryMenus, b)
		if notifyHistoryMenu == notifyCard {
			notifyHistoryMenu = nil
		}
		destroy(notifyCard)

		layoutCard := layoutMenus[b]
		delete(layoutMenus, b)
		if layoutMenu == layoutCard {
			layoutMenu = nil
		}
		destroy(layoutCard)

		wallpaperCard := wallpaperMenus[b]
		delete(wallpaperMenus, b)
		if wallpaperMenu == wallpaperCard {
			wallpaperMenu, wallpaperMenuBar = nil, nil
			wallpaperPickerOpen.SetPaused(false)
			wallpaperGeneration++
			wallpaperWorker.setGeneration(wallpaperGeneration)
			if wallpaperScanCancel != nil {
				wallpaperScanCancel()
				wallpaperScanCancel = nil
			}
			wallpaperFiles = nil
			wallpaperCache.ClearMemory()
		}
		if wallpaperCard != nil {
			wallpaperCard.Destroy()
			debug.FreeOSMemory()
		}
		// A picker mid close-animation is not in wallpaperMenus, but it still
		// owns surfaces; destroy it now that its bar is going away.
		for closing := range closingWallpapers.take(b) {
			destroy(closing)
		}
		reconcileDemand()
	}
	refreshBatteryMenu := func() {
		if batteryMenu == nil || !batteryMenu.IsOpen() || batteryClient == nil {
			return
		}
		batteryThreshold = batteryClient.Threshold()
		pct, state, ok := batteryClient.Snapshot()
		items := batteryMenuItems(profilesCache, currentProfile, pct, state, ok, batteryThreshold, batteryError)
		batteryMenu.SetItems(menu.Header{}, items)
	}
	handleBatteryAction := func(action batteryAction) {
		bc := batteryClient
		if bc == nil {
			return
		}
		switch action.kind {
		case batteryActionThreshold, batteryActionThresholdEnabled:
			if batteryThresholdBusy {
				batteryThresholdQueued.offer(action)
				return
			}
			batteryThresholdBusy = true
			batteryError = ""
			if action.kind == batteryActionThresholdEnabled {
				go func(enabled bool) {
					batteryThresholdResults <- batteryThresholdResult{err: bc.SetChargeThresholdEnabled(enabled)}
				}(action.enabled)
			} else {
				go func(percent int) {
					batteryThresholdResults <- batteryThresholdResult{err: bc.SetChargeThreshold(percent)}
				}(action.percent)
			}
		case batteryActionProfile:
			if batteryProfileBusy {
				return
			}
			batteryProfileBusy = true
			batteryError = ""
			// Any list read started before this switch is stale: its selected
			// profile can no longer describe the daemon's state.
			profileListGen++
			profileListInFlightGen = 0
			refreshInFlight = false
			currentProfile = action.profile
			refreshBatteryMenu()
			name := action.profile
			go func() {
				// Observe the daemon immediately before Set; the cached card value
				// can be stale after an external profile change.
				previous := name
				if _, observed, err := powerprofile.List(); err == nil && observed != "" {
					previous = observed
				}
				if err := powerprofile.Set(name); err != nil {
					log.Printf("obar: %v", err)
					profileSet <- profileSetResult{name: name, previous: previous, err: err}
					return
				}
				profileSet <- profileSetResult{name: name, previous: previous}
			}()
		}
	}
	openBatteryMenu := func(b *bar.Bar) {
		if bars[b.Output()] != b {
			return
		}
		defer reconcileDemand()
		closeMenus()
		startBattery()
		menuEpoch.Add(1)
		m := batteryMenus[b]
		if m == nil {
			m = menu.New(client, b.Output(), b.Scale(), b.Placement(), b.Faces(), pointer, keyboard,
				func(item menu.Item) {
					action := resolveBatteryAction(item)
					if action.kind == batteryActionNone {
						return
					}
					if action.kind == batteryActionThreshold || action.kind == batteryActionThresholdEnabled {
						sendLatestBatteryAction(batteryThresholdActions, action)
						return
					}
					select {
					case batteryActions <- action:
					default:
					}
				}, func() {
					select {
					case menuCloses <- struct{}{}:
					default:
					}
				})
			m.SetWidth(theme.BatteryMenuWidth)
			m.SetBarInset(theme.MenuBarSideInset)
			m.SetBoxInset(theme.MenuTextIndent)
			m.SetBoxFill(theme.MenuBoxFill)
			batteryMenus[b] = m
		}
		batteryError = ""
		batteryThreshold = batteryClient.Threshold()
		pct, state, ok := batteryClient.Snapshot()
		items := batteryMenuItems(profilesCache, currentProfile, pct, state, ok, batteryThreshold, batteryError)
		m.SetAnchor(moduleCardAnchor(b, bar.ModuleBattery))
		if err := m.Open(menu.Header{}, items); err != nil {
			log.Printf("obar: power menu: %v", err)
			m.Close()
			return
		}
		batteryMenu, batteryMenuBar = m, b
	}
	refreshProfiles := func() {
		if refreshInFlight {
			return
		}
		refreshInFlight = true
		generation := profileListGen
		profileListInFlightGen = generation
		go func() {
			profiles, current, err := powerprofile.List()
			profilesResults <- profilesResult{generation: generation, profiles: profiles, current: current, err: err}
		}()
	}
	ensureProfiles := func() {
		if len(profilesCache) > 0 && time.Since(profilesCachedAt) < profileListTTL {
			return
		}
		refreshProfiles()
	}
	handleBatteryClick := func(b *bar.Bar) {
		if batteryMenu != nil && batteryMenuBar == b && batteryMenu.IsOpen() {
			// Same battery clicked again: toggle the open menu shut.
			closeBatteryMenu()
			return
		}
		// Open immediately with the battery and threshold data already in hand;
		// a missing powerprofilesctl must never hide the charge controls.
		openBatteryMenu(b)
		ensureProfiles()
	}
	invalidateAll := func() {
		for _, b := range bars {
			b.Invalidate()
		}
	}
	// The reusable wakeup exists only while a countdown runs. Paused, idle and
	// awaiting-next stop it, leaving the idle loop with no timer.
	stopTimerWake := func() {
		if timerWake != nil {
			timerWake.Stop()
		}
		timerWakeC = nil
	}
	defer func() {
		if timerWake != nil {
			timerWake.Stop()
		}
	}()
	widestTimerBar := func() int32 {
		if !timerProgress || !demand.enabled[bar.ModuleClock] {
			return 0
		}
		var widest int32
		for _, b := range bars {
			if !b.Visible() {
				continue
			}
			if width := b.PhysicalWidth(); width > widest {
				widest = width
			}
		}
		return widest
	}
	syncTimerWake := func(snapshot timer.Snapshot) {
		if snapshot.State != timer.StateRunning {
			stopTimerWake()
			return
		}
		interval := timerLineWakeInterval(snapshot.Total, snapshot.Remaining, widestTimerBar())
		if timerWake == nil {
			timerWake = time.NewTimer(interval)
		} else {
			timerWake.Reset(interval)
		}
		timerWakeC = timerWake.C
	}
	refreshTimerMenu := func(snapshot timer.Snapshot, force bool) {
		if timerMenu == nil || !timerMenu.IsOpen() {
			return
		}
		if !force && timerMenuShownValid && !timerMenuSnapshotChanged(timerMenuShown, snapshot) {
			return
		}
		timerMenu.SetItems(menu.Header{}, timerMenuItems(snapshot, timerMenuError))
		timerMenuShown = snapshot
		timerMenuShownValid = true
	}
	invalidateTimerLine := func(previous, next *bar.TimerLine) {
		if !demand.enabled[bar.ModuleClock] {
			return
		}
		for _, b := range bars {
			if !b.Visible() {
				continue
			}
			if timerLineChanged(previous, next, b.PhysicalWidth()) {
				b.Invalidate()
			}
		}
	}
	// publishTimerSnapshot stores the new line before any bar repaint so the
	// draw path always observes the state that triggered the invalidation. A
	// caller that repaints every surface itself passes invalidateLine=false.
	publishTimerSnapshot := func(snapshot timer.Snapshot, forceMenu, invalidateLine bool) {
		var previous, next *bar.TimerLine
		if timerProgress {
			next = timerLineFromSnapshot(snapshot)
			previous = timerLine.Swap(next)
		}
		syncTimerWake(snapshot)
		refreshTimerMenu(snapshot, forceMenu)
		if timerProgress && invalidateLine {
			invalidateTimerLine(previous, next)
		}
	}
	// syncTimerPresentation applies a timerProgress or clock-layout change
	// without restarting the controller: it clears or restores the progress line
	// from the current snapshot and recalculates the wake cadence.
	syncTimerPresentation = func() {
		snapshot := timerCtrl.SnapshotNow()
		var next *bar.TimerLine
		if timerProgress {
			next = timerLineFromSnapshot(snapshot)
		}
		previous := timerLine.Swap(next)
		invalidateTimerLine(previous, next)
		syncTimerWake(snapshot)
	}
	settleTimerChange := func() {
		publishTimerSnapshot(timerCtrl.SnapshotNow(), true, true)
	}
	deliverTimerEvent := func(event timer.CompletionEvent) {
		if !event.Completed {
			return
		}
		// Never reuse an earlier toast ID: each explicit-dismissal alarm must
		// stay visible until the user dismisses it.
		_ = localNotify.post(0, timerCompletionContent(event))
	}
	applyTimerControl := func(id string) {
		event, ok := applyTimerAction(timerCtrl, id)
		if !ok {
			return
		}
		timerMenuError = ""
		timerHintActive.Store(false)
		deliverTimerEvent(event)
		settleTimerChange()
	}
	submitTimerInput := func(value string) {
		if err := applyTimerInput(timerCtrl, value); err != nil {
			if timerMenu == nil || timerMenu.InputValue() != value {
				return
			}
			timerMenuError = err.Error()
			timerHintActive.Store(true)
		} else {
			timerMenuError = ""
			timerHintActive.Store(false)
		}
		settleTimerChange()
	}
	enqueueTimerAction := func(action timerActionEvent) {
		select {
		case timerActions <- action:
		default:
		}
	}
	openTimerMenu := func(b *bar.Bar) {
		if bars[b.Output()] != b {
			return
		}
		closeMenus()
		timerMenuError = ""
		timerHintActive.Store(false)
		m := timerMenus[b]
		if m == nil {
			m = menu.New(client, b.Output(), b.Scale(), b.Placement(), b.Faces(), pointer, keyboard,
				func(item menu.Item) {
					// Reset clears the field and any stale hint without closing
					// the card or touching a running timer. Start submits the
					// typed field exactly as Enter would.
					if item.ID == timerResetID {
						m.ClearInput()
						return
					}
					if item.ID == timerStartID {
						enqueueTimerAction(timerActionEvent{input: m.InputValue(), isInput: true})
						return
					}
					enqueueTimerAction(timerActionEvent{id: item.ID})
				},
				func() {
					select {
					case menuCloses <- struct{}{}:
					default:
					}
				})
			m.SetWidth(theme.TimerMenuWidth)
			m.SetMaxHeight(theme.TimerMenuMaxHeight)
			m.SetBarInset(theme.MenuBarSideInset)
			m.SetTextInput(func(value string) {
				enqueueTimerAction(timerActionEvent{input: value, isInput: true})
			}, func(string) {
				// An edit clears a parse hint without waiting for the next
				// Enter. The atomic keeps the keyboard thread off the main
				// loop's string, and a clear is only queued while one is shown.
				if timerHintActive.Load() {
					enqueueTimerAction(timerActionEvent{clearError: true})
				}
			})
			timerMenus[b] = m
		}
		m.SetAnchor(moduleCardAnchor(b, bar.ModuleClock))
		snapshot := timerCtrl.SnapshotNow()
		if err := m.Open(menu.Header{}, timerMenuItems(snapshot, "")); err != nil {
			log.Printf("obar: timer menu: %v", err)
			m.Close()
			return
		}
		timerMenu, timerMenuBar = m, b
		timerMenuShown = snapshot
		timerMenuShownValid = true
	}
	handleTimerClick := func(b *bar.Bar) {
		if timerMenu != nil && timerMenuBar == b && timerMenu.IsOpen() {
			closeTimerMenu()
			return
		}
		openTimerMenu(b)
	}
	aiUsageLabel := func() (percent int, longPercent int, ok bool) {
		value := aiLabel.Load()
		if value == nil {
			return 0, -1, false
		}
		return value.Percent, value.LongPercent, value.OK
	}
	githubUnreadLabel := func() (count int, ok bool, visible bool) {
		value := ghLabel.Load()
		if value == nil {
			return 0, false, false
		}
		return value.Count, value.OK, value.Visible
	}
	facesByScale := make(map[int32]*render.FaceSet)

	var firstFrameOnce sync.Once
	var unnamedOutputOnce sync.Once
	onFirstFrame := func() {
		firstFrameOnce.Do(func() {
			fmt.Printf("first-frame-us=%d\n", time.Since(startedAt).Microseconds())
			// First-run setup clones layoutModules on the main goroutine before
			// probing dependencies off the frame path.
			select {
			case setupStarts <- struct{}{}:
			default:
			}
			// Brightness starts only after the first frame, so a cold start
			// never waits on the sysfs scan.
			select {
			case osdBrightnessStarts <- struct{}{}:
			default:
			}
			// The remembered wallpaper is re-applied now so a restarted bar
			// restores its saved selection.
			select {
			case wallpaperRestoreStarts <- struct{}{}:
			default:
			}
			// The preview cache is filled once, well after the first frame,
			// so startup never competes with a burst of children. The main
			// loop reads the live bars' scales before starting the pass.
			time.AfterFunc(wallpaperWarmDelay, func() {
				select {
				case wallpaperWarmStarts <- struct{}{}:
				default:
				}
			})
		})
	}

	facesFor = func(scale int32) (*render.FaceSet, error) {
		if faces, ok := facesByScale[scale]; ok {
			return faces, nil
		}
		// FreeType cleanup is a finalizer on each *Face, so shared slots
		// also share a single teardown.
		type faceKey struct {
			pattern string
			pixels  int32
		}
		loaded := make(map[faceKey]*render.Face)
		load := func(pattern string, size int32) (*render.Face, error) {
			key := faceKey{pattern, size * scale}
			if face := loaded[key]; face != nil {
				return face, nil
			}
			face, err := render.LoadFace(pattern, float64(key.pixels))
			if err == nil {
				loaded[key] = face
			}
			return face, err
		}
		primary, err := load(theme.WorkspaceFontPattern, theme.FontSize)
		if err != nil {
			return nil, fmt.Errorf("load workspace font: %w", err)
		}
		bold, err := load(theme.ModuleFontPattern, theme.FontSize)
		if err != nil {
			log.Printf("obar: clock font: %v (using regular weight)", err)
			bold = nil
		}
		faces := &render.FaceSet{Primary: primary, Bold: bold}
		fallback, err := load(theme.NerdFontPattern, theme.FontSize)
		if err != nil {
			log.Printf("obar: nerd font fallback: %v (the update glyph will be blank)", err)
		} else {
			faces.Fallback = fallback
			if large, err := load(theme.NerdFontPattern, 16); err == nil {
				faces.Large = large
			}
		}
		// The six module glyphs share a 13 px icon face; the values stay on
		// the 12 px bold face.
		if icon, err := load(theme.NerdFontPattern, theme.ModuleIconSize); err == nil {
			faces.Icon = icon
		} else {
			log.Printf("obar: module icon font: %v (using the 12 px fallback)", err)
		}
		// The media card sets its track text apart from the bar: a 13 px title,
		// an 11 px album line and 10 px times. A failed load leaves the field
		// nil and the card falls back to the 12 px face.
		if title, err := load(theme.ModuleFontPattern, 13); err == nil {
			faces.Title = title
		} else {
			log.Printf("obar: media title font: %v (using 12 px)", err)
		}
		if title, err := load(theme.WorkspaceFontPattern, 13); err == nil {
			faces.TitleRegular = title
		} else {
			log.Printf("obar: 13 px regular font: %v (using 12 px)", err)
		}
		if small, err := load(theme.WorkspaceFontPattern, 11); err == nil {
			faces.Small = small
		} else {
			log.Printf("obar: media album font: %v (using 12 px)", err)
		}
		if tiny, err := load(theme.WorkspaceFontPattern, 10); err == nil {
			faces.Tiny = tiny
		} else {
			log.Printf("obar: media time font: %v (using 12 px)", err)
		}
		if action, err := load(theme.NerdFontPattern, 14); err == nil {
			faces.Action = action
		} else {
			log.Printf("obar: card action font: %v (using 13 px)", err)
		}
		if event, err := load(theme.NerdFontPattern, 12); err == nil {
			faces.EventIcon = event
		} else {
			log.Printf("obar: event icon font: %v (using 13 px)", err)
		}
		if chevron, err := load(theme.NerdFontPattern, theme.TrayChevronSize); err == nil {
			faces.Chevron = chevron
		} else {
			log.Printf("obar: tray chevron font: %v (using 13 px)", err)
		}
		if placeholder, err := load(theme.NerdFontPattern, 24); err == nil {
			faces.Placeholder = placeholder
		} else {
			log.Printf("obar: media placeholder font: %v (using 16 px)", err)
		}
		facesByScale[scale] = faces
		return faces, nil
	}

	addBar := func(output *wl.Output) error {
		if _, exists := bars[output]; exists {
			return nil
		}
		info := output.Snapshot()
		scale := info.Scale
		if scale < 1 {
			scale = 1
		}
		faces, err := facesFor(scale)
		if err != nil {
			return err
		}
		if info.DisplayName == "" {
			unnamedOutputOnce.Do(func() {
				log.Printf("obar: output %d has no connector name; showing all workspaces", output.Name)
			})
		}
		b, err := bar.New(client, output, info, barPlacement, faces, bar.Clients{
			Workspaces:    workspaceSource,
			Battery:       batteryClient,
			Audio:         audioClient,
			Updates:       updateClient,
			System:        systemClient,
			Network:       networkClient,
			Bluetooth:     bluetoothClient,
			BluetoothText: bluetoothTextLabel,
			AIUsage:       aiUsageLabel,
			GitHubUnread:  githubUnreadLabel,
			TimerLine: func() bar.TimerLine {
				if line := timerLine.Load(); line != nil {
					return *line
				}
				return bar.TimerLine{}
			},
			Media:          mediaClient,
			Tray:           trayClient,
			WorkspaceStyle: workspaceStyle,
		}, onFirstFrame)
		if err != nil {
			return fmt.Errorf("bar for output %q: %w", info.DisplayName, err)
		}
		text, labels := displayState.lists()
		b.SetModuleModes(text, labels)
		b.SetLayout(barLayout)
		b.SetTrayDrawer(trayDrawer)
		b.SetMediaCompact(mediaCompact)
		b.SetWorkspaceStyle(workspaceStyle)
		surface := b.LayerSurface().Surface()
		if pointer != nil {
			pointer.OnPointer(surface, wl.PointerHandlers{
				Press: func(x, y int32, button uint32, pressID uint64) {
					pointerEvents <- pointerEvent{
						kind: pointerPress, bar: b, x: x, y: y,
						pressID: pressID, button: button, target: pressTargetFor(b, x, y),
					}
				},
				Motion: func(x, y int32, pressID uint64) {
					select {
					case pointerEvents <- pointerEvent{
						kind: pointerMotion, bar: b, x: x, y: y, pressID: pressID,
					}:
					default:
					}
				},
				Release: func(x, y int32, button uint32, pressID uint64) {
					pointerEvents <- pointerEvent{
						kind: pointerRelease, bar: b, x: x, y: y,
						pressID: pressID, button: button,
					}
				},
				Cancel: func(pressID uint64) {
					pointerEvents <- pointerEvent{kind: pointerCancel, bar: b, pressID: pressID}
				},
			})
			onScroll := func(x, y int32, event wl.ScrollEvent) {
				target, step := classifyBarScroll(b, x, y, event)
				if target == scrollNone {
					return
				}
				select {
				case barScrolls <- barScroll{bar: b, target: target, notches: step}:
				default:
				}
			}
			pointer.OnScroll(surface, onScroll)
			pointer.OnHorizontalScroll(surface, onScroll)
			// Drawer mode expands only while the pointer is inside the group.
			// Every motion is a cheap box check; the atomic and the repaint only
			// change when the answer flips.
			pointer.OnHover(surface, func(x, y int32, inside bool) {
				if inside {
					lastPointerOutput.Store(b.Output().Snapshot().DisplayName)
				}
				b.SetTrayHovered(inside && b.TrayContains(x, y))
			})
		}
		if keyboard != nil {
			// The bar only takes exclusive keyboard focus while a drag is
			// active; Escape there abandons the gesture.
			keyboard.On(surface, func(event wl.KeyEvent) {
				if event.Key != wl.KeyEscape {
					return
				}
				select {
				case escapeCancels <- struct{}{}:
				default:
				}
			})
		}
		bars[output] = b
		resetSystemDisplayBaseline()
		if barHidden {
			b.SetVisible(false)
		}
		notifyServer.SetScale(notificationScale(bars))
		syncAllNotifications()
		return nil
	}
	removeBar := func(output *wl.Output) {
		b, ok := bars[output]
		if !ok {
			return
		}
		if drag.Bar() == b {
			drag.Cancel()
		}
		doubleClick.Cancel()
		osdGroup.Remove(output)
		destroyBarMenus(b)
		if pointer != nil {
			pointer.Forget(b.LayerSurface().Surface())
		}
		if keyboard != nil {
			keyboard.Forget(b.LayerSurface().Surface())
		}
		b.Destroy()
		delete(bars, output)
		resetSystemDisplayBaseline()
		notifyGroup.Remove(output)
		notifyServer.SetScale(notificationScale(bars))
		syncAllNotifications()
	}
	// startBrightness opens the sysfs watch after the first frame and forwards
	// its rare percentage changes to the main select.
	startBrightness := func() {
		if brightnessClient != nil {
			return
		}
		brightnessClient = brightness.New()
		updates := brightnessClient.Updates()
		go func() {
			for percent := range updates {
				select {
				case brightnessUpdates <- percent:
				default:
				}
			}
		}()
	}
	// showOSD resolves the one focused output and draws the capsule there. No
	// answer means no OSD; it is never copied to every output.
	showOSD := func(level osd.Level) bool {
		available := make([]osd.Target, 0, len(bars))
		for output := range bars {
			available = append(available, osd.Target{Output: output, Info: output.Snapshot()})
		}
		focused, _ := workspaceSource.FocusedOutput()
		lastEntered, _ := lastPointerOutput.Load().(string)
		targets := osdTargets(available, focused, lastEntered)
		if len(targets) == 0 {
			return false
		}
		osdGroup.Show(targets, level)
		return true
	}
	// os.Exit skips the deferred Closes, so every fatal path runs this first:
	// the audio child must never outlive the bar.
	shutdown := func() {
		stopSettingsWatch()
		closeIPC()
		closeMenus()
		warmCancel()
		for output := range bars {
			removeBar(output)
		}
		osdGroup.Close()
		notifyGroup.Close()
		notifyServer.Close()
		if brightnessClient != nil {
			brightnessClient.Close()
		}
		volumeBurst.Stop()
		audioClient.Close()
		if updateClient != nil {
			updateClient.Close()
		}
		systemClient.Close()
		if networkClient != nil {
			networkClient.Close()
		}
		if bluetoothClient != nil {
			bluetoothClient.Close()
		}
		replyPendingMedia(errors.New("shutting down"))
		if mediaClient != nil {
			mediaClient.Close()
		}
		if batteryClient != nil {
			batteryClient.Close()
		}
		if clockClient != nil {
			clockClient.Close()
		}
		stopGitHub()
		stopTray()
		wallpaperManager.Close()
		_ = workspaceSource.Close()
	}
	exitWithError := func(err error) {
		log.Printf("obar: %v", err)
		shutdown()
		os.Exit(1)
	}
	// openMenuByName maps one `--menu` name onto the same opener a click uses.
	// A disabled module still opens its card: the layout only hides the bar
	// slot, not the card. Battery reads the profile list first when startup has
	// not filled the cache, so the card never opens with zero rows.
	openMenuByName := func(name string, b *bar.Bar, reply chan<- string) (error, bool) {
		action, ok := cardActionForName(name)
		if !ok {
			return fmt.Errorf("unknown menu %q", name), false
		}
		switch action {
		case cardWiFi:
			openWiFiMenu(b)
		case cardBluetooth:
			openBluetoothMenu(b)
		case cardDisk:
			return openDiskMenu(b), false
		case cardVolume:
			openVolumeMenu(b)
		case cardCPU:
			return openCPUMenu(b), false
		case cardMedia:
			return openMediaMenu(b, reply, name)
		case cardMemory:
			return openMemoryMenu(b), false
		case cardNotifications:
			_, err := openNotifyHistory(b)
			return err, false
		case cardCalendar:
			openCalendarMenu(b)
		case cardTimer:
			openTimerMenu(b)
		case cardAI:
			openAIMenu(b)
		case cardUpdates:
			return openUpdateMenu(b), false
		case cardGitHub:
			openGitHubMenu(b)
		case cardBattery:
			openBatteryMenu(b)
			ensureProfiles()
		case cardLayout:
			openLayoutMenu(b)
		case cardWallpaper:
			if wallpaperMenu != nil && wallpaperMenu.IsOpen() && wallpaperMenuBar == b {
				return nil, false
			}
			openWallpaperMenu(b)
			if wallpaperMenu == nil || !wallpaperMenu.IsOpen() {
				return errors.New("could not open wallpaper"), false
			}
		default:
			return fmt.Errorf("unknown menu %q", name), false
		}
		return nil, false
	}

	currentReloadLive := func() layoutReloadState {
		text, labels := displayState.lists()
		return layoutReloadState{
			BarState:      barState,
			Edge:          barPlacement.Position,
			OSDOverlay:    osdOverlayPos,
			NotifyOverlay: notifyOverlayPos,
			BorderRadius:  borderRadius,
			TimerProgress: timerProgress,
			DiskPaths:     diskPaths,
			MediaPlayer:   mediaPreferred,
			WallpaperDir:  wallpaperDir,
			TextModules:   text,
			LabelModules:  labels,
			Modules:       layoutModules,
		}
	}
	settingsPrevious := currentReloadLive()
	applySettingsReload := func(values settings.Values) {
		live := currentReloadLive()
		next := layoutReloadSettingsState(values)
		plan := planLayoutReload(settingsPrevious, live, next, positionFlagged, flagPosition)
		settingsPrevious = plan.Next
		changes := plan.Changes
		if !changes.any() {
			return
		}
		if changes.BarPosition {
			barState.Position = next.BarState.Position
		}
		if changes.TimerProgress {
			timerProgress = next.TimerProgress
		}
		if changes.WallpaperDir {
			wallpaperDir = next.WallpaperDir
			if len(wallpaperDirFlags) == 0 {
				wallpaperRoots = resolveWallpaperRoots(nil, wallpaperDir)
			}
		}
		if changes.MediaPlayer {
			mediaPreferred = next.MediaPlayer
		}
		repaintAll := false
		if changes.Opacity {
			barState.Opacity = next.BarState.Opacity
			effective := next.BarState.Opacity
			if opacityFlagged {
				effective = opacityValue
			}
			if effective == settings.SurfaceOpacityDimmed {
				theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityDimmed))
			} else {
				theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityOpaque))
			}
			repaintAll = true
		}
		if changes.BorderRadius {
			if values.BorderRadius != nil {
				theme.SetBorderRadius(next.BorderRadius)
			} else {
				theme.SetBorderRadius(-1)
			}
			borderRadius = next.BorderRadius
			repaintAll = true
		}
		if changes.Drawer {
			barState.Drawer = next.BarState.Drawer
			trayDrawer = next.BarState.Drawer
			applyTrayMode()
		}
		if changes.MediaCompact {
			barState.Compact = next.BarState.Compact
			mediaCompact = next.BarState.Compact
			targets := make([]mediaCompactBar, 0, len(bars))
			for _, b := range bars {
				targets = append(targets, b)
			}
			applyMediaCompactMode(targets, mediaCompact)
		}
		if changes.WorkspaceStyle {
			barState.Style = next.BarState.Style
			workspaceStyle = workspaceStyleFromName(next.BarState.Style)
			targets := make([]workspaceStyleBar, 0, len(bars))
			for _, b := range bars {
				targets = append(targets, b)
			}
			applyWorkspaceStyle(targets, workspaceStyle)
		}
		if changes.TextModules || changes.LabelModules {
			displayState = mergeReloadedModuleDisplayState(displayState, next, changes)
			text, labels := displayState.lists()
			for _, b := range bars {
				b.SetModuleModes(text, labels)
				b.Invalidate()
			}
			resetSystemDisplayBaseline()
		}
		if changes.DiskPaths {
			diskPaths = next.DiskPaths
			diskExtraMounts = nil
			diskFolders = nil
			diskFoldersLoaded = false
			diskFoldersCachedAt = time.Time{}
			diskMenuEpoch++
			if diskMenu != nil && diskMenu.IsOpen() && diskMenuBar != nil &&
				bars[diskMenuBar.Output()] == diskMenuBar {
				if diskMountsLoaded {
					header, items := diskMenuItems(diskMounts, diskExtraMounts, diskFolders, len(diskPaths) > 0 && !diskFoldersLoaded)
					diskMenu.SetItems(header, items)
				} else {
					header, items := diskMenuLoadingItems()
					diskMenu.SetItems(header, items)
				}
				requestDiskProbe()
			}
		}
		if changes.OSDOverlay {
			osdOverlayPos = next.OSDOverlay
		}
		if changes.NotifyOverlay {
			notifyOverlayPos = next.NotifyOverlay
		}
		movedEdge := changes.Edge
		if movedEdge {
			drag.Cancel()
			doubleClick.Cancel()
			barPlacement.Position = plan.TargetEdge
		}
		if changes.OSDOverlay || movedEdge {
			osdGroup.SetPlacement(theme.OverlayPlacement{Bar: barPlacement, Position: osdOverlayPos})
		}
		if changes.NotifyOverlay || movedEdge {
			notifyGroup.SetPlacement(theme.OverlayPlacement{Bar: barPlacement, Position: notifyOverlayPos})
			syncAllNotifications()
		}
		if movedEdge {
			for _, other := range bars {
				destroyBarMenus(other)
				other.SetPlacement(barPlacement)
			}
		}
		if changes.Modules {
			applyLayoutModules(next.Modules, layoutEntriesFromModules(next.Modules))
		}
		if changes.MediaPlayer && mediaClient != nil {
			mediaClient.Select(mediaPreferred)
		}
		if changes.TimerProgress && syncTimerPresentation != nil {
			syncTimerPresentation()
		}
		if repaintAll {
			repaintAllSurfaces()
		}
	}

	reconcileDemand()
	for _, output := range client.OutputsSnapshot() {
		if err := addBar(output); err != nil {
			exitWithError(err)
		}
	}
	if len(bars) == 0 {
		exitWithError(errors.New("no outputs found"))
	}

	dispatchErrors := make(chan error, 1)
	go func() {
		for {
			if err := client.Dispatch(); err != nil {
				dispatchErrors <- err
				return
			}
		}
	}()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)

	// Recompute after demand, request or rate-limit changes. Only send a
	// changed schedule, so unrelated events never restart the worker timer.
	syncSystemSampling := func() {
		next := systemSamplingFor(demand)
		if demand.wants(bar.ModuleAI) && aiAvailable && !aiUsageInFlight {
			next.WakeAt = aiLastAttempt.Add(aiRefreshInterval)
		}
		if demand.wants(bar.ModuleGitHub) && ghAvailable && ghEnabledFlag && ghAuthenticated {
			scheduleGitHub := func(at time.Time) {
				if at.Before(githubRateLimitedUntil) {
					at = githubRateLimitedUntil
				}
				if next.WakeAt.IsZero() || at.Before(next.WakeAt) {
					next.WakeAt = at
				}
			}
			if !githubInFlight {
				scheduleGitHub(githubNextPoll(githubLastAttempt, githubLastSuccess, githubPollInterval))
			}
			if !githubProfileInFlight {
				scheduleGitHub(githubNextPoll(githubProfileAttempt, githubProfileSuccess, githubProfileInterval))
			}
		}
		if next != lastAppliedSampling {
			systemClient.SetSampling(next)
			lastAppliedSampling = next
		}
	}

	for {
		syncSystemSampling()
		select {
		case _, ok := <-settingsUpdates:
			if !ok {
				settingsUpdates = nil
				continue
			}
			values, err := settings.LoadReload()
			if err != nil {
				log.Printf("obar: settings reload: %v", err)
				continue
			}
			applySettingsReload(values)
		case <-bluetoothScanTimerC:
			// The bounded session reached its 15 s: release obar's discovery
			// session off the dispatch. The rows the scan found stay visible.
			stopBluetoothScanTimer()
			stopBluetoothScan(false)
		case <-wallpaperWarmStarts:
			go startWallpaperWarm(warmCtx, wallpaperCache, previewTool, wallpaperRoots, wallpaperPickerOpen)
		case <-wallpaperRestoreStarts:
			outputs := make([]string, 0, len(bars))
			for _, b := range bars {
				if name := b.Output().Snapshot().DisplayName; name != "" {
					outputs = append(outputs, name)
				}
			}
			go restoreWallpaper(wallpaperManager, wallpaperRoots, wallpaperStatePath, outputs, logWallpaperRestoreOnce)
		case <-workspaceSource.Updates():
			if demand.enabled[bar.ModuleWorkspaces] {
				invalidateAll()
			}
		case <-clockUpdates:
			if demand.enabled[bar.ModuleClock] {
				invalidateAll()
			}
		case action := <-timerActions:
			switch {
			case action.clearError:
				timerHintActive.Store(false)
				if timerMenuError != "" {
					timerMenuError = ""
					refreshTimerMenu(timerCtrl.SnapshotNow(), true)
				}
			case action.isInput:
				submitTimerInput(action.input)
			default:
				applyTimerControl(action.id)
			}
		case <-timerWakeC:
			// The reusable wakeup exists only while a countdown runs. Advance
			// the state machine once, publish the new progress line before any
			// repaint, and rebuild the open card only when its view changed.
			timerWakeC = nil
			event, _ := timerCtrl.TickNow()
			deliverTimerEvent(event)
			publishTimerSnapshot(timerCtrl.SnapshotNow(), false, true)
		case <-osdBrightnessStarts:
			startBrightness()
		case <-setupStarts:
			go firstRunSetup(notifyServer.Owns, notifyManager, setupModules(layoutModules, ghEnabledFlag), deps.Clients{
				AI:     aiClient,
				GitHub: ghClient,
			})
		case percent := <-brightnessUpdates:
			showOSD(osdBrightnessLevel(percent))
		case <-osdVolumeReady:
			percent, muted, ok := audioClient.Snapshot()
			if level, changed := volumeTrigger.Apply(osdVolumeLevel(percent, muted), ok); changed {
				showOSD(level)
			}
		case sequence := <-osdHides:
			osdGroup.HideIfCurrent(sequence)
		case <-notifyUpdates:
			if !notifyServer.Owns() {
				closeNotifyHistoryMenu()
			}
			syncAllNotifications()
		case event := <-notifyEvents:
			applyNotificationEvent(notifyManager, notifyGroup, event, func(id uint32) {
				if page, ok := githubToastURLs[id]; ok {
					delete(githubToastURLs, id)
					openGitHubPage(page)
				}
			}, func(output *wl.Output) {
				b := bars[output]
				if b == nil {
					return
				}
				if notifyHistoryMenu != nil && notifyHistoryMenu == notifyHistoryMenus[b] && notifyHistoryMenu.IsOpen() {
					refreshNotifyCenter()
					return
				}
				_, _ = openNotifyHistory(b)
			})
			syncAllNotifications()
		case action := <-notifyCenterActions:
			if action.delete {
				if id, ok := notifyCenterActiveID(action.id); ok {
					if notifyManager.DismissActiveWithoutHistory(id) {
						syncAllNotifications()
					}
					continue
				}
				if entryID, ok := notifyHistoryEntryID(action.id); ok {
					if notifyManager.DeleteHistory(entryID) {
						refreshNotifyCenter()
					}
				}
				continue
			}
			switch action.id {
			case notifyCenterDNDID:
				notifyManager.ToggleDND()
				syncAllNotifications()
				continue
			case notifyCenterClearID:
				notifyManager.ClearAll()
				syncAllNotifications()
				continue
			}
			if id, ok := notifyCenterActiveID(action.id); ok {
				if page, ok := githubToastURLs[id]; ok {
					delete(githubToastURLs, id)
					openGitHubPage(page)
				}
				if !notifyManager.Activate(id, "default") {
					notifyManager.Dismiss(id, notify.ReasonDismissed)
				}
				syncAllNotifications()
				continue
			}
			if id, ok := notifyHistoryEntryID(action.id); ok {
				if _, restored := notifyManager.RestoreID(id); restored {
					syncAllNotifications()
				}
			}
		case <-resumeUpdates:
			// A suspend can stretch the usage report past the 5-minute tick;
			// refresh it once on resume through the normal one-in-flight and
			// 60 s floor path.
			requestAIUsage(true)
			// A countdown that elapsed while the machine slept completes on
			// wake: Tick compares the deadline against the current clock, so
			// the persistent toast appears immediately.
			event, _ := timerCtrl.TickNow()
			deliverTimerEvent(event)
			publishTimerSnapshot(timerCtrl.SnapshotNow(), false, false)
			invalidateAll()
		case <-batteryUpdates:
			if demand.enabled[bar.ModuleBattery] {
				invalidateAll()
			}
			refreshBatteryMenu()
		case <-audioClient.Updates():
			// The snapshot is already the fetched value when Updates fires, so
			// apply it now: the first change of a burst shows with no coalesce
			// delay. The 16 ms burst below still folds any extra events into
			// at most one more in-place repaint (usually a no-op).
			percent, muted, ok := audioClient.Snapshot()
			if level, changed := volumeTrigger.Apply(osdVolumeLevel(percent, muted), ok); changed {
				showOSD(level)
			}
			if volumeMenu != nil {
				// A sink change triggered by the wheel over the bar must not
				// leave an old hover or slider state on the card.
				volumeMenu.ClearHover()
			}
			// Source, device and stream updates affect the card independently.
			if demand.enabled[bar.ModuleVolume] {
				text := displayState.mode("volume") == modules.ModeText
				previous := volumeDisplayFrom(lastSinkPercent, lastSinkMuted, lastSinkOK, text)
				if volumeDisplayFrom(percent, muted, ok, text) != previous {
					invalidateAll()
				}
			}
			lastSinkPercent, lastSinkMuted, lastSinkOK = percent, muted, ok
			refreshVolumeMenu()
			volumeBurst.Schedule(func() {
				select {
				case osdVolumeReady <- struct{}{}:
				default:
				}
			})
		case <-audioClient.DeviceChanges():
			// One dedicated toast per default: a burst coalesces to the newest
			// change per kind, so rapid switches replace in place instead of
			// stacking near-identical cards.
			for _, change := range audioClient.TakeDeviceChanges() {
				if change.Kind == audio.SourceDevice {
					audioInputToastID, _ = notifyAudioDeviceChanged(localNotify, audioInputToastID, change)
				} else {
					audioOutputToastID, _ = notifyAudioDeviceChanged(localNotify, audioOutputToastID, change)
				}
			}
		case <-updatesUpdates:
			if demand.enabled[bar.ModuleUpdates] {
				invalidateAll()
			}
			refreshUpdateMenu()
		case <-systemClient.Updates():
			currentSystemDisplay := systemDisplayStateFor(systemClient.Snapshot(), barLayout, displayState, activeBarFaces(bars))
			systemDrawn := demand.enabled[bar.ModuleCPU] || demand.enabled[bar.ModuleMemory] ||
				demand.enabled[bar.ModuleDisk] || demand.enabled[bar.ModuleRecording]
			if systemDrawn {
				if systemDisplay.shouldRepaint(currentSystemDisplay) {
					invalidateAll()
				}
			} else {
				systemDisplay.reset()
			}
			now := time.Now()
			if now.Sub(aiLastAttempt) >= aiRefreshInterval {
				requestAIUsage(false)
			}
			if githubNotificationsDue(githubLastAttempt, githubLastSuccess, now, githubPollInterval) {
				requestGitHubNotifications(false, false)
			}
			if githubProfileDue(githubProfileAttempt, githubProfileSuccess, now) {
				requestGitHubProfile(false)
			}
			// An open AI card follows the existing 2 s tick so its reset
			// countdown stays current; SetItems skips unchanged rows.
			refreshAIMenu()
			// The memory card samples /proc on the same tick, strictly while it
			// is open; a closed card leaves the idle loop untouched.
			refreshMemoryMenu()
			// An open media card follows the existing 2 s tick; a closed one
			// owns no read and no timer.
			if mediaMenu != nil {
				requestMediaPosition()
			}
			// The CPU card's only per-tick work is starting one background
			// sample. It is skipped while the previous read is still in flight,
			// and a closed card starts nothing.
			if cpuMenu != nil && cpuMenu.IsOpen() {
				if !cpuRefreshInFlight {
					startCPUTickRefresh(cpuSample, cpuSampleValid)
				}
			} else if cpuMenu != nil {
				closeCPUMenu()
			}
		case <-networkUpdates:
			if demand.enabled[bar.ModuleWiFi] {
				invalidateAll()
			}
		case <-bluetoothUpdates:
			previous := bluetoothSnapshot
			bluetoothSnapshot = bluetoothClient.Snapshot()
			if bluetoothMenu != nil && bluetoothMenu.IsOpen() {
				if bluetoothSnapshot.Discovering {
					bluetoothScanned = true
				}
				switch {
				case !bluetoothSnapshot.Present:
					// The adapter went away: release the session and its bound
					// without waiting for another event.
					stopBluetoothDiscovery(false)
				case !bluetoothSnapshot.Powered:
					if previous.Powered || bluetoothScanTimer != nil {
						// A powered-off adapter has no live results to retain.
						bluetoothScanned = false
						stopBluetoothDiscovery(false)
					}
				case !previous.Powered:
					// The radio's powered confirmation arrived while the card
					// is open; run the same audio/cooldown-aware auto check.
					maybeAutoStartBluetoothDiscovery()
				}
			}
			syncBluetoothScanTimer()
			refreshBluetoothMenu()
			if demand.enabled[bar.ModuleBluetooth] {
				invalidateAll()
			}
		case client := <-mediaReadyUpdates:
			if client != mediaClient {
				continue
			}
			mediaReady = true
			if mediaPendingOpen {
				b := mediaPendingBar
				expired := !mediaPendingDeadline.IsZero() && time.Now().After(mediaPendingDeadline)
				mediaPendingOpen, mediaPendingBar = false, nil
				switch {
				case expired:
					replyPendingMedia(errors.New("timed out"))
				case b != nil && bars[b.Output()] == b:
					track, err := selectedMedia(mediaClient)
					if err == nil {
						err = showMediaMenu(b, track)
					}
					replyPendingMedia(err)
				default:
					replyPendingMedia(errors.New("output removed"))
				}
				reconcileDemand()
			}
		case <-mediaUpdates:
			if demand.enabled[bar.ModuleMedia] {
				invalidateAll()
			}
			if mediaMenu != nil {
				if mediaCurrentPage == mediaPlayersPage {
					mediaMenu.SetItems(menu.Header{}, mediaPlayerRows(mediaClient.Players(), mediaPreferred))
				} else {
					refreshMediaMenu()
				}
				requestMediaPosition()
			}
		case <-mediaReselections:
			if demand.enabled[bar.ModuleMedia] {
				invalidateAll()
			}
			if mediaPendingMain {
				mediaPendingMain = false
				showMediaPage(mediaMainPage)
			}
			if mediaMenu != nil && mediaMenu.IsOpen() && mediaCurrentPage == mediaPlayersPage {
				mediaMenu.SetItems(menu.Header{}, mediaPlayerRows(mediaClient.Players(), mediaPreferred))
			}
		case <-trayUpdates:
			if demand.enabled[bar.ModuleTray] {
				invalidateAll()
			}
		case submit := <-promptSubmits:
			go func(submit promptSubmit) {
				activePath, err := network.ActivateWiFiWithPassword(submit.target, submit.password)
				if err == nil {
					err = network.WaitWiFiActivation(activePath)
				}
				promptResults <- promptResult{menu: submit.menu, token: submit.token, err: err}
			}(submit)
		case result := <-promptResults:
			if result.menu == wifiMenu && result.token == result.menu.PromptToken() && result.menu.PromptActive() {
				if result.err != nil {
					if errors.Is(result.err, network.ErrWrongPassword) {
						result.menu.PromptError("wrong password")
					} else {
						result.menu.PromptError("could not connect")
					}
				} else {
					result.menu.CancelPrompt()
				}
			}
		case activation := <-wifiActivations:
			if activation.err == nil {
				continue
			}
			log.Printf("obar: wifi connect: %v", activation.err)
			if errors.Is(activation.err, network.ErrWrongPassword) && wifiMenu != nil && wifiMenu.IsOpen() {
				m := wifiMenu
				target := activation.network
				m.ShowPrompt(string(target.APPath), target.SSID, func(password string) {
					select {
					case promptSubmits <- promptSubmit{menu: m, token: m.PromptToken(), target: target, password: password}:
					default:
					}
				})
				m.PromptError("wrong password")
			}
		case forget := <-wifiForgets:
			go func(target network.WiFiNetwork) {
				wifiForgetResults <- network.ForgetWiFi(target)
			}(forget.network)
		case err := <-wifiForgetResults:
			if err != nil {
				log.Printf("obar: wifi forget: %v", err)
				continue
			}
			if wifiMenu != nil && wifiMenu.IsOpen() {
				stopWiFiSession()
				startWiFiSession()
			}
		case update := <-wifiUpdates:
			if update.generation != wifiGeneration {
				continue
			}
			wifiSnapshot = update.snapshot
			if wifiMenu != nil && wifiMenu.IsOpen() {
				header, items := wifiMenuItems(wifiSnapshot)
				wifiMenu.SetItems(header, items)
			}
		case item := <-bluetoothSelects:
			handleBluetoothSelect(item)
		case path := <-bluetoothForgetConfirms:
			bt := bluetoothClient
			if bt == nil {
				continue
			}
			runBluetoothAction(path, "forgetting…", "forget", func() error {
				return bt.Forget(path)
			})
		case result := <-bluetoothResults:
			delete(bluetoothPending, result.path)
			if result.countsOp && bluetoothOpsInFlight > 0 {
				bluetoothOpsInFlight--
			}
			if result.verb == "scan" || result.verb == "scan-stop" {
				if bluetoothClient != nil {
					bluetoothSnapshot = bluetoothClient.Snapshot()
				}
				syncBluetoothScanTimer()
			}
			if result.err != nil {
				// Automatic scan/stop failures stay quiet in the card; manual
				// refresh actions report their own failure inline.
				if (result.verb != "scan" && result.verb != "scan-stop") || result.manual {
					bluetoothError = bluetoothFailureMessage(result.verb)
				}
				logBluetoothOnce(result.err)
			} else {
				bluetoothError = ""
			}
			refreshBluetoothMenu()
			reconcileDemand()
		case result := <-bluetoothAgentOpens:
			if result.err != nil || result.agent == nil {
				if result.agent != nil {
					result.agent.Close()
				}
				// Pairing still works through the client; only the agent's
				// confirmation prompts are missing.
				if result.err != nil {
					logBluetoothOnce(result.err)
				}
				continue
			}
			// The card may have closed or been replaced while the agent was
			// registering; a stale agent is dropped instead of adopted.
			if bluetoothMenu == nil || bluetoothMenu != result.menu ||
				!bluetoothMenu.IsOpen() || result.epoch != menuEpoch.Load() ||
				bluetoothMenuBar != result.bar || bars[result.bar.Output()] != result.bar {
				result.agent.Close()
				continue
			}
			bluetoothAgent = result.agent
			startBluetoothAgentForwarders(result.agent)
		case request := <-bluetoothAgentRequests:
			if bluetoothMenu == nil || !bluetoothMenu.IsOpen() {
				request.Reject()
				continue
			}
			// A request never overwrites a confirmation or prompt that is
			// still waiting for the owner: the first BlueZ call would be
			// orphaned.
			if bluetoothMenu.ConfirmActive() || bluetoothMenu.PromptActive() {
				request.Reject()
				continue
			}
			card := bluetoothMenu
			name := bluetoothDeviceName(bluetoothSnapshot, request.Device)
			accept := func() { request.Accept("") }
			reject := func() { request.Reject() }
			switch request.Kind {
			case bluetooth.RequestConfirmation:
				card.ShowConfirmDetail("pair with "+name+"?", "code "+request.Code, "pair", accept, reject)
			case bluetooth.RequestAuthorization:
				card.ShowConfirmDetail("pair with "+name+"?", "", "pair", accept, reject)
			case bluetooth.RequestPinCode:
				card.ShowPinPrompt("pair with "+name+"?", 16,
					func(secret string) { request.Accept(secret) }, reject)
			case bluetooth.RequestPasskey:
				card.ShowPinPrompt("pair with "+name+"?", 6,
					func(secret string) { request.Accept(secret) }, reject)
			case bluetooth.AuthorizeService:
				card.ShowConfirmDetail("allow "+bluetoothServiceName(request.Service)+"?", "", "allow", accept, reject)
			default:
				request.Reject()
			}
		case notice := <-bluetoothNotices:
			if bluetoothMenu == nil || !bluetoothMenu.IsOpen() {
				continue
			}
			// A notice never covers a request that still needs an answer.
			if bluetoothMenu.ConfirmActive() || bluetoothMenu.PromptActive() {
				continue
			}
			detail := "code " + notice.Code
			if notice.Entered > 0 {
				detail += fmt.Sprintf(" · %d of 6", notice.Entered)
			}
			bluetoothMenu.ShowNotice("pair with "+bluetoothDeviceName(bluetoothSnapshot, notice.Device)+"?", detail)
		case result := <-memoryDetailResults:
			memoryRefreshInFlight = false
			if memoryMenu == nil || !memoryMenu.IsOpen() || result.epoch != memoryMenuEpoch {
				// A newer open owns the card; fetch again for it rather than
				// painting a reading taken for the previous epoch.
				if memoryMenu != nil && memoryMenu.IsOpen() {
					requestMemoryDetail()
				}
				continue
			}
			if result.err != nil {
				log.Printf("obar: memory menu: %v", result.err)
			}
			memoryDetail, memoryDetailOK = result.detail, result.err == nil
			header, items := memoryMenuItems(memoryDetail, memoryDetailOK)
			memoryMenu.SetItems(header, items)
		case <-menuCloses:
			// Close events can coalesce or arrive after a card has reopened.
			closeMenuBatch(false)
			reconcileDemand()
		case result := <-diskMountResults:
			if result.epoch == diskMenuEpoch {
				if result.hasMounts {
					diskMounts, diskMountsLoaded = result.mounts, true
				}
				if result.hasExtraMounts {
					diskExtraMounts = result.extraMounts
				}
				if result.hasFolders {
					diskFolders, diskFoldersLoaded = result.folders, true
					if result.foldersScanned {
						diskFoldersCachedAt = time.Now()
					}
				}
				if diskMenu != nil && diskMenu.IsOpen() && diskMenuBar != nil &&
					bars[diskMenuBar.Output()] == diskMenuBar {
					header, items := diskMenuItems(diskMounts, diskExtraMounts, diskFolders, len(diskPaths) > 0 && !diskFoldersLoaded)
					diskMenu.SetItems(header, items)
				}
			}
			if result.done {
				diskRefreshInFlight = false
				if diskRefreshQueued {
					diskRefreshQueued = false
					startDiskProbe()
				}
			}
		case change := <-layoutChanges:
			settleLayoutNow(change.entries)
		case intent := <-wallpaperApplyIntents:
			if !acceptWallpaperApplyIntent(intent, wallpaperGeneration, wallpaperMenu) {
				continue
			}
			outputs := make([]string, 0, len(bars))
			for _, other := range bars {
				if name := other.Output().Snapshot().DisplayName; name != "" {
					outputs = append(outputs, name)
				}
			}
			if len(outputs) == 0 {
				if intent.picker != nil {
					intent.picker.SetWallpaperError("could not apply wallpaper")
				}
				wallpaperApplyFailureOnce.Do(func() {
					log.Printf("obar: wallpaper: no output connector to apply to")
				})
				continue
			}
			if !wallpaperApplyGate.begin() {
				continue
			}
			seq := wallpaperAppliedTracker.nextSeq()
			previous := wallpaperAppliedTracker.path
			go applyWallpaper(wallpaperManager, wallpaperStatePath, intent.generation, seq, outputs, intent.path, previous, wallpaperApplies)
		case result := <-wallpaperScans:
			if result.generation != wallpaperGeneration || wallpaperMenu == nil || !wallpaperMenu.IsOpen() {
				continue
			}
			if len(result.files) > 0 {
				wallpaperFiles = append(wallpaperFiles, result.files...)
			}
			if !result.done {
				continue
			}
			// Publish the completed list in one step so the initial random
			// centre is uniform over every file, not just the first page.
			if len(wallpaperFiles) > 0 {
				wallpaperMenu.AddWallpaperCards(wallpaperMenuCards(wallpaperFiles))
			}
			wallpaperScanCancel = nil
			wallpaperMenu.SetWallpaperScanning(false)
			if result.skipped > 0 {
				wallpaperSkipOnce.Do(func() {
					log.Printf("obar: wallpaper scan skipped %d files (unreadable or over 24 MP)", result.skipped)
				})
			}
			if result.err != nil {
				wallpaperScanFailureOnce.Do(func() {
					log.Printf("obar: wallpaper scan: %v", result.err)
				})
				if len(wallpaperFiles) == 0 {
					wallpaperMenu.SetWallpaperEmpty("wallpaper directory missing")
				}
			}
		case result := <-wallpaperThumbs:
			if result.generation != wallpaperGeneration || wallpaperMenu == nil || !wallpaperMenu.IsOpen() {
				continue
			}
			if result.err != nil {
				wallpaperThumbFailureOnce.Do(func() {
					log.Printf("obar: wallpaper preview: %v", result.err)
				})
				result.image = nil
			}
			wallpaperMenu.SetWallpaperThumbnail(result.need, result.image, result.side)
		case result := <-wallpaperApplies:
			wallpaperApplyGate.finish()
			drainWallpaperApplyIntents(wallpaperApplyIntents)
			if result.err != nil {
				if result.generation == wallpaperGeneration && wallpaperMenu != nil && wallpaperMenu.IsOpen() &&
					result.seq >= wallpaperAppliedTracker.appliedSeq {
					wallpaperMenu.SetWallpaperError("could not apply wallpaper")
				}
				wallpaperApplyFailureOnce.Do(func() {
					log.Printf("obar: wallpaper %v: %v", result.outputs, result.err)
				})
				continue
			}
			// The wallpaper changed even if the picker was closed while the
			// children were starting; ApplyAndSave already recorded the state
			// under the shared mutation lock, so only mirror any write warning.
			logWallpaperStateFailure(result.stateErr, log.Printf)
			if wallpaperAppliedTracker.complete(result.seq, result.path, result.stateErr) {
				for _, picker := range wallpaperMenus {
					if picker.IsOpen() {
						picker.SetWallpaperApplied(result.path)
					}
				}
				wallpaperNotifyID, _ = notifyWallpaperChange(localNotify, wallpaperNotifyID, result.path, result.changed, nil)
			}
			if result.generation == wallpaperGeneration && wallpaperMenu != nil && wallpaperMenu.IsOpen() {
				closeWallpaperMenu()
			}
		case result := <-wallpaperCommandResults:
			wallpaperApplyGate.finish()
			drainWallpaperApplyIntents(wallpaperApplyIntents)
			if result.err != nil {
				continue
			}
			if wallpaperAppliedTracker.complete(result.seq, result.path, result.stateErr) {
				for _, picker := range wallpaperMenus {
					if picker.IsOpen() {
						picker.SetWallpaperApplied(result.path)
					}
				}
				wallpaperNotifyID, _ = notifyWallpaperChange(localNotify, wallpaperNotifyID, result.path, result.changed, nil)
			}
		case result := <-githubAuthResults:
			if result.generation != githubGeneration {
				continue
			}
			githubAuthInFlight = false
			githubAuthChecked = true
			ghAuthenticated = result.authenticated
			if !result.authenticated {
				log.Printf("obar: github: gh is not authenticated; module hidden")
			}
			updateGitHubLabel()
			refreshGitHubMenu()
			if demand.enabled[bar.ModuleGitHub] {
				invalidateAll()
			}
			if result.authenticated && demand.wants(bar.ModuleGitHub) {
				requestGitHubNotifications(true, false)
				requestGitHubProfile(false)
			}
		case result := <-githubNotifications:
			if result.generation != githubGeneration {
				continue
			}
			githubInFlight = false
			now := time.Now()
			if result.err != nil {
				if github.KindOf(result.err) == github.KindRateLimit {
					githubRateLimitedUntil = githubMergeRateLimit(githubRateLimitedUntil,
						githubRateLimitUntil(result.err, now), now)
					// The card-level reset row replaces a second critical row.
					gh.threadsErr = nil
				} else {
					gh.threadsErr = result.err
				}
				switch github.KindOf(result.err) {
				case github.KindAuth:
					ghAuthenticated = false
				case github.KindUnavailable:
					ghAvailable = false
				}
				updateGitHubLabel()
				if demand.enabled[bar.ModuleGitHub] {
					invalidateAll()
				}
				logGitHubOnce(result.err)
			} else {
				gh.threadsErr = nil
				gh.threadsOK = true
				githubRateLimitedUntil = githubClearRateLimitIfExpired(githubRateLimitedUntil, now)
				githubPollInterval = githubPollIntervalNext(githubPollInterval, result.result.PollInterval)
				if !result.result.NotModified {
					gh.threads = result.result.Threads
				}
				githubLastManual = githubManualStamp(githubLastManual, result.result, result.manual, now)
				if result.result.ETag != "" {
					gh.etag = result.result.ETag
				}
				if result.result.LastModified != "" {
					gh.lastModified = result.result.LastModified
				}
				githubLastSuccess = now
				updateGitHubLabel()
				if demand.enabled[bar.ModuleGitHub] {
					invalidateAll()
				}
			}
			refreshGitHubMenu()
		case result := <-githubProfiles:
			if result.generation != githubGeneration {
				continue
			}
			githubProfileInFlight = false
			now := time.Now()
			if result.err != nil {
				gh.activityErr = result.err
				logGitHubOnce(result.err)
				switch github.KindOf(result.err) {
				case github.KindRateLimit:
					githubRateLimitedUntil = githubMergeRateLimit(githubRateLimitedUntil,
						githubRateLimitUntil(result.err, now), now)
				case github.KindAuth:
					ghAuthenticated = false
					updateGitHubLabel()
					if demand.enabled[bar.ModuleGitHub] {
						invalidateAll()
					}
				case github.KindUnavailable:
					ghAvailable = false
					updateGitHubLabel()
					if demand.enabled[bar.ModuleGitHub] {
						invalidateAll()
					}
				}
				// A partial snapshot may still carry usable sections. Apply
				// those without losing cached state, then restore the real
				// error the snapshot helper may have replaced with PartialErr.
				if githubSnapshotUsable(result.snapshot) {
					newEvents := applyGitHubActivitySnapshot(&gh, result.snapshot, now)
					postGitHubActivityToasts(newEvents, now)
					gh.activityErr = result.err
				}
				refreshGitHubMenu()
				continue
			}
			gh.activityErr = nil
			newEvents := applyGitHubActivitySnapshot(&gh, result.snapshot, now)
			postGitHubActivityToasts(newEvents, now)
			githubProfileSuccess = now
			githubRateLimitedUntil = githubClearRateLimitIfExpired(githubRateLimitedUntil, now)
			if result.manual {
				githubLastManual = now
			}
			refreshGitHubMenu()
		case result := <-githubMarkReads:
			if result.generation != githubGeneration {
				continue
			}
			githubMarkReadInFlight = false
			now := time.Now()
			if !applyGitHubMarkReadResult(&gh, result.err) {
				if github.KindOf(result.err) == github.KindRateLimit {
					githubRateLimitedUntil = githubMergeRateLimit(githubRateLimitedUntil,
						githubRateLimitUntil(result.err, now), now)
				}
				logGitHubOnce(result.err)
			} else {
				githubLastSuccess = now
				githubRateLimitedUntil = githubClearRateLimitIfExpired(githubRateLimitedUntil, now)
				updateGitHubLabel()
				if demand.enabled[bar.ModuleGitHub] {
					invalidateAll()
				}
				requestGitHubNotifications(false, false)
			}
			refreshGitHubMenu()
		case res := <-githubThreadReads:
			if res.generation != githubGeneration {
				continue
			}
			if res.err != nil {
				now := time.Now()
				logGitHubOnce(res.err)
				if github.KindOf(res.err) == github.KindRateLimit {
					githubRateLimitedUntil = githubMergeRateLimit(githubRateLimitedUntil,
						githubRateLimitUntil(res.err, now), now)
				}
				gh.markReadErr = res.err
				refreshGitHubMenu()
			}
		case result := <-aiUsageResults:
			if result.generation != aiRequestGeneration {
				// A disabled or superseded module owns no result: the cancel
				// path already cleared the in-flight flag.
				continue
			}
			aiUsageInFlight = false
			if aiRequestCancel != nil {
				aiRequestCancel()
				aiRequestCancel = nil
			}
			if result.err != nil {
				ai.stale = true
				if errors.Is(result.err, aiusage.ErrNoCLI) {
					// A missing binary has no report to keep: the card and the
					// bar read unavailable rather than stale numbers.
					ai.report = aiusage.Report{}
					ai.unavailable = true
					aiAvailable = false
					ai.stale = false
					aiPanelOrder = nil
					updateAILabel()
					if demand.enabled[bar.ModuleAI] {
						invalidateAll()
					}
				}
				logAIFailureOnce(result.err)
			} else {
				ai.report = result.report
				ai.stale, ai.unavailable = false, false
				aiLastSuccess = time.Now()
				// The order is frozen while the card is open; only a card with
				// no panels yet adopts the first order that arrives.
				if len(aiPanelOrder) == 0 {
					aiPanelOrder = aiInitialOrder(ai.report)
				}
				updateAILabel()
				if demand.enabled[bar.ModuleAI] {
					invalidateAll()
				}
			}
			refreshAIMenu()
		case <-aiRefreshes:
			// The footer refresh action intentionally bypasses the 60 s
			// card-open floor; requestAIUsage(false) still honours one-in-flight.
			requestAIUsage(false)
		case result := <-trayMenuOpens:
			if result.session == nil {
				continue
			}
			if result.bar == nil || trayClient == nil ||
				result.generation != trayOpenGeneration.Load() ||
				result.epoch != menuEpoch.Load() ||
				bars[result.bar.Output()] != result.bar {
				result.session.Close()
				continue
			}
			items, _ := buildTrayPage(result.session, nil, false)
			if len(items) == 0 {
				result.session.Close()
				// A provider whose root became empty after load: one fallback.
				trayClient.ContextMenu(result.target, result.x, result.y)
				continue
			}
			closeMenus()
			m := trayMenus[result.bar]
			if m == nil {
				m = menu.New(client, result.bar.Output(), result.bar.Scale(), result.bar.Placement(),
					result.bar.Faces(), pointer, keyboard, handleTraySelect,
					func() {
						select {
						case menuCloses <- struct{}{}:
						default:
						}
					})
				m.SetWidth(theme.TrayMenuWidth)
				m.SetMaxHeight(theme.TrayMenuMaxHeight)
				m.SetBarInset(theme.MenuBarSideInset)
				trayMenus[result.bar] = m
			}
			m.SetAnchorAt(trayCardAnchorLeft(result.iconRight, result.bar.Scale()))
			if err := m.Open(menu.Header{}, items); err != nil {
				log.Printf("obar: tray menu: %v", err)
				m.Close()
				result.session.Close()
				continue
			}
			trayMenu, trayMenuBar, trayMenuTarget = m, result.bar, result.target
			trayMenuSession, trayMenuPath = result.session, nil
			trayMenuLoading = false
			result.bar.SetTrayHoldOpen(true)
			go forwardTrayUpdates(result.session)
		case session := <-trayMenuUpdates:
			if trayClient == nil || session != trayMenuSession || trayMenu == nil || !trayMenu.IsOpen() {
				continue
			}
			trayMenuLoading = false
			showTrayPage(false)
		case choice := <-trayMenuChoices:
			if trayClient == nil || choice.epoch != menuEpoch.Load() || trayMenuSession == nil || trayMenu == nil {
				continue
			}
			if choice.back {
				if len(trayMenuPath) > 0 {
					trayMenuPath = trayMenuPath[:len(trayMenuPath)-1]
				}
				trayMenuLoading = false
				showTrayPage(true)
				continue
			}
			node, ok := trayMenuSession.Item(choice.id)
			if !ok || node.Separator {
				continue
			}
			if node.Submenu {
				if node.Enabled {
					trayMenuPath = append(trayMenuPath, node.ID)
					trayMenuLoading = !trayMenuSession.ShowSubmenu(node.ID)
					showTrayPage(true)
				}
				continue
			}
			if !node.Enabled {
				continue
			}
			// Hand the session to its watch goroutine for the Event call and
			// the close, so the card's own close callback cannot drop the
			// connection first.
			session := trayMenuSession
			card := trayMenu
			if trayMenuBar != nil {
				trayMenuBar.SetTrayHoldOpen(false)
			}
			trayMenu, trayMenuBar, trayMenuSession, trayMenuPath = nil, nil, nil, nil
			trayMenuTarget = tray.Target{}
			trayMenuLoading = false
			trayOpenGeneration.Add(1)
			session.Click(node.ID)
			if card != nil {
				card.Close()
			}
			reconcileDemand()
		case action := <-volumeChoices:
			if volumeMenu == nil || !volumeMenu.IsOpen() || volumeMenuBar == nil {
				continue
			}
			if action.kind == volumeActionDevice {
				audioClient.SetDefaultDevice(action.name, action.deviceKind)
				volumePage = volumeMainPage
			} else {
				volumePage = action.page
			}
			header, items := volume.build(volumePage, volumeMenuBar.Placement().Position, volumeMenuBar.Scale(), volumeMenuBar.Faces())
			volumeMenu.SetPage(header, items, volumeWidth(volumePage))
		case result := <-mediaPositions:
			if result.generation != mediaPositionGeneration || mediaMenu == nil || !mediaMenu.IsOpen() {
				continue
			}
			mediaPositionState = sampleMediaPosition(result.position, result.ok, mediaTrack, time.Now())
			refreshMediaMenu()
		case <-mediaArt.Wake():
			result, ok := mediaArt.Take()
			if !ok {
				continue
			}
			if mediaMenu == nil || !mediaMenu.IsOpen() || mediaMenuBar == nil {
				continue
			}
			visible := mediaCurrentPage == mediaMainPage
			accepted, changed := mediaArt.Accept(result, mediaTrack.TrackGeneration, mediaMenuBar.Scale(), visible)
			if !accepted || !changed {
				continue
			}
			refreshMediaMenu()
		case percent := <-mediaSeeks:
			mc := mediaClient
			if mc == nil || mediaMenu == nil || !mediaMenu.IsOpen() || mediaTrack.Length <= 0 {
				continue
			}
			track := mediaTrack
			position := mediaPositionState
			now := time.Now()
			go func(mc *mpris.Client, track mpris.NowPlaying, percent int, position mediaPosition, now time.Time) {
				target, err := seekMedia(mc, track, position, now, percent)
				mediaSeekResults <- mediaSeekResult{trackID: track.TrackID, target: target, err: err}
			}(mc, track, percent, position, now)
		case result := <-mediaSeekResults:
			if result.err != nil {
				if !errors.Is(result.err, mpris.ErrNoPlayer) && !errors.Is(result.err, errNoMediaPosition) && !errors.Is(result.err, errNoMediaLength) {
					log.Printf("obar: media seek: %v", result.err)
				}
				continue
			}
			if mediaMenu == nil || !mediaMenu.IsOpen() || result.trackID != mediaTrack.TrackID {
				continue
			}
			mediaPositionState.position = result.target
			mediaPositionState.sampledAt = time.Now()
			mediaPositionState.known = true
			refreshMediaMenu()
			requestMediaPosition()
		case command := <-mediaCommands:
			mc := mediaClient
			if mc == nil {
				continue
			}
			go func(mc *mpris.Client, command mediaCommand) {
				mediaActionResults <- runMediaCommand(mc, command)
			}(mc, command)
		case page := <-mediaPages:
			showMediaPage(page)
		case key := <-mediaPlayerChoices:
			if mediaMenu == nil || !mediaMenu.IsOpen() {
				continue
			}
			if err := settings.SaveMediaPlayer(key); err != nil {
				mediaSettingFailureOnce.Do(func() {
					log.Printf("obar: media player setting: %v", err)
				})
			}
			mediaPreferred = key
			mediaClient.Select(key)
			mediaPendingMain = true
		case err := <-mediaActionResults:
			if err != nil && !errors.Is(err, mpris.ErrNoPlayer) {
				log.Printf("obar: media: %v", err)
			}
			if mediaMenu != nil && mediaMenu.IsOpen() {
				refreshMediaMenu()
				requestMediaPosition()
			}
		case result := <-cpuSamples:
			// A result from an earlier open is stale: its epoch no longer
			// matches, so it never touches the current card or in-flight flag.
			if result.epoch != cpuSampleEpoch {
				continue
			}
			cpuRefreshInFlight = false
			if cpuMenu == nil || !cpuMenu.IsOpen() {
				continue
			}
			if result.err != nil {
				cpuSampleFailureOnce.Do(func() {
					log.Printf("obar: cpu menu: %v", result.err)
				})
				// The first read failed: stop the sampling line so the card
				// says "idle" instead of waiting forever. A later tick retries.
				if cpuSampling {
					cpuSampling = false
					cpuMenu.SetItems(menu.Header{}, cpuMenuItems(systemClient.Snapshot(), nil,
						result.load, result.loadOK, result.tempC, result.tempOK, nil, false))
				}
				continue
			}
			cpuSampling = false
			if result.sampleValid {
				cpuSample = result.lastSample
				cpuSampleValid = true
			}
			cpuMenu.SetItems(menu.Header{}, cpuMenuItems(systemClient.Snapshot(),
				result.cores, result.load, result.loadOK, result.tempC, result.tempOK, result.procs, false))
		case event := <-pointerEvents:
			switch event.kind {
			case pointerPress:
				if bars[event.bar.Output()] != event.bar || !event.bar.Visible() {
					continue
				}
				if drag.Pending() || drag.Dragging() {
					// A fresh left press means the previous release never
					// arrived. Drop the stale gesture instead of blocking every
					// later press; other buttons are ignored mid-drag.
					if event.button != wl.BtnLeft {
						continue
					}
					drag.Cancel()
				}
				// Only a plain left press on empty background can be half of
				// the opacity gesture; any other press replaces the record.
				if !opacityClickCandidate(event.button, event.target, event.bar.DragAllowed(event.x, event.y)) {
					doubleClick.Cancel()
				}
				if id, isLabel, ok := moduleDisplayTarget(event.target, event.button); ok {
					toggleModuleDisplay(id, isLabel)
					continue
				}
				switch event.target {
				case targetTray:
					if trayClient == nil {
						continue
					}
					target, ok := event.bar.TrayItemAt(event.x, event.y)
					switch trayPressActionFor(event.button, target, ok) {
					case trayPressToggleMode:
						closeMenus()
						drawer := toggleTrayMode()
						settleTrayMode(&barState, drawer, barStateSaves)
						applyTrayMode()
					case trayPressActivate:
						closeMenus()
						if client := trayClient; client != nil {
							client.Activate(target, event.x, event.y)
						}
					case trayPressMenu:
						sameMenu := trayMenu != nil && trayMenuBar == event.bar && trayMenu.IsOpen() &&
							trayMenuTarget.Service == target.Service && trayMenuTarget.Path == target.Path
						iconRight := int32(0)
						if hit, ok := event.bar.TrayIconHitAt(event.x, event.y); ok {
							iconRight = hit.Right
						}
						closeMenus()
						if !sameMenu {
							requestTrayMenu(event.bar, target, event.x, event.y, iconRight)
						}
					case trayPressNone:
						// A left press on the drawer chevron or a gap closes an
						// open card; nothing starts a drag.
						if event.button == wl.BtnLeft {
							closeMenus()
						}
					}
				case targetWorkspaces:
					switch event.button {
					case wl.BtnLeft:
						if workspace, ok := event.bar.WorkspaceAt(event.x, event.y); ok {
							closeMenus()
							if id, focus := workspaceFocusID(event.button, workspace); focus {
								workspacesauto.RequestFocus(workspaceSource, id)
							}
						}
					case wl.BtnMiddle:
						closeMenus()
						style := toggleWorkspaceStyle()
						targets := make([]workspaceStyleBar, 0, len(bars))
						for _, b := range bars {
							targets = append(targets, b)
						}
						applyWorkspaceStyle(targets, style)
						settleWorkspaceStyle(&barState, workspaceStyleName(style), barStateSaves)
					}
				case targetRecording:
					if event.button == wl.BtnLeft {
						closeMenus()
						go stopOrRunRecording()
					}
				case targetMemory:
					if event.button == wl.BtnLeft {
						handleMemoryClick(event.bar)
					}
				case targetBattery:
					if event.button == wl.BtnLeft {
						handleBatteryClick(event.bar)
					}
				case targetVolume:
					if event.button == wl.BtnRight {
						closeMenus()
						audioClient.ToggleMute()
					}
					if event.button == wl.BtnLeft {
						handleVolumeClick(event.bar)
					}
				case targetBluetooth:
					if event.button == wl.BtnLeft {
						handleBluetoothClick(event.bar)
					}
				case targetDisk:
					if event.button == wl.BtnLeft {
						handleDiskClick(event.bar)
					}
				case targetWiFi:
					if event.button == wl.BtnLeft {
						handleWiFiClick(event.bar)
					}
				case targetCPU:
					// Middle-click on the CPU module still toggles its icon/text
					// mode in textToggleTarget before this switch runs.
					if event.button == wl.BtnLeft {
						handleCPUClick(event.bar)
					}
				case targetAI:
					if event.button == wl.BtnLeft {
						handleAIClick(event.bar)
					}
				case targetUpdates:
					if event.button == wl.BtnLeft {
						handleUpdateClick(event.bar)
					}
				case targetGitHub:
					if event.button == wl.BtnLeft {
						handleGitHubClick(event.bar)
					}
				case targetMedia:
					switch mediaPressActionFor(event.button) {
					case mediaPressCard:
						handleMediaClick(event.bar)
					case mediaPressPlayPause:
						// One-shot play/pause on the label, no card.
						if _, ok := mediaClient.NowPlaying(); ok {
							select {
							case mediaCommands <- mediaCommandPlayPause:
							default:
							}
						}
					case mediaPressToggleLabel:
						targets := make([]mediaCompactBar, 0, len(bars))
						for _, b := range bars {
							targets = append(targets, b)
						}
						compact := toggleMediaCompact()
						applyMediaCompactMode(targets, compact)
						settleMediaCompact(&barState, compact, barStateSaves)
					}
				case targetClock:
					switch event.button {
					case wl.BtnLeft:
						handleCalendarClick(event.bar)
					case wl.BtnRight:
						_, _ = openNotifyHistory(event.bar)
					case wl.BtnMiddle:
						handleTimerClick(event.bar)
					}
				default:
					open := layoutMenus[event.bar] != nil && layoutMenus[event.bar].IsOpen()
					switch layoutEditorGestureFor(event.button,
						event.bar.DragAllowed(event.x, event.y), open) {
					case layoutEditorClose:
						closeLayoutMenuOn(event.bar)
						continue
					case layoutEditorOpen:
						openLayoutMenu(event.bar)
						continue
					}
					if wallpaperPickerPress(event.button, event.bar.DragAllowed(event.x, event.y)) {
						if wallpaperMenu != nil && wallpaperMenuBar == event.bar && wallpaperMenu.IsOpen() {
							closeWallpaperMenu()
						} else {
							openWallpaperMenu(event.bar)
						}
						continue
					}
					if event.button == wl.BtnLeft {
						// A press that closes an open menu is consumed: the
						// next press-hold can start a drag.
						menuWasOpen := onlyDismissedCard(
							batteryMenu != nil && batteryMenu.IsOpen(),
							wifiMenu != nil && wifiMenu.IsOpen(),
							trayMenu != nil && trayMenu.IsOpen(),
							volumeMenu != nil && volumeMenu.IsOpen(),
							mediaMenu != nil && mediaMenu.IsOpen(),
							bluetoothMenu != nil && bluetoothMenu.IsOpen(),
							diskMenu != nil && diskMenu.IsOpen(),
							calendarMenu != nil && calendarMenu.IsOpen(),
							aiMenu != nil && aiMenu.IsOpen(),
							updateMenu != nil && updateMenu.IsOpen(),
							layoutMenu != nil && layoutMenu.IsOpen(),
							wallpaperMenu != nil && wallpaperMenu.IsOpen(),
							githubMenu != nil && githubMenu.IsOpen(),
							notifyHistoryMenu != nil && notifyHistoryMenu.IsOpen(),
							memoryMenu != nil && memoryMenu.IsOpen(),
							cpuMenu != nil && cpuMenu.IsOpen(),
							timerMenu != nil && timerMenu.IsOpen())
						closeMenus()
						if !menuWasOpen && event.bar.DragAllowed(event.x, event.y) {
							drag.Press(event.bar, event.x, event.y, event.pressID)
						} else {
							// A press consumed by closing a card is not a
							// plain click and cannot pair with an earlier one.
							doubleClick.Cancel()
						}
					}
				}
			case pointerMotion:
				if !event.bar.Visible() || drag.Bar() != event.bar || drag.PressID() != event.pressID {
					continue
				}
				if drag.Motion(event.x, event.y, event.pressID) {
					doubleClick.Cancel()
					closeMenus()
				}
			case pointerRelease:
				if !event.bar.Visible() || drag.Bar() != event.bar || drag.PressID() != event.pressID {
					continue
				}
				_, edge, changed, committed := drag.Release(event.x, event.y, event.pressID)
				if !committed {
					// A plain left click that never became a drag can pair
					// with the previous one; the second release toggles.
					if event.button == wl.BtnLeft &&
						doubleClick.Click(event.bar, event.x, event.y, time.Now()) {
						opacity := toggleSurfaceOpacity()
						repaintAllSurfaces()
						settleSurfaceOpacity(&barState, opacity, barStateSaves)
					}
					continue
				}
				if changed {
					doubleClick.Cancel()
					settleBarEdge(&barState, edge, barStateSaves)
					barPlacement.Position = edge
					// The OSD and toasts follow the bar edge while keeping
					// their own auto or explicit overlay position; a visible
					// capsule or strip is recreated, a hidden one stays absent.
					osdGroup.SetPlacement(theme.OverlayPlacement{Bar: barPlacement, Position: osdOverlayPos})
					notifyGroup.SetPlacement(theme.OverlayPlacement{Bar: barPlacement, Position: notifyOverlayPos})
					syncAllNotifications()
					for _, other := range bars {
						destroyBarMenus(other)
						other.SetPlacement(barPlacement)
					}
				}
			case pointerCancel:
				doubleClick.Cancel()
				if drag.Bar() == event.bar && drag.PressID() == event.pressID {
					log.Printf("obar: bar drag: pointer grab lost")
					drag.Cancel()
				}
			}
		case seq := <-dragHolds:
			if drag.Hold(seq) {
				doubleClick.Cancel()
				closeMenus()
			}
		case <-escapeCancels:
			doubleClick.Cancel()
			if drag.Pending() || drag.Dragging() {
				drag.Cancel()
			}
		case scroll := <-barScrolls:
			dispatchBarScroll(
				bars,
				scroll,
				func(id uint64) { workspacesauto.RequestFocus(workspaceSource, id) },
				func(steps int) {
					if volumeMenu != nil {
						volumeMenu.ClearInteraction()
					}
					audioClient.StepVolume(steps)
				},
			)
		case action := <-batteryThresholdActions:
			handleBatteryAction(action)
		case action := <-batteryActions:
			handleBatteryAction(action)
		case result := <-profilesResults:
			if result.generation != profileListGen {
				if refreshInFlight && result.generation == profileListInFlightGen {
					refreshInFlight = false
				}
				continue
			}
			refreshInFlight = false
			if result.err != nil {
				log.Printf("obar: power profiles: %v", result.err)
				refreshBatteryMenu()
				continue
			}
			profilesCache, currentProfile = result.profiles, result.current
			profilesCachedAt = time.Now()
			refreshBatteryMenu()
		case result := <-profileSet:
			batteryProfileBusy = false
			if result.err != nil {
				currentProfile = result.previous
				batteryError = "could not change profile"
			} else {
				currentProfile = result.name
				batteryError = ""
				powerProfileNotifyID, _ = notifyPowerProfileChanged(localNotify, powerProfileNotifyID,
					result.name, result.previous, nil)
			}
			refreshBatteryMenu()
			if demand.enabled[bar.ModuleBattery] {
				invalidateAll()
			}
		case result := <-batteryThresholdResults:
			batteryThresholdBusy = false
			if result.err != nil {
				log.Printf("obar: charge threshold: %v", result.err)
			}
			if next, ok := batteryThresholdQueued.take(); ok {
				// A newer target arrived while the write was in flight. Launch it
				// now; the final read-back reconciles the card.
				handleBatteryAction(next)
				continue
			}
			if batteryClient != nil {
				batteryThreshold = batteryClient.Threshold()
			}
			if result.err != nil {
				batteryError = batteryThresholdFailure(result.err)
			} else {
				batteryError = ""
			}
			refreshBatteryMenu()
			if demand.enabled[bar.ModuleBattery] {
				invalidateAll()
			}
		case result := <-notifyServer.Images():
			notifyManager.SetImage(result.ID, result.Created, result.Image)
			syncAllNotifications()
		case request := <-ipcCommands:
			if request.kind == ipcKindNotify {
				if !notifyCommandBusy.CompareAndSwap(false, true) {
					request.reply <- "error busy"
					continue
				}
				switch request.verb {
				case "history":
					b, _, ok := focusedBar()
					if !ok {
						request.reply <- "error no outputs"
						break
					}
					opened, err := openNotifyHistory(b)
					if err != nil {
						request.reply <- "error " + err.Error()
					} else if opened {
						request.reply <- "ok notifications"
					} else {
						request.reply <- "ok closed"
					}
				case "dismiss-all":
					closeNotifyHistoryMenu()
					count := notifyManager.DismissAll()
					syncAllNotifications()
					request.reply <- fmt.Sprintf("ok dismissed %d", count)
				case "restore":
					closeNotifyHistoryMenu()
					id, ok := notifyManager.Restore()
					syncAllNotifications()
					if !ok {
						request.reply <- "error history empty"
					} else {
						request.reply <- fmt.Sprintf("ok %d", id)
					}
				case "dnd":
					var on bool
					switch request.arg {
					case "on":
						on = true
						notifyManager.SetDND(true)
					case "off":
						on = false
						notifyManager.SetDND(false)
					case "toggle":
						on = notifyManager.ToggleDND()
					default:
						on = notifyManager.DND()
					}
					state := "off"
					if on {
						state = "on"
					}
					refreshNotifyCenter()
					request.reply <- "ok " + state
				}
				notifyCommandBusy.Store(false)
				continue
			}
			if request.kind == ipcKindBar {
				// Bar visibility is idempotent and must never be dropped: the
				// dispatch runs on the main loop, so applying each request in
				// order already serializes it. Gating it would answer "busy"
				// for a rapid toggle press and let the parity drift.
				nextHidden := barHiddenAfter(request.verb, barHidden)
				if nextHidden != barHidden {
					barHidden = nextHidden
					visible := make([]barVisibility, 0, len(bars))
					for _, b := range bars {
						visible = append(visible, b)
					}
					applyBarVisibility(barHidden, visible, closeMenus, func() {
						doubleClick.Cancel()
						if drag.Pending() || drag.Dragging() {
							drag.Cancel()
						}
					})
				}
				request.reply <- barStateReply(barHidden)
				continue
			}
			if request.kind == ipcKindMenu {
				if !interactionGate.begin() {
					request.reply <- "error busy"
					continue
				}
				b, _, ok := focusedBar()
				if !ok {
					log.Printf("obar: ipc: menu: no outputs")
					request.reply <- "error no outputs"
					interactionGate.finish()
					continue
				}
				err, deferred := openMenuByName(request.verb, b, request.reply)
				if !deferred {
					if err != nil {
						request.reply <- "error " + err.Error()
					} else {
						request.reply <- menuReply(request.verb)
					}
				}
				interactionGate.finish()
				continue
			}
			if request.kind == ipcKindOSD {
				if showOSD(osdBrightnessLevel(request.percent)) {
					request.reply <- fmt.Sprintf("ok brightness %d", request.percent)
				} else {
					request.reply <- "error no outputs"
				}
				continue
			}
			if request.verb != "open" {
				if !wallpaperApplyGate.begin() {
					request.reply <- "error busy"
					continue
				}
				outputs := make([]string, 0, len(bars))
				for _, b := range bars {
					if name := b.Output().Snapshot().DisplayName; name != "" {
						outputs = append(outputs, name)
					}
				}
				ensureWallpaperRoots()
				seq := wallpaperAppliedTracker.nextSeq()
				go func(request ipcRequest, outputs, roots []string, seq uint64) {
					result, err := runWallpaperChangeResult(wallpaperManager, roots, wallpaperStatePath, outputs, request.verb, request.arg)
					completed := wallpaperCommandResult{seq: seq, err: err}
					if err == nil {
						logWallpaperStateFailure(result.StateErr, log.Printf)
						completed.path, completed.changed, completed.stateErr = result.Path, result.Changed, result.StateErr
					}
					select {
					case wallpaperCommandResults <- completed:
					case <-warmCtx.Done():
					}
					if err != nil {
						request.reply <- "error " + err.Error()
					} else {
						request.reply <- "ok " + result.Path
					}
				}(request, outputs, wallpaperRoots, seq)
				continue
			}
			b, name, ok := focusedBar()
			if !ok {
				log.Printf("obar: ipc: wallpaper: no outputs")
				request.reply <- "error no outputs"
				continue
			}
			if wallpaperMenu != nil && wallpaperMenu.IsOpen() && wallpaperMenuBar == b {
				request.reply <- "ok " + name
				continue
			}
			openWallpaperMenu(b)
			request.reply <- "ok " + name
		case event := <-client.OutputEvents():
			switch event.Kind {
			case wl.OutputReady:
				if err := addBar(event.Output); err != nil {
					log.Printf("obar: hot-plug %q: %v", event.Output.Snapshot().DisplayName, err)
				}
			case wl.OutputChanged:
				removeBar(event.Output)
				if err := addBar(event.Output); err != nil {
					log.Printf("obar: reconfigure %q: %v", event.Output.Snapshot().DisplayName, err)
				}
			case wl.OutputRemoved:
				removeBar(event.Output)
			}
		case err := <-dispatchErrors:
			exitWithError(err)
		case <-signals:
			closeMenus()
			for output := range bars {
				removeBar(output)
			}
			return
		}
	}
}
