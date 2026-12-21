package main

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"github.com/vyrx-dev/obar/internal/island"
	"github.com/vyrx-dev/obar/internal/timer"
)

var (
	errTimerClosed     = errors.New("timer unavailable")
	errTimerActive     = errors.New("timer already active")
	errTimerNotRunning = errors.New("timer not running")
	errTimerNotPaused  = errors.New("timer not paused")
	errTimerIdle       = errors.New("timer idle")
	errTimerStale      = errors.New("stale timer action")
	errTimerDuration   = errors.New("invalid timer duration")
)

// timerWake is the minimal absolute-deadline wake backend. The production
// implementation owns one CLOCK_BOOTTIME timerfd, a wake pipe and one reader
// goroutine only while a countdown is running.
type timerWake interface {
	Arm(delay time.Duration) error
	Close()
}

type timerfdWake struct {
	fd        int
	wakeR     int
	wakeW     int
	events    chan<- struct{}
	done      chan struct{}
	closeOnce sync.Once
}

func newTimerfdWake(events chan<- struct{}) (timerWake, error) {
	fd, err := unix.TimerfdCreate(unix.CLOCK_BOOTTIME, unix.TFD_NONBLOCK|unix.TFD_CLOEXEC)
	if err != nil {
		return nil, err
	}
	var pipe [2]int
	if err := unix.Pipe2(pipe[:], unix.O_CLOEXEC|unix.O_NONBLOCK); err != nil {
		_ = unix.Close(fd)
		return nil, err
	}
	w := &timerfdWake{
		fd:     fd,
		wakeR:  pipe[0],
		wakeW:  pipe[1],
		events: events,
		done:   make(chan struct{}),
	}
	go w.readLoop()
	return w, nil
}

func (w *timerfdWake) Arm(delay time.Duration) error {
	if w == nil || w.fd < 0 {
		return errors.New("timerfd closed")
	}
	if delay < 0 {
		delay = 0
	}
	var now unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_BOOTTIME, &now); err != nil {
		return err
	}
	seconds := now.Sec + int64(delay/time.Second)
	nanos := now.Nsec + int64(delay%time.Second)
	if nanos >= 1_000_000_000 {
		seconds++
		nanos -= 1_000_000_000
	}
	spec := unix.ItimerSpec{
		Value: unix.Timespec{Sec: seconds, Nsec: nanos},
	}
	return unix.TimerfdSettime(w.fd, unix.TFD_TIMER_ABSTIME, &spec, nil)
}

func (w *timerfdWake) readLoop() {
	defer close(w.done)
	pollfds := []unix.PollFd{
		{Fd: int32(w.fd), Events: unix.POLLIN},
		{Fd: int32(w.wakeR), Events: unix.POLLIN},
	}
	for {
		pollfds[0].Revents = 0
		pollfds[1].Revents = 0
		n, err := unix.Poll(pollfds, -1)
		if err == unix.EINTR {
			continue
		}
		if err != nil || n <= 0 {
			return
		}
		if pollfds[0].Revents&unix.POLLIN != 0 {
			var buf [8]byte
			for {
				read, readErr := unix.Read(w.fd, buf[:])
				if readErr == unix.EINTR {
					continue
				}
				if readErr == unix.EAGAIN {
					break
				}
				if readErr != nil {
					return
				}
				if read > 0 {
					select {
					case w.events <- struct{}{}:
					default:
					}
				}
				break
			}
		}
		if pollfds[1].Revents&(unix.POLLIN|unix.POLLHUP|unix.POLLERR) != 0 {
			return
		}
	}
}

func (w *timerfdWake) Close() {
	if w == nil {
		return
	}
	w.closeOnce.Do(func() {
		var b [1]byte
		_, _ = unix.Write(w.wakeW, b[:])
		<-w.done
		_ = unix.Close(w.fd)
		_ = unix.Close(w.wakeR)
		_ = unix.Close(w.wakeW)
	})
}

type timerPublishKey struct {
	phase   island.TimerPhase
	seconds int64
}

type timerCoordinator struct {
	mu           sync.Mutex
	ctrl         *timer.Controller
	island       *island.Island
	clock        func() time.Time
	islandNow    func() time.Time
	newWake      func(chan<- struct{}) (timerWake, error)
	wakeCh       chan struct{}
	wake         timerWake
	armedDelay   time.Duration
	armedVisible bool
	armedValid   bool
	hasPublished bool
	published    timerPublishKey
	closed       bool
}

