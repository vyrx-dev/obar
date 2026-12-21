// Package audio reads the default sink volume from PipeWire through wpctl and
// follows changes through pactl's subscription stream. A server-level change
// also reports the default sink or source switch through DeviceChanges.
package audio

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

const defaultSink = "@DEFAULT_AUDIO_SINK@"
const defaultSource = "@DEFAULT_AUDIO_SOURCE@"

const (
	// commandTimeout bounds one wpctl call so a wedged PipeWire cannot hold
	// the audio worker forever.
	commandTimeout = 2 * time.Second
	// stableAfter is how long a subscription has to survive before the retry
	// delay resets, so a flapping pactl does not stay at the maximum delay.
	stableAfter = 3 * time.Second
	minBackoff  = time.Second
	maxBackoff  = 30 * time.Second
	// maxPendingNotches caps a burst of scroll notches so one long spin cannot
	// turn into an absurd wpctl argument.
	maxPendingNotches = 20
	// percentPerNotch matches the owner's Waybar scroll-step.
	percentPerNotch = 5
)

// Client caches the default sink and source levels and the device list, and
// signals Updates when any of them changes. An urgent worker runs every level
// action and wpctl query, while a separate device worker owns the slower pactl
// list/stream/devices work, so a structural read never delays a volume change.
// A burst of scroll notches becomes a single set-volume call. While pactl
// subscribe is connected there is no timer, so an idle bar stays idle.
type Client struct {
	mu           sync.Mutex
	volume       int
	muted        bool
	ok           bool
	sourceVolume int
	sourceMuted  bool
	sourceOK     bool
	devices      Devices
	streams      []Stream
	streamsOK    bool
	streamsRead  bool

	updates       chan struct{}
	deviceChanges chan struct{}

	// disableDeviceTracking keeps lightweight clients to the default sink level
	// path: no device worker, no structural pactl reads and no default switches.
	disableDeviceTracking bool

	// The last default names the worker read. Only the worker touches them, so
	// they need no lock; defaultInit marks the first successful device read as
	// the silent baseline that must never toast.
	lastSinkName   string
	lastSourceName string
	defaultInit    bool

	// changeMu guards the newest unnotified change per default. Coalescing per
	// kind means a burst always delivers the final selection even when the main
	// loop has not drained the previous signal yet.
	changeMu             sync.Mutex
	pendingSinkChange    DeviceChange
	pendingSinkPending   bool
	pendingSourceChange  DeviceChange
	pendingSourcePending bool

	ctx       context.Context
	cancel    context.CancelFunc
	closeOnce sync.Once

	// pendingMu guards the work the worker consumes. The pointer handler and
	// the subscription reader only touch these fields, so neither can block on
	// a subprocess.
	pendingMu            sync.Mutex
	pendingSteps         int
	pendingToggles       int
	pendingVolume        int
	pendingSet           bool
	pendingSourceSteps   int
	pendingSourceToggles int
	pendingSourceVolume  int
	pendingSourceSet     bool
	pendingDefault       string
	pendingDefaultKind   DeviceKind
	pendingList          bool
	pendingDefaultCheck  bool
	pendingSinkResolve   bool
	pendingSourceResolve bool
	pendingStreamList    bool
	pendingStreams       map[int]pendingStreamAction
	pendingRefresh       bool
	devicesWatched       bool
	wake                 chan struct{}
	deviceWake           chan struct{}

	cmdMu sync.Mutex
	cmd   *exec.Cmd

	logMu         sync.Mutex
	lastSubscribe string
	lastQuery     string
	lastAction    string
	lastDevices   string
	lastStreams   string
}

// Options configures optional Client behaviour.
type Options struct {
	// DisableDeviceTracking skips the structural device worker, device list and
	// default-device tracking while preserving sink volume queries and actions.
	DisableDeviceTracking bool
}

// New starts the worker, the initial query and the subscription watcher. The
// query runs off the startup path so a wpctl exec never delays the first
// frame. Failure leaves the client usable but with no reading: the bar shows
// `vol --` until a query succeeds.
func New() *Client {
	return NewWithOptions(Options{})
}

