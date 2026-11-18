package main

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/vyrx-dev/obar/internal/artwork"
	"github.com/vyrx-dev/obar/internal/audio"
	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/battery"
	"github.com/vyrx-dev/obar/internal/clock"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/mpris"
	"github.com/vyrx-dev/obar/internal/network"
	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/nixupdate"
	"github.com/vyrx-dev/obar/internal/powerprofile"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/system"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/tray"
	"github.com/vyrx-dev/obar/internal/wl"
)

const version = "0.1.0"

// flakeLock is the file the owner's last-updated-nix script reads.
const flakeLock = "/etc/nixos/flake.lock"

// recordingScriptFailureOnce keeps a missing or unexecutable screenrecord
// script from logging one line per click.
var recordingScriptFailureOnce sync.Once

// runRecordingScript toggles the owner's recorder through the script the
// Waybar on-click used. It runs once per click off the dispatch path; the 2 s
// system tick notices the process starting or stopping.
func runRecordingScript() {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Printf("obar: screen recording: %v", err)
		return
	}
	err = exec.Command(filepath.Join(home, "Scripts", "screenrecord")).Run()
	if err == nil {
		return
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		// The script reports its own failures with notify-send. It also ends
		// with a pkill aimed at Waybar, which exits 1 on this host.
		return
	}
	recordingScriptFailureOnce.Do(func() {
		log.Printf("obar: screen recording: %v", err)
	})
}

const (
	wifiCurrentPanel = "wifi-current"
	wifiListPanel    = "wifi-list"
	// wifiTrailingColumn is the fixed right column that holds the lock and the
	// signal percentage on every network row. The label ellipsizes before it,
	// so the pair never moves with the name or the digit count.
	wifiTrailingColumn int32 = 48
)

// wifiMenuItems maps one scan onto two grouped square boxes: a compact current
// box with the radio switch beside its `wifi` header and the connection below,
// then an 8 px gap and one list box with the saved and available sections. The
// connected network is never repeated in the list. When the radio is off the
// list box is omitted and the current box says so, because there is nothing to
// list. expandedPath names the row whose actions are open inline; the actions
// sit directly under that row and scroll with the list.
func wifiMenuItems(snapshot network.WiFiSnapshot, position theme.BarPosition, expandedPath string) (menu.Header, []menu.Item) {
	var current *network.WiFiNetwork
	for i := range snapshot.Networks {
		if snapshot.Networks[i].Active {
			current = &snapshot.Networks[i]
			break
		}
	}

	// The opener supplies the shared 10 px bar-side band through SetBarInset;
	// only the screen-facing edge needs its own spacer here.
	topInset := theme.MenuScreenSideInset - theme.MenuBorderWidth
	if position == theme.BarTop {
		topInset = 0
	}
	var items []menu.Item
	if topInset > 0 {
		items = append(items, pinned(spacer("wifi:gap:top", topInset)))
	}

	// The current box header stays one compact line: the Wi-Fi glyph and
	// `wifi` on the left, the small capsule switch on the right edge. The
	// connection sits below it.
	header := pinned(menu.Item{
		ID: "wifi:current:header", Label: "wifi", Icon: '\uf1eb',
		TitleRow: true, ToggleOn: snapshot.Enabled,
		ActionID: network.WiFiToggleID,
		Height:   28, Panel: wifiCurrentPanel,
		Disabled: !snapshot.Ready ||
			snapshot.Problem == network.WiFiProblemNoManager ||
			snapshot.Problem == network.WiFiProblemNoDevice,
	})
	currentTop := pinned(menu.Item{
		ID: "wifi:current:top", Spacer: true, Height: theme.MenuPanelPadY,
		Panel: wifiCurrentPanel, StartsPanel: true,
	})
	currentBottom := pinned(menu.Item{
		ID: "wifi:current:bottom", Spacer: true, Height: theme.MenuPanelPadY,
		Panel: wifiCurrentPanel,
	})

	boxRows := []menu.Item{header}
	switch {
	case current != nil:
		ssidRow := menu.Item{
			// The SSID row carries the access point path too, so a
			// right-click anywhere on the current connection reaches the same
			// inline actions as its detail row. A left click stays a no-op.
			ID: string(current.APPath), Label: current.SSID, Suffix: "\uf00c",
			Height: 28, Panel: wifiCurrentPanel,
			Expanded: expandedPath != "" && expandedPath == string(current.APPath),
		}
		details := make([]string, 0, 3)
		if current.IP != "" {
			details = append(details, current.IP)
		}
		if band := current.Band(); band != "" {
			details = append(details, band)
		}
		details = append(details, fmt.Sprintf("%d%%", current.Strength))
		detailRow := menu.Item{
			ID:         string(current.APPath),
			Detail:     strings.Join(details, " · "),
			ActionID:   network.WiFiDisconnectID,
			ActionIcon: '\uf011',
			Height:     28,
			Panel:      wifiCurrentPanel,
		}
		if current.SavedPath != "" {
			detailRow.ActionID2 = network.WiFiForgetID
			detailRow.ActionIcon2 = network.WiFiForgetIcon
		}
		boxRows = append(boxRows, ssidRow, detailRow)
		if ssidRow.Expanded {
			boxRows = append(boxRows, wifiInlineActionItems(*current, wifiCurrentPanel)...)
		}
	default:
		detail := "not connected"
		if !snapshot.Ready {
			detail = snapshot.Problem
			if detail == "" {
				detail = "wi-fi unavailable"
			}
		} else if !snapshot.Enabled {
			detail = snapshot.Problem
			if detail == "" {
				detail = network.WiFiProblemOff
			}
		}
		boxRows = append(boxRows, menu.Item{
			ID: "wifi:current:status", Detail: detail, Height: 28, Panel: wifiCurrentPanel,
		})
	}

	boxHeight := int32(2 * theme.MenuPanelPadY)
	for _, row := range boxRows {
		boxHeight += row.Height
	}
	currentTop.PanelHeight = boxHeight
	items = append(items, currentTop)
	items = append(items, boxRows...)
	items = append(items, currentBottom,
		pinned(spacer("wifi:current:gap", theme.MenuPanelGap)))

	if !snapshot.Ready || (snapshot.Enabled && snapshot.Device) {
		items = append(items, wifiListBox(snapshot, expandedPath)...)
	}

	return menu.Header{}, items
}

