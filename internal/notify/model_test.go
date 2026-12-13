package notify

import (
	"fmt"
	"image"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/theme"
)

// testClock is a manually advanced clock with a timer implementation that never
// fires on its own; the test calls Sweep exactly when it wants the deadline
// pass to run.
type testClock struct {
	now time.Time
}

func (c *testClock) Now() time.Time { return c.now }

type stoppedTimer struct{}

func (stoppedTimer) Stop() bool { return true }

func newTestManager() (*Manager, *testClock) {
	clock := &testClock{now: time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)}
	manager := NewManager()
	manager.now = clock.Now
	manager.afterFunc = func(time.Duration, func()) stoppableTimer { return stoppedTimer{} }
	return manager, clock
}

func testContent(expire int32) Content {
	return Content{AppName: "app", Summary: "summary", Body: []string{"body"}, Urgency: UrgencyNormal, ExpireTimeout: expire}
}

func TestAddAssignsMonotonicIDsAndDisplaysNewestFirst(t *testing.T) {
	manager, clock := newTestManager()
	first := manager.Add(0, testContent(0), clock.Now())
	second := manager.Add(0, testContent(0), clock.Now())
	if first != 1 || second != 2 {
		t.Fatalf("ids = %d, %d", first, second)
	}
	visible := manager.Display()
	if len(visible) != 2 || visible[0].ID != 2 || visible[1].ID != 1 {
		t.Fatalf("display order = %+v", visible)
	}
}

func TestDisplayCapsAtMaxVisible(t *testing.T) {
	manager, clock := newTestManager()
	for index := 0; index < 5; index++ {
		manager.Add(0, testContent(0), clock.Now())
	}
	if visible := manager.Display(); len(visible) != theme.NotifyMaxVisible {
		t.Fatalf("visible = %d", len(visible))
	}
	if manager.Total() != 5 {
		t.Fatalf("total = %d", manager.Total())
	}
}

func TestReplacesIDUpdatesInPlace(t *testing.T) {
	manager, clock := newTestManager()
	first := manager.Add(0, testContent(0), clock.Now())
	clock.now = clock.now.Add(time.Second)
	content := testContent(0)
	content.Summary = "updated"
	second := manager.Add(first, content, clock.Now())
	if second != first {
		t.Fatalf("replacement id = %d, want %d", second, first)
	}
	visible := manager.Display()
	if len(visible) != 1 || visible[0].Summary != "updated" {
		t.Fatalf("display = %+v", visible)
	}
}

func TestReplaceOfClosingIDCreatesNewNotification(t *testing.T) {
	manager, clock := newTestManager()
	first := manager.Add(0, testContent(0), clock.Now())
	if !manager.Dismiss(first, ReasonDismissed) {
		t.Fatal("dismiss failed")
	}
	second := manager.Add(first, testContent(0), clock.Now())
	if second == first {
		t.Fatal("replacement reused a closing id")
	}
	if manager.Total() != 2 {
		t.Fatalf("total = %d", manager.Total())
	}
}

func TestTimeoutRules(t *testing.T) {
	tests := []struct {
		name    string
		content Content
		advance time.Duration
		closes  bool
	}{
		{name: "normal default just before", content: testContent(-1), advance: theme.NotifyDefaultTimeout - time.Millisecond},
		{name: "normal default", content: testContent(-1), advance: theme.NotifyDefaultTimeout, closes: true},
		{name: "low default just before", content: Content{Summary: "x", Urgency: UrgencyLow, ExpireTimeout: -1}, advance: theme.NotifyLowTimeout - time.Millisecond},
		{name: "low default", content: Content{Summary: "x", Urgency: UrgencyLow, ExpireTimeout: -1}, advance: theme.NotifyLowTimeout, closes: true},
		{name: "critical sticky", content: Content{Summary: "x", ExpireTimeout: -1, Urgency: UrgencyCritical}, advance: 24 * time.Hour},
		{name: "zero never", content: testContent(0), advance: 24 * time.Hour},
		{name: "positive honoured", content: testContent(2500), advance: 2499 * time.Millisecond},
		{name: "positive honoured at deadline", content: testContent(2500), advance: 2500 * time.Millisecond, closes: true},
		{name: "positive clamped low just before", content: testContent(1), advance: theme.NotifyMinTimeout - time.Millisecond},
		{name: "positive clamped low", content: testContent(1), advance: theme.NotifyMinTimeout, closes: true},
		{name: "positive clamped high just before", content: testContent(60000), advance: theme.NotifyMaxTimeout - time.Millisecond},
		{name: "positive clamped high", content: testContent(60000), advance: theme.NotifyMaxTimeout, closes: true},
		{name: "critical explicit timeout", content: Content{Summary: "x", ExpireTimeout: 5000, Urgency: UrgencyCritical}, advance: 5 * time.Second, closes: true},
		{name: "resident normal default just before", content: Content{Summary: "x", ExpireTimeout: -1, Resident: true, Urgency: UrgencyNormal}, advance: theme.NotifyDefaultTimeout - time.Millisecond},
		{name: "resident normal default", content: Content{Summary: "x", ExpireTimeout: -1, Resident: true, Urgency: UrgencyNormal}, advance: theme.NotifyDefaultTimeout, closes: true},
		{name: "resident low default", content: Content{Summary: "x", ExpireTimeout: -1, Resident: true, Urgency: UrgencyLow}, advance: theme.NotifyLowTimeout, closes: true},
		{name: "resident pairing zero sticky", content: Content{Summary: "x", ExpireTimeout: 0, Resident: true}, advance: 24 * time.Hour},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			manager, clock := newTestManager()
			id := manager.Add(0, test.content, clock.Now())
			clock.now = clock.now.Add(test.advance)
			manager.Sweep(clock.Now())
			toast := manager.byID[id]
			if toast == nil {
				t.Fatal("toast pruned early")
			}
			if toast.Closing != test.closes {
				t.Fatalf("closing = %v, want %v", toast.Closing, test.closes)
			}
		})
	}
}