// NewWithOptions is New with optional behaviour such as disabling structural
// device tracking.
func NewWithOptions(opts Options) *Client {
	ctx, cancel := context.WithCancel(context.Background())
	c := &Client{
		updates:               make(chan struct{}, 1),
		deviceChanges:         make(chan struct{}, 1),
		wake:                  make(chan struct{}, 1),
		deviceWake:            make(chan struct{}, 1),
		disableDeviceTracking: opts.DisableDeviceTracking,
		ctx:                   ctx,
		cancel:                cancel,
	}
	c.startWorkers()
	go c.watch()
	c.requestRefresh()
	return c
}

// startWorkers runs the urgent level worker and, unless disabled, the
// structural device worker. They share the pending queue under pendingMu but
// never wait on each other's subprocesses: a slow pactl list can never delay a
// wpctl volume roundtrip.
func (c *Client) startWorkers() {
	go c.worker()
	if !c.disableDeviceTracking {
		go c.deviceWorker()
	}
}

// Updates fires when the cached volume or mute state changed.
func (c *Client) Updates() <-chan struct{} { return c.updates }

// DeviceChanges signals that TakeDeviceChanges has one or more default sink or
// source switches to report. The first device read only records the baseline,
// so starting the bar never posts a toast.
func (c *Client) DeviceChanges() <-chan struct{} { return c.deviceChanges }

// TakeDeviceChanges returns the newest pending change per kind and clears them.
// A burst coalesces here, so the main loop always reports the final selected
// output and input even when it has not drained the earlier signal yet.
func (c *Client) TakeDeviceChanges() []DeviceChange {
	c.changeMu.Lock()
	defer c.changeMu.Unlock()
	changes := make([]DeviceChange, 0, 2)
	if c.pendingSinkPending {
		changes = append(changes, c.pendingSinkChange)
		c.pendingSinkPending = false
	}
	if c.pendingSourcePending {
		changes = append(changes, c.pendingSourceChange)
		c.pendingSourcePending = false
	}
	return changes
}

// Snapshot returns the default sink's volume percentage, muted flag and whether
// a reading is available.
func (c *Client) Snapshot() (int, bool, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.volume, c.muted, c.ok
}

// SourceSnapshot is Snapshot for the default source.
func (c *Client) SourceSnapshot() (int, bool, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sourceVolume, c.sourceMuted, c.sourceOK
}

// DeviceSnapshot returns the last pactl device list.
func (c *Client) StreamSnapshot() StreamList {
	c.mu.Lock()
	defer c.mu.Unlock()
	return StreamList{
		Streams:   append([]Stream(nil), c.streams...),
		OK:        c.streamsOK,
		Attempted: c.streamsRead,
	}
}

func (c *Client) DeviceSnapshot() Devices {
	c.mu.Lock()
	defer c.mu.Unlock()
	devices := c.devices
	devices.Outputs = append([]Device(nil), c.devices.Outputs...)
	devices.Inputs = append([]Device(nil), c.devices.Inputs...)
	return devices
}

// RequestDevices asks the worker for one pactl device read. The card calls it
// when it opens and when a structural event arrives while it is open.
func (c *Client) RequestDevices() {
	if c.disableDeviceTracking {
		return
	}
	c.pendingMu.Lock()
	c.pendingList = true
	c.pendingMu.Unlock()
	c.signalDeviceWorker()
}

// WatchCard turns the structural part of the pactl stream on while the card is
// open. Turning it on reads the device and stream lists once; turning it off
// stops that work so a closed card costs nothing.
func (c *Client) WatchCard(watch bool) {
	if c.disableDeviceTracking {
		return
	}
	c.pendingMu.Lock()
	changed := c.devicesWatched != watch
	c.devicesWatched = watch
	c.pendingMu.Unlock()
	if watch && changed {
		c.requestRefresh()
		c.RequestDevices()
		c.RequestStreams()
	}
}

// RequestStreams asks the worker for one pactl sink-input read.
func (c *Client) RequestStreams() {
	if c.disableDeviceTracking {
		return
	}
	c.pendingMu.Lock()
	c.pendingStreamList = true
	c.pendingMu.Unlock()
	c.signalDeviceWorker()
}

