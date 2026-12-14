// Package notify implements native in-shell notifications: one session-bus
// service owning org.freedesktop.Notifications, a bounded toast model with a
// single deadline timer, and one lazy overlay strip per output. The D-Bus
// goroutine only mutates the mutex-guarded model and posts one wakeup to the
// main loop; surfaces, signals and timers are owned by the main loop.
package notify

import (
	"fmt"
	"image"
	"log"
	"strings"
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
	// maxPendingSignals bounds the queued D-Bus emissions so a flood of
	// suppressed notifications cannot grow the pending slice without limit.
	maxPendingSignals = 256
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
// a deadline. The D-Bus layer strips markup, caps text and decides whether an
// image source exists; the image itself may arrive later.
type Content struct {
	AppName       string
	Summary       string
	Body          []string
	Actions       []Action
	Image         *image.NRGBA
	HasImage      bool
	Urgency       Urgency
	Resident      bool
	Transient     bool
	ExpireTimeout int32
	// BypassDND lets an explicit user-started alarm, such as a finished timer,
	// surface even while do-not-disturb is on. Every D-Bus and ordinary critical
	// notification leaves it false and keeps the existing DND behaviour.
	BypassDND bool
}

// Toast is one notification in the model. Body is already split into at most
// three display lines. ExpiresAt is zero when the toast never expires; while a
// toast is hovered its remaining time is kept in Remaining and ExpiresAt is
// zero, so one recompute can pause and resume a deadline. Created is the
// generation token a late image result must match before it may attach.
type Toast struct {
	ID            uint32
	AppName       string
	Summary       string
	Body          []string
	Actions       []Action
	Image         *image.NRGBA
	HasImage      bool
	Urgency       Urgency
	Resident      bool
	Transient     bool
	ExpireTimeout int32
	BypassDND     bool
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

// content returns the history-shaped copy of a toast.
func (t *Toast) content() Content {
	return Content{
		AppName:       t.AppName,
		Summary:       t.Summary,
		Body:          append([]string(nil), t.Body...),
		Actions:       append([]Action(nil), t.Actions...),
		Image:         t.Image,
		HasImage:      t.Image != nil,
		Urgency:       t.Urgency,
		Resident:      t.Resident,
		Transient:     t.Transient,
		ExpireTimeout: t.ExpireTimeout,
		BypassDND:     t.BypassDND,
	}
}

// HistoryEntry is one retained closed notification. ID is stable for an open
// history card even while new entries arrive; Time is when it was closed.
type HistoryEntry struct {
	ID uint64
	Content
	Time time.Time
}

// CenterEntry is one notification shown in the Notification Center,
// unifying active/queued toasts and retained history newest-first.
type CenterEntry struct {
	Active    bool
	ToastID   uint32
	HistoryID uint64
	Content
	Time time.Time
}

// Signal is one queued D-Bus emission. ActionInvoked is sent before
// NotificationClosed when both are set, which is the order clients expect.
type Signal struct {
	ID        uint32
	Action    string
	HasAction bool
	Reason    uint8
}

// ImageResult is one decoded image ready for the main loop. Created is the
// toast generation the decode belongs to, so a replace that happened while the
// decoder ran cannot attach the wrong picture.
type ImageResult struct {
	ID      uint32
	Created time.Time
	Image   *image.NRGBA
}

type stoppableTimer interface {
	Stop() bool
}

// Manager is the bounded notification model. Every method is safe from the
// D-Bus goroutine; only post crosses to the main loop. One deadline timer
// covers expiry, close-animation completion and nothing else.
type Manager struct {
	mu         sync.Mutex
	toasts     []*Toast
	byID       map[uint32]*Toast
	history    []HistoryEntry
	historySeq uint64
	nextID     uint32
	hovered    uint32
	dnd        bool
	pending    []Signal
	closed     bool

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

// pushPendingLocked appends one queued D-Bus emission, dropping the oldest
// entry first when the queue is full. The caller holds m.mu.
func (m *Manager) pushPendingLocked(s Signal) {
	if len(m.pending) >= maxPendingSignals {
		m.pending = m.pending[1:]
	}
	m.pending = append(m.pending, s)
}

// Add inserts a new toast or replaces one in place. A replaces_id that names a
// toast already closing is ignored and the call creates a new id, so a late
// replace cannot hijack a bubble that is on its way out.
func (m *Manager) Add(replacesID uint32, content Content, now time.Time) uint32 {
	id, _, _ := m.AddWithStamp(replacesID, content, now)
	return id
}

// AddWithStamp is Add plus the generation stamp an image decode must carry and
// whether the toast will actually be shown. A DND-suppressed notification gets
// an id and a reason-4 close signal but no visible toast.
func (m *Manager) AddWithStamp(replacesID uint32, content Content, now time.Time) (uint32, time.Time, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return 0, time.Time{}, false
	}
	return m.addLocked(replacesID, content, now, content.BypassDND)
}

func (m *Manager) addLocked(replacesID uint32, content Content, now time.Time, force bool) (uint32, time.Time, bool) {
	if !m.dnd || force {
		if existing := m.byID[replacesID]; replacesID != 0 && existing != nil && !existing.Closing {
			existing.AppName = content.AppName
			existing.Summary = content.Summary
			existing.Body = content.Body
			existing.Actions = content.Actions
			existing.Image = content.Image
			existing.HasImage = content.Image != nil || content.HasImage
			existing.Urgency = content.Urgency
			existing.Resident = content.Resident
			existing.Transient = content.Transient
			existing.ExpireTimeout = content.ExpireTimeout
			existing.BypassDND = content.BypassDND
			existing.Created = now
			existing.Remaining = 0
			m.setExpiryLocked(existing, now)
			m.scheduleLocked(now)
			m.wake()
			return existing.ID, now, true
		}
	}

	id := m.nextIDLocked()
	if m.dnd && !force {
		// DND suppresses the replacement before it can refresh or re-show the
		// visible toast. The old bubble closes without a duplicate history copy;
		// only the suppressed new content is retained.
		if existing := m.byID[replacesID]; replacesID != 0 && existing != nil && !existing.Closing {
			existing.Closing = true
			existing.ClosingSince = now
			existing.Hovered = false
			existing.ExpiresAt = time.Time{}
			if m.hovered == existing.ID {
				m.hovered = 0
			}
			m.pushPendingLocked(Signal{ID: existing.ID, Reason: ReasonUndefined})
		}
		historyContent := content
		historyContent.HasImage = historyContent.Image != nil
		if !historyContent.Transient {
			m.pushHistoryLocked(historyContent, now)
		}
		m.pushPendingLocked(Signal{ID: id, Reason: ReasonUndefined})
		m.scheduleLocked(now)
		m.wake()
		return id, time.Time{}, false
	}

	toast := &Toast{
		ID:            id,
		AppName:       content.AppName,
		Summary:       content.Summary,
		Body:          content.Body,
		Actions:       content.Actions,
		Image:         content.Image,
		HasImage:      content.Image != nil || content.HasImage,
		Urgency:       content.Urgency,
		Resident:      content.Resident,
		Transient:     content.Transient,
		ExpireTimeout: content.ExpireTimeout,
		BypassDND:     content.BypassDND,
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
	return id, now, true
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

// DismissActiveWithoutHistory closes one active toast without retaining it in
// history. Dismissing an active item from the Notification Center therefore
// removes it cleanly instead of leaving a copy in the retained list.
func (m *Manager) DismissActiveWithoutHistory(id uint32) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	toast := m.byID[id]
	if toast == nil || toast.Closing {
		return false
	}
	now := m.now()
	toast.Closing = true
	toast.ClosingSince = now
	toast.Hovered = false
	toast.ExpiresAt = time.Time{}
	if m.hovered == id {
		m.hovered = 0
	}
	m.pushPendingLocked(Signal{ID: toast.ID, Reason: ReasonDismissed})
	m.scheduleLocked(now)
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
	m.pushPendingLocked(Signal{ID: id, Action: action, HasAction: true})
	if toast.Resident {
		// The spec's only resident behaviour: keep the toast after an action.
		// It stays until the user dismisses it or dismiss-all runs.
		toast.ExpiresAt = time.Time{}
		toast.Remaining = 0
		toast.Paused = false
		m.scheduleLocked(now)
		m.wake()
		return true
	}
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

// SetImage attaches a decoded image to the toast generation that requested it.
// A nil image means decoding failed and drops the reserved image column, so the
// text reflows to the full width.
func (m *Manager) SetImage(id uint32, created time.Time, image *image.NRGBA) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	toast := m.byID[id]
	if toast == nil || !toast.Created.Equal(created) {
		return false
	}
	toast.Image = image
	toast.HasImage = image != nil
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
		kept = append(kept, toast)
	}
	m.toasts = kept
	// Expire oldest-first so the newest expired toast ends on top of history.
	for index := len(m.toasts) - 1; index >= 0; index-- {
		toast := m.toasts[index]
		if toast.Closing || toast.Hovered || toast.ExpiresAt.IsZero() || now.Before(toast.ExpiresAt) {
			continue
		}
		m.closeLocked(toast, now, ReasonExpired)
		changed = true
	}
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

// Total reports the retained queue length, used by tests and the drop log.
func (m *Manager) Total() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.toasts)
}

// HiddenCount reports how many queued toasts are neither visible nor already
// closing. It is the number the strip's "+N more" pill shows.
func (m *Manager) HiddenCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.toasts) <= theme.NotifyMaxVisible {
		return 0
	}
	hidden := 0
	for _, toast := range m.toasts[theme.NotifyMaxVisible:] {
		if !toast.Closing {
			hidden++
		}
	}
	return hidden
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

