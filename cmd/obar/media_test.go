package main

import (
	"errors"
	"image"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/mpris"
	"github.com/vyrx-dev/obar/internal/theme"
)

type fakeMediaControl struct {
	track      mpris.NowPlaying
	ok         bool
	position   time.Duration
	positionOK bool
	calls      []string
	seeks      []time.Duration
}

func (f *fakeMediaControl) NowPlaying() (mpris.NowPlaying, bool) { return f.track, f.ok }

func (f *fakeMediaControl) Position() (time.Duration, bool) {
	f.calls = append(f.calls, "Position")
	return f.position, f.positionOK
}

func (f *fakeMediaControl) PlayPause() error {
	f.calls = append(f.calls, "PlayPause")
	return nil
}

func (f *fakeMediaControl) Previous() error {
	f.calls = append(f.calls, "Previous")
	return nil
}

func (f *fakeMediaControl) Next() error {
	f.calls = append(f.calls, "Next")
	return nil
}

func (f *fakeMediaControl) SetPosition(trackID string, position time.Duration) error {
	f.calls = append(f.calls, "SetPosition:"+trackID)
	f.seeks = append(f.seeks, position)
	return nil
}

func (f *fakeMediaControl) Seek(offset time.Duration) error {
	f.calls = append(f.calls, "Seek")
	f.seeks = append(f.seeks, offset)
	return nil
}

func testMediaPlayer() mpris.NowPlaying {
	return mpris.NowPlaying{
		Title:   "in the pool",
		Artists: []string{"kensuke ushio"},
		Album:   "the pool",
		ArtURL:  "file:///tmp/cover.png",
		TrackID: "/org/mpd/Track/42",
		Length:  4*time.Minute + 30*time.Second,
		Paused:  true,
	}
}

func TestSelectedMediaReportsNoPlayer(t *testing.T) {
	if _, err := selectedMedia(&fakeMediaControl{}); err != errNoMediaPlayer {
		t.Fatalf("no player error = %v, want %v", err, errNoMediaPlayer)
	}
	track, err := selectedMedia(&fakeMediaControl{track: testMediaPlayer(), ok: true})
	if err != nil || track.Title != "in the pool" {
		t.Fatalf("selected track = %+v, %v", track, err)
	}
}

func TestMediaCardBuildRunsNoTransportCall(t *testing.T) {
	control := &fakeMediaControl{track: testMediaPlayer(), ok: true}
	card := mediaCard{media: control}

	header, items := card.build(mediaPosition{known: true}, theme.BarBottom, nil, time.Now())
	if header.Title != "" {
		t.Fatalf("header = %+v, want no title", header)
	}
	if len(control.calls) != 0 {
		t.Fatalf("building the card ran %v, want no call at all", control.calls)
	}
	if len(items) != 5 {
		t.Fatalf("rows = %d, want top gap, track, progress, transport and bottom gap: %+v", len(items), items)
	}
}

func TestMediaCardRowsCarryTrackAndControls(t *testing.T) {
	control := &fakeMediaControl{track: testMediaPlayer(), ok: true}
	cover := image.NewNRGBA(image.Rect(0, 0, 104, 104))
	position := mediaPosition{position: 90 * time.Second, length: 4*time.Minute + 30*time.Second, known: true}
	_, items := mediaCard{media: control}.build(position, theme.BarBottom, cover, time.Now())

	if items[0].Height != theme.MediaMenuTopPadding || !items[0].Spacer {
		t.Fatalf("top gap = %+v", items[0])
	}
	track := items[1]
	if !track.Track || track.Label != "in the pool" || track.Detail != "kensuke ushio" ||
		track.Album != "the pool" || track.Art != cover || track.ArtSize != theme.MediaArtSize {
		t.Fatalf("track row = %+v", track)
	}
	if track.CornerID != mediaPlayersID || track.CornerIcon != mediaPlayerPickerIcon {
		t.Fatalf("track picker button = %+v", track)
	}
	progress := items[2]
	if !progress.Progress || !progress.Seekable || progress.Trailing != "1:30" || progress.ProgressTotal != "4:30" {
		t.Fatalf("progress row = %+v", progress)
	}
	if progress.Level != 33 {
		t.Fatalf("progress level = %d, want 33", progress.Level)
	}
	transport := items[3]
	if !transport.Transport || transport.PreviousID != mediaPreviousID ||
		transport.PlayPauseID != mediaPlayPauseID || transport.NextID != mediaNextID {
		t.Fatalf("transport row = %+v", transport)
	}
	if transport.PlayPauseIcon != mediaPlayIcon {
		t.Fatalf("paused transport glyph = %U, want play %U", transport.PlayPauseIcon, mediaPlayIcon)
	}
	if transport.Height != theme.MediaMenuTransportRow {
		t.Fatalf("transport height = %d", transport.Height)
	}
	if gap := items[4]; !gap.Spacer || gap.Height != theme.MediaMenuBottomPadding {
		t.Fatalf("media bottom gap = %+v, want %d px", gap, theme.MediaMenuBottomPadding)
	}

	control.track.Paused, control.track.Playing = false, true
	_, playing := mediaCard{media: control}.build(position, theme.BarBottom, cover, time.Now())
	if playing[3].PlayPauseIcon != mediaPauseIcon {
		t.Fatalf("playing transport glyph = %U, want pause %U", playing[3].PlayPauseIcon, mediaPauseIcon)
	}
}