// SetStreamVolume queues an absolute per-application level. Bursts collapse to
// one pactl call per stream index.
func (c *Client) SetStreamVolume(index, percent int) {
	if c.disableDeviceTracking {
		return
	}
	c.pendingMu.Lock()
	if c.pendingStreams == nil {
		c.pendingStreams = make(map[int]pendingStreamAction)
	}
	action := c.pendingStreams[index]
	action.volume, action.set = clampPercent(percent), true
	c.pendingStreams[index] = action
	c.pendingMu.Unlock()
	c.signalDeviceWorker()
}

// StepStreamVolume applies a wheel step to the cached per-stream level.
func (c *Client) StepStreamVolume(index, notches int) {
	if notches == 0 || c.disableDeviceTracking {
		return
	}
	base, ok := c.cachedStreamVolume(index)
	if !ok {
		return
	}
	c.pendingMu.Lock()
	if c.pendingStreams == nil {
		c.pendingStreams = make(map[int]pendingStreamAction)
	}
	action := c.pendingStreams[index]
	target := base
	if action.set {
		target = action.volume
	}
	action.volume = clampPercent(target + notches*percentPerNotch)
	action.set = true
	c.pendingStreams[index] = action
	c.pendingMu.Unlock()
	c.signalDeviceWorker()
}

// SetStreamMute sets one application stream's mute state explicitly, because a
// toggle against a stale snapshot could invert the wrong way.
func (c *Client) SetStreamMute(index int, muted bool) {
	if c.disableDeviceTracking {
		return
	}
	c.pendingMu.Lock()
	if c.pendingStreams == nil {
		c.pendingStreams = make(map[int]pendingStreamAction)
	}
	action := c.pendingStreams[index]
	action.muted, action.muteSet = muted, true
	c.pendingStreams[index] = action
	c.pendingMu.Unlock()
	c.signalDeviceWorker()
}

func (c *Client) cachedStreamVolume(index int) (int, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, stream := range c.streams {
		if stream.Index == index {
			return stream.Volume, true
		}
	}
	return 0, false
}

func (c *Client) watchingDevices() bool {
	c.pendingMu.Lock()
	defer c.pendingMu.Unlock()
	return c.devicesWatched
}

// SetDefaultDevice selects the default sink or source by its stable node name.
func (c *Client) SetDefaultDevice(name string, kind DeviceKind) {
	if name == "" || c.disableDeviceTracking {
		return
	}
	c.pendingMu.Lock()
	c.pendingDefault = name
	c.pendingDefaultKind = kind
	c.pendingMu.Unlock()
	c.signalWorker()
}

// StepVolume queues n wheel notches, 5% each, positive being louder. The
// worker coalesces notches that arrive together into one set-volume call.
func (c *Client) StepVolume(notches int) {
	if notches == 0 {
		return
	}
	c.pendingMu.Lock()
	if c.pendingSet {
		// A wheel notch over an in-flight slider target adjusts that target
		// instead of overtaking it with a relative step.
		c.pendingVolume = clampPercent(c.pendingVolume + notches*percentPerNotch)
	} else {
		c.pendingSteps = clampNotches(c.pendingSteps + notches)
	}
	c.pendingMu.Unlock()
	c.signalWorker()
}

// SetVolume queues an absolute level in 0-100, as the volume slider reports it.
// A drag sends a value per motion event, but the worker drains the queue into a
// single wpctl call with the last value, so a drag never runs one process per
// pixel. A later absolute level replaces queued steps, and a later step adjusts
// the queued level, so commands keep their arrival order.
func (c *Client) SetVolume(percent int) {
	percent = clampPercent(percent)
	c.pendingMu.Lock()
	c.pendingVolume = percent
	c.pendingSet = true
	c.pendingSteps = 0
	c.pendingMu.Unlock()
	c.signalWorker()
}

func clampPercent(percent int) int {
	if percent < 0 {
		return 0
	}
	if percent > 100 {
		return 100
	}
	return percent
}