// DismissAll closes every retained toast with reason 2 and reports the count.
// Closing toasts are skipped; each closed toast enters history unless transient.
func (m *Manager) DismissAll() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return 0
	}
	now := m.now()
	count := 0
	// Close oldest-first so the newest toast ends on top of history and is the
	// first one `restore` brings back.
	for index := len(m.toasts) - 1; index >= 0; index-- {
		toast := m.toasts[index]
		if toast.Closing {
			continue
		}
		m.closeLocked(toast, now, ReasonDismissed)
		count++
	}
	if count > 0 {
		m.scheduleLocked(now)
		m.wake()
	}
	return count
}

// ClearAll closes every active toast without retaining it and empties history.
// It is the Notification Center's clear button: nothing survives to restore.
func (m *Manager) ClearAll() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return 0
	}
	now := m.now()
	active := 0
	for _, toast := range m.toasts {
		if toast.Closing {
			continue
		}
		toast.Closing = true
		toast.ClosingSince = now
		toast.Hovered = false
		toast.ExpiresAt = time.Time{}
		if m.hovered == toast.ID {
			m.hovered = 0
		}
		m.pushPendingLocked(Signal{ID: toast.ID, Reason: ReasonDismissed})
		active++
	}
	cleared := len(m.history)
	m.history = nil
	if active+cleared > 0 {
		m.scheduleLocked(now)
		m.wake()
	}
	return active + cleared
}

