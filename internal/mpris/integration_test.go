package mpris

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/vyrx-dev/obar/internal/testutil"
)

func TestClientFollowsPlayersOnPrivateBus(t *testing.T) {
	startPrivateSessionBus(t)

	mpd := startFakePlayer(t, "org.mpris.MediaPlayer2.mpd", "Paused", []string{"kensuke ushio"}, "in the pool")
	client := New()
	t.Cleanup(client.Close)

	waitForState(t, client, State{Text: "kensuke ushio • in the pool", Title: "in the pool", Paused: true, Visible: true})

	mpd.set("Playing", []string{"kensuke ushio"}, "in the pool")
	waitForState(t, client, State{Text: "kensuke ushio • in the pool", Title: "in the pool", Visible: true})

	mpd.set("Playing", []string{"kensuke ushio"}, "the other side")
	waitForState(t, client, State{Text: "kensuke ushio • the other side", Title: "the other side", Visible: true})

	// Players sometimes send Metadata only as an invalidated key; the client
	// must re-read it with GetAll.
	mpd.setSilent("Playing", []string{"kensuke ushio"}, "silent update")
	mpd.emitInvalidatedMetadata()
	waitForState(t, client, State{Text: "kensuke ushio • silent update", Title: "silent update", Visible: true})

	mpd.set("Stopped", []string{"kensuke ushio"}, "silent update")
	waitForState(t, client, State{})

	mpd.set("Playing", []string{"kensuke ushio"}, "back again")
	waitForState(t, client, State{Text: "kensuke ushio • back again", Title: "back again", Visible: true})

	// Closing the connection removes the name; the label must not keep the
	// dead player's metadata.
	mpd.conn.Close()
	waitForState(t, client, State{})

	// A player may own the same well-known name again on a new connection.
	restarted := startFakePlayer(t, "org.mpris.MediaPlayer2.mpd", "Paused", []string{"restarted"}, "track")
	waitForState(t, client, State{Text: "restarted • track", Title: "track", Paused: true, Visible: true})
	restarted.conn.Close()
	waitForState(t, client, State{})
}

func TestClientFollowsMultiplePlayersOnPrivateBus(t *testing.T) {
	startPrivateSessionBus(t)

	mpd := startFakePlayer(t, "org.mpris.MediaPlayer2.mpd", "Paused", []string{"kensuke ushio"}, "in the pool")
	phone := startFakePlayer(t, "org.mpris.MediaPlayer2.kdeconnect.phone", "Playing", []string{"phone"}, "notification")

	client := New()
	t.Cleanup(client.Close)

	// KDE Connect publishes a player for phone notifications. A real player
	// wins even while it is only paused.
	waitForState(t, client, State{Text: "kensuke ushio • in the pool", Title: "in the pool", Paused: true, Visible: true})

	mpd.set("Stopped", []string{"kensuke ushio"}, "in the pool")
	waitForState(t, client, State{Text: "phone • notification", Title: "notification", Visible: true})

	// The real player starts again and takes the label back even though KDE
	// Connect reported more recent activity.
	mpd.set("Playing", []string{"kensuke ushio"}, "in the pool")
	waitForState(t, client, State{Text: "kensuke ushio • in the pool", Title: "in the pool", Visible: true})

	// With the real player stopped, KDE Connect is eligible again; when it
	// exits too, the label hides instead of keeping stale metadata.
	mpd.set("Stopped", []string{"kensuke ushio"}, "in the pool")
	waitForState(t, client, State{Text: "phone • notification", Title: "notification", Visible: true})
	phone.conn.Close()
	waitForState(t, client, State{})
}

