// Package mpris discovers MPRIS media players on the session bus and keeps the
// centred media label's text and playback state. It is event-driven: ListNames,
// NameOwnerChanged and PropertiesChanged are the only wakeups, and there is no
// polling timer.
package mpris

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	mediaPlayerPrefix   = "org.mpris.MediaPlayer2."
	playerctldName      = "org.mpris.MediaPlayer2.playerctld"
	kdeConnectPrefix    = "org.mpris.MediaPlayer2.kdeconnect"
	playerInterface     = "org.mpris.MediaPlayer2.Player"
	propertiesInterface = "org.freedesktop.DBus.Properties"
	busService          = "org.freedesktop.DBus"
	busInterface        = "org.freedesktop.DBus"
	mprisPath           = dbus.ObjectPath("/org/mpris/MediaPlayer2")
	busPath             = dbus.ObjectPath("/org/freedesktop/DBus")

	// A hung player must not stall discovery or the signal loop forever.
	callTimeout = 2 * time.Second
)

// ErrNoPlayer is returned by a transport call when no player is selected, so a
// click while nothing plays is a no-op instead of a bus error.
var ErrNoPlayer = errors.New("mpris: no selected player")

// ErrStaleTrack is returned when an asynchronous operation was prepared for a
// selected-track generation that is no longer current.
var ErrStaleTrack = errors.New("mpris: selected track changed")

// rootInterface names the player's application interface, which carries the
// human-readable Identity used by the picker.
const rootInterface = "org.mpris.MediaPlayer2"

// State is the displayed media label. Text is the full `artist • title` form;
// Title is the compact title-only form, empty when the track has no title.
type State struct {
	Text    string
	Title   string
	Paused  bool
	Visible bool
}

// Player is one entry in the media card's player picker. Key is stable across
// bus-name instance suffixes, so a browser or player that restarts comes back
// under the same stored choice.
type Player struct {
	Key      string
	BusName  string
	Identity string
	Playing  bool
	Paused   bool
	Selected bool
}

// NowPlaying is the selected player's card data: the same track the label shows
// plus the album, cover-art URL, track id and length only the media card needs.
// It is a cached snapshot; reading it never touches the bus.
type NowPlaying struct {
	Title         string
	Artists       []string
	Album         string
	ArtURL        string
	TrackID       string
	Length        time.Duration
	Playing       bool
	Paused        bool
	CanControl    bool
	CanPlay       bool
	CanPause      bool
	CanGoNext     bool
	CanGoPrevious bool
	CanSeek       bool
	Rate          float64
	// TrackGeneration increments whenever the selected player, owner, track id
	// or ID-less track identity changes. Asynchronous artwork, position and
	// transport work is tagged with it so a reused title or object path from
	// another player can never inherit stale state.
	TrackGeneration uint64
}

// ValidTrackID reports whether id is a usable MPRIS track object path for
// SetPosition and stable track identity. Empty ids, the TrackList/NoTrack
// sentinel and malformed paths are treated as ID-less tracks.
func ValidTrackID(id string) bool {
	if id == "" || id == "/org/mpris/MediaPlayer2/TrackList/NoTrack" {
		return false
	}
	return dbus.ObjectPath(id).IsValid()
}

