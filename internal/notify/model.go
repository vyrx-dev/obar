// Package notify implements native in-shell notifications: one session-bus
// service owning org.freedesktop.Notifications, a bounded toast model with a
// single deadline timer, and one lazy overlay strip per output. The D-Bus
// goroutine only mutates the mutex-guarded model and posts one wakeup to the
// main loop; surfaces, signals and timers are owned by the main loop.
package notify

import (
	"image"
	"log"
	"sync"
	"time"

	"github.com/vyrx-dev/obar/internal/theme"
)

const (
	// NotificationClosed reasons from the freedesktop specification.
	ReasonExpired          uint8 = 1
	ReasonDismissed        uint8 = 2
	ReasonClosed           uint8 = 3
	ReasonUndefined        uint8 = 4
	notificationsBus             = "org.freedesktop.Notifications"
	notificationsPath            = "/org/freedesktop/Notifications"
	notificationsInterface       = "org.freedesktop.Notifications"
)

// Urgency is the freedesktop urgency hint. Clients send it as a byte, a
// uint32 or an int32; the decoder accepts all three.
type Urgency uint8

const (
	UrgencyLow Urgency = iota
	UrgencyNormal
	UrgencyCritical
)

// Action is one entry of the Notify actions array. The array is a flat list of
// key/label pairs; "default" is the body click and never becomes a button.
type Action struct {
	Key   string
	Label string
}

// Content is one normalised notification before the model assigns it an id and
// a deadline. The D-Bus layer strips markup, caps text and decodes the image
// before it reaches the model.
type Content struct {
	AppName       string
	Summary       string
	Body          []string
	Actions       []Action
	Image         *image.NRGBA
	Urgency       Urgency
	Resident      bool
	ExpireTimeout int32
}

// Toast is one notification in the model. Body is already split into at most
// three display lines. ExpiresAt is zero when the toast never expires; while a
// toast is hovered its remaining time is kept in Remaining and ExpiresAt is
// zero, so one recompute can pause and resume a deadline.
type Toast struct {
	ID            uint32
	AppName       string
	Summary       string
	Body          []string
	Actions       []Action
	Image         *image.NRGBA
	Urgency       Urgency
	Resident      bool
	ExpireTimeout int32
	Created       time.Time
	ExpiresAt     time.Time
	Remaining     time.Duration
	Hovered       bool
	Paused        bool
	Closing       bool
	ClosingSince  time.Time
}

// HasAction reports whether the toast carries the action key.
func (t Toast) HasAction(key string) bool {
	for _, action := range t.Actions {
		if action.Key == key {
			return true
		}
	}
	return false
}

// Signal is one queued D-Bus emission. ActionInvoked is sent before
// NotificationClosed when both are set, which is the order clients expect.
type Signal struct {
	ID        uint32
	Action    string
	HasAction bool
	Reason    uint8
}

type stoppableTimer interface {
	Stop() bool
}

// Manager is the bounded notification model. Every method is safe from the
// D-Bus goroutine; only post crosses to the main loop. One deadline timer
// covers expiry, close-animation completion and nothing else.
type Manager struct {
	mu      sync.Mutex
	toasts  []*Toast
	byID    map[uint32]*Toast
	nextID  uint32
	hovered uint32
	pending []Signal
	closed  bool

	now       func() time.Time
	afterFunc func(time.Duration, func()) stoppableTimer
	post      func()

	timer    stoppableTimer
	timerSeq uint64
	deadline time.Time
	dropOnce sync.Once
}

// NewManager returns an empty model. Its first toast starts at id 1.
func NewManager() *Manager {
	return &Manager{
		byID:      make(map[uint32]*Toast),
		now:       time.Now,
		afterFunc: func(d time.Duration, f func()) stoppableTimer { return time.AfterFunc(d, f) },
	}
}

// SetPost sets the single non-blocking wakeup that tells the main loop the
// model changed or a deadline fired. It is set once during wiring.
func (m *Manager) SetPost(post func()) { m.post = post }

func (m *Manager) wake() {
	if m.post != nil {
		m.post()
	}
}

