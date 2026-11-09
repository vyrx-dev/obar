// Package audio reads the default sink volume from PipeWire through wpctl and
// follows changes through pactl's subscription stream.
package audio

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

const defaultSink = "@DEFAULT_AUDIO_SINK@"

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

// Client caches the default sink's volume and mute state and signals Updates
// when either actually changes. One worker goroutine runs every wpctl call, so
// actions and queries cannot race and a burst of scroll notches becomes a
// single set-volume call. While pactl subscribe is connected there is no timer,
// so an idle bar stays idle.
type Client struct {
	mu     sync.Mutex
	volume int
	muted  bool
	ok     bool

	updates chan struct{}

	ctx       context.Context
	cancel    context.CancelFunc
	closeOnce sync.Once

	// pendingMu guards the work the worker consumes. The pointer handler and
	// the subscription reader only touch these fields, so neither can block on
	// a subprocess.
	pendingMu      sync.Mutex
	pendingSteps   int
	pendingToggles int
	pendingRefresh bool
	wake           chan struct{}

	cmdMu sync.Mutex
	cmd   *exec.Cmd

	logMu         sync.Mutex
	lastSubscribe string
	lastQuery     string
	lastAction    string
}

// New starts the worker, the initial query and the subscription watcher. The
// query runs off the startup path so a wpctl exec never delays the first
// frame. Failure leaves the client usable but with no reading: the bar shows
// `vol --` until a query succeeds.
func New() *Client {
	ctx, cancel := context.WithCancel(context.Background())
	c := &Client{
		updates: make(chan struct{}, 1),
		wake:    make(chan struct{}, 1),
		ctx:     ctx,
		cancel:  cancel,
	}
	go c.worker()
	go c.watch()
	c.requestRefresh()
	return c
}

// Updates fires when the cached volume or mute state changed.
func (c *Client) Updates() <-chan struct{} { return c.updates }

// Snapshot returns the volume percentage, the muted flag and whether a reading
// is available.
func (c *Client) Snapshot() (int, bool, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.volume, c.muted, c.ok
}

// StepVolume queues n wheel notches, 5% each, positive being louder. The
// worker coalesces notches that arrive together into one set-volume call.
func (c *Client) StepVolume(notches int) {
	if notches == 0 {
		return
	}
	c.pendingMu.Lock()
	c.pendingSteps += notches
	if c.pendingSteps > maxPendingNotches {
		c.pendingSteps = maxPendingNotches
	}
	if c.pendingSteps < -maxPendingNotches {
		c.pendingSteps = -maxPendingNotches
	}
	c.pendingMu.Unlock()
	c.signalWorker()
}

// ToggleMute queues a mute toggle.
func (c *Client) ToggleMute() {
	c.pendingMu.Lock()
	c.pendingToggles++
	c.pendingMu.Unlock()
	c.signalWorker()
}

// OpenMixer launches the owner's mixer in a terminal. Its exit status is not a
// failure: closing the terminal is the normal way to dismiss it.
func (c *Client) OpenMixer() {
	go func() {
		cmd := exec.Command("foot", "-e", "wiremix")
		if err := cmd.Start(); err != nil {
			c.logAction("open mixer", err)
			return
		}
		_ = cmd.Wait()
	}()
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

func (c *Client) signalWorker() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// worker is the only goroutine that runs wpctl. Everything queued while it was
// busy is coalesced into the next pass, and the refresh after the actions makes
// the cached state match what the sink ended up with.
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
			refresh := c.pendingRefresh
			c.pendingSteps, c.pendingToggles, c.pendingRefresh = 0, 0, false
			c.pendingMu.Unlock()

			busy := refresh
			for ; toggles > 0; toggles-- {
				c.run("toggle mute", "wpctl", "set-mute", defaultSink, "toggle")
				busy = true
			}
			if steps != 0 {
				c.run("set volume", "wpctl", "set-volume", defaultSink, volumeStepArgument(steps))
				busy = true
			}
			if busy {
				c.fetch()
			}

			c.pendingMu.Lock()
			more := c.pendingSteps != 0 || c.pendingToggles != 0 || c.pendingRefresh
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

// fetch queries the default sink and signals only on a real change of the
// displayed state. Only the worker calls it, so the last query always wins.
func (c *Client) fetch() {
	volume, muted, err := c.query()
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

func (c *Client) signal() {
	select {
	case c.updates <- struct{}{}:
	default:
	}
}

func (c *Client) query() (int, bool, error) {
	ctx, cancel := context.WithTimeout(c.ctx, commandTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "wpctl", "get-volume", defaultSink).Output()
	if err != nil {
		return 0, false, fmt.Errorf("wpctl get-volume: %w", err)
	}
	return parseWpctlOutput(string(out))
}

func (c *Client) run(action, name string, args ...string) {
	ctx, cancel := context.WithTimeout(c.ctx, commandTimeout)
	defer cancel()
	if err := exec.CommandContext(ctx, name, args...).Run(); err != nil && !c.closed() {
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

// isSinkChange reports whether a pactl subscribe line warrants a fresh query.
// Only the default sink's own changes and server-level changes (default sink
// switches) can alter the label.
func isSinkChange(line string) bool {
	const prefix = "Event 'change' on "
	if !strings.HasPrefix(line, prefix) {
		return false
	}
	target := strings.TrimPrefix(line, prefix)
	return strings.HasPrefix(target, "server") ||
		strings.HasPrefix(target, "sink #") ||
		target == "sink"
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
	cmd := exec.CommandContext(c.ctx, "pactl", "subscribe")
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
	// query ran before PipeWire was ready.
	c.requestRefresh()

	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		if isSinkChange(scanner.Text()) {
			c.requestRefresh()
		}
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
