package mpris

import (
	"errors"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

func seekedSignal(path dbus.ObjectPath, sender string, body ...any) *dbus.Signal {
	return &dbus.Signal{
		Path:   path,
		Name:   playerInterface + ".Seeked",
		Sender: sender,
		Body:   body,
	}
}

func TestHandleSeekedFromSelectedPlayer(t *testing.T) {
	const name = "org.mpris.MediaPlayer2.mpd"
	c := newTestClient()
	c.selected = name
	c.owners[":1.7"] = name

	pending := make(map[string]struct{})
	c.handle(seekedSignal(mprisPath, ":1.7", int64(42_500_000)), pending)
	if len(pending) != 0 {
		t.Fatalf("Seeked queued a refresh: %v", pending)
	}
	assertSignaled(t, c.Seeked(), true, "Seeked()")

	before := time.Now()
	pos, at, ok := c.LastSeek()
	if !ok {
		t.Fatal("LastSeek() reported no seek after selected player Seeked")
	}
	if pos != 42*time.Second+500*time.Millisecond {
		t.Fatalf("LastSeek() position = %v, want 42.5s", pos)
	}
	if at.IsZero() || at.Before(before.Add(-time.Second)) || at.After(time.Now().Add(time.Second)) {
		t.Fatalf("LastSeek() timestamp = %v, want around %v", at, before)
	}
}

func TestHandleSeekedClampsNegativePosition(t *testing.T) {
	const name = "org.mpris.MediaPlayer2.mpd"
	c := newTestClient()
	c.selected = name
	c.owners[":1.7"] = name

	c.handle(seekedSignal(mprisPath, ":1.7", int64(-5_000_000)), make(map[string]struct{}))
	pos, _, ok := c.LastSeek()
	if !ok || pos != 0 {
		t.Fatalf("LastSeek() after negative Seeked = (%v, ok=%v), want (0, true)", pos, ok)
	}
	assertSignaled(t, c.Seeked(), true, "Seeked() after negative position")
}

func TestHandleSeekedIgnoresOtherAndInvalidSignals(t *testing.T) {
	const selected = "org.mpris.MediaPlayer2.mpd"
	const other = "org.mpris.MediaPlayer2.brave"

	tests := []struct {
		name   string
		signal *dbus.Signal
	}{
		{"non-selected player", seekedSignal(mprisPath, ":1.8", int64(10_000_000))},
		{"unknown sender", seekedSignal(mprisPath, ":1.99", int64(10_000_000))},
		{"wrong path", seekedSignal(dbus.ObjectPath("/org/other"), ":1.7", int64(10_000_000))},
		{"missing body", seekedSignal(mprisPath, ":1.7")},
		{"non-numeric body", seekedSignal(mprisPath, ":1.7", "ten seconds")},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c := newTestClient()
			c.selected = selected
			c.owners[":1.7"] = selected
			c.owners[":1.8"] = other

			c.handle(test.signal, make(map[string]struct{}))
			if _, _, ok := c.LastSeek(); ok {
				t.Fatal("LastSeek() reported a seek for an ignored Seeked signal")
			}
			assertSignaled(t, c.Seeked(), false, "Seeked() for ignored signal")
		})
	}
}

func TestSeekedAndGenerationScopeAfterOwnerReplacement(t *testing.T) {
	const name = "org.mpris.MediaPlayer2.mpd"
	c := newCardTestClient(name, nil)
	c.players[name].owner = ":1.7"
	c.owners[":1.7"] = name
	c.publish()
	current, ok := c.NowPlaying()
	if !ok {
		t.Fatal("NowPlaying reported no track")
	}
	generation := current.TrackGeneration
	if _, owner, err := c.SelectedForGeneration(generation); err != nil || owner != ":1.7" {
		t.Fatalf("SelectedForGeneration = (%q, %v)", owner, err)
	}
	c.handle(seekedSignal(mprisPath, ":1.7", int64(20_000_000)), make(map[string]struct{}))
	if pos, _, ok := c.LastSeek(); !ok || pos != 20*time.Second {
		t.Fatalf("LastSeek before replacement = (%v, %v)", pos, ok)
	}

	// Same bus name and metadata, new unique owner -> stale generation and
	// cleared seek state; the old owner's later Seeked is ignored.
	c.players[name].owner = ":1.8"
	delete(c.owners, ":1.7")
	c.owners[":1.8"] = name
	c.publish()
	if _, _, err := c.SelectedForGeneration(generation); !errors.Is(err, ErrStaleTrack) {
		t.Fatalf("stale generation after owner replacement = %v, want ErrStaleTrack", err)
	}
	if _, _, ok := c.LastSeek(); ok {
		t.Fatal("LastSeek survived unique owner replacement")
	}
	c.handle(seekedSignal(mprisPath, ":1.7", int64(30_000_000)), make(map[string]struct{}))
	if _, _, ok := c.LastSeek(); ok {
		t.Fatal("Seeked from replaced owner was accepted")
	}
	c.handle(seekedSignal(mprisPath, ":1.8", int64(40_000_000)), make(map[string]struct{}))
	if pos, _, ok := c.LastSeek(); !ok || pos != 40*time.Second {
		t.Fatalf("LastSeek from new owner = (%v, %v), want 40s", pos, ok)
	}
}

