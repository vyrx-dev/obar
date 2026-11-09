// Package menu implements the first Obar popup: a small row list next to the bar.
package menu

import (
	"fmt"
	"image/color"
	"sync"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// Menu is one reusable popup. It owns a full-screen click catcher on the top
// layer and a card on the overlay layer. Closing hides both instead of
// destroying them: a destroyed surface under the pointer can still receive a
// queued enter/leave event, which crashes go-wayland's generated dispatcher.
type Menu struct {
	mu sync.Mutex

	client    *wl.Client
	output    *wl.Output
	scale     int32
	placement theme.BarPlacement
	faces     *render.FaceSet
	pointer   *wl.PointerRouter
	keyboard  *wl.KeyboardRouter

	rows     []string
	current  string
	onSelect func(string)

	open      bool
	destroyed bool
	popup     *wl.LayerSurface
	catcher   *wl.LayerSurface
}

func New(
	client *wl.Client,
	output *wl.Output,
	scale int32,
	placement theme.BarPlacement,
	faces *render.FaceSet,
	pointer *wl.PointerRouter,
	keyboard *wl.KeyboardRouter,
	onSelect func(string),
) *Menu {
	return &Menu{
		client:    client,
		output:    output,
		scale:     scale,
		placement: placement,
		faces:     faces,
		pointer:   pointer,
		keyboard:  keyboard,
		onSelect:  onSelect,
	}
}

// Open shows the menu against the bar's inner edge at anchorX (logical pixels).
func (m *Menu) Open(anchorX int32, rows []string, current string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.destroyed {
		return fmt.Errorf("menu: destroyed")
	}
	if m.open {
		m.hideLocked()
	}
	if len(rows) == 0 {
		return fmt.Errorf("menu: no rows")
	}
	m.rows, m.current = rows, current

	x := anchorX
	if x < 8 {
		x = 8
	}
	if info := m.output.Snapshot(); info.Width > 0 {
		screen := info.Width / m.scale
		if maxX := screen - theme.MenuWidth - 8; x > maxX {
			x = maxX
		}
	}

	if m.popup == nil {
		if err := m.createLocked(x); err != nil {
			return err
		}
	} else {
		top, bottom := m.barOffsets()
		if err := m.popup.SetMargin(top, 0, bottom, x); err != nil {
			return err
		}
	}

	m.open = true
	m.catcher.Show()
	m.popup.Show()
	return nil
}

// barOffsets returns the strips the bar occupies from the top and bottom screen
// edges. A popup anchored to the same edge uses the matching margin, so it
// opens against the bar instead of the screen edge; the catcher leaves those
// strips out of its input region so the bar stays clickable.
func (m *Menu) barOffsets() (top, bottom int32) {
	offset := m.placement.Offset()
	if m.placement.Position == theme.BarTop {
		return offset, 0
	}
	return 0, offset
}

func (m *Menu) createLocked(x int32) error {
	info := m.output.Snapshot()
	screenWidth, screenHeight := info.Width/m.scale, info.Height/m.scale
	if screenWidth <= 0 || screenHeight <= 0 {
		return fmt.Errorf("menu: output has no size")
	}
	top, bottom := m.barOffsets()

	catcher, err := wl.NewLayerSurface(m.client, wl.SurfaceOptions{
		Output:        m.output,
		Namespace:     "obar-menu-catcher",
		Anchor:        wl.AnchorTop | wl.AnchorLeft,
		Width:         screenWidth,
		Height:        screenHeight,
		ExclusiveZone: -1,
		Layer:         wl.LayerTop,
		Keyboard:      wl.KeyboardNone,
		Scale:         m.scale,
		SingleBuffer:  true,
		// Leave the bar strip clickable so a second battery click reaches the
		// bar and can close the menu without moving the cursor.
		InputExcludeTop:    top,
		InputExcludeBottom: bottom,
	})
	if err != nil {
		return err
	}
	catcher.Draw = func(pixels []byte, width, height, stride int32, scale int32) {
		(&render.Canvas{Pix: pixels, W: width, H: height, Stride: stride}).Fill(color.RGBA{})
	}

	height := theme.MenuPadding*2 + int32(len(m.rows))*theme.MenuRowHeight
	anchor := uint32(wl.AnchorLeft)
	if m.placement.Position == theme.BarTop {
		anchor |= wl.AnchorTop
	} else {
		anchor |= wl.AnchorBottom
	}
	popup, err := wl.NewLayerSurface(m.client, wl.SurfaceOptions{
		Output:        m.output,
		Namespace:     "obar-menu",
		Anchor:        anchor,
		Width:         theme.MenuWidth,
		Height:        height,
		MarginTop:     top,
		MarginBottom:  bottom,
		MarginLeft:    x,
		ExclusiveZone: -1,
		Layer:         wl.LayerOverlay,
		Keyboard:      wl.KeyboardExclusive,
		Scale:         m.scale,
		SingleBuffer:  true,
	})
	if err != nil {
		catcher.Destroy()
		return err
	}
	popup.Draw = m.draw

	m.catcher, m.popup = catcher, popup
	if m.pointer != nil {
		m.pointer.On(catcher.Surface(), func(_, _ int32, button uint32, _ uint64) {
			if button == wl.BtnLeft {
				m.Close()
			}
		})
		m.pointer.On(popup.Surface(), m.handleClick)
	}
	if m.keyboard != nil {
		m.keyboard.On(popup.Surface(), m.handleKey)
	}
	if err := catcher.Realize(); err != nil {
		return err
	}
	if err := popup.Realize(); err != nil {
		return err
	}
	return nil
}

func (m *Menu) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.hideLocked()
}

