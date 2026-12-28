package menu

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func TestConfirmDetailGrowsTheCardByOneRow(t *testing.T) {
	if got, want := confirmCardBaseHeight(true), confirmCardBaseHeight(false)+confirmDetailRow; got != want {
		t.Fatalf("detail confirmation height = %d, want %d", got, want)
	}
	if confirmDetailRow <= 0 {
		t.Fatalf("confirmDetailRow = %d, want a positive row", confirmDetailRow)
	}

	m := slideTestMenu(t, theme.BarBottom, 240, 320)
	m.ShowConfirmDetail("pair this device?", "123456", "confirm", nil, nil)
	m.promptProgress.Store(1000)
	m.publishDrawStateLocked()
	if got, want := m.confirmCardHeight(), confirmCardBaseHeight(true)+m.contentPadsLocked(); got != want {
		t.Fatalf("open detail card height = %d, want %d", got, want)
	}
	if m.confirm.detail != "123456" {
		t.Fatalf("stored detail = %q", m.confirm.detail)
	}
	// The confirmation, detail and single draw paths must all paint.
	drawSlideTest(m, 240, 320)

	m.ShowConfirm("forget this network?", "forget", nil)
	drawSlideTest(m, 240, 320)

	m.ShowNotice("pairing code", "654321")
	drawSlideTest(m, 240, 320)
}

// confirmActionPoint finds a clickable point for one action of the open
// confirmation, using the same geometry the draw and click paths use.
func confirmActionPoint(t *testing.T, m *Menu, want string) (int32, int32) {
	t.Helper()
	top := int32(0)
	if m.placement.Position == theme.BarBottom {
		top = m.height - m.confirmCardHeight()
	}
	actionTop := top + theme.MenuBorderWidth + confirmPadding + confirmQuestionRow + confirmGap
	if m.confirm.detail != "" {
		actionTop += confirmDetailRow
	}
	y := actionTop + 10
	for x := int32(0); x < m.cardWidth; x++ {
		if m.confirmActionAtLocked(x, y) == want {
			return x, y
		}
	}
	t.Fatalf("no %q action in the confirmation", want)
	return 0, 0
}

func TestShowConfirmDetailCancelRunsOnNo(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, 240, 320)
	var confirmed bool
	var cancelCalls int
	m.ShowConfirmDetail("pair this device?", "123456", "confirm",
		func() { confirmed = true },
		func() { cancelCalls++ })

	x, y := confirmActionPoint(t, m, "confirm:cancel")
	m.handleClick(x, y, wl.BtnLeft, 0)
	if cancelCalls != 1 || confirmed {
		t.Fatalf("cancel action called confirmed=%v cancelCalls=%d", confirmed, cancelCalls)
	}

	// The cancel hook is taken once, so a second Escape cannot reject twice.
	m.handleKey(wl.KeyEvent{Key: wl.KeyEscape})
	if cancelCalls != 1 {
		t.Fatalf("the second cancel ran onNo %d times", cancelCalls)
	}
}

func TestShowConfirmDetailConfirmRunsOnYes(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, 240, 320)
	var confirmed, canceled bool
	m.ShowConfirmDetail("pair this device?", "123456", "confirm",
		func() { confirmed = true },
		func() { canceled = true })

	x, y := confirmActionPoint(t, m, "confirm:yes")
	m.handleClick(x, y, wl.BtnLeft, 0)
	if !confirmed || canceled {
		t.Fatalf("confirm action called confirmed=%v canceled=%v", confirmed, canceled)
	}
}

