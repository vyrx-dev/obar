package notify

import (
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
	return Content{AppName: "app", Summary: "summary", Body: []string{"body"}, ExpireTimeout: expire}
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

func TestDisplayCapsAtThreeVisible(t *testing.T) {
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
		{name: "default five seconds", content: testContent(-1), advance: theme.NotifyDefaultTimeout - time.Millisecond},
		{name: "default expires", content: testContent(-1), advance: theme.NotifyDefaultTimeout, closes: true},
		{name: "zero never", content: testContent(0), advance: 24 * time.Hour},
		{name: "positive honoured", content: testContent(2500), advance: 2500 * time.Millisecond, closes: true},
		{name: "critical sticky", content: Content{Summary: "x", ExpireTimeout: -1, Urgency: UrgencyCritical}, advance: 24 * time.Hour},
		{name: "resident sticky", content: Content{Summary: "x", ExpireTimeout: -1, Resident: true}, advance: 24 * time.Hour},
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
