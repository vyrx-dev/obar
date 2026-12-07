// Package lastupdate reports how many whole days have passed since a host's
// last real package upgrade. It detects the distribution once, then reads the
// authoritative package-manager log for that family: NixOS delegates to the
// locked nixpkgs age, Arch reads a full-upgrade transaction from pacman.log,
// apt reads a stanza with a non-empty Upgrade: field, Fedora reads dnf's
// transaction data, Void reads install-date from the xbps package database and
// openSUSE reads a zypper upgrade transaction from the zypp history.
//
// Repository synchronisation is never an upgrade. A missing or unreadable
// source reports Missing rather than a misleading zero-day age.
package lastupdate

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"log"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"github.com/vyrx-dev/obar/internal/nixupdate"
	"golang.org/x/sys/unix"
)

// refreshInterval is a safety net only. Every family has an inotify watch, and
// the day count also changes at midnight, so an idle bar sees no work from this
// package except this one tick.
const refreshInterval = 30 * time.Minute

const (
	watchRetryDelay = time.Second
	watchRetryLimit = 10
	maxLogBytes     = 4 << 20
)

// Class is the styling class for a day count.
type Class int

const (
	ClassOK Class = iota
	ClassWarning
	ClassCritical
)

// Status is the displayed state for one host.
type Status struct {
	Days           int
	Missing        bool
	LastUpdate     time.Time
	RebuildPending bool
	Distro         Distro
}

// Class maps the day count to the same OK <7d / Warning 7..13d / Critical >=14d
// thresholds the bar has always used. Unknown age is critical.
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

// Detail is the on-demand snapshot a card shows. Nix is non-nil only on NixOS,
// where the card keeps its detailed release and generation rows.
type Detail struct {
	Status Status
	Nix    *nixupdate.Detail
}

// dnfHistoryRunner runs `dnf history list` with a hard timeout. It is a field
// on the scanner so tests never touch the host's dnf.
type dnfHistoryRunner func(context.Context) ([]byte, error)

// scanner reads one distribution's authoritative upgrade timestamp.
type scanner struct {
	paths         paths
	runDNFHistory dnfHistoryRunner
}

// Client caches one host's status, watches the family's log location through a
// single inotify descriptor, and signals Updates when the visible state moves.
type Client struct {
	distro  Distro
	paths   paths
	scanner scanner
	updates chan struct{}
	nix     *nixupdate.Client
	targets []watchTarget
	stop    chan struct{}
	done    chan struct{}
	closed  sync.Once

	mu     sync.Mutex
	status Status

	// inotifyFd is -1 when inotify is unavailable; the 30 minute tick then
	// carries every refresh. stopRead/stopWrite wake a blocked poll on Close.
	inotifyFd int
	stopRead  int
	stopWrite int

	watched  map[int]bool
	watchers map[int]int

	logMu     sync.Mutex
	lastError string
}

// watchTarget is one directory watch plus the file names that matter in it.
type watchTarget struct {
	dir   string
	match func(string) bool
}

// New detects the distribution and starts the appropriate watcher.
func New() *Client {
	return newClient(defaultPaths())
}

func newClient(p paths) *Client {
	distro := detectDistro(p)
	client := &Client{
		distro:    distro,
		paths:     p,
		scanner:   scanner{paths: p, runDNFHistory: runDNFHistory},
		updates:   make(chan struct{}, 1),
		stop:      make(chan struct{}),
		done:      make(chan struct{}),
		inotifyFd: -1,
		stopRead:  -1,
		stopWrite: -1,
		watched:   make(map[int]bool),
		watchers:  make(map[int]int),
	}

	if distro.Family == FamilyNixOS {
		client.nix = nixupdate.NewSystem(p.flakeLock, p.nixVersion, p.nixProfiles)
		return client
	}
	if distro.Family == FamilyUnknown {
		client.status = Status{Missing: true, Distro: distro}
		// No watcher runs, so Close has no goroutine to wait for.
		client.done = nil
		return client
	}

	client.targets = watchTargetsFor(p, distro)
	client.startWatcher()
	// The scan runs after the watches are armed, so a log written in the
	// startup window is not missed until the safety tick.
	client.refresh()
	go client.run()
	return client
}

// Distro returns the detected distribution.
func (c *Client) Distro() Distro { return c.distro }

// Updates fires when the visible status changes.
func (c *Client) Updates() <-chan struct{} {
	if c.nix != nil {
		return c.nix.Updates()
	}
	return c.updates
}