func TestShowNoticeIsSingleAction(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, 240, 320)
	m.ShowNotice("pairing code", "123456")
	if m.confirm == nil || !m.confirm.single || m.confirm.label != "close" {
		t.Fatalf("notice = %+v", m.confirm)
	}
	if m.confirm.detail != "123456" {
		t.Fatalf("notice detail = %q", m.confirm.detail)
	}

	// The whole action row maps to confirm:yes, not only the label.
	top := int32(0)
	if m.placement.Position == theme.BarBottom {
		top = m.height - m.confirmCardHeight()
	}
	actionTop := top + theme.MenuBorderWidth + confirmPadding + confirmQuestionRow + confirmGap + confirmDetailRow
	y := actionTop + 10
	for _, x := range []int32{theme.MenuTextIndent, m.cardWidth / 2, m.cardWidth - theme.MenuTextIndent} {
		if got := m.confirmActionAtLocked(x, y); got != "confirm:yes" {
			t.Fatalf("single action at x=%d = %q, want confirm:yes", x, got)
		}
	}
	if got := m.confirmActionAtLocked(theme.MenuTextIndent, actionTop-1); got != "" {
		t.Fatalf("a click above the single action row = %q", got)
	}

	// Activating it closes the notice without running anything.
	x, _ := confirmActionPoint(t, m, "confirm:yes")
	m.handleClick(x, y, wl.BtnLeft, 0)
	if m.confirm == nil {
		t.Fatal("a single-action notice must stay until its close animation ends")
	}
}

// TestPlainRowSecondActionHitBox pins the trailing forget icon on a normal row:
// the rightmost 28 px report ActionID2, the rest of the row reports its ID.
func TestPlainRowSecondActionHitBox(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, 440, 120)
	m.header = Header{}
	m.items = []Item{{
		ID: "device", Label: "Buds", Height: 34,
		ActionID2: "forget", ActionIcon2: '\uf1f8',
	}}
	m.height = 120
	m.progress.Store(1000)
	m.publishDrawStateLocked()

	y := m.contentTopLocked() + 17
	buttonX := m.cardWidth - theme.MenuTextIndent - 28
	item, ok := m.itemAtLocked(buttonX+14, y)
	if !ok || item.ID != "forget" || !item.KeepOpen {
		t.Fatalf("trailing icon = %+v (ok=%v), want forget with KeepOpen so the confirmation can open", item, ok)
	}
	item, ok = m.itemAtLocked(20, y)
	if !ok || item.ID != "device" {
		t.Fatalf("row body = %+v (ok=%v), want device", item, ok)
	}
	item, ok = m.itemAtLocked(buttonX-10, y)
	if !ok || item.ID != "device" {
		t.Fatalf("just left of the icon = %+v (ok=%v), want device", item, ok)
	}
}

// TestInsetRowSecondActionHitBoxKeepsTheCardOpen pins the same rule on the
// Wi-Fi-style inset block: its second icon keeps the card up for the forget
// confirmation, while the primary power button keeps closing the card.
func TestInsetRowSecondActionHitBoxKeepsTheCardOpen(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, 440, 120)
	m.header = Header{}
	m.items = []Item{{
		ID: "current", Label: "Maple5", Height: 54, Inset: true,
		ActionID: "power", ActionIcon: '\uf011',
		ActionID2: "forget", ActionIcon2: '\uf1f8',
	}}
	m.height = 120
	m.progress.Store(1000)
	m.publishDrawStateLocked()

	y := m.contentTopLocked() + 27
	buttonX := m.cardWidth - theme.MenuTextIndent - 28
	secondX := buttonX - 28 - theme.MenuActionGap
	item, ok := m.itemAtLocked(secondX+14, y)
	if !ok || item.ID != "forget" || !item.KeepOpen {
		t.Fatalf("inset second icon = %+v (ok=%v), want forget with KeepOpen", item, ok)
	}
	item, ok = m.itemAtLocked(buttonX+14, y)
	if !ok || item.ID != "power" || item.KeepOpen {
		t.Fatalf("inset primary button = %+v (ok=%v), want power without KeepOpen", item, ok)
	}
}