// startPrivateSessionBus runs its own dbus-daemon and points
// DBUS_SESSION_BUS_ADDRESS at it, so no fake service ever reaches the owner's
// real bus.
func startPrivateSessionBus(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("dbus-daemon"); err != nil {
		t.Skip("dbus-daemon is not installed")
	}
	// Keep the socket in a short path, so a run cannot leave a /tmp/dbus-* file
	// behind and a long TMPDIR cannot exceed the sun_path limit.
	socket := filepath.Join(testutil.ShortTempDir(t), "bus")
	command := exec.Command("dbus-daemon", "--session", "--print-address=1", "--nofork", "--nopidfile", "--address=unix:path="+socket)
	output, err := command.StdoutPipe()
	if err != nil {
		t.Fatalf("dbus-daemon stdout: %v", err)
	}
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		t.Fatalf("start dbus-daemon: %v", err)
	}
	t.Cleanup(func() {
		if command.Process == nil {
			return
		}
		_ = command.Process.Signal(syscall.SIGTERM)
		waited := make(chan struct{})
		go func() {
			_ = command.Wait()
			close(waited)
		}()
		select {
		case <-waited:
		case <-time.After(5 * time.Second):
			_ = command.Process.Kill()
			<-waited
		}
	})

	address, err := bufio.NewReader(output).ReadString('\n')
	if err != nil {
		t.Fatalf("read dbus-daemon address: %v (%s)", err, stderr.String())
	}
	address = strings.TrimSpace(address)
	if address == "" {
		t.Fatalf("dbus-daemon printed no address (%s)", stderr.String())
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", address)
}

type fakePlayer struct {
	mu             sync.Mutex
	status         string
	artists        []string
	title          string
	album          string
	identity       string
	artURL         string
	trackID        string
	lengthMicros   int64
	positionMicros int64
	extra          map[string]dbus.Variant
	positionReads  int
	setPositions   []int64
	seekOffsets    []int64
	calls          []string
	conn           *dbus.Conn
}

func startFakePlayer(t *testing.T, name, status string, artists []string, title string) *fakePlayer {
	t.Helper()
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatalf("fake player connection: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	fake := &fakePlayer{status: status, artists: artists, title: title, conn: conn}
	if err := conn.Export(fake, mprisPath, propertiesInterface); err != nil {
		t.Fatalf("export fake player: %v", err)
	}
	// A method table keeps the MPRIS Seek name while the helper stays a plain
	// function, so go vet does not read it as an io.Seeker implementation.
	if err := conn.ExportMethodTable(map[string]interface{}{
		"PlayPause":   fake.PlayPause,
		"Previous":    fake.Previous,
		"Next":        fake.Next,
		"SetPosition": fake.SetPosition,
		"Seek":        func(offset int64) *dbus.Error { return fake.seekOffset(offset) },
	}, mprisPath, playerInterface); err != nil {
		t.Fatalf("export fake player interface: %v", err)
	}
	reply, err := conn.RequestName(name, dbus.NameFlagDoNotQueue)
	if err != nil {
		t.Fatalf("request %s: %v", name, err)
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("request %s: reply %v", name, reply)
	}
	return fake
}

func (f *fakePlayer) GetAll(interfaceName string) (map[string]dbus.Variant, *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if interfaceName == rootInterface {
		return map[string]dbus.Variant{"Identity": dbus.MakeVariant(f.identity)}, nil
	}
	if interfaceName != playerInterface {
		return map[string]dbus.Variant{}, nil
	}
	properties := map[string]dbus.Variant{
		"PlaybackStatus": dbus.MakeVariant(f.status),
		"Metadata":       dbus.MakeVariant(f.metadataLocked()),
	}
	for key, value := range f.extra {
		properties[key] = value
	}
	return properties, nil
}

func (f *fakePlayer) Get(interfaceName, propertyName string) (dbus.Variant, *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if interfaceName != playerInterface {
		return dbus.MakeVariant(""), dbus.NewError("org.freedesktop.DBus.Error.UnknownProperty", nil)
	}
	switch propertyName {
	case "Position":
		f.positionReads++
		return dbus.MakeVariant(f.positionMicros), nil
	case "PlaybackStatus":
		return dbus.MakeVariant(f.status), nil
	default:
		if value, ok := f.extra[propertyName]; ok {
			return value, nil
		}
		return dbus.MakeVariant(""), dbus.NewError("org.freedesktop.DBus.Error.UnknownProperty", nil)
	}
}

// PlayPause behaves like a real player: it flips the status and announces it.
func (f *fakePlayer) PlayPause() *dbus.Error {
	f.mu.Lock()
	f.calls = append(f.calls, "PlayPause")
	if f.status == "Playing" {
		f.status = "Paused"
	} else {
		f.status = "Playing"
	}
	f.mu.Unlock()
	f.emitChanged()
	return nil
}

func (f *fakePlayer) Previous() *dbus.Error {
	f.mu.Lock()
	f.calls = append(f.calls, "Previous")
	f.mu.Unlock()
	return nil
}

func (f *fakePlayer) Next() *dbus.Error {
	f.mu.Lock()
	f.calls = append(f.calls, "Next")
	f.mu.Unlock()
	return nil
}

func (f *fakePlayer) SetPosition(trackID dbus.ObjectPath, position int64) *dbus.Error {
	f.mu.Lock()
	f.calls = append(f.calls, "SetPosition:"+string(trackID))
	f.setPositions = append(f.setPositions, position)
	f.positionMicros = position
	f.mu.Unlock()
	return nil
}

func (f *fakePlayer) seekOffset(offset int64) *dbus.Error {
	f.mu.Lock()
	f.calls = append(f.calls, "Seek")
	f.seekOffsets = append(f.seekOffsets, offset)
	f.positionMicros += offset
	f.mu.Unlock()
	return nil
}

func (f *fakePlayer) positionReadCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.positionReads
}

