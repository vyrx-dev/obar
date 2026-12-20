package main

import (
	"errors"
	"fmt"
	"image"
	"math"
	"strings"
	"time"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/mpris"
	"github.com/vyrx-dev/obar/internal/theme"
)

// Nerd Font glyphs, verified in the installed CaskaydiaCove Nerd Font:
// headphones for the player picker, then step-backward, play, pause and
// step-forward for the transport.
const (
	mediaPlayerPickerIcon = '\U000F02CB'
	mediaBackIcon         = '\uf060'
	mediaPreviousIcon     = '\uf048'
	mediaPlayIcon         = '\uf04b'
	mediaPauseIcon        = '\uf04c'
	mediaNextIcon         = '\uf051'
)

const (
	mediaPlayersID      = "media:players"
	mediaBackID         = "media:back"
	mediaAutomaticID    = "media:automatic"
	mediaPlayerIDPrefix = "media:player:"

	mediaTitleID     = "media:title"
	mediaProgressID  = "media:progress"
	mediaTransportID = "media:transport"
	mediaPreviousID  = "media:previous"
	mediaPlayPauseID = "media:playpause"
	mediaNextID      = "media:next"
)

// mediaControl is the part of internal/mpris the card reads and commands.
// Keeping it an interface lets a test prove that building a card runs no
// transport call and that the three controls map to their MPRIS methods.
type mediaControl interface {
	NowPlaying() (mpris.NowPlaying, bool)
	Position() (time.Duration, bool)
	PlayPause() error
	Previous() error
	Next() error
	SetPosition(trackID string, position time.Duration) error
	Seek(offset time.Duration) error
}

// selectedMedia returns the player the card would show, or the clean error a
// `--menu media` command reports when nothing is playing.
func selectedMedia(control mediaControl) (mpris.NowPlaying, error) {
	track, ok := control.NowPlaying()
	if !ok {
		return mpris.NowPlaying{}, errNoMediaPlayer
	}
	return track, nil
}

// mediaCommand is one transport action posted by a card row or the bar's
// right-click. The D-Bus call runs on the main loop's worker, never in the
// pointer callback.
type mediaCommand int

const (
	mediaCommandPlayPause mediaCommand = iota
	mediaCommandPrevious
	mediaCommandNext
)

// mediaCommandForID maps a transport row to the action it runs. Any other row
// is ignored.
func mediaCommandForID(id string) (mediaCommand, bool) {
	switch id {
	case mediaPlayPauseID:
		return mediaCommandPlayPause, true
	case mediaPreviousID:
		return mediaCommandPrevious, true
	case mediaNextID:
		return mediaCommandNext, true
	default:
		return 0, false
	}
}

// runMediaCommand performs one transport call against the selected player.
func runMediaCommand(control mediaControl, command mediaCommand) error {
	switch command {
	case mediaCommandPlayPause:
		return control.PlayPause()
	case mediaCommandPrevious:
		return control.Previous()
	case mediaCommandNext:
		return control.Next()
	default:
		return nil
	}
}

// mediaPosition is the card's last known playback position. It advances only
// while the player is playing, so a paused card never runs forward between the
// 2 s reads, and it never passes the track length.
type mediaPosition struct {
	position  time.Duration
	length    time.Duration
	sampledAt time.Time
	playing   bool
	known     bool
}

func (p mediaPosition) elapsed(now time.Time) time.Duration {
	if !p.known {
		return 0
	}
	elapsed := p.position
	if p.playing && !p.sampledAt.IsZero() {
		elapsed += now.Sub(p.sampledAt)
	}
	if elapsed < 0 {
		elapsed = 0
	}
	if p.length > 0 && elapsed > p.length {
		elapsed = p.length
	}
	return elapsed
}

// mediaPage is the media card's two-level shape: the player page only chooses
// what the card and label display.
type mediaPage int

const (
	mediaMainPage mediaPage = iota
	mediaPlayersPage
)

// mediaCard renders the media menu from the selected player. The card is
// display, seek and transport only: it draws the player's own metadata, cover
// and position and never invents a track.
type mediaCard struct {
	media mediaControl
}