func TestPublishClearsLastSeekOnTrackChange(t *testing.T) {
	const name = "org.mpris.MediaPlayer2.mpd"
	c := newCardTestClient(name, nil)
	c.players[name].trackID = "/org/mpd/Track/7"
	c.owners[":1.7"] = name
	c.publish()

	c.handle(seekedSignal(mprisPath, ":1.7", int64(30_000_000)), make(map[string]struct{}))
	if _, _, ok := c.LastSeek(); !ok {
		t.Fatal("LastSeek() reported no seek before track change")
	}

	// Republishing the same track keeps the recorded seek.
	c.publish()
	if _, _, ok := c.LastSeek(); !ok {
		t.Fatal("LastSeek() was cleared without a track or player change")
	}

	// A different track id clears it.
	c.players[name].trackID = "/org/mpd/Track/8"
	c.players[name].title = "another track"
	c.publish()
	if pos, at, ok := c.LastSeek(); ok || pos != 0 || !at.IsZero() {
		t.Fatalf("LastSeek() after track change = (%v, %v, %v), want cleared", pos, at, ok)
	}
}

func TestPublishClearsLastSeekOnTrackChangeWithoutTrackID(t *testing.T) {
	const name = "org.mpris.MediaPlayer2.mpd"
	tests := []struct {
		name   string
		mutate func(*player)
	}{
		{"Title", func(p *player) { p.title = "another track" }},
		{"Album", func(p *player) { p.album = "another album" }},
		{"Length", func(p *player) { p.length = 5 * time.Minute }},
		{"Artists", func(p *player) { p.artists = []string{"another artist"} }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c := newCardTestClient(name, nil)
			c.players[name].trackID = ""
			c.owners[":1.7"] = name
			c.publish()

			c.handle(seekedSignal(mprisPath, ":1.7", int64(30_000_000)), make(map[string]struct{}))
			if _, _, ok := c.LastSeek(); !ok {
				t.Fatal("LastSeek() reported no seek before track change")
			}

			// Republishing the same track keeps the recorded seek.
			c.publish()
			if _, _, ok := c.LastSeek(); !ok {
				t.Fatal("LastSeek() was cleared without a track or player change")
			}

			test.mutate(c.players[name])
			c.publish()
			if pos, at, ok := c.LastSeek(); ok || pos != 0 || !at.IsZero() {
				t.Fatalf("LastSeek() after track change = (%v, %v, %v), want cleared", pos, at, ok)
			}
		})
	}
}

func TestPublishClearsLastSeekOnOwnerReplacement(t *testing.T) {
	const name = "org.mpris.MediaPlayer2.mpd"
	c := newCardTestClient(name, nil)
	c.players[name].trackID = "/org/mpd/Track/7"
	c.players[name].owner = ":1.7"
	c.owners[":1.7"] = name
	c.publish()

	c.handle(seekedSignal(mprisPath, ":1.7", int64(15_000_000)), make(map[string]struct{}))
	if _, _, ok := c.LastSeek(); !ok {
		t.Fatal("LastSeek() reported no seek before owner replacement")
	}

	// Same bus name and same track id, but a new D-Bus owner means a new
	// player instance whose progress cannot be trusted.
	c.players[name].owner = ":1.8"
	delete(c.owners, ":1.7")
	c.owners[":1.8"] = name
	c.publish()
	if pos, at, ok := c.LastSeek(); ok || pos != 0 || !at.IsZero() {
		t.Fatalf("LastSeek() after owner replacement = (%v, %v, %v), want cleared", pos, at, ok)
	}
}

func TestPublishClearsLastSeekOnPlayerChangeAndHide(t *testing.T) {
	const first = "org.mpris.MediaPlayer2.mpd"
	const second = "org.mpris.MediaPlayer2.brave"
	c := newCardTestClient(first, nil)
	c.players[first].trackID = "/org/mpd/Track/7"
	c.players[second] = &player{
		busName:      second,
		key:          "brave",
		status:       statusPaused,
		artists:      []string{"Studio Gek"},
		title:        "anime amvs",
		trackID:      "/org/brave/Track/1",
		lastActivity: selectionEpoch,
	}
	c.owners[":1.7"] = first
	c.owners[":1.8"] = second
	c.publish()

	c.handle(seekedSignal(mprisPath, ":1.7", int64(12_000_000)), make(map[string]struct{}))
	if _, _, ok := c.LastSeek(); !ok {
		t.Fatal("LastSeek() reported no seek before player change")
	}

	c.mu.Lock()
	c.preferred = "brave"
	c.mu.Unlock()
	c.publish()
	if pos, at, ok := c.LastSeek(); ok || pos != 0 || !at.IsZero() {
		t.Fatalf("LastSeek() after player change = (%v, %v, %v), want cleared", pos, at, ok)
	}

	// Seeking the newly selected player records again, then hiding the card
	// clears it.
	c.handle(seekedSignal(mprisPath, ":1.8", int64(9_000_000)), make(map[string]struct{}))
	if pos, _, ok := c.LastSeek(); !ok || pos != 9*time.Second {
		t.Fatalf("LastSeek() for newly selected player = (%v, ok=%v), want 9s", pos, ok)
	}
	c.players[second].status = statusStopped
	c.players[first].status = statusStopped
	c.publish()
	if _, _, ok := c.LastSeek(); ok {
		t.Fatal("LastSeek() survived hiding the card")
	}
}

func TestSeekedSignalOnPrivateBus(t *testing.T) {
	startPrivateSessionBus(t)

	fake := startFakePlayer(t, "org.mpris.MediaPlayer2.mpd", "Playing", []string{"kensuke ushio"}, "in the pool")
	client := New()
	t.Cleanup(client.Close)

	waitForState(t, client, State{Text: "kensuke ushio • in the pool", Title: "in the pool", Visible: true})

	_ = fake.conn.Emit(mprisPath, playerInterface+".Seeked", int64(45_000_000))
	select {
	case <-client.Seeked():
	case <-time.After(2 * time.Second):
		t.Fatal("selected player Seeked did not signal Seeked()")
	}
	pos, _, ok := client.LastSeek()
	if !ok || pos != 45*time.Second {
		t.Fatalf("LastSeek() = (%v, ok=%v), want 45s", pos, ok)
	}
}