func (f *fakePlayer) setPositionCalls() []int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]int64(nil), f.setPositions...)
}

func (f *fakePlayer) seekCalls() []int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]int64(nil), f.seekOffsets...)
}

func (f *fakePlayer) called() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func (f *fakePlayer) metadataLocked() map[string]dbus.Variant {
	artists := f.artists
	if artists == nil {
		artists = []string{}
	}
	metadata := map[string]dbus.Variant{
		"xesam:artist": dbus.MakeVariant(artists),
		"xesam:title":  dbus.MakeVariant(f.title),
	}
	if f.album != "" {
		metadata["xesam:album"] = dbus.MakeVariant(f.album)
	}
	if f.lengthMicros > 0 {
		metadata["mpris:length"] = dbus.MakeVariant(f.lengthMicros)
	}
	if f.artURL != "" {
		metadata["mpris:artUrl"] = dbus.MakeVariant(f.artURL)
	}
	if f.trackID != "" {
		metadata["mpris:trackid"] = dbus.MakeVariant(dbus.ObjectPath(f.trackID))
	}
	return metadata
}

func (f *fakePlayer) set(status string, artists []string, title string) {
	f.setSilent(status, artists, title)
	f.emitChanged()
}

func (f *fakePlayer) setSilent(status string, artists []string, title string) {
	f.mu.Lock()
	f.status, f.artists, f.title = status, artists, title
	f.mu.Unlock()
}

func (f *fakePlayer) emitChanged() {
	f.mu.Lock()
	changed := map[string]dbus.Variant{
		"PlaybackStatus": dbus.MakeVariant(f.status),
		"Metadata":       dbus.MakeVariant(f.metadataLocked()),
	}
	f.mu.Unlock()
	_ = f.conn.Emit(mprisPath, propertiesInterface+".PropertiesChanged", playerInterface, changed, []string{})
}

func (f *fakePlayer) emitInvalidatedMetadata() {
	_ = f.conn.Emit(mprisPath, propertiesInterface+".PropertiesChanged", playerInterface, map[string]dbus.Variant{}, []string{"Metadata"})
}