func TestExpirySignalsOnceAndPrunesAfterAnimation(t *testing.T) {
	manager, clock := newTestManager()
	id := manager.Add(0, testContent(-1), clock.Now())
	clock.now = clock.now.Add(theme.NotifyDefaultTimeout)
	manager.Sweep(clock.Now())
	signals := manager.TakeSignals()
	if len(signals) != 1 || signals[0].ID != id || signals[0].Reason != ReasonExpired {
		t.Fatalf("signals = %+v", signals)
	}
	clock.now = clock.now.Add(theme.NotifyCloseDuration - time.Millisecond)
	manager.Sweep(clock.Now())
	if manager.byID[id] == nil {
		t.Fatal("toast pruned before its close animation finished")
	}
	if signals := manager.TakeSignals(); len(signals) != 0 {
		t.Fatalf("second expiry signal = %+v", signals)
	}
	clock.now = clock.now.Add(time.Millisecond)
	manager.Sweep(clock.Now())
	if manager.byID[id] != nil {
		t.Fatal("toast survived its close animation")
	}
}

func TestDismissIgnoresClosingID(t *testing.T) {
	manager, clock := newTestManager()
	id := manager.Add(0, testContent(0), clock.Now())
	if !manager.Dismiss(id, ReasonDismissed) {
		t.Fatal("first dismiss failed")
	}
	if manager.Dismiss(id, ReasonDismissed) {
		t.Fatal("second dismiss changed a closing toast")
	}
	signals := manager.TakeSignals()
	if len(signals) != 1 || signals[0].Reason != ReasonDismissed {
		t.Fatalf("signals = %+v", signals)
	}
}

func TestActionInvokedBeforeClosed(t *testing.T) {
	manager, clock := newTestManager()
	content := testContent(0)
	content.Actions = []Action{{Key: "default", Label: "Open"}, {Key: "reply", Label: "Reply"}}
	id := manager.Add(0, content, clock.Now())
	if !manager.Activate(id, "reply") {
		t.Fatal("activate failed")
	}
	signals := manager.TakeSignals()
	if len(signals) != 2 {
		t.Fatalf("signals = %+v", signals)
	}
	if !signals[0].HasAction || signals[0].Action != "reply" || signals[1].Reason != ReasonDismissed {
		t.Fatalf("signal order = %+v", signals)
	}
	if manager.Activate(id, "reply") {
		t.Fatal("activated a closing toast twice")
	}
}

func TestHoverPausesAndResumesExpiry(t *testing.T) {
	manager, clock := newTestManager()
	id := manager.Add(0, testContent(1000), clock.Now())
	start := clock.Now()

	clock.now = start.Add(400 * time.Millisecond)
	if !manager.SetHovered(id) {
		t.Fatal("hover did not change state")
	}
	clock.now = start.Add(10 * time.Second)
	manager.Sweep(clock.Now())
	if toast := manager.byID[id]; toast == nil || toast.Closing {
		t.Fatal("hovered toast expired while paused")
	}

	manager.SetHovered(0)
	clock.now = start.Add(10 * time.Second)
	manager.Sweep(clock.Now())
	if toast := manager.byID[id]; toast == nil || toast.Closing {
		t.Fatal("toast expired before its resumed deadline")
	}
	clock.now = start.Add(10*time.Second + 600*time.Millisecond)
	manager.Sweep(clock.Now())
	if toast := manager.byID[id]; toast == nil || !toast.Closing {
		t.Fatal("resumed deadline did not expire")
	}
}

