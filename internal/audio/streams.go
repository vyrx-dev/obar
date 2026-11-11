package audio

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

// Stream is one application playback stream from `pactl list sink-inputs`.
type Stream struct {
	Index     int
	Name      string
	MediaName string
	IconName  string
	Binary    string
	Volume    int
	Muted     bool
}

// StreamList is the last application list and whether it has been read.
type StreamList struct {
	Streams   []Stream
	OK        bool
	Attempted bool
}

type pendingStreamAction struct {
	volume  int
	set     bool
	muted   bool
	muteSet bool
}

type pactlSinkInput struct {
	Index      int                    `json:"index"`
	Mute       bool                   `json:"mute"`
	Properties map[string]any         `json:"properties"`
	Volume     map[string]pactlVolume `json:"volume"`
}

type pactlVolume struct {
	Value int `json:"value"`
}

// parseStreams keeps only real application playback streams: no application
// name, EasyEffects/filter-chain nodes and node link groups are skipped, and a
// repeated index is ignored. Volume is the average of the channel values.
func parseStreams(data []byte) ([]Stream, error) {
	var inputs []pactlSinkInput
	if err := json.Unmarshal(data, &inputs); err != nil {
		return nil, fmt.Errorf("pactl list sink-inputs: %w", err)
	}
	seen := make(map[int]bool)
	streams := make([]Stream, 0, len(inputs))
	for _, input := range inputs {
		if seen[input.Index] {
			continue
		}
		name := propertyString(input.Properties, "application.name")
		if name == "" || isFilterApplication(name, input.Properties) {
			continue
		}
		seen[input.Index] = true
		streams = append(streams, Stream{
			Index:     input.Index,
			Name:      name,
			MediaName: propertyString(input.Properties, "media.name"),
			IconName:  propertyString(input.Properties, "application.icon_name"),
			Binary:    propertyString(input.Properties, "application.process.binary"),
			Volume:    averageVolume(input.Volume),
			Muted:     input.Mute,
		})
	}
	return streams, nil
}

// isFilterApplication drops DSP nodes that are not user-facing playback. A
// node link group is how EasyEffects and filter chains chain their streams.
func isFilterApplication(name string, properties map[string]any) bool {
	lower := strings.ToLower(name)
	if strings.Contains(lower, "easyeffects") || strings.Contains(lower, "filter-chain") {
		return true
	}
	return propertyString(properties, "filter.want") != "" ||
		propertyString(properties, "node.link-group") != ""
}

func averageVolume(channels map[string]pactlVolume) int {
	if len(channels) == 0 {
		return 0
	}
	total, count := 0, 0
	for _, channel := range channels {
		total += channel.Value
		count++
	}
	if count == 0 {
		return 0
	}
	percent := int(math.Round(float64(total) / float64(count) / 65536 * 100))
	return clampPercent(percent)
}

func sameStreams(a, b []Stream) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}

// listStreams replaces the cached application list. A removed stream therefore
// disappears instead of lingering as a stale row.
func (c *Client) listStreams() {
	out, err := c.pactlOutput("-f", "json", "list", "sink-inputs")
	if err == nil {
		var streams []Stream
		streams, err = parseStreams(out)
		if err == nil {
			c.clearStreamsLog()
			c.mu.Lock()
			changed := !c.streamsOK || !c.streamsRead || !sameStreams(c.streams, streams)
			c.streams, c.streamsOK, c.streamsRead = streams, true, true
			c.mu.Unlock()
			if changed {
				c.signal()
			}
			return
		}
	}
	if c.closed() {
		return
	}
	c.logStreams(err)
	c.mu.Lock()
	changed := c.streamsOK || !c.streamsRead
	c.streamsOK, c.streamsRead = false, true
	c.mu.Unlock()
	if changed {
		c.signal()
	}
}

// isStreamChange reports whether a pactl subscribe line concerns an application
// stream. It runs only while the card is open.
func isStreamChange(line string) bool {
	return strings.HasPrefix(line, "Event 'new' on sink-input") ||
		strings.HasPrefix(line, "Event 'remove' on sink-input") ||
		strings.HasPrefix(line, "Event 'change' on sink-input")
}