func TestMediaCardWithoutLengthShowsElapsedAndCannotSeek(t *testing.T) {
	control := &fakeMediaControl{track: mpris.NowPlaying{Title: "stream"}, ok: true}
	position := mediaPosition{position: 42 * time.Second, known: true}
	_, items := mediaCard{media: control}.build(position, theme.BarBottom, nil, time.Now())
	progress := items[2]
	if !progress.Progress || progress.Seekable || progress.ProgressTotal != "" || progress.Trailing != "0:42" {
		t.Fatalf("stream progress row = %+v", progress)
	}
}

func TestMediaCardWithoutPlayerSaysSo(t *testing.T) {
	control := &fakeMediaControl{}
	_, items := mediaCard{media: control}.build(mediaPosition{}, theme.BarBottom, nil, time.Now())
	if len(items) != 1 || items[0].Label != "no media" || !items[0].Disabled {
		t.Fatalf("rows = %+v, want one disabled no media row", items)
	}
	if len(control.calls) != 0 {
		t.Fatalf("building the empty card ran %v", control.calls)
	}
}

func TestMediaPlayerRows(t *testing.T) {
	players := []mpris.Player{
		{Key: "brave", BusName: "org.mpris.MediaPlayer2.brave.instance1", Identity: "Brave", Playing: true, Selected: true},
		{Key: "mpd", BusName: "org.mpris.MediaPlayer2.mpd", Identity: "mpd", Paused: true},
	}
	rows := mediaPlayerRows(players, "brave")
	if len(rows) != 4 {
		t.Fatalf("rows = %d, want the back row, Automatic and two players: %+v", len(rows), rows)
	}
	if rows[0].ID != mediaBackID || !rows[0].KeepOpen || rows[0].Label != "" ||
		rows[0].Icon != mediaBackIcon || !rows[0].LargeIcon {
		t.Fatalf("back row = %+v", rows[0])
	}
	if rows[1].ID != mediaAutomaticID || rows[1].Label != "Automatic" ||
		!rows[1].KeepOpen || rows[1].ActiveMark || rows[1].Disabled ||
		rows[1].Box || rows[1].BoxStart || rows[1].BoxEnd ||
		rows[1].Check || rows[1].ToggleOn || rows[1].Trailing != "" {
		t.Fatalf("automatic row = %+v", rows[1])
	}
	if rows[2].ID != mediaPlayerIDPrefix+"brave" || rows[2].Label != "Brave" ||
		rows[2].Trailing != "playing" || !rows[2].KeepOpen || !rows[2].ActiveMark ||
		rows[2].Box || rows[2].BoxStart || rows[2].BoxEnd ||
		rows[2].Check || rows[2].ToggleOn {
		t.Fatalf("brave row = %+v", rows[2])
	}
	if rows[3].ID != mediaPlayerIDPrefix+"mpd" || rows[3].Trailing != "paused" ||
		rows[3].ActiveMark || rows[3].Box || rows[3].BoxStart || rows[3].BoxEnd || rows[3].Check {
		t.Fatalf("mpd row = %+v", rows[3])
	}

	byBusName := mediaPlayerRows(players, "org.mpris.MediaPlayer2.mpd")
	if byBusName[1].ActiveMark || byBusName[2].ActiveMark || !byBusName[3].ActiveMark {
		t.Fatalf("bus-name pin = %+v, want only mpd marked", byBusName)
	}

	automatic := mediaPlayerRows(players, "")
	if len(automatic) != 4 || !automatic[1].ActiveMark || automatic[1].ID != mediaAutomaticID {
		t.Fatalf("automatic picker = %+v, want Automatic marked when no player is pinned", automatic)
	}
	if automatic[2].ActiveMark || automatic[3].ActiveMark {
		t.Fatalf("automatic picker = %+v, want only Automatic marked (no duplicate player check)", automatic)
	}

	disconnected := mediaPlayerRows(players, "spotify")
	if len(disconnected) != 4 || disconnected[1].ActiveMark || disconnected[2].ActiveMark || disconnected[3].ActiveMark {
		t.Fatalf("disconnected pin = %+v, want no fallback player falsely checked", disconnected)
	}

	empty := mediaPlayerRows(nil, "")
	last := empty[len(empty)-1]
	if len(empty) != 2 || last.Label != "no players" || !last.Disabled || last.ID != "media:players:none" {
		t.Fatalf("empty picker = %+v", empty)
	}
	for _, row := range empty {
		if row.ID == mediaAutomaticID {
			t.Fatalf("empty picker without pin kept the Automatic row: %+v", empty)
		}
	}

	emptyPinned := mediaPlayerRows(nil, "spotify")
	if len(emptyPinned) != 3 ||
		emptyPinned[1].ID != mediaAutomaticID || emptyPinned[1].ActiveMark || emptyPinned[1].Disabled ||
		emptyPinned[2].ID != "media:players:none" || !emptyPinned[2].Disabled {
		t.Fatalf("empty pinned picker = %+v, want Automatic kept to clear saved pin", emptyPinned)
	}
}