// Snapshot returns the cached status. For NixOS it reads the delegated client
// so the universal and detailed views can never disagree.
func (c *Client) Snapshot() Status {
	if c.nix != nil {
		return nixStatus(c.nix.Snapshot(), c.distro)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.status
}

// Detail builds the card snapshot on demand. It never starts subprocesses: the
// dnf history command is reserved for startup and watch refreshes.
func (c *Client) Detail(now time.Time) Detail {
	if c.nix != nil {
		nixDetail := c.nix.Detail(now)
		status := rejectFuture(nixStatusWithTime(nixDetail.Status, c.distro, nixDetail.LastUpdate), now)
		if status.Missing && !nixDetail.Status.Missing {
			nixDetail.Status.Missing = true
			nixDetail.Status.Days = 0
			nixDetail.LastUpdate = time.Time{}
		}
		return Detail{Status: status, Nix: &nixDetail}
	}
	status := c.Snapshot()
	if !status.Missing {
		if status.LastUpdate.IsZero() {
			status.Missing = true
		} else {
			status.Days = clampDays(daysSince(now, status.LastUpdate))
		}
	}
	return Detail{Status: rejectFuture(status, now)}
}

// futureTolerance allows for a log written by a machine whose clock is a few
// minutes ahead, but not for a timestamp that would fabricate a fresh update.
const futureTolerance = 5 * time.Minute

func rejectFuture(status Status, now time.Time) Status {
	if status.Missing || status.LastUpdate.IsZero() {
		return status
	}
	if status.LastUpdate.After(now.Add(futureTolerance)) {
		status.Missing = true
		status.Days = 0
		status.LastUpdate = time.Time{}
	}
	return status
}

// Close stops the watcher or the delegated NixOS client and waits for exit.
func (c *Client) Close() {
	c.closed.Do(func() {
		if c.nix != nil {
			c.nix.Close()
			return
		}
		if c.stopWrite >= 0 {
			_, _ = unix.Write(c.stopWrite, []byte{0})
		}
		close(c.stop)
		if c.done != nil {
			<-c.done
		}
	})
}

func nixStatus(status nixupdate.Status, distro Distro) Status {
	return nixStatusWithTime(status, distro, time.Time{})
}

func nixStatusWithTime(status nixupdate.Status, distro Distro, lastUpdate time.Time) Status {
	return Status{
		Days:           status.Days,
		Missing:        status.Missing,
		LastUpdate:     lastUpdate,
		RebuildPending: status.RebuildPending,
		Distro:         distro,
	}
}

func (c *Client) readStatus(now time.Time) Status {
	lastUpdate, ok := c.scanner.lastUpgrade(c.distro)
	if !ok || lastUpdate.IsZero() || lastUpdate.After(now.Add(futureTolerance)) {
		return Status{Missing: true, Distro: c.distro}
	}
	return Status{
		Days:       clampDays(daysSince(now, lastUpdate)),
		LastUpdate: lastUpdate,
		Distro:     c.distro,
	}
}

func (s scanner) lastUpgrade(distro Distro) (time.Time, bool) {
	switch distro.Family {
	case FamilyArch:
		return latestArchUpgrade(s.paths.pacmanLog)
	case FamilyApt:
		return latestAPTUpgrade(s.paths.aptLog)
	case FamilyFedora:
		return latestFedoraUpgrade(s.paths, s.runDNFHistory)
	case FamilyVoid:
		return latestVoidUpgrade(s.paths.xbpsLogDir)
	case FamilyOpenSUSE:
		return latestOpenSUSEUpgrade(s.paths.zyppLog)
	default:
		return time.Time{}, false
	}
}

func watchTargetsFor(p paths, distro Distro) []watchTarget {
	switch distro.Family {
	case FamilyArch:
		name := filepath.Base(p.pacmanLog)
		return []watchTarget{{dir: filepath.Dir(p.pacmanLog), match: func(candidate string) bool {
			return candidate == name
		}}}
	case FamilyApt:
		return []watchTarget{{dir: filepath.Dir(p.aptLog), match: func(candidate string) bool {
			return candidate == "history.log" || candidate == "history.log.1" || candidate == "history.log.1.gz"
		}}}
	case FamilyFedora:
		return []watchTarget{
			{dir: filepath.Dir(p.dnfRpmLog), match: func(candidate string) bool {
				return candidate == "dnf.rpm.log"
			}},
			{dir: filepath.Dir(p.dnf5DB), match: func(candidate string) bool {
				return candidate == "transaction_history.sqlite" ||
					candidate == "transaction_history.sqlite-wal" ||
					candidate == "transaction_history.sqlite-journal" ||
					candidate == "history.sqlite"
			}},
		}
	case FamilyVoid:
		return []watchTarget{{dir: p.xbpsLogDir, match: voidLogName}}
	case FamilyOpenSUSE:
		return []watchTarget{{dir: filepath.Dir(p.zyppLog), match: func(candidate string) bool {
			return candidate == "history"
		}}}
	default:
		return nil
	}
}

// daysSince truncates towards zero like shell integer division.
func daysSince(now, modified time.Time) int {
	return int((now.Unix() - modified.Unix()) / 86400)
}

func clampDays(days int) int {
	if days < 0 {
		return 0
	}
	return days
}

// scanLines walks a bounded log buffer line by line. The scanner buffer is
// large enough for a normal package-manager line, never the whole file.
func scanLines(data []byte, visit func(string)) {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		visit(scanner.Text())
	}
}