// Client caches every MPRIS player and signals Updates when the selected label
// actually changes. One goroutine owns the session-bus connection, the player
// cache and all D-Bus reads.
type Client struct {
	mu      sync.Mutex
	state   State
	track   NowPlaying
	hasCard bool
	// selected is the bus name the label came from. Position and the transport
	// calls read it under mu; the player cache itself stays on the watch
	// goroutine. selectedOwner is the D-Bus unique name behind that bus name.
	selected      string
	selectedOwner string
	// preferred is the owner's manual player choice (a key or a bus name). It
	// outlives that player disappearing, so the choice returns with the player.
	preferred  string
	playersUI  []Player
	update     chan struct{}
	cardUpdate chan struct{}
	seeked     chan struct{}
	reselect   chan struct{}
	reselected chan struct{}

	// lastSeek* describe the most recent Seeked signal from the selected
	// player. They are cleared when the track or player changes.
	lastSeekPos time.Duration
	lastSeekAt  time.Time
	hasSeek     bool
	// trackGeneration is the monotonic selected-track identity counter.
	trackGeneration uint64

	conn      *dbus.Conn
	signals   chan *dbus.Signal
	done      chan struct{}
	closeOnce sync.Once
	// ready closes after the first discovery pass (or a failed connect), so a
	// lazily started client can open a card without flashing "No media player".
	ready     chan struct{}
	readyOnce sync.Once
	// wg joins the signal watcher in Close, so a disable/enable cycle leaves no
	// goroutine or bus connection behind.
	wg sync.WaitGroup

	// players and owners are only touched by the owning goroutine.
	players map[string]*player
	owners  map[string]string

	logMu     sync.Mutex
	lastError string
}

// New starts following NameOwnerChanged and PropertiesChanged. The existing
// players are read on the background goroutine, so a slow or hung player cannot
// delay the first frame. A missing session bus hides the label for the session
// with one log line; there is no reconnect timer.
func New() *Client {
	c := &Client{
		update:     make(chan struct{}, 1),
		cardUpdate: make(chan struct{}, 1),
		seeked:     make(chan struct{}, 1),
		reselect:   make(chan struct{}, 1),
		reselected: make(chan struct{}, 1),
		done:       make(chan struct{}),
		ready:      make(chan struct{}),
		players:    make(map[string]*player),
		owners:     make(map[string]string),
	}
	if err := c.connect(); err != nil {
		c.closeReady()
		c.logFailure(err)
		return c
	}
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		c.watch()
	}()
	return c
}

func (c *Client) connect() error {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return fmt.Errorf("session bus: %w", err)
	}
	// Subscribe before reading so a player that changes between the read and
	// the subscription is not missed.
	if err := conn.AddMatchSignal(
		dbus.WithMatchObjectPath(mprisPath),
		dbus.WithMatchInterface(propertiesInterface),
		dbus.WithMatchMember("PropertiesChanged"),
	); err != nil {
		conn.Close()
		return fmt.Errorf("match PropertiesChanged: %w", err)
	}
	if err := conn.AddMatchSignal(
		dbus.WithMatchObjectPath(mprisPath),
		dbus.WithMatchInterface(playerInterface),
		dbus.WithMatchMember("Seeked"),
	); err != nil {
		conn.Close()
		return fmt.Errorf("match Seeked: %w", err)
	}
	// arg0namespace limits the bus traffic to MPRIS names; playerctld is
	// filtered in isPlayerName.
	if err := conn.AddMatchSignal(
		dbus.WithMatchSender(busService),
		dbus.WithMatchObjectPath(busPath),
		dbus.WithMatchInterface(busInterface),
		dbus.WithMatchMember("NameOwnerChanged"),
		dbus.WithMatchArg0Namespace(strings.TrimSuffix(mediaPlayerPrefix, ".")),
	); err != nil {
		conn.Close()
		return fmt.Errorf("match NameOwnerChanged: %w", err)
	}

	c.conn = conn
	c.signals = make(chan *dbus.Signal, 64)
	conn.Signal(c.signals)
	return nil
}

// discover reads the names already on the bus. Players publish their name a
// little after starting, so NameOwnerChanged covers the rest.
func (c *Client) discover() {
	names, err := c.listNames()
	if err != nil {
		if !c.closed() {
			c.logFailure(err)
		}
		return
	}
	// Every player discovered at startup shares one timestamp. There is no
	// real recency yet, so the bus-name tie-break decides deterministically
	// instead of ListNames order.
	now := time.Now()
	for _, name := range names {
		if isPlayerName(name) {
			c.refreshPlayerAt(name, now)
		}
	}
	c.publish()
}

func (c *Client) listNames() ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	var names []string
	object := c.conn.Object(busService, busPath)
	if err := object.CallWithContext(ctx, busInterface+".ListNames", 0).Store(&names); err != nil {
		return nil, fmt.Errorf("list names: %w", err)
	}
	return names, nil
}