func TestShowPinPromptNumericAndUnmasked(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, 240, 320)
	m.ShowPinPrompt("pairing", 6, nil, nil)
	if m.prompt == nil {
		t.Fatal("ShowPinPrompt did not open a prompt")
	}
	if !m.prompt.unmasked || !m.prompt.numeric || m.prompt.maxLength != 6 {
		t.Fatalf("prompt config = %+v", m.prompt)
	}
	if m.prompt.action != "pair" || m.prompt.title != "pairing" {
		t.Fatalf("prompt text = %+v", m.prompt)
	}

	// A zero max length falls back to 16.
	other := slideTestMenu(t, theme.BarBottom, 240, 320)
	other.ShowPinPrompt("pairing", 0, nil, nil)
	if other.prompt.maxLength != 16 {
		t.Fatalf("default max length = %d, want 16", other.prompt.maxLength)
	}
}

func TestShowPinPromptDigitsOnlyAndMaxLength(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, 240, 320)
	var submitted string
	m.ShowPinPrompt("pairing", 6, func(value string) { submitted = value }, nil)

	for _, r := range []rune{'a', '1', 'x', '2', '3', '4', '5', '6', '7', '-'} {
		m.handleKey(wl.KeyEvent{Rune: r})
	}
	if got := string(m.prompt.password); got != "123456" {
		t.Fatalf("typed value = %q, want 123456", got)
	}

	m.handleKey(wl.KeyEvent{Key: wl.KeyEnter})
	if submitted != "123456" {
		t.Fatalf("Enter submitted %q, want 123456", submitted)
	}
	if len(m.prompt.password) != 0 {
		t.Fatal("the submitted value was not cleared from the buffer")
	}

	// Enter with an empty field submits nothing.
	empty := slideTestMenu(t, theme.BarBottom, 240, 320)
	called := false
	empty.ShowPinPrompt("pairing", 6, func(string) { called = true }, nil)
	empty.handleKey(wl.KeyEvent{Key: wl.KeyEnter})
	if called {
		t.Fatal("Enter submitted an empty PIN")
	}

	// Backspace edits the field.
	edited := slideTestMenu(t, theme.BarBottom, 240, 320)
	edited.ShowPinPrompt("pairing", 6, nil, nil)
	for _, r := range []rune{'1', '2'} {
		edited.handleKey(wl.KeyEvent{Rune: r})
	}
	edited.handleKey(wl.KeyEvent{Key: wl.KeyBackspace})
	if got := string(edited.prompt.password); got != "1" {
		t.Fatalf("after backspace = %q, want 1", got)
	}
}

func TestShowPinPromptEscapeCancels(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, 240, 320)
	canceled := false
	m.ShowPinPrompt("pairing", 6, nil, func() { canceled = true })
	m.handleKey(wl.KeyEvent{Key: wl.KeyEscape})
	if !canceled {
		t.Fatal("Escape did not reject the pending pairing")
	}
}

func TestDismissedConfirmCannotAcceptEnter(t *testing.T) {
	for _, dismissal := range []string{"outside", "escape", "close"} {
		t.Run(dismissal, func(t *testing.T) {
			m := closeTestMenu(t)
			t.Cleanup(m.Destroy)
			yes, no := 0, 0
			m.ShowConfirmDetail("pair?", "123456", "pair", func() { yes++ }, func() {
				// Re-enter the menu to verify the callback runs unlocked.
				m.IsOpen()
				no++
			})
			switch dismissal {
			case "outside":
				m.handleClick(-1, -1, wl.BtnLeft, 0)
			case "escape":
				m.handleKey(wl.KeyEvent{Key: wl.KeyEscape})
				if !m.IsOpen() || no != 1 {
					t.Fatal("Escape should cancel just the confirmation")
				}
				m.handleKey(wl.KeyEvent{Key: wl.KeyEnter}) // still collapsing
				m.Close()
			case "close":
				m.Close()
			}
			if m.IsOpen() || m.ConfirmActive() || no != 1 {
				t.Fatalf("dismissal left open=%v active=%v cancellations=%d", m.IsOpen(), m.ConfirmActive(), no)
			}
			m.handleKey(wl.KeyEvent{Key: wl.KeyEnter})
			m.Close()
			reopenTestCard(t, m)
			m.handleKey(wl.KeyEvent{Key: wl.KeyEnter})
			if yes != 0 || no != 1 {
				t.Fatalf("accepted %d times, canceled %d times", yes, no)
			}
		})
	}
}

