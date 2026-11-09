// Package nixupdate reports how many whole days have passed since
// /etc/nixos/flake.lock was last written, which is when the owner last ran
// `nix flake update`. It reproduces the output of the owner's
// last-updated-nix script: <7 days ok, 7-13 warning, 14+ critical, missing
// file shown as "?" and treated as critical.
package nixupdate

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// refreshInterval matches the owner's Waybar interval of 1800 s. It is only a
// safety net: the day count changes at midnight and inotify covers the file
// itself, so an idle bar never sees a wakeup from this package except this one.
const refreshInterval = 30 * time.Minute

// watchRetryDelay is the first tick when the initial watch could not be armed,
// so a directory that appears late is picked up without waiting half an hour.
const watchRetryDelay = time.Second

// Status is the displayed state: the whole days since the last flake update, or
// Missing when the file is not there.
type Status struct {
	Days    int
	Missing bool
}

// Class is the styling class the owner's script assigns to a day count.
type Class int

const (
	ClassOK Class = iota
	ClassWarning
	ClassCritical
)

func (s Status) Class() Class {
	switch {
	case s.Missing, s.Days >= 14:
		return ClassCritical
	case s.Days >= 7:
		return ClassWarning
	default:
		return ClassOK
	}
}

// Client caches the status of one flake.lock and signals Updates when the day
// count or the file's presence actually changed.
type Client struct {
	path string
	dir  string
	name string

	updates chan struct{}

	mu     sync.Mutex
	status Status

	// inotifyFd is -1 when the kernel has no inotify; the ticker then carries
	// every refresh. stopRead/stopWrite form a pipe that Close writes to, so a
	// blocked poll returns without the watcher touching the inotify descriptor.
	inotifyFd int
	stopRead  int
	stopWrite int

	// watching and watchDescriptor are only touched by the run goroutine after
	// New hands over. The descriptor lets stale events from a watch the kernel
	// dropped during a directory replacement be ignored.
	watching        bool
	watchDescriptor int

	logMu     sync.Mutex
	lastError string

	stop      chan struct{}
	done      chan struct{}
	closeOnce sync.Once
}

// New reads the file once and starts watching its directory. path is normally
// /etc/nixos/flake.lock.
func New(path string) *Client {
	c := &Client{
		path:            path,
		dir:             filepath.Dir(path),
		name:            filepath.Base(path),
		updates:         make(chan struct{}, 1),
		inotifyFd:       -1,
		stopRead:        -1,
		stopWrite:       -1,
		watchDescriptor: -1,
		stop:            make(chan struct{}),
		done:            make(chan struct{}),
	}
	c.status = readStatus(path, time.Now())
	c.startWatcher()
	// The file may have changed between the stat above and the watch being
	// armed; that window would otherwise stay wrong until the 30 minute tick.
	c.refresh()
	go c.run()
	return c
}

// Updates fires when the days since the last update, or the file's absence,
// changed.
func (c *Client) Updates() <-chan struct{} { return c.updates }

// Snapshot returns the cached status.
func (c *Client) Snapshot() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.status
}

// Close stops the watcher and waits for it to exit.
func (c *Client) Close() {
	c.closeOnce.Do(func() {
		if c.stopWrite >= 0 {
			_, _ = unix.Write(c.stopWrite, []byte{0})
		}
		close(c.stop)
		<-c.done
	})
}

func readStatus(path string, now time.Time) Status {
	info, err := os.Stat(path)
	if err != nil {
		return Status{Missing: true}
	}
	return Status{Days: daysSince(now, info.ModTime())}
}

// daysSince truncates towards zero like the script's shell integer division.
// The script works in whole seconds, so 8.49 days is 8d.
func daysSince(now, modified time.Time) int {
	return int((now.Unix() - modified.Unix()) / 86400)
}

// startWatcher creates the inotify instance and the stop pipe. A failure here
// leaves the ticker as the only refresh path.
func (c *Client) startWatcher() {
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		c.logWatcherError(fmt.Errorf("inotify unavailable: %w", err))
		return
	}
	var pipe [2]int
	if err := unix.Pipe2(pipe[:], unix.O_CLOEXEC|unix.O_NONBLOCK); err != nil {
		c.logWatcherError(fmt.Errorf("inotify stop pipe: %w", err))
		unix.Close(fd)
		return
	}
	c.inotifyFd, c.stopRead, c.stopWrite = fd, pipe[0], pipe[1]
	c.ensureWatch()
}

// watchMask covers every way flake.lock or its directory can be rewritten:
// in-place writes, utimes, and an editor or `nix flake update` replacing the
// file by rename.
const watchMask = unix.IN_MODIFY | unix.IN_ATTRIB | unix.IN_CLOSE_WRITE |
	unix.IN_CREATE | unix.IN_MOVED_TO | unix.IN_MOVED_FROM | unix.IN_DELETE |
	unix.IN_DELETE_SELF | unix.IN_MOVE_SELF | unix.IN_ONLYDIR

// ensureWatch (re)adds the directory watch. The kernel drops a watch when the
// directory is removed or replaced, so it is retried after every tick.
func (c *Client) ensureWatch() {
	if c.inotifyFd < 0 || c.watching {
		return
	}
	descriptor, err := unix.InotifyAddWatch(c.inotifyFd, c.dir, watchMask)
	if err != nil {
		c.logWatcherError(fmt.Errorf("watch %s: %w", c.dir, err))
		return
	}
	c.watchDescriptor = descriptor
	c.watching = true
	c.clearWatcherError()
}

func (c *Client) dropWatch() {
	c.watching = false
	c.watchDescriptor = -1
}

