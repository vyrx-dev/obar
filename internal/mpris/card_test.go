package mpris

import (
	"errors"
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
		Title:           "in the pool",
		Artists:         []string{"kensuke ushio"},
		Album:           "the pool",
		ArtURL:          "file:///music/pool.jpg",
		TrackID:         "/org/mpd/Track/7",
		Length:          4*time.Minute + 30*time.Second,
		Playing:         true,
		Paused:          false,
		CanControl:      true,
		CanPlay:         false,
		CanPause:        true,
		CanGoNext:       false,
		CanGoPrevious:   false,
		CanSeek:         true,
		Rate:            2.0,
		TrackGeneration: 1,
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

func TestTrackGenerationStabilityOwnerReplacementAndOwnerUpdates(t *testing.T) {
	const name = "org.mpris.MediaPlayer2.mpd"
	c := newCardTestClient(name, nil)
	c.players[name].owner = ":1.7"
	c.owners[":1.7"] = name
	c.publish()
	assertSignaled(t, c.CardUpdates(), true, "initial CardUpdates")
	assertSignaled(t, c.Updates(), true, "initial Updates")

	first, ok := c.NowPlaying()
	if !ok || first.TrackGeneration == 0 {
		t.Fatalf("initial TrackGeneration = %d (ok=%v), want non-zero", first.TrackGeneration, ok)
	}

	// Republishing the same state is stable.
	c.publish()
	same, _ := c.NowPlaying()
	if same.TrackGeneration != first.TrackGeneration {
		t.Fatalf("generation changed on unchanged publish: %d -> %d", first.TrackGeneration, same.TrackGeneration)
	}
	assertSignaled(t, c.CardUpdates(), false, "unchanged CardUpdates")

	// Capability-only updates keep the generation while notifying CardUpdates.
	c.players[name].canSeek = true
	c.publish()
	capability, _ := c.NowPlaying()
	if capability.TrackGeneration != first.TrackGeneration {
		t.Fatalf("capability update changed generation: %d -> %d", first.TrackGeneration, capability.TrackGeneration)
	}
	assertSignaled(t, c.Updates(), false, "capability Updates")
	assertSignaled(t, c.CardUpdates(), true, "capability CardUpdates")

	// Unique owner replacement with identical metadata earns a new generation
	// and a CardUpdates even though the compact label is unchanged.
	c.players[name].owner = ":1.8"
	delete(c.owners, ":1.7")
	c.owners[":1.8"] = name
	c.publish()
	replaced, _ := c.NowPlaying()
	if replaced.TrackGeneration == first.TrackGeneration {
		t.Fatalf("owner replacement kept generation %d", replaced.TrackGeneration)
	}
	assertSignaled(t, c.Updates(), false, "owner-only Updates")
	assertSignaled(t, c.CardUpdates(), true, "owner-only CardUpdates")

	// Track title with no track id changes identity and increments again.
	c.players[name].trackID = ""
	c.players[name].title = "another track"
	c.publish()
	nextTrack, _ := c.NowPlaying()
	if nextTrack.TrackGeneration <= replaced.TrackGeneration {
		t.Fatalf("ID-less track change generation = %d, want > %d", nextTrack.TrackGeneration, replaced.TrackGeneration)
	}

	// Selection change to another player increments too.
	second := "org.mpris.MediaPlayer2.brave"
	c.players[second] = &player{
		busName: second, key: "brave", owner: ":1.9", status: statusPaused,
		artists: []string{"Other"}, title: "Song", lastActivity: selectionEpoch,
	}
	c.owners[":1.9"] = second
	c.mu.Lock()
	c.preferred = "brave"
	c.mu.Unlock()
	c.publish()
	selected, _ := c.NowPlaying()
	if selected.TrackGeneration <= nextTrack.TrackGeneration {
		t.Fatalf("selection generation = %d, want > %d", selected.TrackGeneration, nextTrack.TrackGeneration)
	}
}

func TestSelectedForGenerationRejectsStaleOwnerAndCapabilities(t *testing.T) {
	const name = "org.mpris.MediaPlayer2.mpd"
	c := newCardTestClient(name, nil)
	c.players[name].owner = ":1.7"
	c.owners[":1.7"] = name
	c.players[name].canSeek = true
	c.publish()
	current, _ := c.NowPlaying()
	got, owner, err := c.SelectedForGeneration(current.TrackGeneration)
	if err != nil || owner != ":1.7" || got.TrackGeneration != current.TrackGeneration || !got.CanSeek {
		t.Fatalf("SelectedForGeneration = (%+v, %q, %v)", got, owner, err)
	}
	if _, _, err := c.SelectedForGeneration(current.TrackGeneration + 1); !errors.Is(err, ErrStaleTrack) {
		t.Fatalf("stale SelectedForGeneration err = %v, want ErrStaleTrack", err)
	}
	c.players[name].owner = ":1.8"
	delete(c.owners, ":1.7")
	c.owners[":1.8"] = name
	c.publish()
	if _, _, err := c.SelectedForGeneration(current.TrackGeneration); !errors.Is(err, ErrStaleTrack) {
		t.Fatalf("owner replacement did not reject stale generation: %v", err)
	}
	replaced, _ := c.NowPlaying()
	if replaced.TrackGeneration == current.TrackGeneration {
		t.Fatal("owner replacement did not increment generation")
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

func TestValidTrackIDHelper(t *testing.T) {
	for _, id := range []string{"/org/mpd/Track/1", "/org/mpris/MediaPlayer2/TrackList/Track0"} {
		if !ValidTrackID(id) {
			t.Errorf("ValidTrackID(%q) = false, want true", id)
		}
	}
	for _, id := range []string{
		"",
		"/org/mpris/MediaPlayer2/TrackList/NoTrack",
		"not a path",
		"relative/path",
		"//double//slash",
	} {
		if ValidTrackID(id) {
			t.Errorf("ValidTrackID(%q) = true, want false", id)
		}
	}
}

func TestPublishTreatsNoTrackAndInvalidPathsAsIDLessIdentity(t *testing.T) {
	const name = "org.mpris.MediaPlayer2.mpd"
	c := newCardTestClient(name, func(p *player) {
		p.trackID = "/org/mpris/MediaPlayer2/TrackList/NoTrack"
		p.title = "First"
	})
	c.players[name].owner = ":1.7"
	c.owners[":1.7"] = name
	c.publish()
	first, ok := c.NowPlaying()
	if !ok || first.TrackGeneration == 0 {
		t.Fatalf("initial generation = %d (ok=%v)", first.TrackGeneration, ok)
	}

	// Successive tracks sharing the NoTrack sentinel still change identity
	// through their metadata.
	c.players[name].title = "Second"
	c.publish()
	second, _ := c.NowPlaying()
	if second.TrackGeneration <= first.TrackGeneration {
		t.Fatalf("NoTrack metadata change generation = %d, want > %d", second.TrackGeneration, first.TrackGeneration)
	}
	c.publish()
	same, _ := c.NowPlaying()
	if same.TrackGeneration != second.TrackGeneration {
		t.Fatalf("unchanged NoTrack generation changed %d -> %d", second.TrackGeneration, same.TrackGeneration)
	}

	// A malformed nonempty object path is also treated as ID-less.
	c.players[name].trackID = "not a valid path"
	c.players[name].title = "Third"
	c.publish()
	third, _ := c.NowPlaying()
	if third.TrackGeneration <= second.TrackGeneration {
		t.Fatalf("invalid path track generation = %d, want > %d", third.TrackGeneration, second.TrackGeneration)
	}
	c.players[name].title = "Fourth"
	c.publish()
	fourth, _ := c.NowPlaying()
	if fourth.TrackGeneration <= third.TrackGeneration {
		t.Fatalf("invalid path metadata generation = %d, want > %d", fourth.TrackGeneration, third.TrackGeneration)
	}
}
