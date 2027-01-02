package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

func feedTestMenu(t *testing.T, items []Item) *Menu {
	t.Helper()
	opaqueSurface(t)
	m := slideTestMenu(t, theme.BarBottom, theme.GitHubMenuWidth, 300)
	m.items = items
	m.hover = -1
	m.height = m.clampedCardHeightLocked(Header{}, items)
	m.surfaceW, m.surfaceH = m.cardWidth, m.height
	m.publishDrawStateLocked()
	return m
}

func TestFeedActionBoxGeometry(t *testing.T) {
	left, top, size := feedActionBox(theme.GitHubMenuWidth, theme.GitHubFeedRowHeight)
	if size != theme.GitHubActionSize {
		t.Fatalf("action size = %d, want %d", size, theme.GitHubActionSize)
	}
	wantLeft := theme.GitHubMenuWidth - theme.MenuBoxInset - 10 - theme.GitHubActionSize
	if left != wantLeft {
		t.Fatalf("action left = %d, want %d", left, wantLeft)
	}
	wantTop := (theme.GitHubFeedRowHeight - theme.GitHubActionSize) / 2
	if top != wantTop {
		t.Fatalf("action top = %d, want %d", top, wantTop)
	}
}

func TestFeedItemAtLockedSeparatesActionFromCard(t *testing.T) {
	item := Item{
		ID:           "github:thread:1",
		Feed:         true,
		Label:        "Add the GitHub card",
		FeedSource:   "vyrx-dev/obar",
		FeedReason:   "review requested",
		FeedUnread:   true,
		Trailing:     "2m",
		Height:       theme.GitHubFeedRowHeight,
		ActionID:     "github:markthread:1",
		ActionIcon:   '\U0000F00C',
		KeepOpen:     true,
		FeedTypeIcon: theme.GitHubPRGlyph,
	}
	m := feedTestMenu(t, []Item{item})
	card := m.cardRectLocked()
	top := m.contentTopLocked()
	rowY := card.y + top + theme.GitHubFeedRowHeight/2

	actionLeft, _, actionSize := feedActionBox(m.cardWidth, itemHeight(item))
	actionX := card.x + actionLeft + actionSize/2
	hit, ok := m.itemAtLocked(actionX, rowY)
	if !ok || !hit.FeedAction || hit.ID != item.ActionID {
		t.Fatalf("action hit = %+v/%v, want the mark-read action", hit, ok)
	}

	body, ok := m.itemAtLocked(card.x+60, rowY)
	if !ok || body.FeedAction || body.ID != item.ID {
		t.Fatalf("body hit = %+v/%v, want the feed card", body, ok)
	}
}

func TestFeedStaticRowIsAnEmptyState(t *testing.T) {
	m := feedTestMenu(t, []Item{{Feed: true, Static: true, Label: "all caught up",
		Height: theme.GitHubFeedRowHeight}})
	card := m.cardRectLocked()
	top := card.y + m.contentTopLocked()
	canvas := drawSlideTest(m, m.cardWidth, m.height)
	boxX := card.x + theme.MenuBoxInset
	boxY := top + 3
	boxFill := glassOver(theme.MenuBoxFill, theme.MenuBackground)
	if got := redAt(canvas, boxX+4, boxY+4); got == boxFill.R {
		t.Fatal("a static feed row drew the inset card instead of the empty state")
	}
	if _, ok := m.itemAtLocked(card.x+60, top+theme.GitHubFeedRowHeight/2); ok {
		t.Fatal("a static feed row accepted a click")
	}
}

func TestFeedCardRadiusOverrideRenders(t *testing.T) {
	theme.SetBorderRadius(-1)
	t.Cleanup(func() { theme.SetBorderRadius(-1) })

	items := []Item{
		{ID: "github:thread:1", Feed: true, Label: "Add the GitHub card",
			FeedSource: "vyrx-dev/obar", FeedReason: "review requested",
			Trailing: "2m", Height: theme.GitHubFeedRowHeight},
		{ID: "github:activity:1", AvatarRow: true, AvatarInitial: "A", Label: "@alice",
			AvatarGlyph: theme.GitHubFollowGlyph, AvatarAction: "started following you",
			Trailing: "1h", Height: theme.GitHubActivityRowHeight},
	}
	m := feedTestMenu(t, items)
	card := m.cardRectLocked()
	top := card.y + m.contentTopLocked()
	boxX := card.x + theme.MenuBoxInset
	boxY := top + 3
	boxFill := glassOver(theme.MenuBoxFill, theme.MenuBackground)

	sharp := drawSlideTest(m, m.cardWidth, m.height)
	if got := redAt(sharp, boxX+1, boxY+1); got != boxFill.R {
		t.Fatalf("sharp feed corner red = %#x, want the box fill %#x", got, boxFill.R)
	}

	theme.SetBorderRadius(8)
	rounded := drawSlideTest(m, m.cardWidth, m.height)
	if got := redAt(rounded, boxX+1, boxY+1); got == boxFill.R {
		t.Fatalf("rounded feed corner red = %#x, want the card surface", got)
	}
	// The activity card paints below the feed card and must render cleanly too.
	activityY := top + theme.GitHubFeedRowHeight + 3
	if got := redAt(rounded, boxX+1, activityY+1); got == boxFill.R {
		t.Fatalf("rounded activity corner red = %#x, want the card surface", got)
	}
}

// TestFeedActionHoverStaysMonochrome: the mark-read hover uses the brightest
// neutral glyph, never the operational green.
func TestFeedActionHoverStaysMonochrome(t *testing.T) {
	item := Item{
		ID:           "github:thread:1",
		Feed:         true,
		Label:        "Add the GitHub card",
		FeedSource:   "vyrx-dev/obar",
		FeedReason:   "review requested",
		FeedUnread:   true,
		Trailing:     "2m",
		Height:       theme.GitHubFeedRowHeight,
		ActionID:     "github:markthread:1",
		ActionIcon:   '\U0000F00C',
		KeepOpen:     true,
		FeedTypeIcon: theme.GitHubPRGlyph,
	}
	m := feedTestMenu(t, []Item{item})
	icon, err := render.LoadFace(theme.NerdFontPattern, float64(theme.ModuleIconSize))
	if err != nil {
		t.Skipf("icon font unavailable: %v", err)
	}
	m.faces.Icon = icon
	card := m.cardRectLocked()
	top := m.contentTopLocked()
	actionLeft, actionTop, actionSize := feedActionBox(m.cardWidth, itemHeight(item))

	// The glyph brightens only while the card row is hovered too; a real
	// pointer moving onto the button is still inside the row.
	m.hover = 0
	m.actionHover = true
	m.actionHoverID = item.ActionID
	m.publishDrawStateLocked()
	canvas := drawSlideTest(m, m.cardWidth, m.height)

	peak := byte(0)
	for y := card.y + top + actionTop; y < card.y+top+actionTop+actionSize; y++ {
		for x := card.x + actionLeft; x < card.x+actionLeft+actionSize; x++ {
			offset := y*canvas.Stride + x*4
			r, g, b := canvas.Pix[offset+2], canvas.Pix[offset+1], canvas.Pix[offset]
			if g > r+2 || g > b+2 {
				t.Fatalf("hovered mark-read action pixel %v picked up a green cast", [3]byte{r, g, b})
			}
			if r > peak {
				peak = r
			}
		}
	}
	if peak < 200 {
		t.Fatalf("hovered mark-read action peak red = %d, want the bright neutral ink", peak)
	}
}