// SetSourceVolume is SetVolume for the default source.
func (c *Client) SetSourceVolume(percent int) {
	percent = clampPercent(percent)
	c.pendingMu.Lock()
	c.pendingSourceVolume = percent
	c.pendingSourceSet = true
	c.pendingSourceSteps = 0
	c.pendingMu.Unlock()
	c.signalWorker()
}

// StepSourceVolume is StepVolume for the default source.
func (c *Client) StepSourceVolume(notches int) {
	if notches == 0 {
		return
	}
	c.pendingMu.Lock()
	if c.pendingSourceSet {
		c.pendingSourceVolume = clampPercent(c.pendingSourceVolume + notches*percentPerNotch)
	} else {
		c.pendingSourceSteps = clampNotches(c.pendingSourceSteps + notches)
	}
	c.pendingMu.Unlock()
	c.signalWorker()
}

// ToggleSourceMute queues a mute toggle for the default source.
func (c *Client) ToggleSourceMute() {
	c.pendingMu.Lock()
	c.pendingSourceToggles++
	c.pendingMu.Unlock()
	c.signalWorker()
}

func clampNotches(notches int) int {
	if notches > maxPendingNotches {
		return maxPendingNotches
	}
	if notches < -maxPendingNotches {
		return -maxPendingNotches
	}
	return notches
}

// ToggleMute queues a mute toggle.
func (c *Client) ToggleMute() {
	c.pendingMu.Lock()
	c.pendingToggles++
	c.pendingMu.Unlock()
	c.signalWorker()
}

// Close stops the subscription and kills its child. It is safe to call twice.
func (c *Client) Close() {
	c.closeOnce.Do(func() {
		c.cancel()
		c.cmdMu.Lock()
		cmd := c.cmd
		c.cmdMu.Unlock()
		if cmd != nil && cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	})
}

func (c *Client) closed() bool {
	select {
	case <-c.ctx.Done():
		return true
	default:
		return false
	}
}

func (c *Client) requestRefresh() {
	c.pendingMu.Lock()
	c.pendingRefresh = true
	c.pendingMu.Unlock()
	c.signalWorker()
}

// requestDefaultCheck asks the worker for one device read that also compares
// the default sink and source against the remembered baseline. The server
// change event is the only thing that switches a default outside the bar, and
// it fires for a default change, never for a volume adjustment.
func (c *Client) requestDefaultCheck() {
	if c.disableDeviceTracking {
		return
	}
	c.pendingMu.Lock()
	c.pendingDefaultCheck = true
	c.pendingMu.Unlock()
	c.signalDeviceWorker()
}

// unresolvedDefault reports whether a default switch is still waiting for its
// node to appear in pactl's list after a takeover such as a Bluetooth connect.
func (c *Client) unresolvedDefault() bool {
	c.pendingMu.Lock()
	defer c.pendingMu.Unlock()
	return c.pendingSinkResolve || c.pendingSourceResolve
}

// setDefaultResolve marks one default kind as waiting for its node, or clears
// the wait once compareDefaults has seen it.
func (c *Client) setDefaultResolve(kind DeviceKind, pending bool) {
	c.pendingMu.Lock()
	if kind == SourceDevice {
		c.pendingSourceResolve = pending
	} else {
		c.pendingSinkResolve = pending
	}
	c.pendingMu.Unlock()
}

func (c *Client) signalWorker() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (c *Client) signalDeviceWorker() {
	if c.disableDeviceTracking {
		return
	}
	select {
	case c.deviceWake <- struct{}{}:
	default:
	}
}

