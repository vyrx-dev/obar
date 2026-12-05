package main

import "github.com/vyrx-dev/obar/internal/wl"

// mediaCompact selects the compact media label: the headphones glyph and the
// title alone. Normal shows the full `artist • title`. The mode is persisted as
// settings.mediaCompact and runs no timer.
var mediaCompact bool

// toggleMediaCompact flips the shared mode and returns the new value.
func toggleMediaCompact() bool {
	mediaCompact = !mediaCompact
	return mediaCompact
}

// mediaPressAction is what a press inside the media label does.
type mediaPressAction int

const (
	mediaPressNone mediaPressAction = iota
	mediaPressCard
	mediaPressPlayPause
	mediaPressToggleLabel
)

// mediaPressActionFor keeps the label's press rules in one place. Left opens
// the card, right runs one PlayPause, middle toggles the label form; every
// other button is inert, so the wheel and the card are unchanged.
func mediaPressActionFor(button uint32) mediaPressAction {
	switch button {
	case wl.BtnLeft:
		return mediaPressCard
	case wl.BtnRight:
		return mediaPressPlayPause
	case wl.BtnMiddle:
		return mediaPressToggleLabel
	}
	return mediaPressNone
}

// mediaCompactBar is the bar surface a label toggle stores the mode on and
// repaints.
type mediaCompactBar interface {
	SetMediaCompact(bool)
	Invalidate()
}

// applyMediaCompactMode stores compact on every output and repaints each one
// once, so a toggle never leaves an output on the old label.
func applyMediaCompactMode(bars []mediaCompactBar, compact bool) {
	for _, bar := range bars {
		bar.SetMediaCompact(compact)
		bar.Invalidate()
	}
}
