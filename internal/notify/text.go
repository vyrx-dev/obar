package notify

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// maxRawTextBytes bounds the raw text before any markup is parsed, so a client
// cannot feed an unbounded body into stripTags/stripEntities. The cap is
// trimmed on a valid UTF-8 boundary.
const maxRawTextBytes = 16 * 1024

// maxEntitySpan is the longest entity prefix stripEntities will scan for the
// terminating ';'. Every valid XML entity (named or numeric) is shorter than
// this, so decoding stays strictly O(n) single-pass.
const maxEntitySpan = 12

// maxNotificationActions bounds the number of action buttons one notification
// may carry.
const maxNotificationActions = 16

// prepareText strips the Pango-style markup the freedesktop spec allows. obar
// does not advertise body-markup, so tags and entities are removed rather than
// rendered: a client that sends them anyway still produces readable plain text.
func prepareText(text string) string {
	if len(text) > maxRawTextBytes {
		text = trimToBoundary(text, maxRawTextBytes)
	}
	return strings.TrimSpace(stripEntities(stripTags(text)))
}

// trimToBoundary cuts text to at most maxBytes on a UTF-8 rune boundary so a
// multi-byte character is never split in half.
func trimToBoundary(text string, maxBytes int) string {
	if len(text) <= maxBytes {
		return text
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}

// stripTags removes every <...> element. A '<' with no closing '>' within the
// text is kept literally, because a body that only contains "<3" is text.
func stripTags(text string) string {
	if !strings.ContainsRune(text, '<') {
		return text
	}
	var out strings.Builder
	for index := 0; index < len(text); {
		if text[index] != '<' {
			out.WriteByte(text[index])
			index++
			continue
		}
		end := strings.IndexByte(text[index:], '>')
		if end < 0 {
			out.WriteString(text[index:])
			break
		}
		index += end + 1
	}
	return out.String()
}

// stripEntities decodes the five XML entities and numeric character
// references; an unknown entity is left as it was. Only a bounded window is
// scanned for the terminating ';', so the whole pass stays O(n).
func stripEntities(text string) string {
	if !strings.ContainsRune(text, '&') {
		return text
	}
	var out strings.Builder
	for index := 0; index < len(text); {
		if text[index] != '&' {
			out.WriteByte(text[index])
			index++
			continue
		}
		end := -1
		limit := index + 1 + maxEntitySpan
		if limit > len(text) {
			limit = len(text)
		}
		for cursor := index + 1; cursor < limit; cursor++ {
			if text[cursor] == ';' {
				end = cursor - index
				break
			}
		}
		if end < 0 {
			out.WriteByte(text[index])
			index++
			continue
		}
		entity := text[index+1 : index+end]
		if decoded, ok := decodeEntity(entity); ok {
			out.WriteString(decoded)
			index += end + 1
			continue
		}
		out.WriteByte(text[index])
		index++
	}
	return out.String()
}

func decodeEntity(entity string) (string, bool) {
	switch entity {
	case "amp":
		return "&", true
	case "lt":
		return "<", true
	case "gt":
		return ">", true
	case "quot":
		return "\"", true
	case "apos":
		return "'", true
	}
	if strings.HasPrefix(entity, "#") {
		number := entity[1:]
		base := 10
		if strings.HasPrefix(number, "x") || strings.HasPrefix(number, "X") {
			number = number[1:]
			base = 16
		}
		value, err := strconv.ParseInt(number, base, 32)
		if err == nil && value > 0 {
			return string(rune(value)), true
		}
	}
	return "", false
}

// capText truncates to the byte cap on a rune boundary. Newlines survive; other
// control characters are dropped so a client cannot draw over the toast edge.
func capText(text string, maxBytes int) string {
	var out strings.Builder
	for _, r := range text {
		if r != '\n' && (r < 0x20 || r == 0x7f) {
			continue
		}
		if out.Len()+utf8.RuneLen(r) > maxBytes {
			break
		}
		out.WriteRune(r)
	}
	return out.String()
}

// summaryText normalises a summary to a single line and caps it.
func summaryText(summary string) string {
	summary = strings.ReplaceAll(summary, "\r", " ")
	summary = strings.ReplaceAll(summary, "\n", " ")
	return capText(strings.TrimSpace(prepareText(summary)), theme.NotifyTextBytes)
}

// bodyLines normalises a body into at most three display lines. Empty trailing
// lines are dropped so a body ending in a newline does not reserve a blank row.
func bodyLines(body string) []string {
	body = capText(prepareText(body), theme.NotifyTextBytes)
	if body == "" {
		return nil
	}
	raw := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	lines := make([]string, 0, theme.NotifyBodyLines)
	for _, line := range raw {
		lines = append(lines, strings.TrimSpace(line))
		if len(lines) == theme.NotifyBodyLines {
			break
		}
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// parseActions turns the flat D-Bus array into key/label pairs. A trailing key
// with no label is ignored; labels are stripped and capped like any text. The
// action count and each key are capped so a hostile client cannot force an
// unbounded button row.
func parseActions(raw []string) []Action {
	actions := make([]Action, 0, min(len(raw)/2, maxNotificationActions))
	for index := 0; index+1 < len(raw) && len(actions) < maxNotificationActions; index += 2 {
		key := capText(strings.TrimSpace(raw[index]), theme.NotifyTextBytes)
		if key == "" {
			continue
		}
		label := capText(strings.TrimSpace(prepareText(raw[index+1])), theme.NotifyTextBytes)
		actions = append(actions, Action{Key: key, Label: label})
	}
	return actions
}

// fitLine ellipsises text so it fits maxWidth. The measure function returns
// physical pixels; callers pass a scale-aware closure. render.Ellipsize walks
// the runes once, so a multi-byte character is never split and a long body is
// not re-measured prefix by prefix.
func fitLine(measure func(string) int, text string, maxWidth int) string {
	return render.Ellipsize(func(r rune) int32 {
		return int32(measure(string(r)))
	}, text, int32(maxWidth))
}