func TestHoverDoesNotGiveNeverExpiringToastADeadline(t *testing.T) {
	manager, clock := newTestManager()
	id := manager.Add(0, testContent(0), clock.Now())
	manager.SetHovered(id)
	manager.SetHovered(0)
	clock.now = clock.now.Add(24 * time.Hour)
	manager.Sweep(clock.Now())
	if toast := manager.byID[id]; toast == nil || toast.Closing {
		t.Fatal("a zero-timeout toast expired after hover")
	}
}

func TestQueueLimitDropsOldest(t *testing.T) {
	manager, clock := newTestManager()
	for index := 0; index < theme.NotifyMaxTotal+3; index++ {
		manager.Add(0, testContent(0), clock.Now())
	}
	if manager.Total() != theme.NotifyMaxTotal {
		t.Fatalf("total = %d", manager.Total())
	}
	signals := manager.TakeSignals()
	if len(signals) != 3 {
		t.Fatalf("drop signals = %+v", signals)
	}
	for _, signal := range signals {
		if signal.Reason != ReasonUndefined {
			t.Fatalf("drop reason = %d", signal.Reason)
		}
	}
	if _, found := manager.byID[1]; found {
		t.Fatal("oldest toast survived the queue limit")
	}
}

func TestPendingSignalsStayBounded(t *testing.T) {
	manager, clock := newTestManager()
	manager.SetDND(true)
	// Each DND-suppressed notification queues one close signal.
	for index := 0; index < maxPendingSignals+50; index++ {
		manager.Add(0, testContent(0), clock.Now())
	}
	signals := manager.TakeSignals()
	if len(signals) != maxPendingSignals {
		t.Fatalf("pending signals = %d, want %d", len(signals), maxPendingSignals)
	}
	// The oldest signals were dropped; the newest survive.
	if signals[0].ID == 1 {
		t.Fatal("oldest signal was not dropped")
	}
	if last := signals[len(signals)-1].ID; last != uint32(maxPendingSignals+50) {
		t.Fatalf("newest signal id = %d, want %d", last, maxPendingSignals+50)
	}
}

func TestCloseNotificationReason(t *testing.T) {
	manager, clock := newTestManager()
	id := manager.Add(0, testContent(0), clock.Now())
	manager.Dismiss(id, ReasonClosed)
	signals := manager.TakeSignals()
	if len(signals) != 1 || signals[0].Reason != ReasonClosed {
		t.Fatalf("signals = %+v", signals)
	}
}

func TestCloseStopsTimerAndIgnoresLateSweep(t *testing.T) {
	manager, clock := newTestManager()
	manager.Add(0, testContent(-1), clock.Now())
	manager.Close()
	if manager.Total() != 1 {
		t.Fatal("close removed toasts")
	}
	clock.now = clock.now.Add(time.Hour)
	if manager.Sweep(clock.Now()) {
		t.Fatal("closed manager swept")
	}
}

func TestUnknownReplacesIDCreatesNewID(t *testing.T) {
	manager, clock := newTestManager()
	id := manager.Add(999, testContent(0), clock.Now())
	if id == 999 || id == 0 {
		t.Fatalf("unknown replace id = %d", id)
	}
	if manager.Total() != 1 {
		t.Fatalf("total = %d", manager.Total())
	}
}

func TestCloseNotificationRacingExpiryEmitsOnce(t *testing.T) {
	manager, clock := newTestManager()
	id := manager.Add(0, testContent(-1), clock.Now())
	clock.now = clock.now.Add(theme.NotifyDefaultTimeout)
	manager.Sweep(clock.Now())
	if manager.Dismiss(id, ReasonClosed) {
		t.Fatal("CloseNotification changed an already expiring toast")
	}
	signals := manager.TakeSignals()
	if len(signals) != 1 || signals[0].Reason != ReasonExpired {
		t.Fatalf("signals = %+v", signals)
	}
}

