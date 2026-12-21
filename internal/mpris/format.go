package mpris

import "strings"

// maxMediaRunes is the owner's Waybar `max-length: 55`.
const maxMediaRunes = 55

// Format renders the owner's `{artist} • {title}` format. Multiple artists are
// joined with ", ". A field that is missing is omitted rather than leaving a
// dangling separator, and a track with neither field is not shown at all.
func Format(artists []string, title string) (string, bool) {
	artistText := strings.Join(CleanArtists(artists), ", ")
	title = strings.TrimSpace(title)

	switch {
	case artistText != "" && title != "":
		return artistText + " • " + title, true
	case artistText != "":
		return artistText, true
	case title != "":
		return title, true
	default:
		return "", false
	}
}

// FormatTitle renders the title-only media label: the track title alone, capped
// to the owner's 55 runes. A track without a title has no title form, so the bar
// keeps the full `artist • title` label instead.
func FormatTitle(title string) (string, bool) {
	title = strings.TrimSpace(title)
	if title == "" {
		return "", false
	}
	return capRunes(title, maxMediaRunes), true
}

// capRunes limits s to max runes, replacing the last rune with an ellipsis when
// it had to cut. It operates on runes so a multi-byte character is never split.
func capRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max-1]) + "…"
}

// CleanArtists trims and drops empty artist names while preserving order.
func CleanArtists(artists []string) []string {
	cleaned := make([]string, 0, len(artists))
	for _, artist := range artists {
		if artist = strings.TrimSpace(artist); artist != "" {
			cleaned = append(cleaned, artist)
		}
	}
	return cleaned
}