// watch handles signals in batches. Players send metadata in bursts, so all
// queued signals are folded into one refresh per affected player instead of one
// GetAll per signal.
func (c *Client) watch() {
	// Discovery lives here, on the goroutine that owns the player cache, so
	// New returns before any player is queried. Signals sent meanwhile queue
	// on c.signals and are folded in right after discovery.
	c.discover()
	c.closeReady()

	pending := make(map[string]struct{})
	for {
		select {
		case <-c.done:
			return
		case <-c.reselect:
			c.publish()
			select {
			case c.reselected <- struct{}{}:
			default:
			}
		case signal, ok := <-c.signals:
			if !ok {
				c.flush(pending)
				return
			}
			c.handle(signal, pending)
		}

		for {
			select {
			case <-c.done:
				return
			case next, ok := <-c.signals:
				if !ok {
					c.flush(pending)
					return
				}
				c.handle(next, pending)
			default:
				c.flush(pending)
				pending = make(map[string]struct{})
				goto drained
			}
		}
	drained:
	}
}

func (c *Client) flush(pending map[string]struct{}) {
	names := make([]string, 0, len(pending))
	for name := range pending {
		names = append(names, name)
	}
	// A deterministic order keeps two players in one burst reproducible.
	sort.Strings(names)
	for _, name := range names {
		// A name can be pending because it just appeared (no cache entry yet)
		// or because its properties changed. Both need one GetAll.
		c.refreshPlayer(name)
	}
	if len(names) > 0 {
		c.publish()
	}
}

func (c *Client) handle(signal *dbus.Signal, pending map[string]struct{}) {
	switch signal.Name {
	case busInterface + ".NameOwnerChanged":
		if len(signal.Body) < 3 {
			return
		}
		name, _ := signal.Body[0].(string)
		oldOwner, _ := signal.Body[1].(string)
		newOwner, _ := signal.Body[2].(string)
		if !isPlayerName(name) {
			return
		}
		if newOwner == "" {
			c.removePlayer(name, oldOwner)
			return
		}
		// A new owner is a late start or a restart. Read it again with the new
		// owner so an old sender's signals can never keep the label alive.
		delete(c.players, name)
		delete(c.owners, oldOwner)
		pending[name] = struct{}{}
	case propertiesInterface + ".PropertiesChanged":
		if signal.Path != mprisPath || len(signal.Body) < 2 {
			return
		}
		iface, ok := signal.Body[0].(string)
		if !ok || iface != playerInterface {
			return
		}
		busName := c.nameForSender(signal.Sender)
		if busName == "" {
			return
		}
		if !warrantsRefresh(signal) {
			return
		}
		pending[busName] = struct{}{}
	case playerInterface + ".Seeked":
		if signal.Path != mprisPath || len(signal.Body) < 1 {
			return
		}
		busName := c.nameForSender(signal.Sender)
		if busName == "" {
			return
		}
		microseconds, ok := positionMicroseconds(signal.Body[0])
		if !ok {
			return
		}
		if microseconds < 0 {
			microseconds = 0
		}
		c.mu.Lock()
		if c.selected != busName {
			c.mu.Unlock()
			return
		}
		c.lastSeekPos = time.Duration(microseconds) * time.Microsecond
		c.lastSeekAt = time.Now()
		c.hasSeek = true
		c.mu.Unlock()
		select {
		case c.seeked <- struct{}{}:
		default:
		}
	}
}

// warrantsRefresh ignores Volume, LoopStatus, Shuffle, Position and every
// other property: only the track, playback state, controls and rate are drawn.
func warrantsRefresh(signal *dbus.Signal) bool {
	if len(signal.Body) < 2 {
		return false
	}
	changed, _ := signal.Body[1].(map[string]dbus.Variant)
	for key := range changed {
		if refreshProperty(key) {
			return true
		}
	}
	if len(signal.Body) >= 3 {
		invalidated, _ := signal.Body[2].([]string)
		for _, key := range invalidated {
			if refreshProperty(key) {
				return true
			}
		}
	}
	return false
}

