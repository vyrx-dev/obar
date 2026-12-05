package menu

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// TestGitHubTabsPreview writes one offscreen mockup of the Notifications and
// Activity tabs. It is gated because it exists only for a manual visual check:
//
//	OBAR_GITHUB_PREVIEW=/tmp/opencode/github-tabs-v2.png \
//	  go test ./internal/menu -run TestGitHubTabsPreview -count=1
func TestGitHubTabsPreview(t *testing.T) {
	path := os.Getenv("OBAR_GITHUB_PREVIEW")
	if path == "" {
		t.Skip("set OBAR_GITHUB_PREVIEW to write the preview")
	}

	tabs := func(active int) Item {
		return Item{
			ID:        "github:tabs",
			Pinned:    true,
			Height:    theme.GitHubTabHeight,
			Tabs:      []Tab{{Label: "Notifications", ID: "n"}, {Label: "Activity", ID: "a"}},
			ActiveTab: active,
		}
	}
	actions := func(active int) Item {
		item := Item{
			ID:         "github:actions",
			Pinned:     true,
			Height:     theme.MenuRowHeight,
			ActionRow:  true,
			ActionID:   "refresh",
			ActionIcon: '\U000F0450',
		}
		if active == 0 {
			item.ActionID2 = "mark"
			item.ActionIcon2 = '\U0000F00C'
		}
		return item
	}
	notifications := []Item{
		tabs(0), actions(0),
		{Feed: true, FeedSource: "vyrx-dev/obar", FeedReason: "review requested", Label: "Add the GitHub tabs",
			FeedUnread: true, Trailing: "2m", Height: theme.GitHubFeedRowHeight, KeepOpen: true},
		{Feed: true, FeedSource: "jackyzha0/quartz", FeedReason: "subscribed", Label: "Quartz 5.4.2",
			FeedUnread: true, Trailing: "1h", Height: theme.GitHubFeedRowHeight, KeepOpen: true},
		{Feed: true, FeedSource: "vyrx-dev/tarang", FeedReason: "ci activity", Label: "CI workflow run failed",
			FeedUnread: true, Trailing: "3h", Height: theme.GitHubFeedRowHeight, KeepOpen: true},
		{Feed: true, FeedSource: "vyrx-dev/obar", FeedReason: "mention", Label: "Rotated output transform",
			FeedUnread: true, Trailing: "1d", Height: theme.GitHubFeedRowHeight, KeepOpen: true},
		{Feed: true, FeedSource: "jackyzha0/quartz", FeedReason: "release", Label: "Quartz 5.4.1",
			FeedRead: true, Trailing: "2d", Height: theme.GitHubFeedRowHeight, KeepOpen: true},
	}
	activity := []Item{
		tabs(1), actions(1),
		{Label: "recent followers", Section: true, Height: theme.MenuSplitLabelHeight},
		{AvatarRow: true, AvatarInitial: "A", AvatarGlyph: theme.GitHubFollowGlyph, Label: "@alice",
			AvatarAction: "started following you", Height: theme.GitHubFeedRowHeight, KeepOpen: true},
		{AvatarRow: true, AvatarInitial: "M", AvatarGlyph: theme.GitHubFollowGlyph, Label: "@mira",
			AvatarAction: "started following you", Height: theme.GitHubFeedRowHeight, KeepOpen: true},
		{AvatarRow: true, AvatarInitial: "R", AvatarGlyph: theme.GitHubFollowGlyph, Label: "@rin",
			AvatarAction: "started following you", Height: theme.GitHubFeedRowHeight, KeepOpen: true},
		{ID: "gap", Spacer: true, Height: theme.MenuPanelGap},
		{Label: "recent stars", Section: true, Height: theme.MenuSplitLabelHeight},
		{AvatarRow: true, AvatarInitial: "D", AvatarGlyph: theme.GitHubStarGlyph, Label: "@dave",
			AvatarAction: "starred vyrx-dev/obar", Trailing: "12m",
			Height: theme.GitHubFeedRowHeight, KeepOpen: true},
		{AvatarRow: true, AvatarInitial: "K", AvatarGlyph: theme.GitHubStarGlyph, Label: "@kim",
			AvatarAction: "starred vyrx-dev/tarang", Trailing: "2h",
			Height: theme.GitHubFeedRowHeight, KeepOpen: true},
		{AvatarRow: true, AvatarInitial: "S", AvatarGlyph: theme.GitHubStarGlyph, Label: "@sam",
			AvatarAction: "starred vyrx-dev/symphony", Trailing: "1d",
			Height: theme.GitHubFeedRowHeight, KeepOpen: true},
		{ID: "gap2", Spacer: true, Height: theme.MenuPanelGap},
		{Label: "160 followers", Height: theme.MenuRowHeight, Static: true, Disabled: true},
	}

	draw := func(items []Item) *render.Canvas {
		m := slideTestMenu(t, theme.BarBottom, theme.GitHubMenuWidth, theme.GitHubMenuMaxHeight)
		m.faces.Title, _ = render.LoadFace(theme.ModuleFontPattern, 13)
		m.faces.TitleRegular, _ = render.LoadFace(theme.WorkspaceFontPattern, 13)
		m.faces.Tiny, _ = render.LoadFace(theme.WorkspaceFontPattern, 10)
		m.faces.Small, _ = render.LoadFace(theme.WorkspaceFontPattern, 11)
		m.faces.Action, _ = render.LoadFace(theme.NerdFontPattern, 14)
		m.faces.EventIcon, _ = render.LoadFace(theme.NerdFontPattern, 12)
		m.SetBarInset(theme.MenuBarSideInset)
		m.SetMaxHeight(theme.GitHubMenuMaxHeight)
		m.SetItems(Header{}, items)
		return drawSlideTest(m, theme.GitHubMenuWidth, m.height)
	}
	left := draw(notifications)
	right := draw(activity)

	const gap = 16
	width := theme.GitHubMenuWidth*2 + gap*2
	height := left.H
	if right.H > height {
		height = right.H
	}
	height += 32
	out := &render.Canvas{Pix: make([]byte, width*height*4), W: width, H: height, Stride: width * 4}
	out.Fill(color.RGBA{R: 0x0a, G: 0x0a, B: 0x0a, A: 0xff})
	copyCanvas(out, left, gap, 16)
	copyCanvas(out, right, theme.GitHubMenuWidth+gap*2, 16)

	img := image.NewNRGBA(image.Rect(0, 0, int(width), int(height)))
	for i := 0; i+3 < len(out.Pix); i += 4 {
		img.Pix[i+0] = out.Pix[i+2]
		img.Pix[i+1] = out.Pix[i+1]
		img.Pix[i+2] = out.Pix[i+0]
		img.Pix[i+3] = out.Pix[i+3]
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("preview dir: %v", err)
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("preview file: %v", err)
	}
	defer file.Close()
	if err := png.Encode(file, img); err != nil {
		t.Fatalf("preview encode: %v", err)
	}
	t.Logf("wrote %s", path)
}

func copyCanvas(dst *render.Canvas, src *render.Canvas, x, y int32) {
	for row := int32(0); row < src.H; row++ {
		if y+row >= dst.H {
			break
		}
		copy(dst.Pix[(y+row)*dst.Stride+x*4:(y+row)*dst.Stride+(x+src.W)*4],
			src.Pix[row*src.Stride:row*src.Stride+src.W*4])
	}
}