func newTimerCoordinator(inst *island.Island) *timerCoordinator {
	return newTimerCoordinatorWith(inst, timer.BootNow, time.Now, newTimerfdWake)
}

func newTimerCoordinatorWith(inst *island.Island, clock func() time.Time, islandNow func() time.Time, newWake func(chan<- struct{}) (timerWake, error)) *timerCoordinator {
	if clock == nil {
		clock = timer.BootNow
	}
	if islandNow == nil {
		islandNow = time.Now
	}
	if newWake == nil {
		newWake = newTimerfdWake
	}
	coordinator := &timerCoordinator{
		island:       inst,
		clock:        clock,
		islandNow:    islandNow,
		newWake:      newWake,
		wakeCh:       make(chan struct{}, 1),
		hasPublished: true,
		published:    timerPublishKey{phase: island.TimerIdle},
	}
	coordinator.ctrl = timer.New(clock)
	return coordinator
}

func (co *timerCoordinator) Wake() <-chan struct{} {
	if co == nil {
		return nil
	}
	return co.wakeCh
}

func timerInfoFromSnapshot(snapshot timer.Snapshot) island.TimerInfo {
	phase := island.TimerIdle
	switch snapshot.State {
	case timer.StateRunning:
		phase = island.TimerRunning
	case timer.StatePaused:
		phase = island.TimerPaused
	}
	return island.TimerInfo{
		Phase:     phase,
		Remaining: snapshot.Remaining,
		Total:     snapshot.Total,
	}
}

func timerDisplaySecondsFor(remaining time.Duration) int64 {
	if remaining <= 0 {
		return 0
	}
	seconds := int64(remaining / time.Second)
	if remaining%time.Second != 0 {
		seconds++
	}
	return seconds
}

func timerPublishKeyFor(info island.TimerInfo) timerPublishKey {
	seconds := int64(0)
	if info.Phase != island.TimerIdle {
		seconds = timerDisplaySecondsFor(info.Remaining)
	}
	return timerPublishKey{phase: info.Phase, seconds: seconds}
}

func timerWakeDelay(remaining time.Duration, visible bool) time.Duration {
	if remaining <= 0 {
		return 0
	}
	if !visible {
		return remaining
	}
	delay := remaining % time.Second
	if delay <= 0 {
		delay = time.Second
	}
	if delay > remaining {
		delay = remaining
	}
	return delay
}

func (co *timerCoordinator) disarmLocked() {
	if co.wake != nil {
		co.wake.Close()
		co.wake = nil
	}
	co.armedDelay = 0
	co.armedVisible = false
	co.armedValid = false
	if co.wakeCh != nil {
		select {
		case <-co.wakeCh:
		default:
		}
	}
}

func (co *timerCoordinator) markCompleteLocked() {
	co.disarmLocked()
	co.hasPublished = true
	co.published = timerPublishKey{phase: island.TimerIdle}
	if co.island != nil {
		co.island.CompleteTimer(co.islandNow())
	}
}

func (co *timerCoordinator) tickLocked(now time.Time) bool {
	if _, completed := co.ctrl.Tick(now); completed {
		co.markCompleteLocked()
		return true
	}
	return false
}

func (co *timerCoordinator) publishLocked(now time.Time) bool {
	snapshot := co.ctrl.Snapshot(now)
	info := timerInfoFromSnapshot(snapshot)
	key := timerPublishKeyFor(info)
	if co.hasPublished && key == co.published {
		return false
	}
	co.hasPublished = true
	co.published = key
	if co.island != nil {
		co.island.SetTimer(info, co.islandNow())
	}
	return true
}

func (co *timerCoordinator) createArmedWakeLocked(delay time.Duration) (timerWake, error) {
	wake, err := co.newWake(co.wakeCh)
	if err != nil {
		return nil, fmt.Errorf("timer wake: %w", err)
	}
	if err := wake.Arm(delay); err != nil {
		wake.Close()
		return nil, fmt.Errorf("timer wake: %w", err)
	}
	return wake, nil
}