func TestDismissAllKeepsHistoryNewestFirst(t *testing.T) {
	manager, clock := newTestManager()
	for index := 1; index <= 4; index++ {
		content := testContent(0)
		content.Summary = fmt.Sprintf("toast %d", index)
		manager.Add(0, content, clock.Now())
	}
	if got := manager.DismissAll(); got != 4 {
		t.Fatalf("dismissed = %d", got)
	}
	signals := manager.TakeSignals()
	if len(signals) != 4 {
		t.Fatalf("signals = %+v", signals)
	}
	for _, signal := range signals {
		if signal.Reason != ReasonDismissed {
			t.Fatalf("reason = %d", signal.Reason)
		}
	}
	if manager.History() != 4 {
		t.Fatalf("history = %d", manager.History())
	}
	clock.now = clock.now.Add(theme.NotifyCloseDuration)
	manager.Sweep(clock.Now())
	if manager.Total() != 0 {
		t.Fatalf("toasts left = %d", manager.Total())
	}
	id, ok := manager.Restore()
	if !ok || id == 0 {
		t.Fatal("restore failed")
	}
	visible := manager.Display()
	if len(visible) != 1 || visible[0].Summary != "toast 4" {
		t.Fatalf("restored = %+v", visible)
	}
}

func TestRestoreEmptyAndHistoryOrder(t *testing.T) {
	manager, clock := newTestManager()
	if _, ok := manager.Restore(); ok {
		t.Fatal("restored from empty history")
	}
	first := testContent(0)
	first.Summary = "first"
	manager.Add(0, first, clock.Now())
	second := testContent(0)
	second.Summary = "second"
	manager.Add(0, second, clock.Now())
	manager.DismissAll()
	if _, ok := manager.Restore(); !ok {
		t.Fatal("restore failed")
	}
	if summary := manager.Display()[0].Summary; summary != "second" {
		t.Fatalf("restored %q, want second", summary)
	}
}

func TestHistoryDedupesConsecutiveDuplicates(t *testing.T) {
	manager, clock := newTestManager()
	manager.Add(0, testContent(0), clock.Now())
	manager.Add(0, testContent(0), clock.Now())
	manager.DismissAll()
	if manager.History() != 1 {
		t.Fatalf("history = %d", manager.History())
	}
}

func TestHistoryLimitIsBounded(t *testing.T) {
	manager, clock := newTestManager()
	for round := 0; round < 2; round++ {
		for index := 1; index <= theme.NotifyMaxTotal; index++ {
			content := testContent(0)
			content.Summary = fmt.Sprintf("toast %d-%d", round, index)
			manager.Add(0, content, clock.Now())
		}
		manager.DismissAll()
		clock.now = clock.now.Add(theme.NotifyCloseDuration)
		manager.Sweep(clock.Now())
	}
	if got := manager.History(); got != theme.NotifyHistoryLimit {
		t.Fatalf("history = %d, want %d", got, theme.NotifyHistoryLimit)
	}
	if _, ok := manager.Restore(); !ok {
		t.Fatal("restore failed")
	}
	if summary := manager.Display()[0].Summary; summary != fmt.Sprintf("toast 1-%d", theme.NotifyMaxTotal) {
		t.Fatalf("restored %q", summary)
	}
}

func TestDNDSuppressesAndKeepsHistory(t *testing.T) {
	manager, clock := newTestManager()
	manager.SetDND(true)
	id := manager.Add(0, testContent(0), clock.Now())
	if id == 0 {
		t.Fatal("suppressed notification got no id")
	}
	if manager.Total() != 0 || len(manager.Display()) != 0 {
		t.Fatal("DND drew a new toast")
	}
	if manager.History() != 1 {
		t.Fatalf("history = %d", manager.History())
	}
	signals := manager.TakeSignals()
	if len(signals) != 1 || signals[0].Reason != ReasonUndefined {
		t.Fatalf("signals = %+v", signals)
	}
	manager.SetDND(false)
	if id, ok := manager.Restore(); !ok || id == 0 {
		t.Fatal("restore after DND failed")
	}
}

func TestBypassDNDShowsPersistentCriticalToast(t *testing.T) {
	manager, clock := newTestManager()
	manager.SetDND(true)

	bypass := Content{
		AppName:       "OBAR",
		Summary:       "Timer finished",
		Body:          []string{"10m timer finished"},
		Urgency:       UrgencyCritical,
		ExpireTimeout: 0,
		BypassDND:     true,
	}
	id := manager.Add(0, bypass, clock.Now())
	visible := manager.Display()
	if len(visible) != 1 || visible[0].ID != id {
		t.Fatalf("bypassed toast display = %+v, want the timer toast", visible)
	}
	if !visible[0].ExpiresAt.IsZero() {
		t.Fatalf("bypassed toast expires at %v, want no deadline", visible[0].ExpiresAt)
	}
	if visible[0].Urgency != UrgencyCritical {
		t.Fatalf("bypassed urgency = %v", visible[0].Urgency)
	}

	// An ordinary critical notification keeps the exact previous DND behaviour
	// and stays suppressed, even with an explicit zero timeout.
	manager.Add(0, Content{
		AppName:       "app",
		Summary:       "critical",
		Body:          []string{"body"},
		Urgency:       UrgencyCritical,
		ExpireTimeout: 0,
	}, clock.Now())
	if got := len(manager.Display()); got != 1 {
		t.Fatalf("display after suppressed critical = %d, want 1", got)
	}
}