// worker runs only the urgent level work: sink and source volume/mute actions
// and the wpctl level query that feeds the bar and the OSD. It runs them in
// arrival order and fetches the new sink level in the same pass, so a volume
// change reaches Updates without waiting for any structural pactl read. The
// device worker owns those reads.
func (c *Client) worker() {
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-c.wake:
		}
		for {
			c.pendingMu.Lock()
			steps, toggles := c.pendingSteps, c.pendingToggles
			volume, set := c.pendingVolume, c.pendingSet
			sourceSteps, sourceToggles := c.pendingSourceSteps, c.pendingSourceToggles
			sourceVolume, sourceSet := c.pendingSourceVolume, c.pendingSourceSet
			defaultName, defaultKind := c.pendingDefault, c.pendingDefaultKind
			refresh := c.pendingRefresh
			watched := c.devicesWatched
			c.pendingSteps, c.pendingToggles, c.pendingSet = 0, 0, false
			c.pendingSourceSteps, c.pendingSourceToggles, c.pendingSourceSet = 0, 0, false
			c.pendingDefault, c.pendingDefaultKind = "", SinkDevice
			c.pendingRefresh = false
			c.pendingMu.Unlock()

			hadSourceAction := sourceSet || sourceSteps != 0 || sourceToggles > 0
			sinkBusy := refresh
			if defaultName != "" {
				c.run("set default", "pactl", defaultCommand(defaultKind), defaultName)
				c.RequestDevices()
				sinkBusy = true
				if defaultKind == SourceDevice {
					hadSourceAction = true
				}
			}
			for ; toggles > 0; toggles-- {
				c.run("toggle mute", "wpctl", "set-mute", defaultSink, "toggle")
				sinkBusy = true
			}
			if set {
				c.run("set volume", "wpctl", "set-volume", defaultSink, fmt.Sprintf("%d%%", volume))
				sinkBusy = true
			} else if steps != 0 {
				c.run("set volume", "wpctl", "set-volume", defaultSink, volumeStepArgument(steps))
				sinkBusy = true
			}
			for ; sourceToggles > 0; sourceToggles-- {
				c.run("toggle source mute", "wpctl", "set-mute", defaultSource, "toggle")
			}
			if sourceSet {
				c.run("set source volume", "wpctl", "set-volume", defaultSource, fmt.Sprintf("%d%%", sourceVolume))
			} else if sourceSteps != 0 {
				c.run("set source volume", "wpctl", "set-volume", defaultSource, volumeStepArgument(sourceSteps))
			}
			// Fetch the sink immediately after its action, before any slow
			// device read can run: the OSD must show the new level at once.
			if sinkBusy {
				c.fetchSink()
			}
			if watched || hadSourceAction {
				c.fetchSource()
			}

			c.pendingMu.Lock()
			more := c.pendingSteps != 0 || c.pendingToggles != 0 || c.pendingSet ||
				c.pendingSourceSteps != 0 || c.pendingSourceToggles != 0 || c.pendingSourceSet ||
				c.pendingDefault != "" || c.pendingRefresh
			c.pendingMu.Unlock()
			if !more {
				break
			}
		}
	}
}

// deviceWorker runs the structural pactl work: the device list and application
// stream list/actions. These can fork several sequential processes, so they
// never share the urgent worker's queue.
func (c *Client) deviceWorker() {
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-c.deviceWake:
		}
		for {
			c.pendingMu.Lock()
			list := c.pendingList
			defaultCheck := c.pendingDefaultCheck
			streamList := c.pendingStreamList
			streamActions := c.pendingStreams
			c.pendingList, c.pendingDefaultCheck, c.pendingStreamList, c.pendingStreams = false, false, false, nil
			c.pendingMu.Unlock()

			if defaultCheck {
				// A server change or a fresh subscription: read the devices so
				// the default comparison runs even while the card is closed.
				list = true
			}
			if list {
				c.listDevices()
			}
			streamBusy := streamList
			for index, action := range streamActions {
				if action.set {
					c.run("set stream volume", "pactl", "set-sink-input-volume",
						strconv.Itoa(index), fmt.Sprintf("%d%%", action.volume))
					streamBusy = true
				}
				if action.muteSet {
					muted := "0"
					if action.muted {
						muted = "1"
					}
					c.run("set stream mute", "pactl", "set-sink-input-mute", strconv.Itoa(index), muted)
					streamBusy = true
				}
			}
			if streamBusy {
				c.listStreams()
			}

			c.pendingMu.Lock()
			more := c.pendingList || c.pendingDefaultCheck ||
				c.pendingStreamList || len(c.pendingStreams) != 0
			c.pendingMu.Unlock()
			if !more {
				break
			}
		}
	}
}

