package notify

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/vyrx-dev/obar/internal/theme"
)

// prepareText strips the Pango-style markup the freedesktop spec allows. obar
// does not advertise body-markup, so tags and entities are removed rather than
// rendered: a client that sends them anyway still produces readable plain text.
func prepareText(text string) string {
	return strings.TrimSpace(stripEntities(stripTags(text)))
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
// references; an unknown entity is left as it was.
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
		end := strings.IndexByte(text[index:], ';')
		if end < 0 {
			out.WriteString(text[index:])
			break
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
// with no label is ignored; labels are stripped and capped like any text.
func parseActions(raw []string) []Action {
	actions := make([]Action, 0, len(raw)/2)
	for index := 0; index+1 < len(raw); index += 2 {
		key := raw[index]
		if key == "" {
			continue
		}
		label := capText(strings.TrimSpace(prepareText(raw[index+1])), theme.NotifyTextBytes)
		actions = append(actions, Action{Key: key, Label: label})
	}
	return actions
}

// fitLine ellipsises text so it fits maxWidth. The measure function returns
// physical pixels; callers pass a scale-aware closure. It walks runes so a
// multi-byte character is never split.
func fitLine(measure func(string) int, text string, maxWidth int) string {
	if maxWidth <= 0 || text == "" {
		return ""
	}
	if measure(text) <= maxWidth {
		return text
	}
	const ellipsis = "…"
	if measure(ellipsis) > maxWidth {
		return ""
	}
	runes := []rune(text)
	for keep := len(runes) - 1; keep >= 0; keep-- {
		candidate := string(runes[:keep]) + ellipsis
		if measure(candidate) <= maxWidth {
			return candidate
		}
	}
	return ellipsis
}