// Restore pops the newest history entry and shows it again as a new toast with
// a new id. It bypasses DND because it is an explicit owner request. The
// returned id is zero when history is empty.
func (m *Manager) Restore() (uint32, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || len(m.history) == 0 {
		return 0, false
	}
	return m.restoreAtLocked(0)
}

// RestoreID restores one specific history entry by its stable id. It returns
// false when the entry has already been restored or evicted.
func (m *Manager) RestoreID(id uint64) (uint32, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for index, entry := range m.history {
		if entry.ID == id {
			return m.restoreAtLocked(index)
		}
	}
	return 0, false
}

func (m *Manager) restoreAtLocked(index int) (uint32, bool) {
	if m.closed || index < 0 || index >= len(m.history) {
		return 0, false
	}
	entry := m.history[index]
	m.history = append(m.history[:index], m.history[index+1:]...)
	content := entry.Content
	// A restored toast is a new display, so it gets the fresh urgency default
	// rather than the timeout the original notification arrived with.
	content.ExpireTimeout = -1
	id, _, shown := m.addLocked(0, content, m.now(), true)
	return id, shown
}

// DeleteHistory removes one history entry without restoring it. It returns
// false when the entry has already been restored or evicted.
func (m *Manager) DeleteHistory(id uint64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for index, entry := range m.history {
		if entry.ID == id {
			m.history = append(m.history[:index], m.history[index+1:]...)
			return true
		}
	}
	return false
}

// HistoryEntries returns the retained history newest first. The slice and its
// Content values are copies; an open history card can restore by entry ID.
func (m *Manager) HistoryEntries() []HistoryEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	entries := make([]HistoryEntry, len(m.history))
	copy(entries, m.history)
	return entries
}

// History reports the retained history length; tests use it to pin eviction.
func (m *Manager) History() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.history)
}