func TestMediaPlayerSelectionKey(t *testing.T) {
	if key, ok := mediaPlayerSelectionKey(mediaAutomaticID); !ok || key != "" {
		t.Fatalf("automatic key = %q, %v; want empty selection", key, ok)
	}
	if key, ok := mediaPlayerSelectionKey(mediaPlayerIDPrefix + "mpd"); !ok || key != "mpd" {
		t.Fatalf("player key = %q, %v; want mpd", key, ok)
	}
	if key, ok := mediaPlayerSelectionKey(mediaBackID); ok || key != "" {
		t.Fatalf("back key = %q, %v; want ignored", key, ok)
	}
}

func TestMediaPositionAdvancesOnlyWhilePlaying(t *testing.T) {
	sampled := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)
	length := 3 * time.Minute

	paused := mediaPosition{position: 30 * time.Second, length: length, sampledAt: sampled, known: true}
	if got := paused.elapsed(sampled.Add(10 * time.Second)); got != 30*time.Second {
		t.Fatalf("paused elapsed = %v, want 30s", got)
	}
	playing := paused
	playing.playing = true
	if got := playing.elapsed(sampled.Add(2 * time.Second)); got != 32*time.Second {
		t.Fatalf("playing elapsed = %v, want 32s", got)
	}
	nearEnd := mediaPosition{position: length - time.Second, length: length, sampledAt: sampled, playing: true, known: true}
	if got := nearEnd.elapsed(sampled.Add(10 * time.Second)); got != length {
		t.Fatalf("clamped elapsed = %v, want %v", got, length)
	}
	if got := (mediaPosition{}).elapsed(sampled); got != 0 {
		t.Fatalf("unknown elapsed = %v, want 0", got)
	}
}

func TestFormatMediaDuration(t *testing.T) {
	tests := []struct {
		duration time.Duration
		want     string
	}{
		{0, "0:00"},
		{9 * time.Second, "0:09"},
		{90 * time.Second, "1:30"},
		{65 * time.Minute, "1:05:00"},
		{-3 * time.Second, "0:00"},
	}
	for _, test := range tests {
		if got := formatMediaDuration(test.duration); got != test.want {
			t.Errorf("formatMediaDuration(%v) = %q, want %q", test.duration, got, test.want)
		}
	}
}

func TestMediaProgressPercent(t *testing.T) {
	tests := []struct {
		elapsed, length time.Duration
		want            int
	}{
		{0, 0, 0},
		{0, time.Minute, 0},
		{30 * time.Second, time.Minute, 50},
		{59 * time.Second, time.Minute, 98},
		{2 * time.Minute, time.Minute, 100},
		{-time.Second, time.Minute, 0},
	}
	for _, test := range tests {
		if got := mediaProgressPercent(test.elapsed, test.length); got != test.want {
			t.Errorf("mediaProgressPercent(%v, %v) = %d, want %d", test.elapsed, test.length, got, test.want)
		}
	}
}