func refreshProperty(key string) bool {
	switch key {
	case "Metadata", "PlaybackStatus",
		"CanControl", "CanPlay", "CanPause", "CanGoNext", "CanGoPrevious", "CanSeek",
		"Rate":
		return true
	default:
		return false
	}
}

func (c *Client) nameForSender(sender string) string {
	if sender == "" {
		return ""
	}
	return c.owners[sender]
}

// refreshPlayer re-reads one player during normal signal handling.
func (c *Client) refreshPlayer(name string) {
	c.refreshPlayerAt(name, time.Now())
}

// refreshPlayerAt re-reads one player's status and metadata through one
// Properties.GetAll call, stamping activity with now.
func (c *Client) refreshPlayerAt(name string, now time.Time) {
	owner, err := c.nameOwner(name)
	if err != nil {
		if c.closed() {
			return
		}
		c.logFailure(fmt.Errorf("owner of %s: %w", name, err))
		return
	}
	if owner == "" {
		c.removePlayer(name, "")
		return
	}
	properties, err := c.playerProperties(name, playerInterface)
	if err != nil {
		if c.closed() {
			return
		}
		// The player can vanish between GetNameOwner and GetAll; its
		// NameOwnerChanged removes it without a log storm.
		c.logFailure(fmt.Errorf("properties of %s: %w", name, err))
		return
	}
	// Identity names the player in the picker. A player that does not expose
	// the root interface still works and falls back to its bus-name key.
	identityProperties, _ := c.playerProperties(name, rootInterface)
	replacement := c.playerFrom(name, owner, properties, stringProperty(identityProperties, "Identity"), now)
	c.players[name] = replacement
	c.owners[owner] = name
	c.clearLog()
}

func (c *Client) nameOwner(name string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	var owner string
	object := c.conn.Object(busService, busPath)
	if err := object.CallWithContext(ctx, busInterface+".GetNameOwner", 0, name).Store(&owner); err != nil {
		if dbusErrorName(err) == "org.freedesktop.DBus.Error.NameHasNoOwner" {
			return "", nil
		}
		return "", err
	}
	return owner, nil
}

func (c *Client) playerProperties(name, iface string) (map[string]dbus.Variant, error) {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	var properties map[string]dbus.Variant
	object := c.conn.Object(name, mprisPath)
	if err := object.CallWithContext(ctx, propertiesInterface+".GetAll", 0, iface).Store(&properties); err != nil {
		return nil, err
	}
	return properties, nil
}

func (c *Client) playerFrom(name, owner string, properties map[string]dbus.Variant, identity string, now time.Time) *player {
	status := parsePlaybackStatus(stringProperty(properties, "PlaybackStatus"))
	metadata := parseMetadata(properties)
	canControl := boolProperty(properties, "CanControl", true)

	replacement := &player{
		busName:       name,
		key:           playerKey(name),
		identity:      identity,
		owner:         owner,
		status:        status,
		artists:       metadata.artists,
		title:         metadata.title,
		album:         metadata.album,
		artURL:        metadata.artURL,
		trackID:       metadata.trackID,
		length:        metadata.length,
		kdeConnect:    strings.HasPrefix(name, kdeConnectPrefix),
		canControl:    canControl,
		canPlay:       canControl && boolProperty(properties, "CanPlay", true),
		canPause:      canControl && boolProperty(properties, "CanPause", true),
		canGoNext:     canControl && boolProperty(properties, "CanGoNext", true),
		canGoPrevious: canControl && boolProperty(properties, "CanGoPrevious", true),
		canSeek:       canControl && boolProperty(properties, "CanSeek", false),
		rate:          rateProperty(properties),
		lastActivity:  now,
	}
	if status == statusPlaying {
		if previous := c.players[name]; previous != nil && previous.status == statusPlaying {
			replacement.playingSince = previous.playingSince
		} else {
			replacement.playingSince = now
		}
	}
	return replacement
}

