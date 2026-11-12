package mpris

import (
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

var selectionEpoch = time.Date(2026, time.November, 9, 11, 0, 0, 0, time.UTC)

func selectionPlayer(name string, status playbackStatus, activity, playing time.Duration) player {
	return player{
		busName:      name,
		status:       status,
		artists:      []string{name},
		title:        "track",
		lastActivity: selectionEpoch.Add(activity),
		playingSince: selectionEpoch.Add(playing),
	}
}

func pausedPlayer(name string, activity time.Duration) player {
	return selectionPlayer(name, statusPaused, activity, 0)
}

func playingPlayer(name string, playing, activity time.Duration) player {
	return selectionPlayer(name, statusPlaying, activity, playing)
}

func TestChoosePlayerPrefersPlayingByTransition(t *testing.T) {
	paused := pausedPlayer("a", 10*time.Minute)
	early := playingPlayer("b", 1*time.Minute, 5*time.Minute)
	late := playingPlayer("c", 2*time.Minute, 3*time.Minute)

	got, ok := choosePlayer([]player{paused, early, late}, "")
	if !ok || got.busName != "c" {
		t.Fatalf("choosePlayer() = (%q, %v), want the most recent Playing transition c", got.busName, ok)
	}
}

func TestChoosePlayerFallsBackToRecentActivity(t *testing.T) {
	older := pausedPlayer("a", 1*time.Minute)
	newer := pausedPlayer("b", 2*time.Minute)

	got, ok := choosePlayer([]player{older, newer}, "")
	if !ok || got.busName != "b" {
		t.Fatalf("choosePlayer() = (%q, %v), want the most recently active b", got.busName, ok)
	}
}

func TestChoosePlayerNeverShowsStopped(t *testing.T) {
	if _, ok := choosePlayer([]player{selectionPlayer("a", statusStopped, time.Minute, 0)}, ""); ok {
		t.Fatal("choosePlayer() showed a stopped player")
	}
}

func TestChoosePlayerRequiresArtistOrTitle(t *testing.T) {
	noTrack := player{
		busName:      "browser",
		status:       statusPlaying,
		lastActivity: selectionEpoch.Add(time.Minute),
		playingSince: selectionEpoch.Add(time.Minute),
	}
	withTrack := pausedPlayer("mpd", 0)

	got, ok := choosePlayer([]player{noTrack, withTrack}, "")
	if !ok || got.busName != "mpd" {
		t.Fatalf("choosePlayer() = (%q, %v), want the player with usable metadata", got.busName, ok)
	}
}

func TestChoosePlayerSkipsKDEConnectWhileAnotherPlayerExists(t *testing.T) {
	kde := selectionPlayer("org.mpris.MediaPlayer2.kdeconnect.phone", statusPlaying, 10*time.Minute, 10*time.Minute)
	kde.kdeConnect = true
	mpd := pausedPlayer("org.mpris.MediaPlayer2.mpd", time.Minute)

	got, ok := choosePlayer([]player{kde, mpd}, "")
	if !ok || got.busName != mpd.busName {
		t.Fatalf("choosePlayer() = (%q, %v), want the real player over a KDE Connect notification", got.busName, ok)
	}
}

func TestChoosePlayerFallsBackToKDEConnectAlone(t *testing.T) {
	kde := selectionPlayer("org.mpris.MediaPlayer2.kdeconnect.phone", statusPaused, time.Minute, 0)
	kde.kdeConnect = true

	got, ok := choosePlayer([]player{kde}, "")
	if !ok || got.busName != kde.busName {
		t.Fatalf("choosePlayer() = (%q, %v), want KDE Connect when it is the only player", got.busName, ok)
	}
}

func TestChoosePlayerBreaksTiesByName(t *testing.T) {
	a := pausedPlayer("a", time.Minute)
	b := pausedPlayer("b", time.Minute)

	got, ok := choosePlayer([]player{b, a}, "")
	if !ok || got.busName != "a" {
		t.Fatalf("choosePlayer() = (%q, %v), want the deterministic tie-break a", got.busName, ok)
	}
}

func TestIsPlayerName(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{"org.mpris.MediaPlayer2.mpd", true},
		{"org.mpris.MediaPlayer2.kdeconnect.phone", true},
		{"org.mpris.MediaPlayer2.playerctld", false},
		{"dev.noctalia.Mpris", false},
	}
	for _, test := range tests {
		if got := isPlayerName(test.name); got != test.want {
			t.Errorf("isPlayerName(%q) = %v, want %v", test.name, got, test.want)
		}
	}
}

