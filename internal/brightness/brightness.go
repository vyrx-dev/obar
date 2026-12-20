// Package brightness watches the internal panel's backlight through sysfs and
// reports percentage changes without polling. It picks the backlight device
// with the largest max_brightness, seeds the current value, then blocks in
// poll(2) on actual_brightness; the kernel's sysfs_notify wakes it when the
// brightness changes, and only a changed rounded percentage is emitted.
package brightness

import (
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/sys/unix"
)

// sysfsRoot is the kernel's backlight class. Discovery is overridable so tests
// can use a temp directory instead of touching /sys.
const sysfsRoot = "/sys/class/backlight"

// ErrUnavailable reports that no readable backlight device was found.
var ErrUnavailable = errors.New("no backlight device")

// Device is the selected backlight and the attribute poll watches.
type Device struct {
	Dir       string
	Max       int64
	ValuePath string
}

// Discover scans root for backlight devices and keeps the one with the largest
// positive max_brightness, preferring actual_brightness over brightness for the
// watched value. A device with neither readable value is skipped.
func Discover(root string) (Device, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return Device{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	best := Device{}
	for _, entry := range entries {
		dir := filepath.Join(root, entry.Name())
		max, err := readValue(filepath.Join(dir, "max_brightness"))
		if err != nil || max <= 0 {
			continue
		}
		valuePath := ""
		for _, name := range []string{"actual_brightness", "brightness"} {
			path := filepath.Join(dir, name)
			if _, err := readValue(path); err == nil {
				valuePath = path
				break
			}
		}
		if valuePath == "" {
			continue
		}
		if max > best.Max {
			best = Device{Dir: dir, Max: max, ValuePath: valuePath}
		}
	}
	if best.Max <= 0 {
		return Device{}, fmt.Errorf("%w under %s", ErrUnavailable, root)
	}
	return best, nil
}

// Percent converts a raw backlight value to a rounded 0-100 percentage.
func Percent(actual, max int64) int {
	if max <= 0 {
		return 0
	}
	percent := int(math.Round(float64(actual) * 100 / float64(max)))
	if percent < 0 {
		return 0
	}
	if percent > 100 {
		return 100
	}
	return percent
}

func readValue(path string) (int64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return parseValue(data)
}

func parseValue(data []byte) (int64, error) {
	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return 0, errors.New("empty backlight value")
	}
	return strconv.ParseInt(fields[0], 10, 64)
}

// Always read the watched attribute to clear the sysfs notification. Some
// drivers map the requested level to a nonlinear hardware value, so use
// brightness for the percentage when available, matching brightnessctl.
func readPercent(file *os.File, max int64) (int, error) {
	buf := make([]byte, 64)
	n, err := file.ReadAt(buf, 0)
	if err != nil && (!errors.Is(err, io.EOF) || n <= 0) {
		return 0, err
	}
	value, err := parseValue(buf[:n])
	if err != nil {
		return 0, err
	}
	if filepath.Base(file.Name()) == "actual_brightness" {
		if level, err := readValue(filepath.Join(filepath.Dir(file.Name()), "brightness")); err == nil && level >= 0 && level <= max {
			value = level
		}
	}
	return Percent(value, max), nil
}

// Client owns the backlight descriptor and one poll goroutine for the whole
// session. There is no timer and no subprocess; a closed or removed device
// disables brightness feedback for the rest of the run.
type Client struct {
	updates chan int

	stopRead  int
	stopWrite int
	// pipeMu makes Close and the run goroutine share one owner of the stop
	// pipe, so a wake can never write to a descriptor run already closed (and
	// possibly recycled by another open).
	pipeMu    sync.Mutex
	stop      chan struct{}
	done      chan struct{}
	started   bool
	closeOnce sync.Once

	logMu     sync.Mutex
	lastError string
}

// New starts the sysfs watch. A missing or unreadable backlight logs once,
// closes the update stream and leaves the rest of the bar running.
func New() *Client { return newClient(sysfsRoot) }