// recoverWatch retries a watch the kernel dropped. The directory may be
// mid-replacement, so a few one-second retries usually catch it; the 30 minute
// tick is the last resort. Close interrupts the wait.
func (c *Client) recoverWatch() {
	for attempt := 0; attempt < 5 && !c.watching && c.inotifyFd >= 0; attempt++ {
		c.ensureWatch()
		if c.watching {
			return
		}
		if !c.waitForTick(time.Now().Add(time.Second)) {
			return
		}
	}
}

func (c *Client) run() {
	defer close(c.done)
	defer c.closeDescriptors()

	next := time.Now().Add(refreshInterval)
	if c.inotifyFd >= 0 && !c.watching {
		// The initial watch did not arm; try again on a short first tick.
		next = time.Now().Add(watchRetryDelay)
	}
	for {
		if c.inotifyFd < 0 {
			if !c.waitForTick(next) {
				return
			}
			c.refresh()
			next = time.Now().Add(refreshInterval)
			continue
		}

		polled := []unix.PollFd{
			{Fd: int32(c.inotifyFd), Events: unix.POLLIN},
			{Fd: int32(c.stopRead), Events: unix.POLLIN},
		}
		timeout := int(time.Until(next).Milliseconds())
		if timeout < 0 {
			timeout = 0
		}
		n, err := unix.Poll(polled, timeout)
		switch {
		case err == unix.EINTR:
			continue
		case err != nil:
			c.logWatcherError(fmt.Errorf("poll: %w", err))
			if !c.waitForTick(next) {
				return
			}
			c.refresh()
			next = time.Now().Add(refreshInterval)
			continue
		}

		if polled[1].Revents != 0 {
			return
		}
		if n == 0 {
			c.refresh()
			c.ensureWatch()
			next = time.Now().Add(refreshInterval)
			continue
		}
		if polled[0].Revents&unix.POLLIN != 0 {
			refresh, watchLost := c.readEvents()
			if watchLost {
				c.dropWatch()
				c.recoverWatch()
				refresh = true
			}
			if refresh {
				c.refresh()
			}
		}
		if polled[0].Revents&(unix.POLLERR|unix.POLLHUP|unix.POLLNVAL) != 0 {
			c.dropWatch()
			c.recoverWatch()
			c.refresh()
		}
	}
}

// waitForTick blocks until deadline or Close, and returns false when the client
// is closing. It carries the ticker-only mode and the watch recovery retries.
func (c *Client) waitForTick(deadline time.Time) bool {
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-c.stop:
		return false
	}
}

// closeDescriptors is deferred from run, so the fds are closed exactly once and
// only after the loop can no longer use them. The fields keep their values: only
// the run goroutine and Close read them, and Close reads them before waking this
// goroutine.
func (c *Client) closeDescriptors() {
	if c.inotifyFd >= 0 {
		unix.Close(c.inotifyFd)
	}
	if c.stopRead >= 0 {
		unix.Close(c.stopRead)
	}
	if c.stopWrite >= 0 {
		unix.Close(c.stopWrite)
	}
}

// readEvents drains the inotify queue and reports whether anything the label
// depends on happened, plus whether the kernel dropped the watch. refresh
// re-stats and filters out changes that do not move the day count.
func (c *Client) readEvents() (refresh, watchLost bool) {
	buf := make([]byte, 4096)
	for {
		n, err := unix.Read(c.inotifyFd, buf)
		if err == unix.EAGAIN || err == unix.EINTR {
			return refresh, watchLost
		}
		if err != nil {
			c.logWatcherError(fmt.Errorf("read: %w", err))
			return true, true
		}
		if n <= 0 {
			return refresh, watchLost
		}
		for offset := 0; offset+unix.SizeofInotifyEvent <= n; {
			// The kernel writes this struct; x/sys has no decoder for it.
			event := (*unix.InotifyEvent)(unsafe.Pointer(&buf[offset]))
			length := int(event.Len)
			nameEnd := offset + unix.SizeofInotifyEvent + length
			if length < 0 || nameEnd > n {
				return true, watchLost
			}
			name := string(trimNul(buf[offset+unix.SizeofInotifyEvent : nameEnd]))
			offset = nameEnd

			switch {
			case event.Mask&unix.IN_Q_OVERFLOW != 0:
				refresh = true
			case int(event.Wd) != c.watchDescriptor:
				// Queued for a watch that was already dropped and replaced.
			case event.Mask&unix.IN_IGNORED != 0:
				watchLost = true
				refresh = true
			case event.Mask&(unix.IN_DELETE_SELF|unix.IN_MOVE_SELF|unix.IN_UNMOUNT) != 0:
				watchLost = true
				refresh = true
			case event.Mask&unix.IN_ISDIR != 0:
			case name == c.name:
				refresh = true
			}
		}
	}
}

func trimNul(name []byte) []byte {
	for len(name) > 0 && name[len(name)-1] == 0 {
		name = name[:len(name)-1]
	}
	return name
}

// refresh re-stats the file and signals only on a visible change, so touching
// the file inside one day never repaints the bar.
func (c *Client) refresh() {
	status := readStatus(c.path, time.Now())
	c.mu.Lock()
	changed := status != c.status
	c.status = status
	c.mu.Unlock()
	if changed {
		select {
		case c.updates <- struct{}{}:
		default:
		}
	}
}

// logWatcherError logs once per distinct failure; a flapping watch stays quiet
// until it recovers and fails again.
func (c *Client) logWatcherError(err error) {
	c.logMu.Lock()
	defer c.logMu.Unlock()
	if c.lastError == err.Error() {
		return
	}
	c.lastError = err.Error()
	log.Printf("obar: nix update: %v", err)
}

func (c *Client) clearWatcherError() {
	c.logMu.Lock()
	c.lastError = ""
	c.logMu.Unlock()
}