func TestConfirmConcurrentCloseAndEscape(t *testing.T) {
	m := closeTestMenu(t)
	t.Cleanup(m.Destroy)
	var canceled atomic.Int32
	m.ShowConfirmDetail("pair?", "", "pair", nil, func() {
		m.IsOpen()
		canceled.Add(1)
	})
	var wg sync.WaitGroup
	wg.Go(m.Close)
	wg.Go(m.CancelConfirm)
	wg.Go(func() { m.handleKey(wl.KeyEvent{Key: wl.KeyEscape}) })
	wg.Wait()
	if canceled.Load() != 1 || m.ConfirmActive() {
		t.Fatalf("cancellations=%d active=%v", canceled.Load(), m.ConfirmActive())
	}
}

func TestConfirmAcceptedOnlyOnce(t *testing.T) {
	m := closeTestMenu(t)
	t.Cleanup(m.Destroy)
	yes, no := 0, 0
	m.ShowConfirmDetail("pair?", "", "pair", func() { yes++ }, func() { no++ })
	m.handleKey(wl.KeyEvent{Key: wl.KeyEnter})
	m.handleKey(wl.KeyEvent{Key: wl.KeyEnter})
	m.Close()
	if yes != 1 || no != 0 {
		t.Fatalf("accepted %d times, canceled %d times", yes, no)
	}
}

func TestMaskedPromptSnapshotOmitsPlaintext(t *testing.T) {
	m := closeTestMenu(t)
	t.Cleanup(m.Destroy)
	m.ShowPrompt("wifi", "home", nil)
	for _, r := range "a界" {
		m.handleKey(wl.KeyEvent{Rune: r})
	}
	masked := m.drawState.Load().prompt
	if masked.plain != "" || masked.masked != "••" {
		t.Fatal("masked snapshot must contain only one bullet per rune")
	}
	x, y := m.cardWidth-theme.MenuTextIndent-10, m.height-m.promptCardHeight(false)+50
	m.handleClick(x, y, wl.BtnLeft, 0)
	if m.drawState.Load().prompt.plain != "a界" || masked.plain != "" {
		t.Fatal("reveal must expose text only in the new snapshot")
	}
	m.handleClick(x, y, wl.BtnLeft, 0)
	if m.drawState.Load().prompt.plain != "" {
		t.Fatal("re-masked snapshot retained plaintext")
	}
	m.ShowPinPrompt("pair", 6, nil, nil)
	m.handleKey(wl.KeyEvent{Rune: '7'})
	if m.drawState.Load().prompt.plain != "7" {
		t.Fatal("unmasked PIN snapshot lost its text")
	}
}

func TestReopenRetiresConfirmationAndSupersedesOldCollapse(t *testing.T) {
	m := closeTestMenu(t)
	t.Cleanup(m.Destroy)
	accepted := 0
	m.ShowConfirm("old?", "yes", func() { accepted++ })
	reopenTestCard(t, m)
	m.handleKey(wl.KeyEvent{Key: wl.KeyEnter})
	if accepted != 0 {
		t.Fatal("replacing the open card left its confirmation actionable")
	}

	m.ShowConfirm("cancel?", "yes", nil)
	m.handleKey(wl.KeyEvent{Key: wl.KeyEscape})
	m.animMu.Lock()
	start := m.promptAnim.start
	m.animMu.Unlock()
	m.Close()
	reopenTestCard(t, m)
	m.ShowConfirm("new?", "yes", func() { accepted++ })
	m.finishPromptCollapse(start)
	m.handleKey(wl.KeyEvent{Key: wl.KeyEnter})
	if accepted != 1 {
		t.Fatal("a late collapse dismissed the new confirmation")
	}
}