func TestDNDReplaceSuppressesVisibleToast(t *testing.T) {
	manager, clock := newTestManager()
	id := manager.Add(0, testContent(0), clock.Now())
	manager.SetDND(true)
	replacement := testContent(0)
	replacement.Summary = "updated"
	if got := manager.Add(id, replacement, clock.Now()); got == id {
		t.Fatal("a DND replacement reused the visible toast id")
	}
	if old := manager.byID[id]; old == nil || !old.Closing {
		t.Fatalf("old toast = %+v, want it closing", old)
	}
	if old := manager.byID[id]; old.Summary == "updated" {
		t.Fatal("visible toast was refreshed under DND")
	}
	if entries := manager.HistoryEntries(); len(entries) != 1 || entries[0].Content.Summary != "updated" {
		t.Fatalf("history = %+v, want the suppressed replacement", entries)
	}
}

func TestRestoreBypassesDND(t *testing.T) {
	manager, clock := newTestManager()
	manager.Add(0, testContent(0), clock.Now())
	manager.DismissAll()
	clock.now = clock.now.Add(theme.NotifyCloseDuration)
	manager.Sweep(clock.Now())
	manager.SetDND(true)
	if _, ok := manager.Restore(); !ok {
		t.Fatal("explicit restore was suppressed by DND")
	}
	visible := manager.Display()
	if len(visible) != 1 || visible[0].Closing {
		t.Fatal("restored toast not shown under DND")
	}
}

func TestTransientNotInHistory(t *testing.T) {
	manager, clock := newTestManager()
	content := testContent(0)
	content.Transient = true
	id := manager.Add(0, content, clock.Now())
	manager.Dismiss(id, ReasonDismissed)
	if manager.History() != 0 {
		t.Fatalf("transient entered history")
	}
}

func TestExpiryEntersHistory(t *testing.T) {
	manager, clock := newTestManager()
	manager.Add(0, testContent(-1), clock.Now())
	clock.now = clock.now.Add(theme.NotifyDefaultTimeout)
	manager.Sweep(clock.Now())
	if manager.History() != 1 {
		t.Fatalf("history = %d", manager.History())
	}
}

func TestSetImageMatchesGenerationAndReflows(t *testing.T) {
	manager, clock := newTestManager()
	content := testContent(0)
	content.HasImage = true
	id, created, shown := manager.AddWithStamp(0, content, clock.Now())
	if !shown {
		t.Fatal("toast not shown")
	}
	if manager.SetImage(id, created.Add(time.Second), nil) {
		t.Fatal("image attached to the wrong generation")
	}
	image := &image.NRGBA{}
	if !manager.SetImage(id, created, image) {
		t.Fatal("image did not attach")
	}
	visible := manager.Display()[0]
	if visible.Image == nil {
		t.Fatalf("toast image = %+v", visible)
	}
	if !manager.SetImage(id, created, nil) {
		t.Fatal("failed decode did not clear the column")
	}
	if manager.Display()[0].HasImage {
		t.Fatal("failed decode kept the image column")
	}
}

func TestNameLostClearsToastsHistoryAndSignals(t *testing.T) {
	manager, clock := newTestManager()
	manager.SetDND(true)
	manager.SetDND(false)
	manager.Add(0, testContent(0), clock.Now())
	manager.DismissAll()
	if manager.History() == 0 || len(manager.TakeSignals()) == 0 {
		t.Fatal("setup did not queue history and signals")
	}
	manager.NameLost()
	if manager.Total() != 0 || manager.History() != 0 || len(manager.TakeSignals()) != 0 {
		t.Fatal("name loss kept model state")
	}
}

func TestCriticalReplaceStaysSticky(t *testing.T) {
	manager, clock := newTestManager()
	content := Content{Summary: "critical", Urgency: UrgencyCritical, ExpireTimeout: -1}
	id := manager.Add(0, content, clock.Now())
	clock.now = clock.now.Add(4 * time.Second)
	replacement := content
	replacement.Summary = "updated critical"
	if got := manager.Add(id, replacement, clock.Now()); got != id {
		t.Fatalf("replace id = %d", got)
	}
	clock.now = clock.now.Add(24 * time.Hour)
	manager.Sweep(clock.Now())
	if toast := manager.byID[id]; toast == nil || toast.Closing {
		t.Fatal("replace restarted a sticky critical deadline")
	}
}