func (c mediaCard) build(position mediaPosition, _ theme.BarPosition, art *image.NRGBA, now time.Time) (menu.Header, []menu.Item) {
	track, ok := c.media.NowPlaying()
	if !ok {
		return menu.Header{}, []menu.Item{{
			ID:       "media:none",
			Label:    "no media",
			Height:   theme.MediaTrackRow,
			Disabled: true,
		}}
	}

	artists := strings.Join(cleanMediaArtists(track.Artists), ", ")
	title := strings.TrimSpace(track.Title)
	if title == "" {
		title = artists
		artists = ""
	}
	// The media card keeps its own 15 px top padding and 10 px bottom gap in
	// both placements, so a top bar does not mirror it: the cover and controls
	// stay at the top and the gap after the transport row stays at the bottom.
	items := []menu.Item{
		{ID: "media:gap:top", Spacer: true, Height: theme.MediaMenuTopPadding},
		{
			ID:         mediaTitleID,
			Track:      true,
			Label:      title,
			Detail:     artists,
			Album:      strings.TrimSpace(track.Album),
			Art:        art,
			ArtSize:    theme.MediaArtSize,
			CornerID:   mediaPlayersID,
			CornerIcon: mediaPlayerPickerIcon,
			Height:     theme.MediaTrackRow,
			Static:     true,
		},
	}
	position.length = track.Length
	elapsed := position.elapsed(now)
	progress := menu.Item{
		ID:       mediaProgressID,
		Progress: true,
		Level:    mediaProgressPercent(elapsed, track.Length),
		Trailing: formatMediaDuration(elapsed),
		Height:   theme.MediaMenuProgressRow,
		Static:   true,
	}
	if track.Length > 0 {
		progress.ProgressTotal = formatMediaDuration(track.Length)
		progress.Seekable = true
	}
	items = append(items, progress)
	items = append(items, menu.Item{
		ID:            mediaTransportID,
		Transport:     true,
		PreviousIcon:  mediaPreviousIcon,
		PlayPauseIcon: mediaPlayPauseIcon(track),
		NextIcon:      mediaNextIcon,
		PreviousID:    mediaPreviousID,
		PlayPauseID:   mediaPlayPauseID,
		NextID:        mediaNextID,
		Height:        theme.MediaMenuTransportRow,
	})
	// The media card is the one card with a small gap after its last control;
	// a row flush against the screen edge would crowd the transport.
	items = append(items, menu.Item{ID: "media:gap:bottom", Spacer: true, Height: theme.MediaMenuBottomPadding})
	return menu.Header{}, items
}

// mediaTrackChanged reports whether the card's content moved to another
// track, so the old position and cover are discarded before the next build.
func mediaTrackChanged(previous, current mpris.NowPlaying) bool {
	return previous.Title != current.Title || previous.Length != current.Length ||
		previous.ArtURL != current.ArtURL || previous.TrackID != current.TrackID ||
		previous.Album != current.Album || len(previous.Artists) != len(current.Artists)
}

// mediaPlayerSelectionKey maps a player-picker row ID to the key Select
// receives. The Automatic row clears the pinned preference with an empty key;
// every other player row strips the shared prefix. Any other ID is ignored.
func mediaPlayerSelectionKey(id string) (string, bool) {
	switch {
	case id == mediaAutomaticID:
		return "", true
	case strings.HasPrefix(id, mediaPlayerIDPrefix):
		return strings.TrimPrefix(id, mediaPlayerIDPrefix), true
	default:
		return "", false
	}
}

