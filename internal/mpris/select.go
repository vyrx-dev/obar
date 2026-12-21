package mpris

import "time"

// playbackStatus is the MPRIS PlaybackStatus value reduced to what the label
// needs.
type playbackStatus int

const (
	statusUnknown playbackStatus = iota
	statusStopped
	statusPaused
	statusPlaying
)

func parsePlaybackStatus(value string) playbackStatus {
	switch value {
	case "Playing":
		return statusPlaying
	case "Paused":
		return statusPaused
	case "Stopped":
		return statusStopped
	default:
		return statusUnknown
	}
}

// player is the in-memory cache for one bus name. The timestamps exist only for
// selection and are never written to disk.
type player struct {
	busName       string
	key           string
	identity      string
	owner         string
	status        playbackStatus
	artists       []string
	title         string
	album         string
	artURL        string
	trackID       string
	length        time.Duration
	kdeConnect    bool
	canControl    bool
	canPlay       bool
	canPause      bool
	canGoNext     bool
	canGoPrevious bool
	canSeek       bool
	rate          float64

	lastActivity time.Time
	playingSince time.Time
}

func (p player) hasTrack() bool {
	_, ok := Format(p.artists, p.title)
	return ok
}

// choosePlayer picks the label source. Playing players come first, ordered by
// the moment they became Playing; otherwise the most recently active paused
// player wins. Stopped players and players without an artist or title are never
// shown.
//
// KDE Connect publishes a paused player for phone notifications
// (org.mpris.MediaPlayer2.kdeconnect.*). It is not real media playback, so it is
// ignored while any other eligible player exists; if it is the only eligible
// player it may still show, because KDE Connect can play audio from the phone.
func choosePlayer(players []player, preferred string) (player, bool) {
	// A manual choice wins over automatic selection whenever that player is
	// showable. If it is gone the automatic rule takes over, and the stored key
	// stays so the player returns when it reappears.
	if preferred != "" {
		for _, candidate := range players {
			if candidate.status != statusPlaying && candidate.status != statusPaused {
				continue
			}
			if !candidate.hasTrack() {
				continue
			}
			if candidate.busName == preferred || candidate.key == preferred {
				return candidate, true
			}
		}
	}
	nonKDE := make([]player, 0, len(players))
	for _, candidate := range players {
		if !candidate.kdeConnect {
			nonKDE = append(nonKDE, candidate)
		}
	}
	if best, ok := pickPlayer(nonKDE); ok {
		return best, true
	}
	return pickPlayer(players)
}

func pickPlayer(players []player) (player, bool) {
	var best player
	found := false
	for _, candidate := range players {
		if candidate.status != statusPlaying || !candidate.hasTrack() {
			continue
		}
		if !found || betterPlaying(candidate, best) {
			best, found = candidate, true
		}
	}
	if found {
		return best, true
	}
	for _, candidate := range players {
		if candidate.status != statusPaused || !candidate.hasTrack() {
			continue
		}
		if !found || betterActivity(candidate, best) {
			best, found = candidate, true
		}
	}
	return best, found
}

func betterPlaying(a, b player) bool {
	if !a.playingSince.Equal(b.playingSince) {
		return a.playingSince.After(b.playingSince)
	}
	if !a.lastActivity.Equal(b.lastActivity) {
		return a.lastActivity.After(b.lastActivity)
	}
	return a.busName < b.busName
}

func betterActivity(a, b player) bool {
	if !a.lastActivity.Equal(b.lastActivity) {
		return a.lastActivity.After(b.lastActivity)
	}
	return a.busName < b.busName
}