func TestNormalReplaceRefreshesDeadline(t *testing.T) {
	manager, clock := newTestManager()
	id := manager.Add(0, testContent(-1), clock.Now())
	clock.now = clock.now.Add(4900 * time.Millisecond)
	manager.Add(id, testContent(-1), clock.Now())
	clock.now = clock.now.Add(theme.NotifyDefaultTimeout - time.Millisecond)
	manager.Sweep(clock.Now())
	if toast := manager.byID[id]; toast == nil || toast.Closing {
		t.Fatal("replacement did not refresh the normal deadline")
	}
	clock.now = clock.now.Add(time.Millisecond)
	manager.Sweep(clock.Now())
	if toast := manager.byID[id]; toast == nil || !toast.Closing {
		t.Fatal("replacement deadline did not expire")
	}
}

func TestRestoreRetimesByUrgency(t *testing.T) {
	tests := []struct {
		name    string
		content Content
		advance time.Duration
		closes  bool
	}{
		{name: "normal fresh five seconds", content: testContent(0), advance: theme.NotifyDefaultTimeout, closes: true},
		{name: "low fresh three seconds", content: Content{Summary: "low", Urgency: UrgencyLow, ExpireTimeout: 0}, advance: theme.NotifyLowTimeout, closes: true},
		{name: "critical stays sticky", content: Content{Summary: "crit", Urgency: UrgencyCritical, ExpireTimeout: 0}, advance: 24 * time.Hour},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			manager, clock := newTestManager()
			id := manager.Add(0, test.content, clock.Now())
			manager.Dismiss(id, ReasonDismissed)
			clock.now = clock.now.Add(theme.NotifyCloseDuration)
			manager.Sweep(clock.Now())
			restored, ok := manager.Restore()
			if !ok || restored == 0 {
				t.Fatal("restore failed")
			}
			clock.now = clock.now.Add(test.advance)
			manager.Sweep(clock.Now())
			if toast := manager.byID[restored]; toast == nil || toast.Closing != test.closes {
				t.Fatalf("restored closing = %v, want %v", toast != nil && toast.Closing, test.closes)
			}
		})
	}
}

func TestDNDSuppressedToastDoesNotExpireInHistory(t *testing.T) {
	manager, clock := newTestManager()
	manager.SetDND(true)
	manager.Add(0, testContent(-1), clock.Now())
	clock.now = clock.now.Add(24 * time.Hour)
	manager.Sweep(clock.Now())
	if manager.Total() != 0 || manager.History() != 1 {
		t.Fatalf("suppressed state total=%d history=%d", manager.Total(), manager.History())
	}
	manager.SetDND(false)
	restored, ok := manager.Restore()
	if !ok {
		t.Fatal("restore failed")
	}
	clock.now = clock.now.Add(theme.NotifyDefaultTimeout)
	manager.Sweep(clock.Now())
	if toast := manager.byID[restored]; toast == nil || !toast.Closing {
		t.Fatal("restored DND entry did not get a fresh timeout")
	}
}

func TestHoverPausesUrgencyDefault(t *testing.T) {
	manager, clock := newTestManager()
	content := Content{Summary: "low", Urgency: UrgencyLow, ExpireTimeout: -1}
	id := manager.Add(0, content, clock.Now())
	clock.now = clock.now.Add(theme.NotifyLowTimeout - 100*time.Millisecond)
	manager.SetHovered(id)
	clock.now = clock.now.Add(10 * time.Second)
	manager.Sweep(clock.Now())
	if toast := manager.byID[id]; toast == nil || toast.Closing {
		t.Fatal("hovered low toast expired")
	}
	manager.SetHovered(0)
	clock.now = clock.now.Add(100 * time.Millisecond)
	manager.Sweep(clock.Now())
	if toast := manager.byID[id]; toast == nil || !toast.Closing {
		t.Fatal("resumed low deadline did not expire")
	}
}

