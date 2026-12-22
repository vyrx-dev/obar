package mpris

import (
	"reflect"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

func newTestClient() *Client {
	return &Client{
		update:  make(chan struct{}, 1),
		done:    make(chan struct{}),
		players: make(map[string]*player),
		owners:  make(map[string]string),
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
		busName:      name,
		key:          "mpd",
		status:       statusPlaying,
		artists:      []string{"kensuke ushio"},
		title:        "in the pool",
		album:        "the pool",
		artURL:       "file:///music/pool.jpg",
		trackID:      "/org/mpd/Track/7",
		length:       4*time.Minute + 30*time.Second,
		lastActivity: selectionEpoch,
		playingSince: selectionEpoch,
	}
	if mutate != nil {
		mutate(p)
	}
	c.players[name] = p
	return c
}

func TestPublishUpdatesMetadataWithStableLabel(t *testing.T) {
	const name = "org.mpris.MediaPlayer2.mpd"
	tests := []struct {
		name   string
		change func(*player)
		check  func(*testing.T, NowPlaying)
	}{
		{
			name:   "ArtURL",
			change: func(p *player) { p.artURL = "file:///music/other.jpg" },
			check: func(t *testing.T, card NowPlaying) {
				if card.ArtURL != "file:///music/other.jpg" {
					t.Fatalf("ArtURL = %q", card.ArtURL)
				}
			},
		},
		{
			name:   "TrackID",
			change: func(p *player) { p.trackID = "/org/mpd/Track/8" },
			check: func(t *testing.T, card NowPlaying) {
				if card.TrackID != "/org/mpd/Track/8" {
					t.Fatalf("TrackID = %q", card.TrackID)
				}
			},
		},
		{
			name:   "Album",
			change: func(p *player) { p.album = "another album" },
			check: func(t *testing.T, card NowPlaying) {
				if card.Album != "another album" {
					t.Fatalf("Album = %q", card.Album)
				}
			},
		},
		{
			name:   "Length",
			change: func(p *player) { p.length = 5 * time.Minute },
			check: func(t *testing.T, card NowPlaying) {
				if card.Length != 5*time.Minute {
					t.Fatalf("Length = %v", card.Length)
				}
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c := newCardTestClient(name, nil)
			c.publish()
			assertSignaled(t, c.Updates(), true, "initial Updates")

			before := c.Snapshot()
			beforeCard, ok := c.NowPlaying()
			if !ok {
				t.Fatal("NowPlaying() reported no initial card")
			}
			generation := beforeCard.TrackGeneration
			test.change(c.players[name])
			c.publish()

			if after := c.Snapshot(); after != before {
				t.Fatalf("label state changed for %s: %+v -> %+v", test.name, before, after)
			}
			assertSignaled(t, c.Updates(), false, "Updates after "+test.name)
			afterCard, ok := c.NowPlaying()
			if !ok {
				t.Fatalf("NowPlaying() reported no card after %s", test.name)
			}
			test.check(t, afterCard)
			if test.name != "TrackID" && afterCard.TrackGeneration != generation {
				t.Fatalf("%s changed generation: %d -> %d", test.name, generation, afterCard.TrackGeneration)
			}

			// A second publish with no changes must not signal the label or
			// change the card generation.
			stableGeneration := afterCard.TrackGeneration
			c.publish()
			assertSignaled(t, c.Updates(), false, "unchanged Updates")
			again, _ := c.NowPlaying()
			if again.TrackGeneration != stableGeneration {
				t.Fatalf("unchanged publish changed generation: %d -> %d", stableGeneration, again.TrackGeneration)
			}
		})
	}
}

func TestNowPlayingOnPublishAndSafeArtistsCopy(t *testing.T) {
	const name = "org.mpris.MediaPlayer2.mpd"
	c := newCardTestClient(name, nil)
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
	assertSignaled(t, c.Updates(), false, "unchanged Updates")

	// Unique owner replacement with identical metadata earns a new generation
	// even though the compact label is unchanged.
	c.players[name].owner = ":1.8"
	delete(c.owners, ":1.7")
	c.owners[":1.8"] = name
	c.publish()
	replaced, _ := c.NowPlaying()
	if replaced.TrackGeneration == first.TrackGeneration {
		t.Fatalf("owner replacement kept generation %d", replaced.TrackGeneration)
	}
	assertSignaled(t, c.Updates(), false, "owner-only Updates")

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

func TestWarrantsRefreshMetadataAndPlayback(t *testing.T) {
	positive := []string{"Metadata", "PlaybackStatus"}
	signalFor := func(changed map[string]dbus.Variant, invalidated []string) *dbus.Signal {
		return &dbus.Signal{
			Path: mprisPath,
			Name: propertiesInterface + ".PropertiesChanged",
			Body: []any{playerInterface, changed, invalidated},
		}
	}
	for _, key := range positive {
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

	ignored := []string{"Volume", "LoopStatus", "Shuffle", "Position", "CanSeek", "Rate", "Unrelated"}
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