func TestSeekMediaUsesSetPositionWithTheTrackID(t *testing.T) {
	control := &fakeMediaControl{}
	track := testMediaPlayer()
	now := time.Now()
	target, err := seekMedia(control, track, mediaPosition{position: 30 * time.Second, known: true}, now, 50)
	if err != nil {
		t.Fatalf("seekMedia() = %v", err)
	}
	if target != track.Length/2 {
		t.Fatalf("target = %v, want %v", target, track.Length/2)
	}
	if len(control.calls) != 1 || control.calls[0] != "SetPosition:"+track.TrackID {
		t.Fatalf("calls = %v", control.calls)
	}
	if len(control.seeks) != 1 || control.seeks[0] != track.Length/2 {
		t.Fatalf("seek arguments = %v", control.seeks)
	}
}

func TestSeekMediaFallsBackToRelativeSeekWithoutATrackID(t *testing.T) {
	control := &fakeMediaControl{}
	track := testMediaPlayer()
	track.TrackID = ""
	current := 10 * time.Second
	target, err := seekMedia(control, track, mediaPosition{position: current, known: true}, time.Now(), 10)
	if err != nil {
		t.Fatalf("seekMedia() = %v", err)
	}
	if len(control.calls) != 1 || control.calls[0] != "Seek" {
		t.Fatalf("calls = %v", control.calls)
	}
	if len(control.seeks) != 1 || control.seeks[0] != target-current {
		t.Fatalf("offset = %v, want %v", control.seeks, target-current)
	}
}

func TestSeekMediaRefusesRelativeSeekWithoutAPositionSample(t *testing.T) {
	control := &fakeMediaControl{}
	track := testMediaPlayer()
	track.TrackID = ""
	if _, err := seekMedia(control, track, mediaPosition{}, time.Now(), 50); !errors.Is(err, errNoMediaPosition) {
		t.Fatalf("relative seek without a sample = %v, want errNoMediaPosition", err)
	}
	if len(control.calls) != 0 {
		t.Fatalf("a relative seek without a sample ran %v", control.calls)
	}

	// An absolute seek still works because it does not need the current time.
	absolute := testMediaPlayer()
	target, err := seekMedia(control, absolute, mediaPosition{}, time.Now(), 50)
	if err != nil || target != absolute.Length/2 {
		t.Fatalf("absolute seek without a sample = (%v, %v), want the half-length target", target, err)
	}
	if len(control.calls) != 1 || control.calls[0] != "SetPosition:"+absolute.TrackID {
		t.Fatalf("calls = %v", control.calls)
	}
}

func TestSeekMediaClampsAndRefusesWithoutLength(t *testing.T) {
	control := &fakeMediaControl{}
	track := testMediaPlayer()
	known := mediaPosition{known: true}

	if target, _ := seekMedia(control, track, known, time.Now(), 250); target != track.Length {
		t.Fatalf("over-range target = %v, want %v", target, track.Length)
	}
	if target, _ := seekMedia(control, track, known, time.Now(), -5); target != 0 {
		t.Fatalf("under-range target = %v, want 0", target)
	}
	stream := track
	stream.Length = 0
	before := len(control.calls)
	if _, err := seekMedia(control, stream, mediaPosition{known: true}, time.Now(), 50); !errors.Is(err, errNoMediaLength) {
		t.Fatalf("seek without length = %v, want errNoMediaLength", err)
	}
	if len(control.calls) != before {
		t.Fatalf("a lengthless seek ran %v", control.calls[before:])
	}
}

func TestMediaCommandRouting(t *testing.T) {
	control := &fakeMediaControl{}
	want := map[string]string{
		mediaPlayPauseID: "PlayPause",
		mediaPreviousID:  "Previous",
		mediaNextID:      "Next",
	}
	for id, method := range want {
		command, ok := mediaCommandForID(id)
		if !ok {
			t.Fatalf("mediaCommandForID(%q) reported no command", id)
		}
		if err := runMediaCommand(control, command); err != nil {
			t.Fatalf("runMediaCommand(%q) = %v", id, err)
		}
		if got := control.calls[len(control.calls)-1]; got != method {
			t.Fatalf("runMediaCommand(%q) called %q, want %q", id, got, method)
		}
	}
	if _, ok := mediaCommandForID(mediaTitleID); ok {
		t.Fatal("a non-transport row produced a command")
	}
}

// failingMediaControl proves the bar logs and ignores a player that vanishes
// between the click and the call.
type failingMediaControl struct{ fakeMediaControl }

func (f *failingMediaControl) PlayPause() error { return errors.New("no player") }

func TestMediaCommandFailureIsReported(t *testing.T) {
	control := &failingMediaControl{}
	if err := runMediaCommand(control, mediaCommandPlayPause); err == nil {
		t.Fatal("failing PlayPause reported no error")
	}
	if err := runMediaCommand(control, mediaCommandNext); err != nil {
		t.Fatalf("Next() = %v, want the fake's success", err)
	}
}