func TestResidentActionKeepsToastOpen(t *testing.T) {
	manager, clock := newTestManager()
	content := Content{Summary: "pair", ExpireTimeout: -1, Resident: true,
		Actions: []Action{{Key: "accept", Label: "Accept"}, {Key: "reject", Label: "Reject"}}}
	id := manager.Add(0, content, clock.Now())
	if !manager.Activate(id, "accept") {
		t.Fatal("resident action failed")
	}
	if toast := manager.byID[id]; toast == nil || toast.Closing {
		t.Fatal("resident action closed the toast")
	}
	signals := manager.TakeSignals()
	if len(signals) != 1 || !signals[0].HasAction || signals[0].Reason != 0 {
		t.Fatalf("resident action signals = %+v", signals)
	}
	clock.now = clock.now.Add(24 * time.Hour)
	manager.Sweep(clock.Now())
	if toast := manager.byID[id]; toast == nil || toast.Closing {
		t.Fatal("resident toast did not stay open after its action")
	}
}

func TestDNDTransientStaysOutOfHistory(t *testing.T) {
	manager, clock := newTestManager()
	manager.SetDND(true)
	content := testContent(-1)
	content.Transient = true
	manager.Add(0, content, clock.Now())
	if manager.Total() != 0 || manager.History() != 0 {
		t.Fatalf("transient DND state total=%d history=%d", manager.Total(), manager.History())
	}
}

func TestHistoryEntriesKeepOrderAndIDs(t *testing.T) {
	manager, clock := newTestManager()
	for index := 1; index <= 3; index++ {
		content := testContent(0)
		content.Summary = fmt.Sprintf("toast %d", index)
		id := manager.Add(0, content, clock.Now())
		manager.Dismiss(id, ReasonDismissed)
	}
	entries := manager.HistoryEntries()
	if len(entries) != 3 || entries[0].Summary != "toast 3" || entries[2].Summary != "toast 1" {
		t.Fatalf("history order = %+v", entries)
	}
	if entries[0].ID == 0 || entries[0].ID == entries[1].ID {
		t.Fatalf("history ids = %+v", entries)
	}
	id := entries[2].ID
	restored, ok := manager.RestoreID(id)
	if !ok || restored == 0 {
		t.Fatal("restore by id failed")
	}
	if manager.History() != 2 {
		t.Fatalf("history after restore = %d", manager.History())
	}
	if _, ok := manager.RestoreID(id); ok {
		t.Fatal("restored id could be restored twice")
	}
}

func TestSweepHistoryKeepsNewestFirst(t *testing.T) {
	manager, clock := newTestManager()
	first := testContent(-1)
	first.Summary = "first"
	second := testContent(-1)
	second.Summary = "second"
	manager.Add(0, first, clock.Now())
	manager.Add(0, second, clock.Now())
	clock.now = clock.now.Add(theme.NotifyDefaultTimeout)
	manager.Sweep(clock.Now())
	entries := manager.HistoryEntries()
	if len(entries) != 2 || entries[0].Summary != "second" || entries[1].Summary != "first" {
		t.Fatalf("history order = %+v", entries)
	}
}

func TestDeleteHistoryRemovesOnlyThatEntry(t *testing.T) {
	manager, clock := newTestManager()
	for index := 1; index <= 2; index++ {
		content := testContent(0)
		content.Summary = fmt.Sprintf("toast %d", index)
		id := manager.Add(0, content, clock.Now())
		manager.Dismiss(id, ReasonDismissed)
	}
	entries := manager.HistoryEntries()
	if !manager.DeleteHistory(entries[1].ID) {
		t.Fatal("delete failed")
	}
	if manager.History() != 1 {
		t.Fatalf("history = %d", manager.History())
	}
	if remaining := manager.HistoryEntries(); remaining[0].Summary != "toast 2" {
		t.Fatalf("remaining = %+v", remaining)
	}
	if manager.DeleteHistory(entries[1].ID) {
		t.Fatal("deleted entry removed twice")
	}
	if !manager.DeleteHistory(entries[0].ID) || manager.History() != 0 {
		t.Fatal("history did not empty")
	}
}

func TestHiddenCountExcludesClosingToasts(t *testing.T) {
	manager, clock := newTestManager()
	for index := 0; index < theme.NotifyMaxVisible+2; index++ {
		manager.Add(0, testContent(0), clock.Now())
	}
	if got := manager.HiddenCount(); got != 2 {
		t.Fatalf("hidden = %d, want 2", got)
	}
	// The oldest toast sits past the visible window; closing it must drop it
	// from the count so the pill does not promise a toast that is leaving.
	if !manager.DismissActiveWithoutHistory(1) {
		t.Fatal("dismiss oldest failed")
	}
	if got := manager.HiddenCount(); got != 1 {
		t.Fatalf("hidden after dismiss = %d, want 1", got)
	}
	manager.DismissActiveWithoutHistory(2)
	if got := manager.HiddenCount(); got != 0 {
		t.Fatalf("hidden after both dismissed = %d, want 0", got)
	}
}