func waitForState(t *testing.T, client *Client, want State) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if got := client.Snapshot(); got == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("state = %+v, want %+v", client.Snapshot(), want)
}

func TestNowPlayingPositionAndControlsOnPrivateBus(t *testing.T) {
	startPrivateSessionBus(t)

	fake := startFakePlayer(t, "org.mpris.MediaPlayer2.mpd", "Paused", []string{"kensuke ushio"}, "in the pool")
	fake.mu.Lock()
	fake.album = "the pool"
	fake.artURL = "file:///music/pool.jpg"
	fake.trackID = "/org/mpd/Track/7"
	fake.lengthMicros = int64((4*time.Minute + 30*time.Second) / time.Microsecond)
	fake.positionMicros = int64((90 * time.Second) / time.Microsecond)
	fake.mu.Unlock()

	client := New()
	t.Cleanup(client.Close)

	waitForState(t, client, State{Text: "kensuke ushio • in the pool", Title: "in the pool", Paused: true, Visible: true})

	track, ok := client.NowPlaying()
	if !ok {
		t.Fatal("NowPlaying() reported no card while the label is visible")
	}
	if track.Title != "in the pool" || track.Album != "the pool" ||
		track.ArtURL != "file:///music/pool.jpg" || track.TrackID != "/org/mpd/Track/7" ||
		len(track.Artists) != 1 || track.Artists[0] != "kensuke ushio" ||
		track.Length != 4*time.Minute+30*time.Second || !track.Paused || track.Playing {
		t.Fatalf("NowPlaying() = %+v", track)
	}

	position, ok := client.Position()
	if !ok || position != 90*time.Second {
		t.Fatalf("Position() = %v (ok=%v), want 1m30s", position, ok)
	}
	// A paused player's position is frozen; reading it again cannot advance it.
	fake.mu.Lock()
	fake.positionMicros = int64((120 * time.Second) / time.Microsecond)
	fake.mu.Unlock()
	paused, ok := client.Position()
	if !ok || paused != 120*time.Second {
		t.Fatalf("Position() after a seek = %v (ok=%v), want the player's 2m", paused, ok)
	}

	if err := client.PlayPause(); err != nil {
		t.Fatalf("PlayPause() = %v", err)
	}
	waitForState(t, client, State{Text: "kensuke ushio • in the pool", Title: "in the pool", Visible: true})
	if err := client.Previous(); err != nil {
		t.Fatalf("Previous() = %v", err)
	}
	if err := client.Next(); err != nil {
		t.Fatalf("Next() = %v", err)
	}
	if err := client.SetPosition(track.TrackID, 2*time.Minute); err != nil {
		t.Fatalf("SetPosition() = %v", err)
	}
	if err := client.Seek(30 * time.Second); err != nil {
		t.Fatalf("Seek() = %v", err)
	}
	if position, ok := client.Position(); !ok || position != 2*time.Minute+30*time.Second {
		t.Fatalf("Position() after seek = %v (ok=%v), want 2m30s", position, ok)
	}
	want := []string{"PlayPause", "Previous", "Next", "SetPosition:/org/mpd/Track/7", "Seek"}
	if got := fake.called(); !slices.Equal(got, want) {
		t.Fatalf("player calls = %v, want %v", got, want)
	}
}