func (co *timerCoordinator) armWakeLocked(delay time.Duration, visible bool) error {
	if co.wake == nil {
		wake, err := co.createArmedWakeLocked(delay)
		if err != nil {
			return err
		}
		co.wake = wake
	} else if err := co.wake.Arm(delay); err != nil {
		co.disarmLocked()
		return fmt.Errorf("timer wake: %w", err)
	}
	co.armedDelay = delay
	co.armedVisible = visible
	co.armedValid = true
	return nil
}

func (co *timerCoordinator) visibleLocked() bool {
	return co.island != nil && co.island.TimerVisible()
}

// Start parses no input and starts one plain countdown of d. It rejects
// replacing an active timer, selects the compact Timer view beneath any cover,
// and rolls back cleanly if the wake cannot be created or armed.
func (co *timerCoordinator) Start(d time.Duration) error {
	if co == nil {
		return errTimerClosed
	}
	co.mu.Lock()
	defer co.mu.Unlock()
	if co.closed {
		return errTimerClosed
	}
	if d <= 0 {
		return errTimerDuration
	}
	now := co.clock().Round(0)
	co.tickLocked(now)
	snapshot := co.ctrl.Snapshot(now)
	if snapshot.State == timer.StateRunning || snapshot.State == timer.StatePaused {
		return errTimerActive
	}
	co.disarmLocked()
	visible := co.island != nil && co.island.TimerVisibleOnSelect()
	wake, err := co.newWake(co.wakeCh)
	if err != nil {
		return fmt.Errorf("timer wake: %w", err)
	}
	co.ctrl.StartStandard(d)
	now = co.clock().Round(0)
	delay := timerWakeDelay(co.ctrl.Snapshot(now).Remaining, visible)
	if err := wake.Arm(delay); err != nil {
		co.ctrl.Reset()
		wake.Close()
		return fmt.Errorf("timer wake: %w", err)
	}
	if co.island != nil {
		co.island.SelectCompactMode(island.ModeTimer, co.islandNow())
	}
	now = co.clock().Round(0)
	co.publishLocked(now)
	co.wake = wake
	co.armedDelay = delay
	co.armedVisible = visible
	co.armedValid = true
	return nil
}

// Pause freezes a running countdown. It ticks the controller first so a pause
// arriving at or after the deadline completes and latches cleanly instead of
// freezing 00:00.
func (co *timerCoordinator) Pause() error {
	if co == nil {
		return errTimerClosed
	}
	co.mu.Lock()
	defer co.mu.Unlock()
	if co.closed {
		return errTimerClosed
	}
	now := co.clock().Round(0)
	if co.tickLocked(now) {
		return errTimerNotRunning
	}
	snapshot := co.ctrl.Snapshot(now)
	if snapshot.State != timer.StateRunning {
		return errTimerNotRunning
	}
	if _, completed := co.ctrl.Pause(); completed {
		co.markCompleteLocked()
		return errTimerNotRunning
	}
	co.disarmLocked()
	now = co.clock().Round(0)
	co.publishLocked(now)
	return nil
}

// Resume restarts a paused countdown after arming the next wake. A failed arm
// leaves the controller paused with no timerfd or reader goroutine.
func (co *timerCoordinator) Resume() error {
	if co == nil {
		return errTimerClosed
	}
	co.mu.Lock()
	defer co.mu.Unlock()
	if co.closed {
		return errTimerClosed
	}
	now := co.clock().Round(0)
	co.tickLocked(now)
	snapshot := co.ctrl.Snapshot(now)
	if snapshot.State != timer.StatePaused {
		return errTimerNotPaused
	}
	visible := co.visibleLocked()
	wake, err := co.newWake(co.wakeCh)
	if err != nil {
		return fmt.Errorf("timer wake: %w", err)
	}
	co.ctrl.Resume()
	now = co.clock().Round(0)
	delay := timerWakeDelay(co.ctrl.Snapshot(now).Remaining, visible)
	if err := wake.Arm(delay); err != nil {
		if _, completed := co.ctrl.Pause(); completed {
			co.markCompleteLocked()
		}
		wake.Close()
		return fmt.Errorf("timer wake: %w", err)
	}
	co.publishLocked(now)
	co.wake = wake
	co.armedDelay = delay
	co.armedVisible = visible
	co.armedValid = true
	return nil
}