// Add inserts a new toast or replaces one in place. A replaces_id that names a
// toast already closing is ignored and the call creates a new id, so a late
// replace cannot hijack a bubble that is on its way out.
func (m *Manager) Add(replacesID uint32, content Content, now time.Time) uint32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return 0
	}

	if existing := m.byID[replacesID]; replacesID != 0 && existing != nil && !existing.Closing {
		existing.AppName = content.AppName
		existing.Summary = content.Summary
		existing.Body = content.Body
		existing.Actions = content.Actions
		existing.Image = content.Image
		existing.Urgency = content.Urgency
		existing.Resident = content.Resident
		existing.ExpireTimeout = content.ExpireTimeout
		existing.Created = now
		existing.Remaining = 0
		m.setExpiryLocked(existing, now)
		m.scheduleLocked(now)
		m.wake()
		return existing.ID
	}

	toast := &Toast{
		ID:            m.nextIDLocked(),
		AppName:       content.AppName,
		Summary:       content.Summary,
		Body:          content.Body,
		Actions:       content.Actions,
		Image:         content.Image,
		Urgency:       content.Urgency,
		Resident:      content.Resident,
		ExpireTimeout: content.ExpireTimeout,
		Created:       now,
	}
	m.setExpiryLocked(toast, now)
	m.toasts = append(m.toasts, nil)
	copy(m.toasts[1:], m.toasts)
	m.toasts[0] = toast
	m.byID[toast.ID] = toast
	m.trimLocked()
	m.scheduleLocked(now)
	m.wake()
	return toast.ID
}

// Dismiss closes a toast because the user asked. It ignores an unknown or
// already closing id, so a double click or a click racing a deadline is safe.
func (m *Manager) Dismiss(id uint32, reason uint8) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	toast := m.byID[id]
	if toast == nil || toast.Closing {
		return false
	}
	m.closeLocked(toast, m.now(), reason)
	m.scheduleLocked(m.now())
	m.wake()
	return true
}

// Activate invokes one action and then closes the toast, matching the
// specification's default behaviour for non-resident notifications.
func (m *Manager) Activate(id uint32, action string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	toast := m.byID[id]
	if toast == nil || toast.Closing || !toast.HasAction(action) {
		return false
	}
	now := m.now()
	m.pending = append(m.pending, Signal{ID: id, Action: action, HasAction: true})
	m.closeLocked(toast, now, ReasonDismissed)
	m.scheduleLocked(now)
	m.wake()
	return true
}

// SetHovered pauses the deadline of one toast and resumes the previous one.
// Zero clears the hover. It returns whether the visible state changed.
func (m *Manager) SetHovered(id uint32) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if id == m.hovered {
		return false
	}
	now := m.now()
	if previous := m.byID[m.hovered]; previous != nil && previous.Hovered {
		previous.Hovered = false
		if previous.Paused && !previous.Closing && previous.ExpiresAt.IsZero() {
			previous.ExpiresAt = now.Add(previous.Remaining)
		}
		previous.Paused = false
	}
	m.hovered = id
	if toast := m.byID[id]; toast != nil && !toast.Closing {
		toast.Hovered = true
		if !toast.ExpiresAt.IsZero() {
			toast.Remaining = toast.ExpiresAt.Sub(now)
			if toast.Remaining < 0 {
				toast.Remaining = 0
			}
			toast.ExpiresAt = time.Time{}
			toast.Paused = true
		}
	}
	m.scheduleLocked(now)
	m.wake()
	return true
}

// Sweep performs the one deadline pass: it starts the close animation for
// expired toasts and removes toasts whose close animation finished. It reports
// whether the visible list changed.
func (m *Manager) Sweep(now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return false
	}
	changed := false
	kept := m.toasts[:0]
	for _, toast := range m.toasts {
		if toast.Closing && !now.Before(toast.ClosingSince.Add(theme.NotifyCloseDuration)) {
			delete(m.byID, toast.ID)
			changed = true
			continue
		}
		if !toast.Closing && !toast.Hovered && !toast.ExpiresAt.IsZero() && !now.Before(toast.ExpiresAt) {
			m.closeLocked(toast, now, ReasonExpired)
			changed = true
		}
		kept = append(kept, toast)
	}
	m.toasts = kept
	m.scheduleLocked(now)
	return changed
}

// Display returns up to MaxVisible toasts newest first, closing ones included
// so their exit animation has a frame to draw.
func (m *Manager) Display() []Toast {
	m.mu.Lock()
	defer m.mu.Unlock()
	count := len(m.toasts)
	if count > theme.NotifyMaxVisible {
		count = theme.NotifyMaxVisible
	}
	visible := make([]Toast, count)
	for index := 0; index < count; index++ {
		visible[index] = *m.toasts[index]
	}
	return visible
}

