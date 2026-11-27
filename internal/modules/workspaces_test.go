package modules

import (
	"image/color"
	"testing"

	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

func workspaceFaces(t *testing.T) *render.FaceSet {
	t.Helper()
	primary, err := render.LoadFace(theme.WorkspaceFontPattern, float64(theme.FontSize))
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	bold, err := render.LoadFace(theme.ModuleFontPattern, float64(theme.FontSize))
	if err != nil {
		t.Skipf("semibold font unavailable: %v", err)
	}
	small, err := render.LoadFace(theme.WorkspaceFontPattern, float64(theme.FontSize-1))
	if err != nil {
		t.Skipf("11 px font unavailable: %v", err)
	}
	return &render.FaceSet{Primary: primary, Bold: bold, Small: small}
}

func workspaceCanvas(width int32) *render.Canvas {
	canvas := &render.Canvas{
		Pix:    make([]byte, int(width)*int(theme.BarHeight)*4),
		W:      width,
		H:      theme.BarHeight,
		Stride: width * 4,
	}
	canvas.Fill(theme.BarBackground)
	return canvas
}

func numberedWorkspaces(count int, activeIndex int) []niri.Workspace {
	workspaces := make([]niri.Workspace, count)
	for i := range workspaces {
		workspaces[i] = niri.Workspace{ID: uint64(i + 1), Idx: i + 1, Output: "eDP-1", IsActive: i == activeIndex}
	}
	return workspaces
}

func TestWorkspaceTickGeometry(t *testing.T) {
	faces := workspaceFaces(t)
	workspaces := numberedWorkspaces(5, 2)
	canvas := workspaceCanvas(1920)
	tickX := WorkspaceTickX(2, 1)
	right := DrawWorkspaces(canvas, faces, workspaces, 1, tickX)

	if want := theme.WorkspaceLeftPadding + 5*theme.WorkspaceCellWidth; right != want {
		t.Fatalf("workspace right = %d, want %d (8 px inset + 16 px pitch)", right, want)
	}
	if theme.WorkspaceLeftPadding != 8 || theme.WorkspaceCellWidth != 16 {
		t.Fatalf("inset/pitch = %d/%d, want 8/16", theme.WorkspaceLeftPadding, theme.WorkspaceCellWidth)
	}
	if tickX != 43 {
		t.Fatalf("tick x = %d, want 43 (8 + 2*16 + 3)", tickX)
	}
	left, top, tickRight, bottom, ok := colorBounds(canvas, 0, canvas.W, theme.WorkspaceTickForeground)
	if !ok {
		t.Fatal("no accent tick drawn")
	}
	if left != 43 || tickRight != 53 || top != 23 || bottom != 24 {
		t.Fatalf("tick bounds = x %d..%d y %d..%d, want x 43..53 y 23..24", left, tickRight, top, bottom)
	}
	if theme.WorkspaceTickSideAir != 3 || 43-(theme.WorkspaceLeftPadding+2*theme.WorkspaceCellWidth) != 3 ||
		(theme.WorkspaceLeftPadding+3*theme.WorkspaceCellWidth)-53 != 3 {
		t.Fatal("the tick does not keep 3 px of air on each side of its 16 px slot")
	}

	// No pill, block or fill anywhere on the strip: the rows above and below
	// the numbers never carry ink other than the tick.
	for _, y := range []int32{0, 2, 27} {
		if rowHasColor(canvas, 0, canvas.W, y, theme.WorkspaceActiveBackground) {
			t.Fatalf("row %d drew fill", y)
		}
	}
}

func TestWorkspaceNumberFontsAndColours(t *testing.T) {
	if theme.WorkspaceActiveForeground != (color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}) ||
		theme.WorkspaceInactiveForeground != (color.RGBA{R: 0x50, G: 0x50, B: 0x50, A: 0xff}) ||
		theme.WorkspaceTickForeground != (color.RGBA{R: 0xa0, G: 0xa0, B: 0xa0, A: 0xff}) {
		t.Fatalf("workspace tokens changed: active %v inactive %v tick %v",
			theme.WorkspaceActiveForeground, theme.WorkspaceInactiveForeground, theme.WorkspaceTickForeground)
	}
	faces := workspaceFaces(t)
	workspaces := numberedWorkspaces(3, 1)
	canvas := workspaceCanvas(200)
	tickX := WorkspaceTickX(1, 1)
	DrawWorkspaces(canvas, faces, workspaces, 1, tickX)

	cells := []struct {
		name   string
		from   int32
		to     int32
		face   *render.Face
		colour color.RGBA
		label  string
		active bool
	}{
		{"inactive 1", 8, 24, faces.Small, theme.WorkspaceInactiveForeground, "1", false},
		{"active 2", 24, 40, faces.Bold, theme.WorkspaceActiveForeground, "2", true},
		{"inactive 3", 40, 56, faces.Small, theme.WorkspaceInactiveForeground, "3", false},
	}
	centres := make([]int32, 0, len(cells))
	for _, cell := range cells {
		left, top, right, bottom, ok := workspaceInkBounds(canvas, cell.from, cell.to, 23)
		if !ok {
			t.Fatalf("%s has no ink", cell.name)
		}
		_, _, maxInk := brightest(canvas, cell.from, cell.to, 23)
		if cell.active {
			if maxInk != cell.colour.R {
				t.Fatalf("%s ink max = %d, want %d", cell.name, maxInk, cell.colour.R)
			}
		} else if maxInk > cell.colour.R || maxInk <= theme.BarBackground.R {
			t.Fatalf("%s ink max = %d, want above the background and at most %d", cell.name, maxInk, cell.colour.R)
		}
		minY, maxY, ok := cell.face.InkExtent(cell.label)
		if !ok {
			t.Fatalf("%s: no ink extent for %q", cell.name, cell.label)
		}
		if got, want := bottom-top, int32(maxY-minY); got != want {
			t.Fatalf("%s ink height = %d, want %d for its face", cell.name, got, want)
		}
		inkCentre := (left + right - 1) / 2
		if slotCentre := (cell.from + cell.to - 1) / 2; inkCentre < slotCentre-1 || inkCentre > slotCentre+1 {
			t.Fatalf("%s ink centre = %d, want the slot centre %d", cell.name, inkCentre, slotCentre)
		}
		centres = append(centres, (top+bottom-1)/2)
	}
	minCentre, maxCentre := centres[0], centres[0]
	for _, centre := range centres[1:] {
		if centre < minCentre {
			minCentre = centre
		}
		if centre > maxCentre {
			maxCentre = centre
		}
	}
	if maxCentre-minCentre > 1 {
		t.Fatalf("number optical centres span %d..%d, want one shared line", minCentre, maxCentre)
	}
}