func (c *Client) removePlayer(name, owner string) {
	previous, known := c.players[name]
	oldOwner := owner
	if known {
		delete(c.players, name)
		if previous.owner != "" {
			oldOwner = previous.owner
		}
	}
	if oldOwner != "" {
		delete(c.owners, oldOwner)
	}
	if known {
		c.publish()
	}
}

// publish recomputes the selected label and card and signals only a visible
// change.
func (c *Client) publish() {
	players := make([]player, 0, len(c.players))
	for _, cached := range c.players {
		players = append(players, *cached)
	}

	preferred := c.Preferred()

	var next State
	var card NowPlaying
	selectedName := ""
	selectedOwner := ""
	hasCard := false
	if selected, ok := choosePlayer(players, preferred); ok {
		if text, ok := Format(selected.artists, selected.title); ok {
			title, _ := FormatTitle(selected.title)
			next = State{
				Text:    capRunes(text, maxMediaRunes),
				Title:   title,
				Paused:  selected.status == statusPaused,
				Visible: true,
			}
		}
		card = NowPlaying{
			Title:         selected.title,
			Artists:       selected.artists,
			Album:         selected.album,
			ArtURL:        selected.artURL,
			TrackID:       selected.trackID,
			Length:        selected.length,
			Playing:       selected.status == statusPlaying,
			Paused:        selected.status == statusPaused,
			CanControl:    selected.canControl,
			CanPlay:       selected.canPlay,
			CanPause:      selected.canPause,
			CanGoNext:     selected.canGoNext,
			CanGoPrevious: selected.canGoPrevious,
			CanSeek:       selected.canSeek,
			Rate:          selected.rate,
		}
		selectedName = selected.busName
		selectedOwner = selected.owner
		hasCard = true
	}

	// The picker lists every player the bar can actually show: paused players
	// are included, stopped and track-less stubs are not.
	list := make([]Player, 0, len(players))
	for _, candidate := range players {
		if !candidate.hasTrack() || candidate.status == statusStopped || candidate.status == statusUnknown {
			continue
		}
		list = append(list, Player{
			Key:      candidate.key,
			BusName:  candidate.busName,
			Identity: candidate.identity,
			Playing:  candidate.status == statusPlaying,
			Paused:   candidate.status == statusPaused,
			Selected: candidate.busName == selectedName,
		})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Identity != list[j].Identity {
			return list[i].Identity < list[j].Identity
		}
		return list[i].Key < list[j].Key
	})

	c.mu.Lock()
	prevTrack := c.track
	prevHasCard := c.hasCard
	prevSelected := c.selected
	prevOwner := c.selectedOwner
	metadataChanged := prevTrack.Title != card.Title ||
		prevTrack.Album != card.Album ||
		prevTrack.Length != card.Length ||
		!slices.Equal(prevTrack.Artists, card.Artists)
	trackIdentityChanged := card.TrackID != prevTrack.TrackID ||
		(!ValidTrackID(card.TrackID) && metadataChanged)
	identityChanged := !hasCard || selectedName != prevSelected || selectedOwner != prevOwner || trackIdentityChanged
	if identityChanged && (hasCard || prevHasCard) {
		c.trackGeneration++
	}
	card.TrackGeneration = c.trackGeneration
	changed := c.state != next
	cardChanged := changed || prevHasCard != hasCard || prevSelected != selectedName ||
		prevOwner != selectedOwner || !nowPlayingEqual(prevTrack, card)
	c.state = next
	c.track, c.hasCard, c.selected, c.selectedOwner = card, hasCard, selectedName, selectedOwner
	c.playersUI = list
	if !hasCard || selectedName != prevSelected || selectedOwner != prevOwner || trackIdentityChanged {
		c.lastSeekPos = 0
		c.lastSeekAt = time.Time{}
		c.hasSeek = false
	}
	c.mu.Unlock()
	if changed {
		select {
		case c.update <- struct{}{}:
		default:
		}
	}
	if cardChanged {
		select {
		case c.cardUpdate <- struct{}{}:
		default:
		}
	}
}