// CenterEntries returns every notification for the Notification Center, newest
// first: active and queued toasts followed by retained history. Content slices
// are copied so a caller can hold the result without racing the model.
func (m *Manager) CenterEntries() []CenterEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	entries := make([]CenterEntry, 0, len(m.toasts)+len(m.history))
	for _, toast := range m.toasts {
		if toast.Closing {
			continue
		}
		entries = append(entries, CenterEntry{
			Active:  true,
			ToastID: toast.ID,
			Content: toast.content(),
			Time:    toast.Created,
		})
	}
	for _, entry := range m.history {
		content := entry.Content
		content.Body = append([]string(nil), content.Body...)
		content.Actions = append([]Action(nil), content.Actions...)
		entries = append(entries, CenterEntry{
			HistoryID: entry.ID,
			Content:   content,
			Time:      entry.Time,
		})
	}
	return entries
}

// SetDND turns do-not-disturb on or off and returns the new state. Turning it
// off does not replay suppressed notifications; they stay in history.
func (m *Manager) SetDND(on bool) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dnd = on
	return m.dnd
}

// ToggleDND flips do-not-disturb and returns the new state.
func (m *Manager) ToggleDND() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dnd = !m.dnd
	return m.dnd
}

// DND reports whether do-not-disturb is on.
func (m *Manager) DND() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.dnd
}

// NameLost drops every toast, history entry and queued signal after another
// process takes the notification name. DND is kept as a session preference.
func (m *Manager) NameLost() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	m.toasts = nil
	m.byID = make(map[uint32]*Toast)
	m.history = nil
	m.pending = nil
	m.hovered = 0
	m.timerSeq++
	if m.timer != nil {
		m.timer.Stop()
		m.timer = nil
	}
	m.deadline = time.Time{}
	m.wake()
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
	switch {
	case toast.ExpireTimeout > 0:
		timeout := time.Duration(toast.ExpireTimeout) * time.Millisecond
		if timeout < theme.NotifyMinTimeout {
			timeout = theme.NotifyMinTimeout
		}
		if timeout > theme.NotifyMaxTimeout {
			timeout = theme.NotifyMaxTimeout
		}
		toast.ExpiresAt = now.Add(timeout)
	case toast.ExpireTimeout == 0:
		// An explicit zero means the client owns the lifetime; only a click,
		// right-click or dismiss-all closes it.
	case toast.Urgency == UrgencyCritical:
		// Critical is sticky by default and never auto-expires.
	case toast.Urgency == UrgencyLow:
		toast.ExpiresAt = now.Add(theme.NotifyLowTimeout)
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
	if !toast.Transient {
		m.pushHistoryLocked(toast.content(), now)
	}
	toast.Closing = true
	toast.ClosingSince = now
	toast.Hovered = false
	toast.ExpiresAt = time.Time{}
	m.pushPendingLocked(Signal{ID: toast.ID, Reason: reason})
}

func (m *Manager) pushHistoryLocked(content Content, at time.Time) {
	if content.Transient {
		return
	}
	key := historyKey(content)
	if len(m.history) > 0 && historyKey(m.history[0].Content) == key {
		return
	}
	m.historySeq++
	m.history = append(m.history, HistoryEntry{})
	copy(m.history[1:], m.history)
	m.history[0] = HistoryEntry{ID: m.historySeq, Content: content, Time: at}
	if len(m.history) > theme.NotifyHistoryLimit {
		m.history = m.history[:theme.NotifyHistoryLimit]
	}
}

func historyKey(content Content) string {
	var builder strings.Builder
	builder.WriteString(content.Summary)
	builder.WriteByte(0)
	builder.WriteString(strings.Join(content.Body, "\x01"))
	builder.WriteByte(0)
	for _, action := range content.Actions {
		builder.WriteString(action.Key)
		builder.WriteByte('=')
		builder.WriteString(action.Label)
		builder.WriteByte(0)
	}
	builder.WriteString(content.AppName)
	builder.WriteByte(0)
	builder.WriteString(fmt.Sprintf("%d:%p", content.Urgency, content.Image))
	return builder.String()
}

func (m *Manager) trimLocked() {
	for len(m.toasts) > theme.NotifyMaxTotal {
		last := len(m.toasts) - 1
		dropped := m.toasts[last]
		m.toasts = m.toasts[:last]
		delete(m.byID, dropped.ID)
		if !dropped.Closing {
			m.pushPendingLocked(Signal{ID: dropped.ID, Reason: ReasonUndefined})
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