func newClient(root string) *Client {
	c := &Client{
		updates:   make(chan int, 4),
		stopRead:  -1,
		stopWrite: -1,
		stop:      make(chan struct{}),
		done:      make(chan struct{}),
	}
	device, err := Discover(root)
	if err != nil {
		c.logError(err)
		close(c.updates)
		return c
	}
	var pipe [2]int
	if err := unix.Pipe2(pipe[:], unix.O_CLOEXEC|unix.O_NONBLOCK); err != nil {
		c.logError(fmt.Errorf("stop pipe: %w", err))
		close(c.updates)
		return c
	}
	file, err := os.Open(device.ValuePath)
	if err != nil {
		unix.Close(pipe[0])
		unix.Close(pipe[1])
		c.logError(fmt.Errorf("open %s: %w", device.ValuePath, err))
		close(c.updates)
		return c
	}
	// The first read seeds the baseline and clears any readiness the attribute
	// reported at open, so the first real change is the first emission.
	baseline, err := readPercent(file, device.Max)
	if err != nil {
		_ = file.Close()
		unix.Close(pipe[0])
		unix.Close(pipe[1])
		c.logError(fmt.Errorf("read %s: %w", device.ValuePath, err))
		close(c.updates)
		return c
	}
	c.stopRead, c.stopWrite = pipe[0], pipe[1]
	c.started = true
	go c.run(file, device.Max, baseline)
	return c
}

// Updates emits rounded percentages after the initial value. The channel closes
// when the watch ends.
func (c *Client) Updates() <-chan int { return c.updates }

// Close interrupts poll and waits for the watcher. It is safe to call twice.
func (c *Client) Close() {
	c.closeOnce.Do(func() {
		c.wakeStop()
		close(c.stop)
		if c.started {
			<-c.done
		}
	})
}

// wakeStop writes the stop byte only while run still owns the pipe.
func (c *Client) wakeStop() {
	c.pipeMu.Lock()
	defer c.pipeMu.Unlock()
	if c.stopWrite >= 0 {
		_, _ = unix.Write(c.stopWrite, []byte{0})
	}
}

// closeStopPipe closes both ends exactly once and marks them gone before the
// descriptors can be reused. run calls it before it closes done, so a Close
// that runs concurrently either writes first or is skipped.
func (c *Client) closeStopPipe() {
	c.pipeMu.Lock()
	defer c.pipeMu.Unlock()
	if c.stopWrite >= 0 {
		unix.Close(c.stopWrite)
		c.stopWrite = -1
	}
	if c.stopRead >= 0 {
		unix.Close(c.stopRead)
		c.stopRead = -1
	}
}

// On sysfs a normal value change sets both POLLPRI and POLLERR.
func pollReady(events int16) (ready, gone bool) {
	if events&(unix.POLLHUP|unix.POLLNVAL) != 0 {
		return false, true
	}
	if events&unix.POLLPRI != 0 {
		return true, false
	}
	return false, events&unix.POLLERR != 0
}

func (c *Client) run(file *os.File, max int64, baseline int) {
	defer close(c.done)
	defer close(c.updates)
	defer file.Close()
	defer c.closeStopPipe()

	last := baseline
	polled := []unix.PollFd{
		{Fd: int32(file.Fd()), Events: unix.POLLPRI},
		{Fd: int32(c.stopRead), Events: unix.POLLIN},
	}
	for {
		_, err := unix.Poll(polled, -1)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			c.logError(fmt.Errorf("poll: %w", err))
			return
		}
		if polled[1].Revents != 0 {
			return
		}
		ready, gone := pollReady(polled[0].Revents)
		if gone {
			c.logError(errors.New("backlight device went away"))
			return
		}
		if !ready {
			continue
		}
		percent, err := readPercent(file, max)
		if err != nil {
			c.logError(fmt.Errorf("read: %w", err))
			return
		}
		if percent == last {
			continue
		}
		last = percent
		select {
		case c.updates <- percent:
		case <-c.stop:
			return
		}
	}
}

// logError keeps a missing device or a dead watch to one line per distinct
// failure, like the bar's other optional sources.
func (c *Client) logError(err error) {
	c.logMu.Lock()
	defer c.logMu.Unlock()
	if c.lastError == err.Error() {
		return
	}
	c.lastError = err.Error()
	log.Printf("obar: brightness: %v", err)
}