// nowPlayingEqual compares every card field, including capability and rate
// changes that leave the compact bar label untouched.
func nowPlayingEqual(a, b NowPlaying) bool {
	return a.Title == b.Title &&
		slices.Equal(a.Artists, b.Artists) &&
		a.Album == b.Album &&
		a.ArtURL == b.ArtURL &&
		a.TrackID == b.TrackID &&
		a.Length == b.Length &&
		a.Playing == b.Playing &&
		a.Paused == b.Paused &&
		a.CanControl == b.CanControl &&
		a.CanPlay == b.CanPlay &&
		a.CanPause == b.CanPause &&
		a.CanGoNext == b.CanGoNext &&
		a.CanGoPrevious == b.CanGoPrevious &&
		a.CanSeek == b.CanSeek &&
		a.Rate == b.Rate &&
		a.TrackGeneration == b.TrackGeneration
}

// Snapshot returns the last displayed label.
func (c *Client) Snapshot() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}

// NowPlaying returns the selected player's card data. It reports false when no
// player is shown, which is the same condition that hides the label.
func (c *Client) NowPlaying() (NowPlaying, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	card := c.track
	card.Artists = append([]string(nil), card.Artists...)
	return card, c.hasCard && c.state.Visible
}

// Select sets the owner's manual player choice. key is a stable player key or a
// full bus name. It never changes playback; the watch goroutine republishes the
// label and card and signals Reselections. An empty key returns to automatic
// selection.
func (c *Client) Select(key string) {
	key = strings.TrimSpace(key)
	c.mu.Lock()
	c.preferred = key
	c.mu.Unlock()
	select {
	case c.reselect <- struct{}{}:
	default:
	}
}

// Preferred returns the stored manual choice, if any.
func (c *Client) Preferred() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.preferred
}

// Reselections fires after Select has been applied to the cached label, even
// when the label text did not change, so an open card can rebuild.
func (c *Client) Reselections() <-chan struct{} { return c.reselected }

// Players returns the displayable players for the picker, sorted by identity.
func (c *Client) Players() []Player {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Player(nil), c.playersUI...)
}

// playerKey strips the per-process instance suffix so a restarted browser or
// player matches the stored manual choice.
func playerKey(busName string) string {
	key := strings.TrimPrefix(busName, mediaPlayerPrefix)
	if index := strings.Index(key, ".instance"); index > 0 {
		key = key[:index]
	}
	return key
}

// Position reads the selected player's Position. It is a D-Bus call, so callers
// keep it off the Wayland dispatch path. A paused or stopped player's position
// does not change, and nothing here advances it locally.
func (c *Client) Position() (time.Duration, bool) {
	c.mu.Lock()
	name := c.selected
	c.mu.Unlock()
	if name == "" || c.conn == nil {
		return 0, false
	}
	position, ok := c.readPosition(context.Background(), name)
	return position, ok
}

// SelectedForGeneration returns the current selected track and unique D-Bus
// owner, but only while generation is still the active selected-track
// generation. Callers capture the owner under the mutex and direct the bounded
// D-Bus call to that owner so a reused bus name can never receive stale work.
func (c *Client) SelectedForGeneration(generation uint64) (NowPlaying, string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.hasCard || c.selected == "" {
		return NowPlaying{}, "", ErrNoPlayer
	}
	if c.trackGeneration != generation {
		return NowPlaying{}, "", ErrStaleTrack
	}
	if c.selectedOwner == "" {
		return NowPlaying{}, "", ErrNoPlayer
	}
	card := c.track
	card.Artists = append([]string(nil), card.Artists...)
	return card, c.selectedOwner, nil
}

