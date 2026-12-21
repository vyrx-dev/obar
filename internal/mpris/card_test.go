package mpris

import (
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

func newTestClient() *Client {
	return &Client{
		update:     make(chan struct{}, 1),
		cardUpdate: make(chan struct{}, 1),
		seeked:     make(chan struct{}, 1),
		done:       make(chan struct{}),
		players:    make(map[string]*player),
		owners:     make(map[string]string),
	}
}

func assertSignaled(t *testing.T, ch <-chan struct{}, want bool, label string) {
	t.Helper()
	select {
	case <-ch:
		if !want {
			t.Fatalf("%s: unexpectedly signaled", label)
		}
	default:
		if want {
			t.Fatalf("%s: did not signal", label)
		}
	}
}

func newCardTestClient(name string, mutate func(*player)) *Client {
	c := newTestClient()
	p := &player{
		busName:       name,
		key:           "mpd",
		status:        statusPlaying,
		artists:       []string{"kensuke ushio"},
		title:         "in the pool",
		album:         "the pool",
		artURL:        "file:///music/pool.jpg",
		trackID:       "/org/mpd/Track/7",
		length:        4*time.Minute + 30*time.Second,
		canControl:    true,
		canPlay:       true,
		canPause:      true,
		canGoNext:     true,
		canGoPrevious: true,
		canSeek:       false,
		rate:          1.0,
		lastActivity:  selectionEpoch,
		playingSince:  selectionEpoch,
	}
	if mutate != nil {
		mutate(p)
	}
	c.players[name] = p
	return c
}

func TestPublishSignalsCardUpdatesWithoutLabelUpdates(t *testing.T) {
	const name = "org.mpris.MediaPlayer2.mpd"
	tests := []struct {
		name   string
		change func(*player)
	}{
		{"ArtURL", func(p *player) { p.artURL = "file:///music/other.jpg" }},
		{"TrackID", func(p *player) { p.trackID = "/org/mpd/Track/8" }},
		{"Album", func(p *player) { p.album = "another album" }},
		{"Length", func(p *player) { p.length = 5 * time.Minute }},
		{"CanSeek", func(p *player) { p.canSeek = true }},
		{"Rate", func(p *player) { p.rate = 1.5 }},
		{"CanPause", func(p *player) { p.canPause = false }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c := newCardTestClient(name, nil)
			c.publish()
			assertSignaled(t, c.CardUpdates(), true, "initial CardUpdates")
			assertSignaled(t, c.Updates(), true, "initial Updates")

			before := c.Snapshot()
			test.change(c.players[name])
			c.publish()

			if after := c.Snapshot(); after != before {
				t.Fatalf("label state changed for %s: %+v -> %+v", test.name, before, after)
			}
			assertSignaled(t, c.Updates(), false, "Updates after "+test.name)
			assertSignaled(t, c.CardUpdates(), true, "CardUpdates after "+test.name)

			// A second publish with no changes must not repaint the card again.
			c.publish()
			assertSignaled(t, c.CardUpdates(), false, "unchanged CardUpdates")
		})
	}
}

func TestNowPlayingOnPublishAndSafeArtistsCopy(t *testing.T) {
	const name = "org.mpris.MediaPlayer2.mpd"
	c := newCardTestClient(name, nil)
	c.players[name].canPlay = false
	c.players[name].canGoNext = false
	c.players[name].canGoPrevious = false
	c.players[name].canSeek = true
	c.players[name].rate = 2.0
	c.publish()

	got, ok := c.NowPlaying()
	if !ok {
		t.Fatal("NowPlaying() reported no card for a playing player")
	}
	want := NowPlaying{
		Title:         "in the pool",
		Artists:       []string{"kensuke ushio"},
		Album:         "the pool",
		ArtURL:        "file:///music/pool.jpg",
		TrackID:       "/org/mpd/Track/7",
		Length:        4*time.Minute + 30*time.Second,
		Playing:       true,
		Paused:        false,
		CanControl:    true,
		CanPlay:       false,
		CanPause:      true,
		CanGoNext:     false,
		CanGoPrevious: false,
		CanSeek:       true,
		Rate:          2.0,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("NowPlaying() = %+v, want %+v", got, want)
	}

	got.Artists[0] = "mutated"
	again, ok := c.NowPlaying()
	if !ok {
		t.Fatal("NowPlaying() reported no card after mutation")
	}
	if len(again.Artists) != 1 || again.Artists[0] != "kensuke ushio" {
		t.Fatalf("NowPlaying() artists = %v after caller mutation, want original", again.Artists)
	}
}