// mediaPlayerRows is the picker page: a back row, an Automatic row and one row
// per displayable player. The active check reflects the saved selection mode
// (Automatic when unpinned, or the pinned player matched by key or bus name)
// rather than MPRIS's transient fallback. When a pin is saved and all players
// disappear, Automatic stays reachable so the pin can still be cleared.
func mediaPlayerRows(players []mpris.Player, selected string) []menu.Item {
	// The back chevron is icon-only; the whole 36 px row is the hit box. The
	// 10.4b pass will bring this pattern to the audio device pickers.
	selected = strings.TrimSpace(selected)
	items := []menu.Item{
		{ID: mediaBackID, Icon: mediaBackIcon, LargeIcon: true, Height: theme.VolumePickerRowHeight, KeepOpen: true},
	}
	if len(players) == 0 {
		if selected != "" {
			items = append(items, menu.Item{
				ID:       mediaAutomaticID,
				Label:    "Automatic",
				Height:   theme.VolumePickerRowHeight,
				KeepOpen: true,
			})
		}
		return append(items, menu.Item{
			ID:       "media:players:none",
			Label:    "no players",
			Height:   theme.VolumePickerRowHeight,
			Disabled: true,
		})
	}
	items = append(items, menu.Item{
		ID:         mediaAutomaticID,
		Label:      "Automatic",
		Height:     theme.VolumePickerRowHeight,
		KeepOpen:   true,
		ActiveMark: selected == "",
	})
	for _, player := range players {
		label := strings.TrimSpace(player.Identity)
		if label == "" {
			label = player.Key
		}
		status := "paused"
		if player.Playing {
			status = "playing"
		}
		row := menu.Item{
			ID:         mediaPlayerIDPrefix + player.Key,
			Label:      label,
			Trailing:   status,
			Height:     theme.VolumePickerRowHeight,
			KeepOpen:   true,
			ActiveMark: selected != "" && (player.Key == selected || player.BusName == selected),
		}
		items = append(items, row)
	}
	return items
}

// errNoMediaLength disables seeking when the player publishes no length.
var errNoMediaLength = errors.New("media: track has no length")

// errNoMediaPosition refuses a relative seek before any Position read has
// succeeded: without a current time the offset would be invented from zero and
// jump the player forward instead of to the target.
var errNoMediaPosition = errors.New("media: no position sample yet")

// seekMedia turns a 0-100 card position into one MPRIS call. An absolute
// SetPosition needs the track id and works without a position sample; without a
// track id the same target becomes a relative Seek from the last known position,
// which must exist. It returns the target so the card can show it before the next
// position read.
func seekMedia(control mediaControl, track mpris.NowPlaying, position mediaPosition, now time.Time, percent int) (time.Duration, error) {
	if track.Length <= 0 {
		return 0, errNoMediaLength
	}
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	target := time.Duration(int64(track.Length) * int64(percent) / 100)
	if track.TrackID != "" {
		return target, control.SetPosition(track.TrackID, target)
	}
	if !position.known {
		return 0, errNoMediaPosition
	}
	return target, control.Seek(target - position.elapsed(now))
}

// mediaPlayPauseIcon shows pause while the player plays and play otherwise.
// Stopped players never reach the card, but they still get the play glyph.
func mediaPlayPauseIcon(track mpris.NowPlaying) rune {
	if track.Playing {
		return mediaPauseIcon
	}
	return mediaPlayIcon
}

// mediaProgressPercent turns elapsed and total into the 0-100 fill. A missing
// length leaves the track empty instead of inventing a position.
func mediaProgressPercent(elapsed, length time.Duration) int {
	if length <= 0 {
		return 0
	}
	percent := int(math.Round(float64(elapsed) / float64(length) * 100))
	if percent < 0 {
		return 0
	}
	if percent > 100 {
		return 100
	}
	return percent
}

// formatMediaDuration is the card's m:ss timer, with an hours field only when
// the track needs it.
func formatMediaDuration(duration time.Duration) string {
	if duration < 0 {
		duration = 0
	}
	seconds := int64(duration / time.Second)
	hours := seconds / 3600
	minutes := (seconds % 3600) / 60
	remaining := seconds % 60
	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, remaining)
	}
	return fmt.Sprintf("%d:%02d", minutes, remaining)
}

func cleanMediaArtists(artists []string) []string {
	cleaned := make([]string, 0, len(artists))
	for _, artist := range artists {
		if artist = strings.TrimSpace(artist); artist != "" {
			cleaned = append(cleaned, artist)
		}
	}
	return cleaned
}

// sampleMediaPosition stamps a position read against the selected track. The
// elapsed helper needs the length to clamp, and the playing state to know
// whether time may pass.
func sampleMediaPosition(position time.Duration, ok bool, track mpris.NowPlaying, now time.Time) mediaPosition {
	return mediaPosition{
		position:  position,
		length:    track.Length,
		sampledAt: now,
		playing:   track.Playing,
		known:     ok,
	}
}