// CallOwner runs one MPRIS Player method against a captured unique owner with a
// bounded context. It is the generation-safe path used by opill's worker.
func (c *Client) CallOwner(ctx context.Context, owner, method string, args ...any) error {
	if owner == "" || c.conn == nil {
		return ErrNoPlayer
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	object := c.conn.Object(owner, mprisPath)
	return object.CallWithContext(callCtx, playerInterface+"."+method, 0, args...).Err
}

// PositionForGeneration reads Position from the captured owner while generation
// is still current. It is the generation-safe form used by opill's coalesced
// timeline sampler.
func (c *Client) PositionForGeneration(ctx context.Context, generation uint64) (time.Duration, bool) {
	c.mu.Lock()
	if !c.hasCard || c.selected == "" {
		c.mu.Unlock()
		return 0, false
	}
	if c.trackGeneration != generation || c.selectedOwner == "" {
		c.mu.Unlock()
		return 0, false
	}
	owner := c.selectedOwner
	c.mu.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	return c.readPosition(ctx, owner)
}

func (c *Client) readPosition(ctx context.Context, destination string) (time.Duration, bool) {
	if destination == "" || c.conn == nil {
		return 0, false
	}
	if err := ctx.Err(); err != nil {
		return 0, false
	}
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	var value dbus.Variant
	object := c.conn.Object(destination, mprisPath)
	if err := object.CallWithContext(callCtx, propertiesInterface+".Get", 0, playerInterface, "Position").Store(&value); err != nil {
		return 0, false
	}
	microseconds, ok := positionMicroseconds(value.Value())
	if !ok {
		return 0, false
	}
	if microseconds < 0 {
		microseconds = 0
	}
	return time.Duration(microseconds) * time.Microsecond, true
}

func positionMicroseconds(value any) (int64, bool) {
	switch position := value.(type) {
	case int64:
		return position, true
	case uint64:
		return int64(position), true
	case int32:
		return int64(position), true
	case float64:
		return int64(position), true
	default:
		return 0, false
	}
}

// PlayPause toggles the selected player in one MPRIS call. It is the right-click
// action on the bar and the card's middle control.
func (c *Client) PlayPause() error { return c.callPlayer("PlayPause") }

// Previous asks the selected player for the previous track.
func (c *Client) Previous() error { return c.callPlayer("Previous") }

// Next asks the selected player for the next track.
func (c *Client) Next() error { return c.callPlayer("Next") }

// SetPosition moves the playhead to position on the track named by trackID.
// MPRIS types the id as an object path, and a player without one cannot take an
// absolute seek, so the caller uses Seek instead.
func (c *Client) SetPosition(trackID string, position time.Duration) error {
	if !ValidTrackID(trackID) {
		return ErrNoPlayer
	}
	return c.callPlayerArgs("SetPosition", dbus.ObjectPath(trackID), position.Microseconds())
}

// Seek moves the playhead by a relative offset, the fallback when the player
// publishes no track id.
func (c *Client) Seek(offset time.Duration) error {
	return c.callPlayerArgs("Seek", offset.Microseconds())
}

// callPlayer runs one transport method against the selected player. The player
// reports the resulting PlaybackStatus through PropertiesChanged, so no state
// is written here.
func (c *Client) callPlayer(method string) error {
	return c.callPlayerArgs(method)
}

func (c *Client) callPlayerArgs(method string, args ...any) error {
	c.mu.Lock()
	name := c.selected
	c.mu.Unlock()
	if name == "" || c.conn == nil {
		return ErrNoPlayer
	}
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	object := c.conn.Object(name, mprisPath)
	return object.CallWithContext(ctx, playerInterface+"."+method, 0, args...).Err
}

// Updates fires when the label text, visibility or paused state changed.
func (c *Client) Updates() <-chan struct{} { return c.update }

// CardUpdates fires when any NowPlaying card field changed, including album,
// cover art, length, capabilities and rate that leave the label unchanged.
func (c *Client) CardUpdates() <-chan struct{} { return c.cardUpdate }

// Seeked fires when the selected player emits an MPRIS Seeked signal.
func (c *Client) Seeked() <-chan struct{} { return c.seeked }

// LastSeek returns the position and time of the most recent Seeked signal from
// the selected player, if one has been received for the current track.
func (c *Client) LastSeek() (pos time.Duration, at time.Time, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.hasSeek {
		return 0, time.Time{}, false
	}
	return c.lastSeekPos, c.lastSeekAt, true
}

// Ready closes after the first discovery pass, so a card opened immediately
// after a lazy start can wait for the player cache instead of reporting no
// player. It also closes on a failed connect.
func (c *Client) Ready() <-chan struct{} { return c.ready }

func (c *Client) closeReady() {
	c.readyOnce.Do(func() { close(c.ready) })
}

// Close stops the signal goroutine by closing the session-bus connection and
// waits for it to exit. It is safe to call twice.
func (c *Client) Close() {
	c.closeOnce.Do(func() {
		close(c.done)
		if c.conn != nil {
			_ = c.conn.Close()
		}
	})
	c.closeReady()
	c.wg.Wait()
}

func (c *Client) closed() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

func isPlayerName(name string) bool {
	return strings.HasPrefix(name, mediaPlayerPrefix) && name != playerctldName
}

func stringProperty(properties map[string]dbus.Variant, key string) string {
	value, ok := properties[key]
	if !ok {
		return ""
	}
	text, _ := value.Value().(string)
	return text
}

func boolProperty(properties map[string]dbus.Variant, key string, fallback bool) bool {
	value, ok := properties[key]
	if !ok {
		return fallback
	}
	parsed, ok := value.Value().(bool)
	if !ok {
		return false
	}
	return parsed
}

func rateProperty(properties map[string]dbus.Variant) float64 {
	value, ok := properties["Rate"]
	if !ok {
		return 1.0
	}
	rate, ok := value.Value().(float64)
	if !ok || rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
		return 1.0
	}
	return rate
}