func sameStatus(left, right Status) bool {
	if left.Days != right.Days ||
		left.Missing != right.Missing ||
		left.RebuildPending != right.RebuildPending ||
		left.Distro != right.Distro {
		return false
	}
	if left.LastUpdate.IsZero() || right.LastUpdate.IsZero() {
		return left.LastUpdate.IsZero() == right.LastUpdate.IsZero()
	}
	return left.LastUpdate.Equal(right.LastUpdate)
}

// startWatcher creates the single inotify descriptor and the stop pipe. A
// failure leaves the ticker as the only refresh path.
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
	c.ensureWatches()
}

const watchMask = unix.IN_MODIFY | unix.IN_ATTRIB | unix.IN_CLOSE_WRITE |
	unix.IN_CREATE | unix.IN_MOVED_TO | unix.IN_MOVED_FROM | unix.IN_DELETE |
	unix.IN_DELETE_SELF | unix.IN_MOVE_SELF | unix.IN_ONLYDIR

func (c *Client) ensureWatches() {
	if c.inotifyFd < 0 {
		return
	}
	for index, target := range c.targets {
		if c.watched[index] || target.dir == "" {
			continue
		}
		descriptor, err := unix.InotifyAddWatch(c.inotifyFd, target.dir, watchMask)
		if err != nil {
			c.logWatcherError(fmt.Errorf("watch %s: %w", target.dir, err))
			continue
		}
		c.watched[index] = true
		c.watchers[descriptor] = index
		c.clearWatcherError()
	}
}

func (c *Client) watchesArmed() bool {
	for index := range c.targets {
		if !c.watched[index] {
			return false
		}
	}
	return true
}

func (c *Client) dropWatch(index int) {
	delete(c.watched, index)
	for descriptor, current := range c.watchers {
		if current == index {
			if c.inotifyFd >= 0 {
				// The kernel may already have removed it after IN_IGNORED;
				// the error is harmless.
				_, _ = unix.InotifyRmWatch(c.inotifyFd, uint32(descriptor))
			}
			delete(c.watchers, descriptor)
		}
	}
}

func (c *Client) run() {
	defer close(c.done)
	defer c.closeDescriptors()

	next := time.Now().Add(refreshInterval)
	attempts := 0
	if c.inotifyFd >= 0 && !c.watchesArmed() {
		next = time.Now().Add(watchRetryDelay)
		attempts = 1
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
			next, attempts = c.rearmWatches(attempts)
			continue
		}

		if polled[1].Revents != 0 {
			return
		}
		if n == 0 {
			if c.watchesArmed() {
				// Idle rollover: only the day count can change. No file reads,
				// no dnf spawn, and no watch churn.
				c.ageCached(time.Now())
				next = time.Now().Add(refreshInterval)
				attempts = 0
			} else {
				c.refresh()
				next, attempts = c.rearmWatches(attempts)
			}
			continue
		}
		if polled[0].Revents&unix.POLLIN != 0 {
			refresh, lost := c.readEvents()
			for _, index := range lost {
				c.dropWatch(index)
			}
			if len(lost) > 0 {
				c.recoverWatches(lost)
				refresh = true
			}
			if refresh {
				c.refresh()
			}
		}
		if polled[0].Revents&(unix.POLLERR|unix.POLLHUP|unix.POLLNVAL) != 0 {
			lost := make([]int, 0, len(c.targets))
			for index := range c.targets {
				lost = append(lost, index)
				c.dropWatch(index)
			}
			c.recoverWatches(lost)
			c.refresh()
		}
	}
}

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