// Cancel stops a running or paused countdown, or clears a latched completion
// cue. A completely idle timer rejects cancel.
func (co *timerCoordinator) Cancel() error {
	if co == nil {
		return errTimerClosed
	}
	co.mu.Lock()
	defer co.mu.Unlock()
	if co.closed {
		return errTimerClosed
	}
	now := co.clock().Round(0)
	co.tickLocked(now)
	snapshot := co.ctrl.Snapshot(now)
	if snapshot.State == timer.StateRunning || snapshot.State == timer.StatePaused {
		co.ctrl.Cancel()
		co.disarmLocked()
		now = co.clock().Round(0)
		co.publishLocked(now)
		return nil
	}
	if co.island != nil && co.island.TimerDone() {
		co.disarmLocked()
		co.hasPublished = true
		co.published = timerPublishKey{phase: island.TimerIdle}
		co.island.ClearTimerDone(co.islandNow())
		return nil
	}
	return errTimerIdle
}

// OnWake consumes one timerfd wake: it ticks before any rearm, latches
// completion, publishes a changed displayed second, and recomputes the next
// visible boundary or hidden completion deadline from current visibility.
func (co *timerCoordinator) OnWake() error {
	if co == nil {
		return nil
	}
	co.mu.Lock()
	defer co.mu.Unlock()
	if co.closed {
		return nil
	}
	now := co.clock().Round(0)
	if co.tickLocked(now) {
		return nil
	}
	if !co.ctrl.Running() {
		co.disarmLocked()
		return nil
	}
	co.publishLocked(now)
	snapshot := co.ctrl.Snapshot(now)
	visible := co.visibleLocked()
	delay := timerWakeDelay(snapshot.Remaining, visible)
	return co.armWakeLocked(delay, visible)
}

// Reconcile recomputes the wake for the current Timer visibility and catches
// up any elapsed display second after reveal, hide or suspend jump.
func (co *timerCoordinator) Reconcile() error {
	if co == nil {
		return nil
	}
	co.mu.Lock()
	defer co.mu.Unlock()
	if co.closed {
		return nil
	}
	if !co.ctrl.Running() {
		co.disarmLocked()
		return nil
	}
	now := co.clock().Round(0)
	if co.tickLocked(now) {
		return nil
	}
	co.publishLocked(now)
	snapshot := co.ctrl.Snapshot(now)
	visible := co.visibleLocked()
	delay := timerWakeDelay(snapshot.Remaining, visible)
	if co.wake != nil && co.armedValid && co.armedDelay == delay && co.armedVisible == visible {
		return nil
	}
	return co.armWakeLocked(delay, visible)
}

// timerIntentKind classifies bounded pointer intents posted from the Timer
// control card after its press/release safety checks pass.
type timerIntentKind uint8

const (
	timerIntentPreset timerIntentKind = iota
	timerIntentPauseResume
	timerIntentCancel
)

type timerIntent struct {
	kind     timerIntentKind
	duration time.Duration
	session  uint64
}

// HandleIntent serializes one Timer card pointer intent and rejects stale
// panel sessions or invalid transitions.
func (co *timerCoordinator) HandleIntent(intent timerIntent) error {
	if co == nil || co.island == nil {
		return errTimerStale
	}
	session, ok := co.island.TimerPanelSession()
	if !ok || session != intent.session {
		return errTimerStale
	}
	switch intent.kind {
	case timerIntentPreset:
		return co.Start(intent.duration)
	case timerIntentPauseResume:
		co.mu.Lock()
		if co.closed {
			co.mu.Unlock()
			return errTimerClosed
		}
		now := co.clock().Round(0)
		co.tickLocked(now)
		state := co.ctrl.Snapshot(now).State
		co.mu.Unlock()
		switch state {
		case timer.StateRunning:
			return co.Pause()
		case timer.StatePaused:
			return co.Resume()
		default:
			return errTimerIdle
		}
	case timerIntentCancel:
		return co.Cancel()
	default:
		return errTimerStale
	}
}

// Close cancels the controller and closes the timerfd and reader goroutine so
// daemon exit leaves zero timer FDs or goroutines behind.
func (co *timerCoordinator) Close() {
	if co == nil {
		return
	}
	co.mu.Lock()
	defer co.mu.Unlock()
	if co.closed {
		return
	}
	co.closed = true
	co.disarmLocked()
	co.ctrl.Reset()
}