// wifiListBox builds the single list box. Saved and available keep one scroll
// surface because the list is long; the scanning row sits at its top until
// NetworkManager reports a result. An expanded row keeps its place in that
// same list, with its compact action rows inserted underneath it and its fixed
// right column untouched.
func wifiListBox(snapshot network.WiFiSnapshot, expandedPath string) []menu.Item {
	listTop := menu.Item{
		ID: "wifi:list:top", Spacer: true, Height: theme.MenuPanelPadY,
		Panel: wifiListPanel, StartsPanel: true, Pinned: true,
	}
	var listRows []menu.Item
	if !snapshot.Ready || snapshot.Scanning {
		listRows = append(listRows, menu.Item{
			ID: "wifi:scanning", Label: "scanning…", Icon: '\uf021',
			Height: 28, Disabled: true, Panel: wifiListPanel,
		})
	}

	var saved, available []menu.Item
	for _, candidate := range snapshot.Networks {
		if candidate.Active {
			continue
		}
		row := menu.Item{
			ID:             string(candidate.APPath),
			Label:          candidate.SSID,
			Trailing:       candidate.Signal(),
			TrailingLock:   candidate.Secured(),
			TrailingColumn: wifiTrailingColumn,
			Height:         42,
			// A saved profile keeps the card open while its stored secrets are
			// tried, so a missing or wrong one can ask for the password in
			// place. A locked unsaved row opens the prompt; an open network
			// closes the card and connects directly.
			KeepOpen: candidate.SavedPath != "" || !candidate.CanActivate(),
			Panel:    wifiListPanel,
			Expanded: expandedPath != "" && expandedPath == string(candidate.APPath),
		}
		actions := []menu.Item(nil)
		if row.Expanded {
			actions = wifiInlineActionItems(candidate, wifiListPanel)
		}
		if candidate.SavedPath != "" {
			saved = append(saved, row)
			saved = append(saved, actions...)
		} else {
			available = append(available, row)
			available = append(available, actions...)
		}
	}

	if len(saved) > 0 {
		listRows = append(listRows, wifiSection("wifi:section:saved", "saved"))
		listRows = append(listRows, saved...)
	}
	if len(available) > 0 {
		listRows = append(listRows, wifiSection("wifi:section:available", "available"))
		listRows = append(listRows, available...)
	}
	switch {
	case snapshot.Problem != "":
		listRows = append(listRows, menu.Item{
			ID: "problem", Label: snapshot.Problem, Height: 42, Disabled: true, Panel: wifiListPanel,
		})
	case !snapshot.Ready:
		// The scanning row above already says why the list is empty.
	case snapshot.Scanning:
		// Cached rows may already show; do not claim there is nothing else
		// while the radio is still looking.
	case len(saved) == 0 && len(available) == 0:
		listRows = append(listRows, wifiSection("wifi:section:available", "available"),
			menu.Item{ID: "empty", Label: "no other networks", Height: 42, Disabled: true, Panel: wifiListPanel})
	}

	listTop.PanelHeight = listTop.Height + theme.MenuPanelPadY
	for _, row := range listRows {
		listTop.PanelHeight += row.Height
	}
	items := []menu.Item{listTop}
	items = append(items, listRows...)
	items = append(items, menu.Item{
		ID: "wifi:list:bottom", Spacer: true, Height: theme.MenuPanelPadY,
		Panel: wifiListPanel,
	})
	return items
}

func wifiSection(id, label string) menu.Item {
	return menu.Item{ID: id, Label: label, Section: true, Height: theme.MenuSplitLabelHeight, Panel: wifiListPanel}
}

const wifiForgetQuestion = "forget this network?"

// wifiAction is one half of an inline row expansion.
type wifiAction struct {
	ID    string
	Label string
}

// wifiActionRowHeight is the expansion's height. It is shorter than a 42 px
// network row so the strip reads as a compact aside under the row, and the whole
// strip is the hit box.
const wifiActionRowHeight int32 = 32

// wifiActionsRowID names the strip in the list, so opening a row near the
// bottom can scroll it back into view.
const wifiActionsRowID = "wifi:actions"

// wifiActions returns what a network row expands in place. A saved profile
// offers connect with its stored secrets and forget; an unsaved one only offers
// connect, which asks for a password when the access point is locked. The
// connected row swaps connect for disconnect and keeps forget only with a saved
// profile. The strip has one half per action.
func wifiActions(target network.WiFiNetwork) []wifiAction {
	actions := make([]wifiAction, 0, 2)
	if target.Active {
		actions = append(actions, wifiAction{ID: network.WiFiActionDisconnectID, Label: "disconnect"})
	} else {
		actions = append(actions, wifiAction{ID: network.WiFiActionConnectID, Label: "connect"})
	}
	if target.SavedPath != "" {
		actions = append(actions, wifiAction{ID: network.WiFiActionForgetID, Label: "forget"})
	}
	return actions
}

// wifiInlineActionItems renders the expansion directly under its network row:
// one strip that joins the list panel, so the panel, its right column and the
// scroll stay exactly where they are. A row with one action uses the whole
// strip; a row with two splits it into equal halves.
func wifiInlineActionItems(target network.WiFiNetwork, panel string) []menu.Item {
	actions := wifiActions(target)
	if len(actions) == 0 {
		return nil
	}
	strip := menu.Item{
		ID: wifiActionsRowID, RowActions: true, Height: wifiActionRowHeight,
		Panel: panel, KeepOpen: true,
		ActionID: actions[0].ID, ActionLabel: actions[0].Label,
	}
	if len(actions) > 1 {
		strip.ActionID2 = actions[1].ID
		strip.ActionLabel2 = actions[1].Label
	}
	return []menu.Item{strip}
}

// nextWiFiExpandedPath is the rule a right-click on a row follows: the same
// row closes its group, a different row moves the group to that row, and no row
// leaves the current state alone.
func nextWiFiExpandedPath(current, clicked string) string {
	if clicked == "" {
		return current
	}
	if clicked == current {
		return ""
	}
	return clicked
}

// wifiNetworkByID finds the row a right-click matched. Only network rows and
// the current block's detail row use the access point path as their id.
func wifiNetworkByID(snapshot network.WiFiSnapshot, id string) (network.WiFiNetwork, bool) {
	if id == "" {
		return network.WiFiNetwork{}, false
	}
	for _, candidate := range snapshot.Networks {
		if string(candidate.APPath) == id {
			return candidate, true
		}
	}
	return network.WiFiNetwork{}, false
}

// wifiActivationNeedsPassword reports whether a failed activation should ask
// for the password again instead of only logging. A missing or rejected secret
// is fixable only for the security types the prompt can build a profile for.
func wifiActivationNeedsPassword(target network.WiFiNetwork, err error) bool {
	return errors.Is(err, network.ErrWrongPassword) && target.Secured() && target.PromptSupported()
}