// IsOpen reports whether the menu is currently showing. The bar keeps the menu
// pointer after the menu closes itself (outside click, Escape, row selection),
// so the battery toggle has to check the real state.
func (m *Menu) IsOpen() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.open
}

// Destroy closes the menu, removes its surfaces from the input routers and
// destroys them. It is idempotent and only used when an output goes away or is
// reconfigured, not on every close: the reused/hidden lifecycle stays for the
// hot path.
func (m *Menu) Destroy() {
	m.mu.Lock()
	if m.destroyed {
		m.mu.Unlock()
		return
	}
	m.destroyed = true
	m.hideLocked()
	popup, catcher := m.popup, m.catcher
	m.popup, m.catcher = nil, nil
	m.mu.Unlock()

	if popup != nil {
		if m.pointer != nil {
			m.pointer.Forget(popup.Surface())
		}
		if m.keyboard != nil {
			m.keyboard.Forget(popup.Surface())
		}
		popup.Destroy()
	}
	if catcher != nil {
		if m.pointer != nil {
			m.pointer.Forget(catcher.Surface())
		}
		catcher.Destroy()
	}
}

func (m *Menu) hideLocked() {
	if !m.open {
		return
	}
	if m.popup != nil {
		m.popup.Hide()
	}
	if m.catcher != nil {
		m.catcher.Hide()
	}
	m.open = false
}

func (m *Menu) draw(pixels []byte, width, height, stride int32, scale int32) {
	canvas := &render.Canvas{Pix: pixels, W: width, H: height, Stride: stride}
	canvas.Fill(theme.MenuBackground)

	ascent, descent, _ := m.faces.Metrics()
	for i, row := range m.rows {
		top := (theme.MenuPadding + int32(i)*theme.MenuRowHeight) * scale
		if row == m.current {
			canvas.FillRect(0, top, width, theme.MenuRowHeight*scale, theme.MenuCurrentBackground)
		}
		foreground := theme.MenuForeground
		if row == m.current {
			foreground = theme.MenuCurrentForeground
		}
		baseline := top + (theme.MenuRowHeight*scale+int32(ascent)-int32(descent))/2
		canvas.DrawStringBold(m.faces, theme.MenuTextIndent*scale, baseline, row, foreground)
	}
}

func (m *Menu) handleClick(x, y int32, button uint32, _ uint64) {
	if button != wl.BtnLeft {
		return
	}
	m.mu.Lock()
	if !m.open {
		m.mu.Unlock()
		return
	}
	rows := m.rows
	m.mu.Unlock()

	row := (y - theme.MenuPadding) / theme.MenuRowHeight
	if y < theme.MenuPadding || row < 0 || int(row) >= len(rows) {
		return
	}
	name := rows[row]
	m.Close()
	if m.onSelect != nil {
		m.onSelect(name)
	}
}

func (m *Menu) handleKey(key uint32) {
	if key == wl.KeyEscape {
		m.Close()
	}
}