func TestManualPlayerSelectionOnPrivateBus(t *testing.T) {
	startPrivateSessionBus(t)

	brave := startFakePlayer(t, "org.mpris.MediaPlayer2.brave.instance3048", "Playing", []string{"Studio Gek"}, "anime amvs")
	brave.mu.Lock()
	brave.identity = "Brave"
	brave.mu.Unlock()
	mpd := startFakePlayer(t, "org.mpris.MediaPlayer2.mpd", "Paused", []string{"kensuke ushio"}, "Bomb")
	mpd.mu.Lock()
	mpd.identity = "mpd"
	mpd.mu.Unlock()

	client := New()
	t.Cleanup(client.Close)
	waitForState(t, client, State{Text: "Studio Gek • anime amvs", Title: "anime amvs", Visible: true})

	players := client.Players()
	if len(players) != 2 {
		t.Fatalf("Players() = %+v, want Brave and mpd", players)
	}
	if players[0].Identity != "Brave" || !players[0].Playing || !players[0].Selected {
		t.Fatalf("brave row = %+v", players[0])
	}
	if players[1].Key != "mpd" || !players[1].Paused || players[1].Selected {
		t.Fatalf("mpd row = %+v", players[1])
	}

	// Selecting a paused player shows it without touching playback.
	client.Select("mpd")
	waitForState(t, client, State{Text: "kensuke ushio • Bomb", Title: "Bomb", Paused: true, Visible: true})
	select {
	case <-client.Reselections():
	case <-time.After(2 * time.Second):
		t.Fatal("Select did not signal a reselection")
	}
	if calls := append(brave.called(), mpd.called()...); len(calls) != 0 {
		t.Fatalf("selecting a player called %v, want no playback call", calls)
	}
	for _, player := range client.Players() {
		if player.Key == "mpd" && !player.Selected {
			t.Fatalf("mpd row is not selected: %+v", player)
		}
		if player.Key == "brave" && player.Selected {
			t.Fatalf("brave row stayed selected: %+v", player)
		}
	}

	// The manual player disappears: the automatic rule takes over, but the
	// stored key survives.
	mpd.conn.Close()
	waitForState(t, client, State{Text: "Studio Gek • anime amvs", Title: "anime amvs", Visible: true})
	if client.Preferred() != "mpd" {
		t.Fatalf("Preferred() = %q after the player left, want mpd", client.Preferred())
	}

	// The same player returns under a new bus name with the same key, and the
	// manual choice wins again.
	restarted := startFakePlayer(t, "org.mpris.MediaPlayer2.mpd", "Playing", []string{"kensuke ushio"}, "Bomb")
	restarted.mu.Lock()
	restarted.identity = "mpd"
	restarted.mu.Unlock()
	waitForState(t, client, State{Text: "kensuke ushio • Bomb", Title: "Bomb", Visible: true})
}