// powerProfileIcon follows Noctalia's semantic mapping, drawn from the
// verified Nerd Font equivalents: gauge, balance scale and leaf.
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

const trayMenuBackID = "menu:back"

// onlyDismissedCard reports whether an empty-background press only closed an
// open card. Such a press is consumed so it cannot also arm a bar drag.
func onlyDismissedCard(battery, wifi, tray, volume, media bool) bool {
	return battery || wifi || tray || volume || media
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

func main() {
	startedAt := time.Now()

	showVersion := flag.Bool("version", false, "print version and exit")
	position := flag.String("position", "bottom", "screen edge for the bar: bottom or top")
	margin := flag.Int("margin", 0, "gap in logical pixels another bar leaves between obar and its screen edge")
	trayShowPassive := flag.Bool("tray-show-passive", false, "show tray items whose StatusNotifierItem status is Passive")
	flag.Parse()
	if *showVersion {
		fmt.Println("obar", version)
		return
	}
	if *margin < 0 {
		log.Fatalf("obar: -margin must not be negative, got %d", *margin)
	}
	barPosition := theme.BarBottom
	switch *position {
	case "bottom":
	case "top":
		barPosition = theme.BarTop
	default:
		log.Fatalf("obar: -position must be top or bottom, got %q", *position)
	}
	barPlacement := theme.BarPlacement{
		Position: barPosition,
		Height:   theme.BarHeight,
		Margin:   int32(*margin),
	}

	client, err := wl.Connect()
	if err != nil {
		log.Fatalf("obar: %v", err)
	}
	defer client.Close()

	niriClient := niri.NewClient()
	clockClient := clock.New()
	defer clockClient.Close()
	resumeUpdates := clock.WatchResume()
	batteryClient := battery.New()
	audioClient := audio.New()
	defer audioClient.Close()
	nixClient := nixupdate.New(flakeLock)
	defer nixClient.Close()
	systemClient := system.New()
	defer systemClient.Close()
	networkClient := network.New()
	defer networkClient.Close()
	mediaClient := mpris.New()
	defer mediaClient.Close()
	if values, err := settings.Load(); err != nil {
		log.Printf("obar: media player setting: %v", err)
	} else if values.MediaPlayer != "" {
		mediaClient.Select(values.MediaPlayer)
	}
	trayClient := tray.New(*trayShowPassive)
	defer trayClient.Close()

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
	batteryMenus := make(map[*bar.Bar]*menu.Menu)
	wifiMenus := make(map[*bar.Bar]*menu.Menu)
	trayMenus := make(map[*bar.Bar]*menu.Menu)
	volumeMenus := make(map[*bar.Bar]*menu.Menu)
	mediaMenus := make(map[*bar.Bar]*menu.Menu)

	type clickTarget int
	const (
		targetElsewhere clickTarget = iota
		targetBattery
		targetVolume
		targetWiFi
		targetRecording
		targetTray
		targetMedia
	)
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
	type barScroll struct {
		bar     *bar.Bar
		notches int
	}
	type profilesResult struct {
		request  uint64
		profiles []string
		current  string
		err      error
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
	profilesResults := make(chan profilesResult, 4)
	profileSet := make(chan string, 4)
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
	// A card click runs on the dispatch goroutine. It only posts the row here,
	// so the main goroutine owns the Wi-Fi snapshot and the expanded row and no
	// two goroutines read or write them at once.
	wifiChoices := make(chan menu.Item, 8)
	wifiSecondaries := make(chan menu.Item, 4)
	wifiIdles := make(chan struct{}, 4)
	wifiEscapes := make(chan struct{}, 4)
	menuCloses := make(chan struct{}, 4)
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
	type mediaArtResult struct {
		url   string
		cover *image.NRGBA
	}
	mediaArts := make(chan mediaArtResult, 4)
	type mediaSeekResult struct {
		trackID string
		target  time.Duration
		err     error
	}
	mediaSeekResults := make(chan mediaSeekResult, 4)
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
		session    *tray.MenuSession
	}
	trayMenuOpens := make(chan trayMenuOpen, 4)
	trayMenuUpdates := make(chan *tray.MenuSession, 4)
	type trayMenuChoice struct {
		back bool
		id   int32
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

	var batteryMenu *menu.Menu
	var batteryMenuBar *bar.Bar
	var batteryPending *bar.Bar
	var batteryRequest uint64
	var profilesCache []string
	var currentProfile string
	var refreshInFlight bool

	var wifiMenu *menu.Menu
	var wifiMenuBar *bar.Bar
	var wifiSession *network.WiFiSession
	var wifiSnapshot network.WiFiSnapshot
	var wifiGeneration uint64
	// wifiExpandedPath is the access point whose inline actions are open under
	// its list row, or empty when every row is collapsed. The rows live in the
	// same list, so a scan result rebuilds them in place instead of swapping
	// the card for a separate page.
	var wifiExpandedPath string

	var trayMenu *menu.Menu
	var trayMenuBar *bar.Bar
	var trayMenuTarget tray.Target
	var trayMenuSession *tray.MenuSession
	var trayMenuPath []int32
	var trayMenuLoading bool
	var trayOpenGeneration uint64

	var volumeMenu *menu.Menu
	var volumeMenuBar *bar.Bar
	var volumePage volumePage
	volume := volumeCard{audio: audioClient}
	volumeChoices := make(chan volumeAction, 4)

	var mediaMenu *menu.Menu
	var mediaMenuBar *bar.Bar
	media := mediaCard{media: mediaClient}
	var mediaTrack mpris.NowPlaying
	var mediaPositionState mediaPosition
	var mediaPositionGeneration uint64
	var mediaArt *image.NRGBA
	var mediaArtURL string
	var mediaCurrentPage = mediaMainPage
	var mediaPendingMain bool
	var mediaSettingFailureOnce sync.Once
	artLoader := artwork.NewLoader()
	mediaActionResults := make(chan error, 4)

	stopWiFiSession := func() {
		wifiGeneration++
		if wifiSession != nil {
			wifiSession.Close()
			wifiSession = nil
		}
	}
	closeBatteryMenu := func() {
		m := batteryMenu
		batteryMenu, batteryMenuBar = nil, nil
		if m != nil {
			m.Close()
		}
	}
	closeWiFiMenu := func() {
		m := wifiMenu
		wifiMenu, wifiMenuBar = nil, nil
		wifiExpandedPath = ""
		if m != nil {
			m.SetEscapeHandler(nil)
			m.Close()
		}
		stopWiFiSession()
	}
	closeTrayMenu := func() {
		card, session := trayMenu, trayMenuSession
		trayMenu, trayMenuBar, trayMenuSession, trayMenuPath = nil, nil, nil, nil
		trayMenuTarget = tray.Target{}
		trayMenuLoading = false
		if card != nil {
			card.Close()
		}
		if session != nil {
			session.Close()
		}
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
		mediaArt, mediaArtURL = nil, ""
		mediaCurrentPage, mediaPendingMain = mediaMainPage, false
		artLoader.Release()
		if m != nil {
			m.Close()
		}
	}
	closeMenus := func() {
		menuEpoch.Add(1)
		// A card opened while a power-profile read is in flight cancels that
		// read, so a late result cannot open a second battery card.
		if batteryPending != nil {
			batteryPending = nil
			batteryRequest++
		}
		closeBatteryMenu()
		closeWiFiMenu()
		closeTrayMenu()
		closeVolumeMenu()
		closeMediaMenu()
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
	wiFiPosition := func() theme.BarPosition {
		if wifiMenuBar != nil {
			return wifiMenuBar.Placement().Position
		}
		return theme.BarBottom
	}
	showWiFiItems := func() {
		if wifiMenu == nil || !wifiMenu.IsOpen() {
			return
		}
		header, items := wifiMenuItems(wifiSnapshot, wiFiPosition(), wifiExpandedPath)
		wifiMenu.SetItems(header, items)
	}
	// collapseWiFiActions closes the inline group but leaves the list, its
	// scroll position and the card exactly where they are.
	collapseWiFiActions := func() {
		if wifiExpandedPath == "" {
			return
		}
		wifiExpandedPath = ""
		if wifiMenu != nil {
			wifiMenu.SetEscapeHandler(nil)
		}
		showWiFiItems()
	}
	// showWiFiActions expands one row in place. The card keeps its single list
	// and surface; only that row's two-half strip is added under it.
	showWiFiActions := func(path string) {
		if wifiMenu == nil || !wifiMenu.IsOpen() {
			return
		}
		wifiExpandedPath = path
		wifiMenu.SetEscapeHandler(func() bool {
			select {
			case wifiEscapes <- struct{}{}:
			default:
			}
			return true
		})
		showWiFiItems()
		// A row near the bottom of the capped list scrolls just enough to show
		// its strip, so the expansion is never opened off-screen.
		wifiMenu.RevealRow(wifiActionsRowID)
	}
	showWiFiPrompt := func(target network.WiFiNetwork) {
		m := wifiMenu
		if m == nil || !m.IsOpen() {
			return
		}
		m.ShowPrompt(string(target.APPath), target.SSID, func(password string) {
			select {
			case promptSubmits <- promptSubmit{menu: m, token: m.PromptToken(), target: target, password: password}:
			default:
			}
		})
	}
	startWiFiActivation := func(target network.WiFiNetwork) {
		go func(target network.WiFiNetwork) {
			select {
			case wifiActivations <- wifiActivation{network: target, err: network.ActivateWiFi(target)}:
			default:
			}
		}(target)
	}
	// connectWiFi is the one path a row click and the inline connect share: a
	// saved or open network activates directly, a locked unsaved one asks for
	// its password in the card.
	connectWiFi := func(target network.WiFiNetwork) {
		if !target.CanActivate() {
			showWiFiPrompt(target)
			return
		}
		startWiFiActivation(target)
	}
	// The menu callbacks run on the dispatch goroutine and only post what they
	// saw. Everything below runs on the main goroutine.
	handleWiFiSecondary := func(item menu.Item) {
		select {
		case wifiSecondaries <- item:
		default:
		}
	}
	handleWiFiSelect := func(item menu.Item) {
		select {
		case wifiChoices <- item:
		default:
		}
	}
	handleWiFiIdle := func() {
		select {
		case wifiIdles <- struct{}{}:
		default:
		}
	}
	// openWiFiAction toggles the inline strip: the row that owns it collapses
	// it, another saved row moves it, and a right-click that lands anywhere
	// else on the card closes it without closing the card.
	openWiFiAction := func(item menu.Item) {
		target, ok := wifiNetworkByID(wifiSnapshot, item.ID)
		if !ok || wifiMenu == nil || !wifiMenu.IsOpen() || len(wifiActions(target)) == 0 {
			collapseWiFiActions()
			return
		}
		path := nextWiFiExpandedPath(wifiExpandedPath, string(target.APPath))
		if path == "" {
			collapseWiFiActions()
			return
		}
		showWiFiActions(path)
	}
	wifiActionTarget := func() (network.WiFiNetwork, bool) {
		if wifiExpandedPath == "" {
			return network.WiFiNetwork{}, false
		}
		return wifiNetworkByID(wifiSnapshot, wifiExpandedPath)
	}
	handleWiFiChoice := func(item menu.Item) {
		// The expanded target is read before the strip collapses; selecting a
		// half needs the row it belonged to even though the list is about to be
		// rebuilt without it. Both halves collapse the strip.
		expandedTarget, hadExpanded := wifiActionTarget()
		m := wifiMenu
		if wifiExpandedPath != "" {
			if m != nil {
				m.SetEscapeHandler(nil)
			}
			wifiExpandedPath = ""
		}
		switch item.ID {
		case network.WiFiActionConnectID:
			if !hadExpanded {
				showWiFiItems()
				return
			}
			if expandedTarget.CanActivate() && expandedTarget.SavedPath == "" {
				// An open network has nothing to prompt for, so the card
				// closes as it does for a direct row click.
				closeWiFiMenu()
			} else {
				showWiFiItems()
			}
			connectWiFi(expandedTarget)
			return
		case network.WiFiActionForgetID:
			if !hadExpanded || m == nil || !m.IsOpen() {
				showWiFiItems()
				return
			}
			showWiFiItems()
			m.ShowConfirm(wifiForgetQuestion, "forget", func() {
				select {
				case wifiForgets <- wifiForget{network: expandedTarget}:
				default:
				}
			})
			return
		}
		// A direct row click also collapses an open strip before it acts.
		if hadExpanded {
			showWiFiItems()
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
					wifiMenu.ShowConfirm(wifiForgetQuestion, "forget", func() {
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
		target, ok := wifiNetworkByID(wifiSnapshot, item.ID)
		if !ok || target.Active {
			return
		}
		connectWiFi(target)
	}
	openWiFiMenu := func(b *bar.Bar) {
		if bars[b.Output()] != b {
			return
		}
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
			m.SetSecondaryHandler(handleWiFiSecondary)
			m.SetIdleHandler(handleWiFiIdle)
			wifiMenus[b] = m
		}
		wifiExpandedPath = ""
		m.SetEscapeHandler(nil)
		if b.Placement().Position == theme.BarTop {
			// The list box keeps a clear 10 px band below it even when
			// capped, so it never paints over the card's bottom edge.
			m.SetBottomGap(theme.MenuBarSideInset)
		} else {
			m.SetBottomGap(0)
		}
		header, items := wifiMenuItems(wifiSnapshot, b.Placement().Position, "")
		left, width := b.WiFiPopupAnchor()
		if err := m.Open(left, width, header, items); err != nil {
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
			m.SetQuietHover(true)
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
		left, width := b.VolumePopupAnchor()
		if err := m.Open(left, width, header, items); err != nil {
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
		if mediaMenu == nil || !mediaMenu.IsOpen() || mediaMenuBar == nil {
			return
		}
		mediaPositionGeneration++
		generation := mediaPositionGeneration
		go func() {
			position, ok := mediaClient.Position()
			select {
			case mediaPositions <- mediaPositionResult{generation: generation, position: position, ok: ok}:
			default:
			}
		}()
	}
	// requestMediaArt loads the current cover once per URL, off the dispatch
	// path. A failed or missing cover leaves the placeholder and is not retried
	// until the track or the card changes.
	requestMediaArt := func(track mpris.NowPlaying, scale int32) {
		if track.ArtURL == mediaArtURL {
			return
		}
		mediaArt, mediaArtURL = nil, track.ArtURL
		artLoader.Release()
		if track.ArtURL == "" {
			return
		}
		url := track.ArtURL
		size := int(theme.MediaArtSize * scale)
		go func() {
			cover, _ := artLoader.Load(url, size)
			select {
			case mediaArts <- mediaArtResult{url: url, cover: cover}:
			default:
			}
		}()
	}
	refreshMediaMenu := func() {
		if mediaMenu == nil || !mediaMenu.IsOpen() || mediaMenuBar == nil {
			return
		}
		if mediaCurrentPage == mediaPlayersPage {
			// A position or art result must not replace the open picker.
			mediaMenu.SetItems(menu.Header{}, mediaPlayerRows(mediaClient.Players()))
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
		requestMediaArt(track, mediaMenuBar.Scale())
		header, items := media.build(mediaPositionState, mediaMenuBar.Placement().Position, mediaArt, time.Now())
		mediaMenu.SetItems(header, items)
	}
	showMediaPage := func(page mediaPage) {
		if mediaMenu == nil || !mediaMenu.IsOpen() || mediaMenuBar == nil {
			return
		}
		mediaCurrentPage = page
		mediaMenu.ResetScroll()
		if page == mediaPlayersPage {
			mediaMenu.SetPage(menu.Header{}, mediaPlayerRows(mediaClient.Players()), theme.MediaMenuWidth)
			return
		}
		track, ok := mediaClient.NowPlaying()
		if !ok {
			closeMediaMenu()
			return
		}
		if mediaTrackChanged(mediaTrack, track) {
			mediaTrack = track
			mediaPositionState = mediaPosition{length: track.Length, playing: track.Playing}
			requestMediaArt(track, mediaMenuBar.Scale())
			requestMediaPosition()
		}
		header, items := media.build(mediaPositionState, mediaMenuBar.Placement().Position, mediaArt, time.Now())
		mediaMenu.SetPage(header, items, theme.MediaMenuWidth)
	}
	handleMediaSelect := func(item menu.Item) {
		switch {
		case item.ID == mediaPlayersID:
			select {
			case mediaPages <- mediaPlayersPage:
			default:
			}
			return
		case item.ID == mediaBackID:
			select {
			case mediaPages <- mediaMainPage:
			default:
			}
			return
		case strings.HasPrefix(item.ID, mediaPlayerIDPrefix):
			select {
			case mediaPlayerChoices <- strings.TrimPrefix(item.ID, mediaPlayerIDPrefix):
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
	openMediaMenu := func(b *bar.Bar) {
		if bars[b.Output()] != b {
			return
		}
		track, ok := mediaClient.NowPlaying()
		if !ok {
			// No player or a stopped one: a click does nothing rather than
			// opening an empty card.
			return
		}
		closeMenus()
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
			m.SetCentered(true)
			m.SetBackground(theme.BarBackground)
			m.SetSeekHandler(handleMediaSeek)
			mediaMenus[b] = m
		}
		mediaCurrentPage = mediaMainPage
		mediaTrack = track
		mediaPositionState = mediaPosition{length: track.Length, playing: track.Playing}
		requestMediaArt(track, b.Scale())
		header, items := media.build(mediaPositionState, b.Placement().Position, mediaArt, time.Now())
		left, width := b.MediaPopupAnchor()
		if err := m.Open(left, width, header, items); err != nil {
			log.Printf("obar: media menu: %v", err)
			m.Close()
			return
		}
		mediaMenu, mediaMenuBar = m, b
		requestMediaPosition()
	}
	handleMediaClick := func(b *bar.Bar) {
		if mediaMenu != nil && mediaMenuBar == b && mediaMenu.IsOpen() {
			closeMediaMenu()
			return
		}
		closeMenus()
		openMediaMenu(b)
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
		choice := trayMenuChoice{back: item.ID == trayMenuBackID}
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
	requestTrayMenu := func(b *bar.Bar, target tray.Target, x, y int32) {
		menuEpoch.Add(1)
		epoch := menuEpoch.Load()
		trayOpenGeneration++
		generation := trayOpenGeneration
		go func() {
			session := trayClient.OpenMenu(target, x, y, func() bool {
				return menuEpoch.Load() == epoch
			})
			trayMenuOpens <- trayMenuOpen{
				generation: generation,
				epoch:      epoch,
				bar:        b,
				target:     target,
				x:          x,
				y:          y,
				session:    session,
			}
		}()
	}
	destroyBarMenu := func(b *bar.Bar) {
		m := batteryMenus[b]
		delete(batteryMenus, b)
		if batteryMenu == m {
			batteryMenu, batteryMenuBar = nil, nil
		}
		if batteryPending == b {
			batteryPending = nil
			batteryRequest++
		}
		if m != nil {
			m.Destroy()
		}
	}
	destroyBarWiFiMenu := func(b *bar.Bar) {
		m := wifiMenus[b]
		delete(wifiMenus, b)
		if wifiMenu == m {
			wifiMenu, wifiMenuBar = nil, nil
			stopWiFiSession()
		}
		if m != nil {
			m.Destroy()
		}
	}
	destroyBarTrayMenu := func(b *bar.Bar) {
		m := trayMenus[b]
		delete(trayMenus, b)
		if trayMenu == m {
			session := trayMenuSession
			trayMenu, trayMenuBar, trayMenuSession, trayMenuPath = nil, nil, nil, nil
			trayMenuTarget = tray.Target{}
			if session != nil {
				session.Close()
			}
		}
		if m != nil {
			m.Destroy()
		}
	}
	destroyBarVolumeMenu := func(b *bar.Bar) {
		m := volumeMenus[b]
		delete(volumeMenus, b)
		if volumeMenu == m {
			volumeMenu, volumeMenuBar = nil, nil
			volumePage = volumeMainPage
			audioClient.WatchCard(false)
		}
		if m != nil {
			m.Destroy()
		}
	}
	destroyBarMediaMenu := func(b *bar.Bar) {
		m := mediaMenus[b]
		delete(mediaMenus, b)
		if mediaMenu == m {
			mediaMenu, mediaMenuBar = nil, nil
			mediaPositionGeneration++
			mediaPositionState = mediaPosition{}
			mediaTrack = mpris.NowPlaying{}
			mediaArt, mediaArtURL = nil, ""
			artLoader.Release()
		}
		if m != nil {
			m.Destroy()
		}
	}
	openBatteryMenu := func(b *bar.Bar) {
		if bars[b.Output()] != b {
			return
		}
		closeMenus()
		menuEpoch.Add(1)
		m := batteryMenus[b]
		if m == nil {
			m = menu.New(client, b.Output(), b.Scale(), b.Placement(), b.Faces(), pointer, keyboard,
				func(item menu.Item) {
					name := item.ID
					go func() {
						if err := powerprofile.Set(name); err != nil {
							log.Printf("obar: %v", err)
							return
						}
						profileSet <- name
					}()
				}, nil)
			m.SetWidth(theme.BatteryMenuWidth)
			m.SetBarInset(theme.MenuBarSideInset)
			batteryMenus[b] = m
		}
		items := make([]menu.Item, len(profilesCache))
		for i, name := range profilesCache {
			items[i] = menu.Item{
				ID:      name,
				Label:   name,
				Icon:    powerProfileIcon(name),
				Height:  34,
				Current: name == currentProfile,
			}
		}
		left, width := b.BatteryPopupAnchor()
		if err := m.Open(left, width, menu.Header{}, items); err != nil {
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
		go func() {
			profiles, current, err := powerprofile.List()
			profilesResults <- profilesResult{profiles: profiles, current: current, err: err}
		}()
	}
	handleBatteryClick := func(b *bar.Bar) {
		if batteryMenu != nil && batteryMenuBar == b && batteryMenu.IsOpen() {
			// Same battery clicked again: toggle the open menu shut.
			closeBatteryMenu()
			return
		}
		// One popup only: opening the battery closes volume, Wi-Fi and tray.
		closeMenus()
		if batteryPending == b {
			// A second click while the first read is in flight cancels it.
			batteryPending = nil
			batteryRequest++
			return
		}
		if len(profilesCache) > 0 {
			// Open at once from the cache and refresh it in the background.
			openBatteryMenu(b)
			refreshProfiles()
			return
		}
		batteryPending = b
		batteryRequest++
		request := batteryRequest
		go func() {
			profiles, current, err := powerprofile.List()
			profilesResults <- profilesResult{request: request, profiles: profiles, current: current, err: err}
		}()
	}
	cancelBatteryPending := func() {
		batteryPending = nil
		batteryRequest++
	}
	invalidateAll := func() {
		for _, b := range bars {
			b.Invalidate()
		}
	}
	facesByScale := make(map[int32]*render.FaceSet)

	var firstFrameOnce sync.Once
	var unnamedOutputOnce sync.Once
	onFirstFrame := func() {
		firstFrameOnce.Do(func() {
			fmt.Printf("first-frame-us=%d\n", time.Since(startedAt).Microseconds())
		})
	}

	facesFor := func(scale int32) (*render.FaceSet, error) {
		if faces, ok := facesByScale[scale]; ok {
			return faces, nil
		}
		primary, err := render.LoadFace(theme.WorkspaceFontPattern, float64(theme.FontSize*scale))
		if err != nil {
			return nil, fmt.Errorf("load workspace font: %w", err)
		}
		bold, err := render.LoadFace(theme.ModuleFontPattern, float64(theme.FontSize*scale))
		if err != nil {
			log.Printf("obar: clock font: %v (using regular weight)", err)
			bold = nil
		}
		faces := &render.FaceSet{Primary: primary, Bold: bold}
		fallback, err := render.LoadFace(theme.NerdFontPattern, float64(theme.FontSize*scale))
		if err != nil {
			log.Printf("obar: nerd font fallback: %v (the nix glyph will be blank)", err)
		} else {
			faces.Fallback = fallback
			if large, err := render.LoadFace(theme.NerdFontPattern, float64(16*scale)); err == nil {
				faces.Large = large
			}
		}
		// The media card sets its track text apart from the bar: a 13 px title,
		// an 11 px album line and 10 px times. A failed load leaves the field
		// nil and the card falls back to the 12 px face.
		if title, err := render.LoadFace(theme.ModuleFontPattern, float64(13*scale)); err == nil {
			faces.Title = title
		} else {
			log.Printf("obar: media title font: %v (using 12 px)", err)
		}
		if small, err := render.LoadFace(theme.WorkspaceFontPattern, float64(11*scale)); err == nil {
			faces.Small = small
		} else {
			log.Printf("obar: media album font: %v (using 12 px)", err)
		}
		if tiny, err := render.LoadFace(theme.WorkspaceFontPattern, float64(10*scale)); err == nil {
			faces.Tiny = tiny
		} else {
			log.Printf("obar: media time font: %v (using 12 px)", err)
		}
		if placeholder, err := render.LoadFace(theme.NerdFontPattern, float64(24*scale)); err == nil {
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
			Niri:    niriClient,
			Battery: batteryClient,
			Audio:   audioClient,
			Nix:     nixClient,
			System:  systemClient,
			Network: networkClient,
			Media:   mediaClient,
			Tray:    trayClient,
		}, onFirstFrame)
		if err != nil {
			return fmt.Errorf("bar for output %q: %w", info.DisplayName, err)
		}
		surface := b.LayerSurface().Surface()
		if pointer != nil {
			pointer.OnPointer(surface, wl.PointerHandlers{
				Press: func(x, y int32, button uint32, pressID uint64) {
					target := targetElsewhere
					switch {
					case b.TrayContains(x, y):
						target = targetTray
					case b.RecordingContains(x, y):
						target = targetRecording
					case b.BatteryContains(x, y):
						target = targetBattery
					case b.VolumeContains(x, y):
						target = targetVolume
					case b.WiFiContains(x, y):
						target = targetWiFi
					case b.MediaContains(x, y):
						target = targetMedia
					}
					pointerEvents <- pointerEvent{
						kind: pointerPress, bar: b, x: x, y: y,
						pressID: pressID, button: button, target: target,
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
			// Only the volume module reacts to scrolling. Scrolling over the
			// battery or the workspaces keeps doing whatever the compositor
			// does with it.
			pointer.OnScroll(surface, func(x, y int32, notches int) {
				if !b.VolumeContains(x, y) {
					return
				}
				select {
				case barScrolls <- barScroll{bar: b, notches: notches}:
				default:
				}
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
		destroyBarMenu(b)
		destroyBarWiFiMenu(b)
		destroyBarTrayMenu(b)
		destroyBarVolumeMenu(b)
		destroyBarMediaMenu(b)
		if pointer != nil {
			pointer.Forget(b.LayerSurface().Surface())
		}
		if keyboard != nil {
			keyboard.Forget(b.LayerSurface().Surface())
		}
		b.Destroy()
		delete(bars, output)
	}
	// os.Exit skips the deferred Closes, so every fatal path runs this first:
	// the audio child must never outlive the bar.
	shutdown := func() {
		closeMenus()
		for output := range bars {
			removeBar(output)
		}
		audioClient.Close()
		nixClient.Close()
		systemClient.Close()
		networkClient.Close()
		mediaClient.Close()
		trayClient.Close()
	}
	exitWithError := func(err error) {
		log.Printf("obar: %v", err)
		shutdown()
		os.Exit(1)
	}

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

	refreshProfiles()

	for {
		select {
		case <-niriClient.Updates():
			invalidateAll()
		case <-clockClient.Updates():
			invalidateAll()
		case <-resumeUpdates:
			invalidateAll()
		case <-batteryClient.Updates():
			invalidateAll()
		case <-audioClient.Updates():
			if volumeMenu != nil {
				// A sink change triggered by the wheel over the bar must not
				// leave an old hover or slider state on the card.
				volumeMenu.ClearHover()
			}
			invalidateAll()
			refreshVolumeMenu()
		case <-nixClient.Updates():
			invalidateAll()
		case <-systemClient.Updates():
			invalidateAll()
			// An open media card follows the existing 2 s tick; a closed one
			// owns no read and no timer.
			if mediaMenu != nil {
				requestMediaPosition()
			}
		case <-networkClient.Updates():
			invalidateAll()
		case <-mediaClient.Updates():
			invalidateAll()
			if mediaMenu != nil {
				if mediaCurrentPage == mediaPlayersPage {
					mediaMenu.SetItems(menu.Header{}, mediaPlayerRows(mediaClient.Players()))
				} else {
					refreshMediaMenu()
				}
				requestMediaPosition()
			}
		case <-mediaClient.Reselections():
			invalidateAll()
			if mediaPendingMain {
				mediaPendingMain = false
				showMediaPage(mediaMainPage)
			}
			if mediaMenu != nil && mediaMenu.IsOpen() && mediaCurrentPage == mediaPlayersPage {
				mediaMenu.SetItems(menu.Header{}, mediaPlayerRows(mediaClient.Players()))
			}
		case <-trayClient.Updates():
			invalidateAll()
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
		case item := <-wifiSecondaries:
			openWiFiAction(item)
		case item := <-wifiChoices:
			handleWiFiChoice(item)
		case <-wifiIdles:
			collapseWiFiActions()
		case <-wifiEscapes:
			collapseWiFiActions()
		case activation := <-wifiActivations:
			if activation.err == nil {
				// A saved profile keeps the card open while its stored
				// secrets are tried; a successful connect then closes it,
				// exactly like a direct row click.
				if activation.network.SavedPath != "" {
					closeWiFiMenu()
				}
				continue
			}
			log.Printf("obar: wifi connect: %v", activation.err)
			if wifiActivationNeedsPassword(activation.network, activation.err) &&
				wifiMenu != nil && wifiMenu.IsOpen() {
				collapseWiFiActions()
				showWiFiPrompt(activation.network)
				wifiMenu.PromptError("wrong password")
				continue
			}
			// A saved profile kept the card open only while its stored secret
			// was checked; a failure the prompt cannot repair leaves nothing
			// to show, so the card closes like it did before the retry.
			if activation.network.SavedPath != "" {
				closeWiFiMenu()
			}
		case forget := <-wifiForgets:
			// The expanded row ends with the confirmed choice; the forget
			// result or the next snapshot repaints the list.
			collapseWiFiActions()
			go func(target network.WiFiNetwork) {
				wifiForgetResults <- network.ForgetWiFi(target)
			}(forget.network)
		case err := <-wifiForgetResults:
			if err != nil {
				log.Printf("obar: wifi forget: %v", err)
				showWiFiItems()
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
			if wifiExpandedPath != "" {
				// A scan result may remove the expanded row. Keep the group
				// open while the network exists, otherwise fall back to the
				// collapsed list.
				if _, ok := wifiNetworkByID(wifiSnapshot, wifiExpandedPath); !ok {
					wifiExpandedPath = ""
					if wifiMenu != nil {
						wifiMenu.SetEscapeHandler(nil)
					}
				}
			}
			if wifiMenu != nil && wifiMenu.IsOpen() {
				header, items := wifiMenuItems(wifiSnapshot, wiFiPosition(), wifiExpandedPath)
				wifiMenu.SetItems(header, items)
			}
		case <-menuCloses:
			// A card closed itself. Only the Wi-Fi card holds a bus
			// subscription, so stop it unless that card is still open.
			if wifiMenu == nil || !wifiMenu.IsOpen() {
				wifiExpandedPath = ""
				if wifiMenu != nil {
					wifiMenu.SetEscapeHandler(nil)
				}
				stopWiFiSession()
			}
			if volumeMenu != nil && !volumeMenu.IsOpen() {
				volumeMenu, volumeMenuBar = nil, nil
				volumePage = volumeMainPage
				audioClient.WatchCard(false)
			}
			if mediaMenu != nil && !mediaMenu.IsOpen() {
				closeMediaMenu()
			}
			if trayMenu != nil && !trayMenu.IsOpen() {
				session := trayMenuSession
				trayMenu, trayMenuBar, trayMenuSession, trayMenuPath = nil, nil, nil, nil
				trayMenuTarget = tray.Target{}
				if session != nil {
					session.Close()
				}
			}
		case result := <-trayMenuOpens:
			if result.session == nil {
				continue
			}
			if result.generation != trayOpenGeneration ||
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
			cancelBatteryPending()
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
			left, width := result.bar.TrayPopupAnchor(result.target)
			if err := m.Open(left, width, menu.Header{}, items); err != nil {
				log.Printf("obar: tray menu: %v", err)
				m.Close()
				result.session.Close()
				continue
			}
			trayMenu, trayMenuBar, trayMenuTarget = m, result.bar, result.target
			trayMenuSession, trayMenuPath = result.session, nil
			trayMenuLoading = false
			go forwardTrayUpdates(result.session)
		case session := <-trayMenuUpdates:
			if session != trayMenuSession || trayMenu == nil || !trayMenu.IsOpen() {
				continue
			}
			trayMenuLoading = false
			showTrayPage(false)
		case choice := <-trayMenuChoices:
			if trayMenuSession == nil || trayMenu == nil {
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
			trayMenu, trayMenuBar, trayMenuSession, trayMenuPath = nil, nil, nil, nil
			trayMenuTarget = tray.Target{}
			trayMenuLoading = false
			session.Click(node.ID)
			if card != nil {
				card.Close()
			}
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
		case result := <-mediaArts:
			if result.url != mediaArtURL || mediaMenu == nil || !mediaMenu.IsOpen() {
				continue
			}
			mediaArt = result.cover
			refreshMediaMenu()
		case percent := <-mediaSeeks:
			if mediaMenu == nil || !mediaMenu.IsOpen() || mediaTrack.Length <= 0 {
				continue
			}
			track := mediaTrack
			position := mediaPositionState
			now := time.Now()
			go func(track mpris.NowPlaying, percent int, position mediaPosition, now time.Time) {
				target, err := seekMedia(media.media, track, position, now, percent)
				mediaSeekResults <- mediaSeekResult{trackID: track.TrackID, target: target, err: err}
			}(track, percent, position, now)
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
			go func(command mediaCommand) {
				mediaActionResults <- runMediaCommand(media.media, command)
			}(command)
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
		case event := <-pointerEvents:
			switch event.kind {
			case pointerPress:
				if bars[event.bar.Output()] != event.bar {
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
				switch event.target {
				case targetTray:
					target, ok := event.bar.TrayItemAt(event.x, event.y)
					sameMenu := ok && trayMenu != nil && trayMenuBar == event.bar && trayMenu.IsOpen() &&
						trayMenuTarget.Service == target.Service && trayMenuTarget.Path == target.Path
					closeMenus()
					if !ok {
						break
					}
					switch event.button {
					case wl.BtnLeft:
						if target.ItemIsMenu {
							if !sameMenu {
								requestTrayMenu(event.bar, target, event.x, event.y)
							}
						} else {
							trayClient.Activate(target, event.x, event.y)
						}
					case wl.BtnRight:
						if !sameMenu {
							requestTrayMenu(event.bar, target, event.x, event.y)
						}
					case wl.BtnMiddle:
						trayClient.SecondaryActivate(target, event.x, event.y)
					}
				case targetRecording:
					if event.button == wl.BtnLeft {
						closeMenus()
						go runRecordingScript()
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
				case targetWiFi:
					if event.button == wl.BtnLeft {
						handleWiFiClick(event.bar)
					}
				case targetMedia:
					switch event.button {
					case wl.BtnLeft:
						handleMediaClick(event.bar)
					case wl.BtnRight:
						// One-shot play/pause on the label, no card.
						if _, ok := mediaClient.NowPlaying(); ok {
							select {
							case mediaCommands <- mediaCommandPlayPause:
							default:
							}
						}
					}
				default:
					if event.button == wl.BtnLeft {
						// A press that closes an open menu is consumed: the
						// next press-hold can start a drag.
						menuWasOpen := onlyDismissedCard(
							batteryMenu != nil && batteryMenu.IsOpen(),
							wifiMenu != nil && wifiMenu.IsOpen(),
							trayMenu != nil && trayMenu.IsOpen(),
							volumeMenu != nil && volumeMenu.IsOpen(),
							mediaMenu != nil && mediaMenu.IsOpen())
						closeMenus()
						if !menuWasOpen && event.bar.DragAllowed(event.x, event.y) {
							drag.Press(event.bar, event.x, event.y, event.pressID)
						}
					}
				}
			case pointerMotion:
				if drag.Bar() != event.bar || drag.PressID() != event.pressID {
					continue
				}
				if drag.Motion(event.x, event.y, event.pressID) {
					closeMenus()
					cancelBatteryPending()
				}
			case pointerRelease:
				if drag.Bar() != event.bar || drag.PressID() != event.pressID {
					continue
				}
				_, edge, changed, committed := drag.Release(event.x, event.y, event.pressID)
				if !committed {
					continue
				}
				if changed {
					barPlacement.Position = edge
					for _, other := range bars {
						destroyBarMenu(other)
						destroyBarWiFiMenu(other)
						destroyBarTrayMenu(other)
						destroyBarVolumeMenu(other)
						destroyBarMediaMenu(other)
						other.SetPlacement(barPlacement)
					}
				}
			case pointerCancel:
				if drag.Bar() == event.bar && drag.PressID() == event.pressID {
					log.Printf("obar: bar drag: pointer grab lost")
					drag.Cancel()
				}
			}
		case seq := <-dragHolds:
			if drag.Hold(seq) {
				closeMenus()
				cancelBatteryPending()
			}
		case <-escapeCancels:
			if drag.Pending() || drag.Dragging() {
				drag.Cancel()
			}
		case scroll := <-barScrolls:
			if bars[scroll.bar.Output()] != scroll.bar {
				continue
			}
			if volumeMenu != nil {
				volumeMenu.ClearInteraction()
			}
			// Axis notches are positive towards the end of the bar (down);
			// scrolling up turns the volume up.
			audioClient.StepVolume(-scroll.notches)
		case result := <-profilesResults:
			if result.request != 0 {
				if result.request != batteryRequest || batteryPending == nil {
					continue
				}
				b := batteryPending
				batteryPending = nil
				if result.err != nil {
					log.Printf("obar: power profiles: %v", result.err)
					continue
				}
				profilesCache, currentProfile = result.profiles, result.current
				openBatteryMenu(b)
				refreshProfiles()
				continue
			}
			refreshInFlight = false
			if result.err == nil {
				profilesCache, currentProfile = result.profiles, result.current
			}
		case name := <-profileSet:
			currentProfile = name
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