// Visible reports whether the model holds any toast, closing ones included.
func (m *Manager) Visible() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.toasts) > 0
}

// Total reports the retained queue length, used by tests and the drop log.
func (m *Manager) Total() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.toasts)
}

// TakeSignals drains the queued D-Bus emissions. The main loop calls it and
// emits them, never the D-Bus goroutine that produced them.
func (m *Manager) TakeSignals() []Signal {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.pending) == 0 {
		return nil
	}
	signals := m.pending
	m.pending = nil
	return signals
}

// Close stops the deadline timer and marks the model closed. It is called from
// main on shutdown.
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	m.closed = true
	m.timerSeq++
	if m.timer != nil {
		m.timer.Stop()
		m.timer = nil
	}
}

func (m *Manager) nextIDLocked() uint32 {
	for {
		m.nextID++
		if m.nextID == 0 {
			m.nextID = 1
		}
		if _, taken := m.byID[m.nextID]; !taken {
			return m.nextID
		}
	}
}

func (m *Manager) setExpiryLocked(toast *Toast, now time.Time) {
	toast.ExpiresAt = time.Time{}
	toast.Remaining = 0
	toast.Paused = false
	if toast.Resident {
		return
	}
	switch {
	case toast.ExpireTimeout > 0:
		toast.ExpiresAt = now.Add(time.Duration(toast.ExpireTimeout) * time.Millisecond)
	case toast.ExpireTimeout == 0:
		// An explicit zero means the client owns the lifetime.
	case toast.Urgency == UrgencyCritical:
		// The default timeout never removes a critical toast.
	default:
		toast.ExpiresAt = now.Add(theme.NotifyDefaultTimeout)
	}
	if toast.Hovered && !toast.ExpiresAt.IsZero() {
		toast.Remaining = toast.ExpiresAt.Sub(now)
		toast.ExpiresAt = time.Time{}
		toast.Paused = true
	}
}

func (m *Manager) closeLocked(toast *Toast, now time.Time, reason uint8) {
	if toast.Closing {
		return
	}
	toast.Closing = true
	toast.ClosingSince = now
	toast.Hovered = false
	toast.ExpiresAt = time.Time{}
	m.pending = append(m.pending, Signal{ID: toast.ID, Reason: reason})
}

func (m *Manager) trimLocked() {
	for len(m.toasts) > theme.NotifyMaxTotal {
		last := len(m.toasts) - 1
		dropped := m.toasts[last]
		m.toasts = m.toasts[:last]
		delete(m.byID, dropped.ID)
		if !dropped.Closing {
			m.pending = append(m.pending, Signal{ID: dropped.ID, Reason: ReasonUndefined})
		}
		m.dropOnce.Do(func() {
			// One line for the whole session: a client that floods the daemon
			// must not be able to fill the journal.
			logDropped()
		})
	}
}

func (m *Manager) scheduleLocked(now time.Time) {
	if m.closed {
		return
	}
	var earliest time.Time
	for _, toast := range m.toasts {
		var at time.Time
		if toast.Closing {
			at = toast.ClosingSince.Add(theme.NotifyCloseDuration)
		} else if !toast.Hovered && !toast.ExpiresAt.IsZero() {
			at = toast.ExpiresAt
		}
		if at.IsZero() {
			continue
		}
		if earliest.IsZero() || at.Before(earliest) {
			earliest = at
		}
	}
	if earliest.IsZero() {
		m.timerSeq++
		if m.timer != nil {
			m.timer.Stop()
			m.timer = nil
		}
		m.deadline = time.Time{}
		return
	}
	if m.timer != nil && earliest.Equal(m.deadline) {
		return
	}
	delay := earliest.Sub(now)
	if delay < 0 {
		delay = 0
	}
	m.timerSeq++
	sequence := m.timerSeq
	if m.timer != nil {
		m.timer.Stop()
	}
	m.deadline = earliest
	m.timer = m.afterFunc(delay, func() {
		m.mu.Lock()
		current := !m.closed && m.timerSeq == sequence
		if current {
			m.timer = nil
		}
		m.mu.Unlock()
		if current {
			m.wake()
		}
	})
}

func logDropped() {
	log.Printf("obar: notifications: queue full; oldest notification dropped")
}