func TestCenterEntriesOrderAndSliceIsolation(t *testing.T) {
	manager, clock := newTestManager()
	one := testContent(0)
	one.Summary = "one"
	one.Body = []string{"body one"}
	one.Actions = []Action{{Key: "open", Label: "Open"}}
	oneID := manager.Add(0, one, clock.Now())
	clock.now = clock.now.Add(time.Second)
	two := testContent(0)
	two.Summary = "two"
	manager.Add(0, two, clock.Now())
	manager.Dismiss(oneID, ReasonDismissed)
	clock.now = clock.now.Add(time.Second)
	three := testContent(0)
	three.Summary = "three"
	manager.Add(0, three, clock.Now())

	entries := manager.CenterEntries()
	if len(entries) != 3 {
		t.Fatalf("entries = %+v", entries)
	}
	if entries[0].Summary != "three" || !entries[0].Active || entries[0].ToastID == 0 {
		t.Fatalf("newest active = %+v", entries[0])
	}
	if entries[1].Summary != "two" || !entries[1].Active {
		t.Fatalf("second active = %+v", entries[1])
	}
	if entries[2].Summary != "one" || entries[2].Active || entries[2].HistoryID == 0 {
		t.Fatalf("history entry = %+v", entries[2])
	}
	if !entries[0].Time.After(entries[1].Time) {
		t.Fatal("active entries are not newest-first")
	}

	// Callers may hold their copy while the model mutates underneath.
	entries[2].Body[0] = "mutated"
	entries[2].Actions[0].Label = "mutated"
	fresh := manager.CenterEntries()
	if fresh[2].Body[0] != "body one" || fresh[2].Actions[0].Label != "Open" {
		t.Fatalf("history copy leaked into the model: %+v", fresh[2])
	}

	// Retained history stays newest-first behind the active toasts.
	four := testContent(0)
	four.Summary = "four"
	fourID := manager.Add(0, four, clock.Now())
	manager.Dismiss(fourID, ReasonDismissed)
	ordered := manager.CenterEntries()
	if len(ordered) != 4 || ordered[2].Summary != "four" || ordered[3].Summary != "one" {
		t.Fatalf("history order = %+v", ordered)
	}
	if ordered[2].Active || ordered[3].Active {
		t.Fatal("history entries reported as active")
	}
}

func TestDismissActiveWithoutHistoryClosesButRetainsNothing(t *testing.T) {
	manager, clock := newTestManager()
	id := manager.Add(0, testContent(0), clock.Now())
	if !manager.DismissActiveWithoutHistory(id) {
		t.Fatal("dismiss failed")
	}
	if toast := manager.byID[id]; toast == nil || !toast.Closing {
		t.Fatalf("toast = %+v, want it closing", toast)
	}
	if manager.History() != 0 {
		t.Fatalf("history = %d, want none", manager.History())
	}
	signals := manager.TakeSignals()
	if len(signals) != 1 || signals[0].ID != id || signals[0].Reason != ReasonDismissed {
		t.Fatalf("signals = %+v", signals)
	}
	if manager.DismissActiveWithoutHistory(id) {
		t.Fatal("dismissed an already closing toast twice")
	}
}

func TestClearAllDropsActiveToastsAndHistory(t *testing.T) {
	manager, clock := newTestManager()
	first := manager.Add(0, testContent(0), clock.Now())
	manager.Add(0, testContent(0), clock.Now())
	manager.Dismiss(first, ReasonDismissed)
	if manager.History() != 1 {
		t.Fatalf("history = %d", manager.History())
	}

	if got := manager.ClearAll(); got != 2 {
		t.Fatalf("cleared = %d, want one active plus one history entry", got)
	}
	if manager.History() != 0 {
		t.Fatalf("history = %d, want empty", manager.History())
	}
	if len(manager.CenterEntries()) != 0 {
		t.Fatalf("entries = %+v, want empty", manager.CenterEntries())
	}
	signals := manager.TakeSignals()
	last := signals[len(signals)-1]
	if last.Reason != ReasonDismissed || last.ID != 2 {
		t.Fatalf("clear signal = %+v", last)
	}

	clock.now = clock.now.Add(theme.NotifyCloseDuration)
	manager.Sweep(clock.Now())
	if manager.Total() != 0 {
		t.Fatalf("toasts = %d, want none after the close animation", manager.Total())
	}
	if manager.ClearAll() != 0 {
		t.Fatal("cleared an already empty model")
	}
}