func volumeStepArgument(notches int) string {
	percent := notches * percentPerNotch
	if percent < 0 {
		return fmt.Sprintf("%d%%-", -percent)
	}
	return fmt.Sprintf("%d%%+", percent)
}

func defaultCommand(kind DeviceKind) string {
	if kind == SourceDevice {
		return "set-default-source"
	}
	return "set-default-sink"
}

// fetchSink queries the default sink and signals only when the cached level or
// mute state changed. Only the urgent worker calls it, so the last query wins.
func (c *Client) fetchSink() {
	volume, muted, err := c.query(defaultSink)
	if err != nil {
		if c.closed() {
			return
		}
		c.logQuery(err)
		c.mu.Lock()
		wasOK := c.ok
		c.ok = false
		c.mu.Unlock()
		if wasOK {
			c.signal()
		}
		return
	}
	c.clearQueryLog()
	c.mu.Lock()
	changed := !c.ok || c.volume != volume || c.muted != muted
	c.volume, c.muted, c.ok = volume, muted, true
	c.mu.Unlock()
	if changed {
		c.signal()
	}
}

func (c *Client) fetchSource() {
	volume, muted, err := c.query(defaultSource)
	if err != nil {
		if c.closed() {
			return
		}
		c.logQuery(err)
		c.mu.Lock()
		wasOK := c.sourceOK
		c.sourceOK = false
		c.mu.Unlock()
		if wasOK {
			c.signal()
		}
		return
	}
	c.clearQueryLog()
	c.mu.Lock()
	changed := !c.sourceOK || c.sourceVolume != volume || c.sourceMuted != muted
	c.sourceVolume, c.sourceMuted, c.sourceOK = volume, muted, true
	c.mu.Unlock()
	if changed {
		c.signal()
	}
}

func (c *Client) signal() {
	select {
	case c.updates <- struct{}{}:
	default:
	}
}

// audioCommand builds every pactl and wpctl child with a forced C locale.
// pactl localizes its subscribe events and wpctl its "Volume:" line, while
// every parser here matches the English strings.
func audioCommand(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = audioCommandEnv()
	return cmd
}

// audioCommandEnv returns the process environment with exactly one LC_ALL=C.
// Any inherited LC_ALL is dropped first because a duplicate name could win over
// the appended value.
func audioCommandEnv() []string {
	env := os.Environ()
	filtered := make([]string, 0, len(env)+1)
	for _, entry := range env {
		if key, _, _ := strings.Cut(entry, "="); key == "LC_ALL" {
			continue
		}
		filtered = append(filtered, entry)
	}
	return append(filtered, "LC_ALL=C")
}

func (c *Client) query(target string) (int, bool, error) {
	ctx, cancel := context.WithTimeout(c.ctx, commandTimeout)
	defer cancel()
	out, err := audioCommand(ctx, "wpctl", "get-volume", target).Output()
	if err != nil {
		return 0, false, fmt.Errorf("wpctl get-volume: %w", err)
	}
	return parseWpctlOutput(string(out))
}

func (c *Client) run(action, name string, args ...string) {
	ctx, cancel := context.WithTimeout(c.ctx, commandTimeout)
	defer cancel()
	if err := audioCommand(ctx, name, args...).Run(); err != nil && !c.closed() {
		c.logAction(action, err)
	}
}

// parseWpctlOutput reads `Volume: 0.85` or `Volume: 0.85 [MUTED]`.
func parseWpctlOutput(out string) (int, bool, error) {
	fields := strings.Fields(strings.TrimSpace(out))
	if len(fields) < 2 || fields[0] != "Volume:" {
		return 0, false, fmt.Errorf("wpctl get-volume: unexpected output %q", strings.TrimSpace(out))
	}
	fraction, err := strconv.ParseFloat(fields[1], 64)
	if err != nil {
		return 0, false, fmt.Errorf("wpctl get-volume: %w", err)
	}
	muted := len(fields) > 2 && fields[2] == "[MUTED]"
	return int(math.Round(fraction * 100)), muted, nil
}

