// Package mpris discovers MPRIS media players on the session bus and keeps the
// centred media label's text and playback state. It is event-driven: ListNames,
// NameOwnerChanged and PropertiesChanged are the only wakeups, and there is no
// polling timer.
package mpris

import (
	"context"
	"fmt"
	"log"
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

// State is the displayed media label.
type State struct {
	Text    string
	Paused  bool
	Visible bool
}

// Client caches every MPRIS player and signals Updates when the selected label
// actually changes. One goroutine owns the session-bus connection, the player
// cache and all D-Bus reads.
type Client struct {
	mu     sync.Mutex
	state  State
	update chan struct{}

	conn      *dbus.Conn
	signals   chan *dbus.Signal
	done      chan struct{}
	closeOnce sync.Once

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
		update:  make(chan struct{}, 1),
		done:    make(chan struct{}),
		players: make(map[string]*player),
		owners:  make(map[string]string),
	}
	if err := c.connect(); err != nil {
		c.logFailure(err)
		return c
	}
	go c.watch()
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

	pending := make(map[string]struct{})
	for {
		select {
		case <-c.done:
			return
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
	}
}

// warrantsRefresh ignores Volume, LoopStatus, Shuffle, Position, Can* and every
// other property: only the track text and the playing state are drawn.
func warrantsRefresh(signal *dbus.Signal) bool {
	changed, _ := signal.Body[1].(map[string]dbus.Variant)
	for key := range changed {
		if key == "Metadata" || key == "PlaybackStatus" {
			return true
		}
	}
	if len(signal.Body) >= 3 {
		invalidated, _ := signal.Body[2].([]string)
		for _, key := range invalidated {
			if key == "Metadata" || key == "PlaybackStatus" {
				return true
			}
		}
	}
	return false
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
	properties, err := c.playerProperties(name)
	if err != nil {
		if c.closed() {
			return
		}
		// The player can vanish between GetNameOwner and GetAll; its
		// NameOwnerChanged removes it without a log storm.
		c.logFailure(fmt.Errorf("properties of %s: %w", name, err))
		return
	}
	replacement := c.playerFrom(name, owner, properties, now)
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

func (c *Client) playerProperties(name string) (map[string]dbus.Variant, error) {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	var properties map[string]dbus.Variant
	object := c.conn.Object(name, mprisPath)
	if err := object.CallWithContext(ctx, propertiesInterface+".GetAll", 0, playerInterface).Store(&properties); err != nil {
		return nil, err
	}
	return properties, nil
}

func (c *Client) playerFrom(name, owner string, properties map[string]dbus.Variant, now time.Time) *player {
	status := parsePlaybackStatus(stringProperty(properties, "PlaybackStatus"))
	artists, title := parseMetadata(properties)

	replacement := &player{
		busName:      name,
		owner:        owner,
		status:       status,
		artists:      artists,
		title:        title,
		kdeConnect:   strings.HasPrefix(name, kdeConnectPrefix),
		lastActivity: now,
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

// publish recomputes the selected label and signals only a visible change.
func (c *Client) publish() {
	players := make([]player, 0, len(c.players))
	for _, cached := range c.players {
		players = append(players, *cached)
	}

	var next State
	if selected, ok := choosePlayer(players); ok {
		if text, ok := Format(selected.artists, selected.title); ok {
			next = State{
				Text:    capRunes(text, maxMediaRunes),
				Paused:  selected.status == statusPaused,
				Visible: true,
			}
		}
	}

	c.mu.Lock()
	changed := c.state != next
	c.state = next
	c.mu.Unlock()
	if !changed {
		return
	}
	select {
	case c.update <- struct{}{}:
	default:
	}
}

// Snapshot returns the last displayed label.
func (c *Client) Snapshot() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}

// Updates fires when the label text, visibility or paused state changed.
func (c *Client) Updates() <-chan struct{} { return c.update }

// Close stops the signal goroutine by closing the session-bus connection. It is
// safe to call twice.
func (c *Client) Close() {
	c.closeOnce.Do(func() {
		close(c.done)
		if c.conn != nil {
			_ = c.conn.Close()
		}
	})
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

func parseMetadata(properties map[string]dbus.Variant) ([]string, string) {
	value, ok := properties["Metadata"]
	if !ok {
		return nil, ""
	}
	metadata, ok := value.Value().(map[string]dbus.Variant)
	if !ok {
		return nil, ""
	}
	return parseArtists(metadata["xesam:artist"]), stringProperty(metadata, "xesam:title")
}

func parseArtists(value dbus.Variant) []string {
	switch artists := value.Value().(type) {
	case string:
		return cleanArtists([]string{artists})
	case []string:
		return cleanArtists(artists)
	case []any:
		names := make([]string, 0, len(artists))
		for _, artist := range artists {
			if text, ok := artist.(string); ok {
				names = append(names, text)
			}
		}
		return cleanArtists(names)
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