func TestGenerationBoundOperationsAndOwnerReplacementOnPrivateBus(t *testing.T) {
	startPrivateSessionBus(t)

	fake := startFakePlayer(t, "org.mpris.MediaPlayer2.mpd", "Playing", []string{"kensuke ushio"}, "in the pool")
	fake.mu.Lock()
	fake.trackID = "/org/mpd/Track/7"
	fake.lengthMicros = int64((2 * time.Minute) / time.Microsecond)
	fake.positionMicros = int64((30 * time.Second) / time.Microsecond)
	fake.extra = map[string]dbus.Variant{
		"CanControl":    dbus.MakeVariant(true),
		"CanPlay":       dbus.MakeVariant(true),
		"CanPause":      dbus.MakeVariant(true),
		"CanGoNext":     dbus.MakeVariant(true),
		"CanGoPrevious": dbus.MakeVariant(true),
		"CanSeek":       dbus.MakeVariant(true),
		"Rate":          dbus.MakeVariant(1.25),
	}
	fake.mu.Unlock()

	client := New()
	t.Cleanup(client.Close)
	waitForState(t, client, State{Text: "kensuke ushio • in the pool", Title: "in the pool", Visible: true})

	track, ok := client.NowPlaying()
	if !ok || track.TrackGeneration == 0 || !track.CanSeek || track.Rate != 1.25 {
		t.Fatalf("NowPlaying = %+v (ok=%v)", track, ok)
	}
	generation := track.TrackGeneration
	selected, owner, err := client.SelectedForGeneration(generation)
	if err != nil || owner == "" || selected.TrackID != track.TrackID {
		t.Fatalf("SelectedForGeneration = (%+v, %q, %v)", selected, owner, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := client.CallOwner(ctx, owner, "SetPosition", dbus.ObjectPath(track.TrackID), int64(45*time.Second/time.Microsecond)); err != nil {
		t.Fatalf("CallOwner SetPosition: %v", err)
	}
	if err := client.CallOwner(ctx, owner, "Seek", int64(10*time.Second/time.Microsecond)); err != nil {
		t.Fatalf("CallOwner Seek: %v", err)
	}
	if got := fake.setPositionCalls(); !slices.Equal(got, []int64{45_000_000}) {
		t.Fatalf("SetPosition arguments = %v, want [45000000]", got)
	}
	if got := fake.seekCalls(); !slices.Equal(got, []int64{10_000_000}) {
		t.Fatalf("Seek arguments = %v, want [10000000]", got)
	}

	if err := fake.conn.Emit(mprisPath, playerInterface+".Seeked", int64(50_000_000)); err != nil {
		t.Fatalf("emit Seeked: %v", err)
	}
	select {
	case <-client.Seeked():
	case <-time.After(2 * time.Second):
		t.Fatal("Seeked signal was not delivered")
	}
	if pos, _, ok := client.LastSeek(); !ok || pos != 50*time.Second {
		t.Fatalf("LastSeek = (%v, ok=%v), want 50s", pos, ok)
	}

	// Replace the unique owner behind the same well-known name with identical
	// metadata. The old generation must be rejected without reading Position
	// from the new owner.
	fake.conn.Close()
	restarted := startFakePlayer(t, "org.mpris.MediaPlayer2.mpd", "Playing", []string{"kensuke ushio"}, "in the pool")
	restarted.mu.Lock()
	restarted.trackID = "/org/mpd/Track/7"
	restarted.lengthMicros = int64((2 * time.Minute) / time.Microsecond)
	restarted.positionMicros = int64((60 * time.Second) / time.Microsecond)
	restarted.extra = map[string]dbus.Variant{
		"CanControl": dbus.MakeVariant(true),
		"CanPlay":    dbus.MakeVariant(true),
		"CanPause":   dbus.MakeVariant(true),
		"CanSeek":    dbus.MakeVariant(true),
	}
	restarted.mu.Unlock()

	deadline := time.Now().Add(5 * time.Second)
	for {
		if current, ok := client.NowPlaying(); ok && current.TrackGeneration > generation {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("owner replacement did not publish a newer generation")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, _, err := client.SelectedForGeneration(generation); !errors.Is(err, ErrStaleTrack) {
		t.Fatalf("stale generation after owner replacement = %v, want ErrStaleTrack", err)
	}
	if _, ok := client.PositionForGeneration(context.Background(), generation); ok {
		t.Fatal("stale PositionForGeneration returned a position")
	}
	if reads := restarted.positionReadCount(); reads != 0 {
		t.Fatalf("stale position request read the replaced owner %d times", reads)
	}
	current, _ := client.NowPlaying()
	if pos, ok := client.PositionForGeneration(context.Background(), current.TrackGeneration); !ok || pos != 60*time.Second {
		t.Fatalf("current PositionForGeneration = (%v, ok=%v), want 60s", pos, ok)
	}
	if reads := restarted.positionReadCount(); reads != 1 {
		t.Fatalf("current position reads = %d, want 1", reads)
	}
}

func TestControlsWithoutPlayerReturnErrNoPlayer(t *testing.T) {
	startPrivateSessionBus(t)

	client := New()
	t.Cleanup(client.Close)

	if err := client.PlayPause(); !errors.Is(err, ErrNoPlayer) {
		t.Fatalf("PlayPause() without a player = %v, want ErrNoPlayer", err)
	}
	if _, ok := client.NowPlaying(); ok {
		t.Fatal("NowPlaying() reported a card without a player")
	}
	if _, ok := client.Position(); ok {
		t.Fatal("Position() reported a value without a player")
	}
}