func TestWarrantsRefreshOnlyForDrawnProperties(t *testing.T) {
	properties := func(changed map[string]dbus.Variant, invalidated []string) *dbus.Signal {
		return &dbus.Signal{
			Path: mprisPath,
			Name: propertiesInterface + ".PropertiesChanged",
			Body: []any{playerInterface, changed, invalidated},
		}
	}
	tests := []struct {
		name   string
		signal *dbus.Signal
		want   bool
	}{
		{"metadata", properties(map[string]dbus.Variant{"Metadata": dbus.MakeVariant("")}, nil), true},
		{"status", properties(map[string]dbus.Variant{"PlaybackStatus": dbus.MakeVariant("Playing")}, nil), true},
		{"invalidated metadata", properties(nil, []string{"Metadata"}), true},
		{"volume ignored", properties(map[string]dbus.Variant{"Volume": dbus.MakeVariant(1.0)}, nil), false},
		{"position ignored", properties(nil, []string{"Position"}), false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := warrantsRefresh(test.signal); got != test.want {
				t.Fatalf("warrantsRefresh() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestRemovePlayerHidesTheLabel(t *testing.T) {
	c := &Client{
		update:  make(chan struct{}, 1),
		done:    make(chan struct{}),
		players: make(map[string]*player),
		owners:  make(map[string]string),
	}
	c.players["org.mpris.MediaPlayer2.mpd"] = &player{
		busName:      "org.mpris.MediaPlayer2.mpd",
		owner:        ":1.2",
		status:       statusPlaying,
		artists:      []string{"kensuke ushio"},
		title:        "in the pool",
		lastActivity: selectionEpoch,
		playingSince: selectionEpoch,
	}
	c.owners[":1.2"] = "org.mpris.MediaPlayer2.mpd"
	c.publish()
	if !c.Snapshot().Visible {
		t.Fatal("player was not visible before exit")
	}

	c.removePlayer("org.mpris.MediaPlayer2.mpd", ":1.2")
	if state := c.Snapshot(); state.Visible || state.Text != "" {
		t.Fatalf("after player exit Snapshot() = %+v, want hidden", state)
	}
	if _, ok := c.owners[":1.2"]; ok {
		t.Fatal("owner mapping survived player exit")
	}
}

func TestChoosePlayerPrefersTheManualChoice(t *testing.T) {
	playing := selectionPlayer("a", statusPlaying, time.Minute, 0)
	paused := selectionPlayer("b", statusPaused, 0, 0)

	got, ok := choosePlayer([]player{playing, paused}, "b")
	if !ok || got.busName != "b" {
		t.Fatalf("manual choice = (%q, %v), want b", got.busName, ok)
	}
	got, ok = choosePlayer([]player{playing, paused}, "gone")
	if !ok || got.busName != "a" {
		t.Fatalf("missing manual choice = (%q, %v), want automatic a", got.busName, ok)
	}
	stopped := selectionPlayer("b", statusStopped, 0, 0)
	got, ok = choosePlayer([]player{playing, stopped}, "b")
	if !ok || got.busName != "a" {
		t.Fatalf("stopped manual choice = (%q, %v), want automatic a", got.busName, ok)
	}
}