// rearmWatches retries the watches that are not armed.
func (c *Client) rearmWatches(attempts int) (time.Time, int) {
	c.ensureWatches()
	if c.watchesArmed() || attempts >= watchRetryLimit {
		return time.Now().Add(refreshInterval), 0
	}
	return time.Now().Add(watchRetryDelay), attempts + 1
}

// recoverWatches retries a watch the kernel dropped for a few seconds.
func (c *Client) recoverWatches(lost []int) {
	for attempt := 0; attempt < 5 && c.inotifyFd >= 0; attempt++ {
		c.ensureWatches()
		remaining := false
		for _, index := range lost {
			if !c.watched[index] {
				remaining = true
				break
			}
		}
		if !remaining {
			return
		}
		if !c.waitForTick(time.Now().Add(time.Second)) {
			return
		}
	}
}

// readEvents drains the inotify queue, reports whether anything relevant
// changed, and lists the target indexes whose watch the kernel dropped.
func (c *Client) readEvents() (refresh bool, lost []int) {
	buffer := make([]byte, 4096)
	for {
		n, err := unix.Read(c.inotifyFd, buffer)
		if err == unix.EAGAIN || err == unix.EINTR {
			return refresh, lost
		}
		if err != nil {
			c.logWatcherError(fmt.Errorf("read: %w", err))
			return true, allIndexes(c.targets)
		}
		if n <= 0 {
			return refresh, lost
		}
		for offset := 0; offset+unix.SizeofInotifyEvent <= n; {
			event := (*unix.InotifyEvent)(unsafe.Pointer(&buffer[offset]))
			length := int(event.Len)
			nameEnd := offset + unix.SizeofInotifyEvent + length
			if length < 0 || nameEnd > n {
				return true, lost
			}
			name := string(trimNul(buffer[offset+unix.SizeofInotifyEvent : nameEnd]))
			offset = nameEnd
			descriptor := int(event.Wd)

			if event.Mask&unix.IN_Q_OVERFLOW != 0 {
				refresh = true
				continue
			}
			index, known := c.watchers[descriptor]
			if !known {
				continue
			}
			if event.Mask&(unix.IN_IGNORED|unix.IN_DELETE_SELF|unix.IN_MOVE_SELF|unix.IN_UNMOUNT) != 0 {
				lost = append(lost, index)
				refresh = true
				continue
			}
			if event.Mask&unix.IN_ISDIR != 0 {
				continue
			}
			// Refresh on writes that have finished. A bare IN_MODIFY can fire
			// after truncate but before the new contents are on disk, which
			// would briefly report a healthy log as missing.
			if event.Mask&(unix.IN_CLOSE_WRITE|unix.IN_MOVED_TO|unix.IN_ATTRIB|unix.IN_DELETE) == 0 {
				continue
			}
			if c.targets[index].match(name) {
				refresh = true
			}
		}
	}
}

func allIndexes(targets []watchTarget) []int {
	indexes := make([]int, 0, len(targets))
	for index := range targets {
		indexes = append(indexes, index)
	}
	return indexes
}

func trimNul(name []byte) []byte {
	for len(name) > 0 && name[len(name)-1] == 0 {
		name = name[:len(name)-1]
	}
	return name
}

// refresh re-reads the family log and signals only a visible change.
func (c *Client) refresh() {
	c.publish(c.readStatus(time.Now()))
}

// ageCached advances the day count from the cached timestamp without touching
// disk. The 30 minute safety tick uses it while every watch is armed.
func (c *Client) ageCached(now time.Time) {
	c.mu.Lock()
	status := c.status
	c.mu.Unlock()
	if !status.Missing && !status.LastUpdate.IsZero() {
		status.Days = clampDays(daysSince(now, status.LastUpdate))
		status = rejectFuture(status, now)
	}
	c.publish(status)
}

func (c *Client) publish(status Status) {
	c.mu.Lock()
	changed := !sameStatus(status, c.status)
	c.status = status
	c.mu.Unlock()
	if changed {
		select {
		case c.updates <- struct{}{}:
		default:
		}
	}
}

func (c *Client) logWatcherError(err error) {
	c.logMu.Lock()
	defer c.logMu.Unlock()
	if c.lastError == err.Error() {
		return
	}
	c.lastError = err.Error()
	log.Printf("obar: last update: %v", err)
}

func (c *Client) clearWatcherError() {
	c.logMu.Lock()
	c.lastError = ""
	c.logMu.Unlock()
}