// isLevelChange reports whether a pactl subscribe line warrants a fresh level
// query. Sink and source volume, mute and default changes all qualify; server
// changes cover a default switch.
func isLevelChange(line string) bool {
	const prefix = "Event 'change' on "
	if !strings.HasPrefix(line, prefix) {
		return false
	}
	target := strings.TrimPrefix(line, prefix)
	return strings.HasPrefix(target, "server") ||
		strings.HasPrefix(target, "sink #") ||
		strings.HasPrefix(target, "source #") ||
		target == "sink" || target == "source"
}

// isServerChange reports whether pactl announced a server-level change. The
// server event is what a default sink or source switch produces; a plain
// volume adjustment only reports the sink, source or stream node and must not
// trigger a device read.
func isServerChange(line string) bool {
	const prefix = "Event 'change' on server"
	if !strings.HasPrefix(line, prefix) {
		return false
	}
	rest := strings.TrimPrefix(line, prefix)
	return rest == "" || strings.HasPrefix(rest, " #")
}

// isSourceLevelChange reports a change to a source node. The bar label only
// needs the sink, so these events are ignored while the card is closed.
func isSourceLevelChange(line string) bool {
	const prefix = "Event 'change' on "
	if !strings.HasPrefix(line, prefix) {
		return false
	}
	target := strings.TrimPrefix(line, prefix)
	return target == "source" || strings.HasPrefix(target, "source #")
}

// shouldRefreshLevel filters source-level events while the card is closed. The
// sink label still follows every sink/server event.
func shouldRefreshLevel(line string, watching bool) bool {
	if !isLevelChange(line) {
		return false
	}
	return watching || !isSourceLevelChange(line)
}

// isDeviceChange is the structural subset: a node appeared, disappeared, a card
// changed or the server's default changed. Plain volume changes are excluded so
// dragging a slider does not re-read the whole device list.
func isDeviceChange(line string) bool {
	const prefix = "Event '"
	if !strings.HasPrefix(line, prefix) {
		return false
	}
	rest := strings.TrimPrefix(line, prefix)
	quote := strings.Index(rest, "' on ")
	if quote < 0 {
		return false
	}
	kind, target := rest[:quote], rest[quote+len("' on "):]
	switch kind {
	case "new", "remove":
		return target == "sink" || strings.HasPrefix(target, "sink #") ||
			target == "source" || strings.HasPrefix(target, "source #") ||
			strings.HasPrefix(target, "card")
	case "change":
		return strings.HasPrefix(target, "server") || strings.HasPrefix(target, "card")
	}
	return false
}

// isDefaultResolveEvent reports whether a pactl line could mean the node behind
// an unresolved default has just settled. Structural node events qualify, and
// so does a plain change on a node, because a takeover can appear as either.
func isDefaultResolveEvent(line string) bool {
	const prefix = "Event '"
	if !strings.HasPrefix(line, prefix) {
		return false
	}
	rest := strings.TrimPrefix(line, prefix)
	quote := strings.Index(rest, "' on ")
	if quote < 0 {
		return false
	}
	kind, target := rest[:quote], rest[quote+len("' on "):]
	switch kind {
	case "new", "remove":
		return isNodeTarget(target)
	case "change":
		return isNodeTarget(target) || strings.HasPrefix(target, "card")
	}
	return false
}

func isNodeTarget(target string) bool {
	return target == "sink" || strings.HasPrefix(target, "sink #") ||
		target == "source" || strings.HasPrefix(target, "source #")
}

// watch keeps pactl subscribe alive, backing off from 1 s to 30 s when it
// exits. Each attempt that starts successfully refreshes the cached state, so
// a query that ran before PipeWire was ready cannot leave the bar on `vol --`.
func (c *Client) watch() {
	backoff := minBackoff
	for {
		startedAt := time.Now()
		err := c.subscribe()
		if c.closed() {
			return
		}
		if err != nil {
			c.logSubscribe(err)
		} else {
			c.clearSubscribeLog()
		}
		if time.Since(startedAt) >= stableAfter {
			backoff = minBackoff
		}
		select {
		case <-time.After(backoff):
		case <-c.ctx.Done():
			return
		}
		if backoff < maxBackoff {
			backoff *= 2
			if backoff > maxBackoff {
				backoff = maxBackoff
			}
		}
	}
}