func TestPlayerFromCapabilities(t *testing.T) {
	tests := []struct {
		name          string
		properties    map[string]dbus.Variant
		canControl    bool
		canPlay       bool
		canPause      bool
		canGoNext     bool
		canGoPrevious bool
		canSeek       bool
		rate          float64
	}{
		{
			name: "explicit booleans",
			properties: map[string]dbus.Variant{
				"CanControl":    dbus.MakeVariant(true),
				"CanPlay":       dbus.MakeVariant(false),
				"CanPause":      dbus.MakeVariant(true),
				"CanGoNext":     dbus.MakeVariant(false),
				"CanGoPrevious": dbus.MakeVariant(true),
				"CanSeek":       dbus.MakeVariant(true),
				"Rate":          dbus.MakeVariant(1.25),
			},
			canControl: true, canPlay: false, canPause: true,
			canGoNext: false, canGoPrevious: true, canSeek: true, rate: 1.25,
		},
		{
			name:       "missing keys default",
			properties: map[string]dbus.Variant{},
			canControl: true, canPlay: true, canPause: true,
			canGoNext: true, canGoPrevious: true, canSeek: false, rate: 1.0,
		},
		{
			name: "CanControl false disables all controls",
			properties: map[string]dbus.Variant{
				"CanControl":    dbus.MakeVariant(false),
				"CanPlay":       dbus.MakeVariant(true),
				"CanPause":      dbus.MakeVariant(true),
				"CanGoNext":     dbus.MakeVariant(true),
				"CanGoPrevious": dbus.MakeVariant(true),
				"CanSeek":       dbus.MakeVariant(true),
				"Rate":          dbus.MakeVariant(0.75),
			},
			canControl: false, canPlay: false, canPause: false,
			canGoNext: false, canGoPrevious: false, canSeek: false, rate: 0.75,
		},
		{
			name: "CanSeek explicit false",
			properties: map[string]dbus.Variant{
				"CanSeek": dbus.MakeVariant(false),
			},
			canControl: true, canPlay: true, canPause: true,
			canGoNext: true, canGoPrevious: true, canSeek: false, rate: 1.0,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c := newTestClient()
			p := c.playerFrom("org.mpris.MediaPlayer2.mpd", ":1.2", test.properties, "mpd", selectionEpoch)
			if p.canControl != test.canControl ||
				p.canPlay != test.canPlay ||
				p.canPause != test.canPause ||
				p.canGoNext != test.canGoNext ||
				p.canGoPrevious != test.canGoPrevious ||
				p.canSeek != test.canSeek ||
				p.rate != test.rate {
				t.Fatalf("playerFrom() controls = (control=%v play=%v pause=%v next=%v prev=%v seek=%v rate=%v), want (control=%v play=%v pause=%v next=%v prev=%v seek=%v rate=%v)",
					p.canControl, p.canPlay, p.canPause, p.canGoNext, p.canGoPrevious, p.canSeek, p.rate,
					test.canControl, test.canPlay, test.canPause, test.canGoNext, test.canGoPrevious, test.canSeek, test.rate)
			}
		})
	}
}

func TestPlayerFromRateDefaults(t *testing.T) {
	tests := []struct {
		name    string
		value   any
		present bool
		want    float64
	}{
		{"missing", nil, false, 1.0},
		{"zero", 0.0, true, 1.0},
		{"negative", -0.5, true, 1.0},
		{"NaN", math.NaN(), true, 1.0},
		{"positive infinity", math.Inf(1), true, 1.0},
		{"negative infinity", math.Inf(-1), true, 1.0},
		{"valid", 1.25, true, 1.25},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			properties := map[string]dbus.Variant{}
			if test.present {
				properties["Rate"] = dbus.MakeVariant(test.value)
			}
			c := newTestClient()
			p := c.playerFrom("org.mpris.MediaPlayer2.mpd", ":1.2", properties, "mpd", selectionEpoch)
			if p.rate != test.want {
				t.Fatalf("playerFrom() Rate = %v, want %v", p.rate, test.want)
			}
		})
	}
}

func TestWarrantsRefreshCapabilitiesAndRate(t *testing.T) {
	relevant := []string{
		"Metadata", "PlaybackStatus",
		"CanControl", "CanPlay", "CanPause", "CanGoNext", "CanGoPrevious", "CanSeek",
		"Rate",
	}
	signalFor := func(changed map[string]dbus.Variant, invalidated []string) *dbus.Signal {
		return &dbus.Signal{
			Path: mprisPath,
			Name: propertiesInterface + ".PropertiesChanged",
			Body: []any{playerInterface, changed, invalidated},
		}
	}
	for _, key := range relevant {
		t.Run(key+"/changed", func(t *testing.T) {
			signal := signalFor(map[string]dbus.Variant{key: dbus.MakeVariant(true)}, nil)
			if !warrantsRefresh(signal) {
				t.Fatalf("warrantsRefresh() = false for changed %s, want true", key)
			}
		})
		t.Run(key+"/invalidated", func(t *testing.T) {
			signal := signalFor(map[string]dbus.Variant{}, []string{key})
			if !warrantsRefresh(signal) {
				t.Fatalf("warrantsRefresh() = false for invalidated %s, want true", key)
			}
		})
	}

	ignored := []string{"Volume", "LoopStatus", "Shuffle", "Position", "Unrelated"}
	for _, key := range ignored {
		t.Run(key+"/ignored", func(t *testing.T) {
			changed := signalFor(map[string]dbus.Variant{key: dbus.MakeVariant(1.0)}, nil)
			if warrantsRefresh(changed) {
				t.Fatalf("warrantsRefresh() = true for changed %s, want false", key)
			}
			invalidated := signalFor(map[string]dbus.Variant{}, []string{key})
			if warrantsRefresh(invalidated) {
				t.Fatalf("warrantsRefresh() = true for invalidated %s, want false", key)
			}
		})
	}
}