// trackMetadata is the part of an MPRIS Metadata dictionary the bar draws.
type trackMetadata struct {
	artists []string
	title   string
	album   string
	artURL  string
	trackID string
	length  time.Duration
}

func parseMetadata(properties map[string]dbus.Variant) trackMetadata {
	value, ok := properties["Metadata"]
	if !ok {
		return trackMetadata{}
	}
	metadata, ok := value.Value().(map[string]dbus.Variant)
	if !ok {
		return trackMetadata{}
	}
	return trackMetadata{
		artists: parseArtists(metadata["xesam:artist"]),
		title:   stringProperty(metadata, "xesam:title"),
		album:   stringProperty(metadata, "xesam:album"),
		artURL:  stringProperty(metadata, "mpris:artUrl"),
		trackID: trackID(metadata["mpris:trackid"]),
		length:  parseLength(metadata["mpris:length"]),
	}
}

// trackID reads mpris:trackid, which the spec types as an object path. Some
// players send a plain string; both are accepted as the id SetPosition needs.
func trackID(value dbus.Variant) string {
	switch id := value.Value().(type) {
	case dbus.ObjectPath:
		return string(id)
	case string:
		return id
	default:
		return ""
	}
}

// parseLength converts the microseconds in mpris:length. Players type it as
// int64, but some send uint64 or a floating value, and streams omit it.
func parseLength(value dbus.Variant) time.Duration {
	microseconds, ok := positionMicroseconds(value.Value())
	if !ok || microseconds <= 0 {
		return 0
	}
	return time.Duration(microseconds) * time.Microsecond
}

func parseArtists(value dbus.Variant) []string {
	switch artists := value.Value().(type) {
	case string:
		return CleanArtists([]string{artists})
	case []string:
		return CleanArtists(artists)
	case []any:
		names := make([]string, 0, len(artists))
		for _, artist := range artists {
			if text, ok := artist.(string); ok {
				names = append(names, text)
			}
		}
		return CleanArtists(names)
	default:
		return nil
	}
}

func dbusErrorName(err error) string {
	switch dbusErr := err.(type) {
	case dbus.Error:
		return dbusErr.Name
	case *dbus.Error:
		return dbusErr.Name
	default:
		return ""
	}
}

func (c *Client) logFailure(err error) {
	c.logMu.Lock()
	defer c.logMu.Unlock()
	if c.lastError == err.Error() {
		return
	}
	c.lastError = err.Error()
	log.Printf("obar: mpris: %v", err)
}

func (c *Client) clearLog() {
	c.logMu.Lock()
	c.lastError = ""
	c.logMu.Unlock()
}