func TestWorkspaceMediaCentreAndWidth(t *testing.T) {
	faces := workspaceFaces(t)
	workspaces := numberedWorkspaces(5, 2)
	canvas := workspaceCanvas(1920)
	right := DrawWorkspaces(canvas, faces, workspaces, 1, WorkspaceTickX(2, 1))
	if want := theme.WorkspaceLeftPadding + 5*theme.WorkspaceCellWidth; right != want {
		t.Fatalf("workspace right = %d, want %d", right, want)
	}
	width := int32(faces.MeasureStringBold("artist • title"))
	mediaLeft, _ := DrawMedia(canvas, faces, 1, right, 1400, "artist • title", false)
	if want := (canvas.W - width) / 2; mediaLeft != want {
		t.Fatalf("media left = %d, want %d (centred on the bar)", mediaLeft, want)
	}
}

func pixelAt(canvas *render.Canvas, x, y int32) color.RGBA {
	offset := int(y)*int(canvas.Stride) + int(x)*4
	return color.RGBA{R: canvas.Pix[offset+2], G: canvas.Pix[offset+1], B: canvas.Pix[offset], A: canvas.Pix[offset+3]}
}

func hasColor(canvas *render.Canvas, from, to int32, col color.RGBA) bool {
	for y := int32(0); y < canvas.H; y++ {
		for x := from; x < to; x++ {
			if pixelAt(canvas, x, y) == col {
				return true
			}
		}
	}
	return false
}

// inkBounds is the ink's pixel bounds inside one cell above maxY, with right
// and bottom as exclusive edges.
func workspaceInkBounds(canvas *render.Canvas, from, to, maxY int32) (left, top, right, bottom int32, ok bool) {
	for y := int32(0); y < maxY; y++ {
		for x := from; x < to; x++ {
			if pixelAt(canvas, x, y) == theme.BarBackground {
				continue
			}
			if !ok {
				left, top, right, bottom, ok = x, y, x+1, y+1, true
				continue
			}
			if x < left {
				left = x
			}
			if y < top {
				top = y
			}
			if x+1 > right {
				right = x + 1
			}
			if y+1 > bottom {
				bottom = y + 1
			}
		}
	}
	return left, top, right, bottom, ok
}

// colorBounds returns col's pixel bounds, with right and bottom as exclusive
// edges.
func colorBounds(canvas *render.Canvas, from, to int32, col color.RGBA) (left, top, right, bottom int32, ok bool) {
	for y := int32(0); y < canvas.H; y++ {
		for x := from; x < to; x++ {
			if pixelAt(canvas, x, y) != col {
				continue
			}
			if !ok {
				left, top, right, bottom, ok = x, y, x+1, y+1, true
				continue
			}
			if x < left {
				left = x
			}
			if y < top {
				top = y
			}
			if x+1 > right {
				right = x + 1
			}
			if y+1 > bottom {
				bottom = y + 1
			}
		}
	}
	return left, top, right, bottom, ok
}

func brightest(canvas *render.Canvas, from, to, maxY int32) (x, y int32, value uint8) {
	for py := int32(0); py < maxY; py++ {
		for px := from; px < to; px++ {
			p := pixelAt(canvas, px, py)
			if p.R > value {
				x, y, value = px, py, p.R
			}
		}
	}
	return x, y, value
}

func rowHasColor(canvas *render.Canvas, from, to, y int32, col color.RGBA) bool {
	for x := from; x < to; x++ {
		if pixelAt(canvas, x, y) == col {
			return true
		}
	}
	return false
}