// subscribe runs one pactl subscribe child and queues a query on sink or server
// changes. Everything else its stream reports (clients, sink inputs, sources)
// is read and discarded.
func (c *Client) subscribe() error {
	cmd := audioCommand(c.ctx, "pactl", "subscribe")
	cmd.Stderr = io.Discard
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("pactl subscribe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("pactl subscribe: %w", err)
	}
	c.cmdMu.Lock()
	c.cmd = cmd
	c.cmdMu.Unlock()
	defer func() {
		c.cmdMu.Lock()
		if c.cmd == cmd {
			c.cmd = nil
		}
		c.cmdMu.Unlock()
	}()

	// The stream is live now, so the sink can be read even if the startup
	// query ran before PipeWire was ready. This is also the silent baseline
	// device read: the first successful list never posts a toast.
	c.requestRefresh()
	if !c.disableDeviceTracking {
		c.requestDefaultCheck()
	}

	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		c.handleSubscriptionLine(scanner.Text())
	}
	if err := cmd.Wait(); err != nil {
		if c.closed() {
			return nil
		}
		return fmt.Errorf("pactl subscribe: %w", err)
	}
	if c.closed() {
		return nil
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("pactl subscribe: %w", err)
	}
	return errors.New("pactl subscribe: stream ended")
}

// handleSubscriptionLine routes one pactl subscribe line to the queued work.
// A server change always asks for a device check, so an external default switch
// notifies even while the card is closed. While a default is unresolved, a node
// or card event retries the check so a slow takeover is picked up as soon as
// its node appears. Volume and stream events only refresh the level or the open
// card's lists and never read the device list.
func (c *Client) handleSubscriptionLine(line string) {
	if !c.disableDeviceTracking {
		if isServerChange(line) || (c.unresolvedDefault() && isDefaultResolveEvent(line)) {
			c.requestDefaultCheck()
		}
	}
	if shouldRefreshLevel(line, c.watchingDevices()) {
		c.requestRefresh()
	}
	if c.watchingDevices() {
		if isStreamChange(line) {
			c.RequestStreams()
		}
		if isDeviceChange(line) {
			c.RequestDevices()
		}
	}
}

func (c *Client) logSubscribe(err error) {
	c.logMu.Lock()
	defer c.logMu.Unlock()
	if c.lastSubscribe == err.Error() {
		return
	}
	c.lastSubscribe = err.Error()
	log.Printf("obar: audio: %v (retrying with backoff)", err)
}

func (c *Client) clearSubscribeLog() {
	c.logMu.Lock()
	c.lastSubscribe = ""
	c.logMu.Unlock()
}

func (c *Client) logQuery(err error) {
	c.logMu.Lock()
	defer c.logMu.Unlock()
	if c.lastQuery == err.Error() {
		return
	}
	c.lastQuery = err.Error()
	log.Printf("obar: audio: %v", err)
}

func (c *Client) clearQueryLog() {
	c.logMu.Lock()
	c.lastQuery = ""
	c.logMu.Unlock()
}

func (c *Client) logAction(action string, err error) {
	c.logMu.Lock()
	defer c.logMu.Unlock()
	message := action + ": " + err.Error()
	if c.lastAction == message {
		return
	}
	c.lastAction = message
	log.Printf("obar: audio: %v", message)
}

func (c *Client) logDevices(err error) {
	c.logMu.Lock()
	defer c.logMu.Unlock()
	if err == nil || c.lastDevices == err.Error() {
		return
	}
	c.lastDevices = err.Error()
	log.Printf("obar: audio: %v", err)
}

func (c *Client) clearDevicesLog() {
	c.logMu.Lock()
	c.lastDevices = ""
	c.logMu.Unlock()
}

func (c *Client) logStreams(err error) {
	c.logMu.Lock()
	defer c.logMu.Unlock()
	if err == nil || c.lastStreams == err.Error() {
		return
	}
	c.lastStreams = err.Error()
	log.Printf("obar: audio: %v", err)
}

func (c *Client) clearStreamsLog() {
	c.logMu.Lock()
	c.lastStreams = ""
	c.logMu.Unlock()
}
