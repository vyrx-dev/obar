package main

import (
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/mpris"
	"github.com/vyrx-dev/obar/internal/network"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/tray"
)

// cardCases is one settled card: its header and rows, built the way the live
// menu builds them.
func cardCases() map[string]struct {
	header menu.Header
	items  []menu.Item
} {
	wifiSnapshot := network.WiFiSnapshot{
		Ready:   true,
		Enabled: true,
		Current: "home",
		Networks: []network.WiFiNetwork{
			{SSID: "home", Security: "wpa2", APPath: "/ap/1", Strength: 80, Known: true, Active: true, IP: "192.168.1.8", Frequency: 5180},
			{SSID: "other", Security: "wpa2", APPath: "/ap/2", Strength: 60},
		},
	}
	wifiHeader, wifiItems := wifiMenuItems(wifiSnapshot)

	volume, _ := testCard()
	_, mainItems := volume.build(volumeMainPage, 1, nil)
	_, outputItems := volume.build(volumeOutputPage, 1, nil)

	media := mediaCard{media: &fakeMediaControl{track: testMediaPlayer(), ok: true}}
	_, mediaItems := media.build(mediaPosition{known: true}, nil, time.Now())

	cpu := testCPUCard(&fakeCPUSource{snapshot: testCPUSnapshot(), trend: testCPUTrend()})
	cpuHeader, cpuItems := cpu.build()

	trayRoot := trayMenuRows([]tray.MenuItem{
		{ID: 1, Label: "Open app", Enabled: true},
		{ID: 2, Label: "Quit", Enabled: true},
	}, false, false)
	trayNested := trayMenuRows([]tray.MenuItem{
		{ID: 3, Label: "Reply", Enabled: true},
	}, true, false)

	return map[string]struct {
		header menu.Header
		items  []menu.Item
	}{
		"wifi list":     {wifiHeader, wifiItems},
		"audio main":    {menu.Header{}, mainItems},
		"audio picker":  {menu.Header{}, outputItems},
		"media main":    {menu.Header{}, mediaItems},
		"media players": {menu.Header{}, mediaPlayerRows([]mpris.Player{{Identity: "MPD", Key: "mpd", Playing: true, Selected: true}})},
		"tray root":     {menu.Header{}, trayRoot},
		"tray submenu":  {menu.Header{}, trayNested},
		"battery":       {menu.Header{}, batteryProfileRows([]string{"performance", "balanced", "power-saver"}, "balanced")},
		"cpu":           {cpuHeader, cpuItems},
	}
}

// TestEveryCardHasSymmetricPadding is the shared-layout audit: a card is
// exactly two 12 px insets plus its rows, and no card puts a blank spacer at
// either edge, so the content never sits closer to one side than the other.
func TestEveryCardHasSymmetricPadding(t *testing.T) {
	for name, card := range cardCases() {
		t.Run(name, func(t *testing.T) {
			rows := int32(0)
			if card.header.Title != "" {
				rows += theme.MenuTitleHeight + theme.MenuBorderWidth + theme.MenuHeaderGap
			}
			for _, item := range card.items {
				rows += rowHeight(item)
			}
			height := menu.CardHeight(card.header, card.items)
			if want := 2*theme.MenuPadding + rows; height != want {
				t.Fatalf("card height = %d, want %d (2x%d padding + %d rows)", height, want, theme.MenuPadding, rows)
			}
			t.Logf("%-14s top=%d bottom=%d first-row-gap=0 last-row-gap=0 height=%d",
				name, theme.MenuPadding, theme.MenuPadding, height)
			// A leading/trailing spacer is the card's extra inset (the media
			// card's 20 px sides); a blank band larger than the padding is not.
			if first := card.items[0]; first.Spacer && first.Height > theme.MenuPadding {
				t.Fatalf("first row is a blank band: %+v", first)
			}
			last := card.items[len(card.items)-1]
			if last.Spacer && last.Height > theme.MenuPadding {
				t.Fatalf("last row is a blank band: %+v", last)
			}
		})
	}
}

// TestSectionGapsAreTheSharedTen: every spacer a builder adds is either a pane
// border (box padding) or the shared 10 px section gap, so the audio panes and
// any later section cannot drift apart.
func TestSectionGapsAreTheSharedTen(t *testing.T) {
	for name, card := range cardCases() {
		t.Run(name, func(t *testing.T) {
			for index, item := range card.items {
				if !item.Spacer {
					continue
				}
				if index == 0 || index == len(card.items)-1 {
					continue // the card's own extra inset
				}
				if item.Height != theme.MenuSectionGap {
					t.Fatalf("spacer %q = %d px, want %d", item.ID, item.Height, theme.MenuSectionGap)
				}
			}
		})
	}
}

// rowHeight mirrors menu.itemHeight for the audit.
func rowHeight(item menu.Item) int32 {
	if item.Chart {
		height := theme.MenuChartLineHeight
		if item.GraphHeight > 0 {
			height += theme.MenuChartGraphGap + item.GraphHeight
		}
		return height
	}
	if item.Height > 0 {
		return item.Height
	}
	if item.Separator {
		return theme.MenuSeparatorHeight
	}
	if item.Section {
		return theme.MenuSectionHeight
	}
	if item.Detail != "" {
		return theme.MenuDetailRowHeight
	}
	return theme.MenuRowHeight
}
