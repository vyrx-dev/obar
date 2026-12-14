// Package nixupdate reports how many whole days have passed since the nixpkgs
// revision the running system uses (or the locked nixpkgs input) was produced,
// using that input's lastModified timestamp. It reproduces the output of the
// owner's last-updated-nix script: <7 days ok, 7-13 warning, 14+ critical,
// missing file shown as "?" and treated as critical.
//
// The day count follows the running system's nixpkgs revision, not the lock
// file's mtime. Rewriting /etc/nixos/flake.lock during `nixos-rebuild`, editing
// flake.nix or checking out a branch updates that mtime without changing the
// packages the system runs, so the mtime alone would reset the counter falsely.
// Only a changed nixpkgs input, or a switched-to generation built from it, moves
// the count. The lock file's mtime is a last-resort fallback only when no
// running system version and no locked nixpkgs timestamp can be read.
package nixupdate

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// refreshInterval matches the owner's Waybar interval of 1800 s. It is only a
// safety net: the day count changes at midnight and inotify covers both the
// lock file and the system profile, so an idle bar never sees a wakeup from
// this package except this one.
const refreshInterval = 30 * time.Minute

// watchRetryDelay is the first tick when a watch could not be armed, so a
// directory that appears late is picked up without waiting half an hour.
// watchRetryLimit bounds the retries so a machine without a NixOS tree does not
// wake every second forever.
const (
	watchRetryDelay = time.Second
	watchRetryLimit = 10
)

// Status is the displayed state: the whole days since the last nixpkgs update,
// whether the lock file is missing, and whether the lock is ahead of the running
// system (a rebuild that has not been switched to yet).
type Status struct {
	Days           int
	Missing        bool
	RebuildPending bool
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

// Detail is the read-only snapshot the Nix card shows. It is computed on demand
// when the card opens and owns no background work.
type Detail struct {
	Status          Status
	Release         string
	RunningRev      string
	LockedRev       string
	Generation      int
	GenerationCount int
	Generations     []Generation
	LastRebuild     time.Time
	// LastUpdate is the nixpkgs revision timestamp the day count uses, or the
	// lock file's mtime when UsingLockMtime is true. It is independent of the
	// switch time in LastRebuild and the creation dates in Generations.
	LastUpdate     time.Time
	UsingLockMtime bool
	Inputs         []InputInfo
	TotalInputs    int
}

// Generation is one kept system generation: its number, the profile symlink's
// own modification time (the switch that created it) and whether the "system"
// symlink currently points at it. The list is newest first.
type Generation struct {
	Number  int
	Date    time.Time
	Current bool
}

// InputInfo is one direct root input of the flake other than nixpkgs.
type InputInfo struct {
	Name         string
	Rev          string
	LastModified time.Time
	Days         int
}

// Client caches the status of one flake.lock and signals Updates when the day
// count, the rebuild-pending state or the file's presence actually changed.
type Client struct {
	path string
	dir  string
	name string

	// versionPath is /run/current-system/nixos-version; an empty path keeps the
	// client on the lock file alone, which is what New gives unit tests.
	versionPath string
	// profilesDir is /nix/var/nix/profiles; the "system" symlink flips on every
	// nixos-rebuild switch. An empty value skips that watch.
	profilesDir string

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
	// New hands over. The descriptors let stale events from a watch the kernel
	// dropped during a directory replacement be ignored. profilesWatching and
	// profilesWatchDescriptor cover the second watch on the same descriptor.
	watching        bool
	watchDescriptor int

	profilesWatching        bool
	profilesWatchDescriptor int

	logMu     sync.Mutex
	lastError string

	stop      chan struct{}
	done      chan struct{}
	closeOnce sync.Once
}

// New reads the file once and starts watching its directory. path is normally
// /etc/nixos/flake.lock. It watches the lock file alone; NewSystem adds the
// running system's version file and profile directory.
func New(path string) *Client {
	return NewSystem(path, "", "")
}

// NewSystem reads the lock once and watches both the lock directory and, when
// profilesDir is non-empty, the system profile directory. versionPath is
// normally /run/current-system/nixos-version.
func NewSystem(flakeLockPath, versionPath, profilesDir string) *Client {
	c := &Client{
		path:                    flakeLockPath,
		dir:                     filepath.Dir(flakeLockPath),
		name:                    filepath.Base(flakeLockPath),
		versionPath:             versionPath,
		profilesDir:             profilesDir,
		updates:                 make(chan struct{}, 1),
		inotifyFd:               -1,
		stopRead:                -1,
		stopWrite:               -1,
		watchDescriptor:         -1,
		profilesWatchDescriptor: -1,
		stop:                    make(chan struct{}),
		done:                    make(chan struct{}),
	}
	c.status = readStatus(c.path, c.versionPath, time.Now())
	c.startWatcher()
	// The file may have changed between the read above and the watches being
	// armed; that window would otherwise stay wrong until the 30 minute tick.
	c.refresh()
	go c.run()
	return c
}

// Updates fires when the days since the last update, the rebuild-pending state
// or the file's absence changed.
func (c *Client) Updates() <-chan struct{} { return c.updates }

// Snapshot returns the cached status.
func (c *Client) Snapshot() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.status
}

// Detail reads the running system and the lock file for the Nix card. It runs
// only when the card opens, so it costs nothing while the card is closed.
func (c *Client) Detail(now time.Time) Detail {
	detail := Detail{Status: readStatus(c.path, c.versionPath, now)}
	running, runningOK := readRunningVersion(c.versionPath)
	if runningOK {
		detail.Release = running.Release
		detail.RunningRev = running.Rev
	}
	lock := loadLock(c.path)
	if nixpkgs, ok := lock.rootInputNode("nixpkgs"); ok {
		detail.LockedRev = shortRev(nixpkgs.Locked.Rev)
	}
	detail.LastUpdate, detail.UsingLockMtime = readLastUpdate(c.path, lock, running, runningOK)
	detail.Generation, detail.GenerationCount, detail.LastRebuild, detail.Generations = readGeneration(c.profilesDir)
	detail.Inputs, detail.TotalInputs = readInputs(lock, now)
	return detail
}

// readLastUpdate returns the timestamp the day count is measured from, using
// exactly the same precedence as readStatus. The bool is true only when the
// lock file's own mtime was used as the last-resort fallback.
func readLastUpdate(lockPath string, lock *flakeLock, running runningVersion, runningOK bool) (time.Time, bool) {
	if runningOK {
		if locked, ok := lock.matchingInput(running.Rev); ok && locked.LastModified > 0 {
			return time.Unix(locked.LastModified, 0), false
		}
		return running.Date, false
	}
	if lock != nil {
		if locked, ok := lock.rootInputNode("nixpkgs"); ok && locked.Locked.LastModified > 0 {
			return time.Unix(locked.Locked.LastModified, 0), false
		}
		if info, err := os.Stat(lockPath); err == nil {
			return info.ModTime(), true
		}
	}
	return time.Time{}, false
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

// runningVersion is the parsed /run/current-system/nixos-version, for example
// "26.11.20261121.2786a2a".
type runningVersion struct {
	Release string
	Date    time.Time
	Rev     string
}

// flakeLock is the subset of flake.lock this package reads: the root node's
// direct inputs and each node's locked revision.
type flakeLock struct {
	Root  string              `json:"root"`
	Nodes map[string]lockNode `json:"nodes"`
}

type lockNode struct {
	Inputs map[string]lockInput `json:"inputs"`
	Locked lockLocked           `json:"locked"`
}

type lockInput struct {
	Node string
}

// UnmarshalJSON reads the two shapes a real flake.lock v7 uses for an input:
// a string naming the node ("nixpkgs": "nixpkgs_4"), or an array naming the
// path a followed input points at ("nixpkgs-lib": ["toofan", "nixpkgs"]).
// Unknown shapes stay empty instead of failing the whole lockfile.
func (i *lockInput) UnmarshalJSON(data []byte) error {
	i.Node = ""
	var node string
	if err := json.Unmarshal(data, &node); err == nil {
		i.Node = node
		return nil
	}
	var follows []string
	if err := json.Unmarshal(data, &follows); err == nil {
		return nil
	}
	return nil
}

type lockLocked struct {
	LastModified int64  `json:"lastModified"`
	Rev          string `json:"rev"`
}

func readStatus(lockPath, versionPath string, now time.Time) Status {
	lock := loadLock(lockPath)
	running, versionOK := readRunningVersion(versionPath)

	if versionOK {
		// The running system is authoritative. When the lock holds the same
		// nixpkgs revision, its own lastModified is the revision timestamp the
		// age is measured from; the lock file's mtime and unrelated edits never
		// move it.
		status := Status{Days: clampDays(daysSince(now, running.Date))}
		if locked, ok := lock.matchingInput(running.Rev); ok && locked.LastModified > 0 {
			status.Days = clampDays(daysSince(now, time.Unix(locked.LastModified, 0)))
		}
		// Check the canonical nixpkgs input even when the running revision
		// matched a secondary followed input, so a pending canonical update is
		// never hidden.
		if locked, ok := lock.rootInputNode("nixpkgs"); ok &&
			strings.TrimSpace(locked.Locked.Rev) != "" &&
			!revMatches(locked.Locked.Rev, running.Rev) {
			status.RebuildPending = true
		}
		return status
	}

	// No readable nixos-version (unit tests, or not a NixOS host): use the lock
	// file's own nixpkgs timestamp, then the file's mtime. A missing or invalid
	// lock file is not evidence of an update, so it reports Missing instead of
	// trusting an arbitrary mtime.
	if lock != nil {
		if locked, ok := lock.rootInputNode("nixpkgs"); ok && locked.Locked.LastModified > 0 {
			return Status{Days: clampDays(daysSince(now, time.Unix(locked.Locked.LastModified, 0)))}
		}
		if info, err := os.Stat(lockPath); err == nil {
			return Status{Days: clampDays(daysSince(now, info.ModTime()))}
		}
	}
	return Status{Missing: true}
}

// readRunningVersion parses /run/current-system/nixos-version. The file holds
// one line, for example "26.11.20261121.2786a2a".
func readRunningVersion(path string) (runningVersion, bool) {
	if path == "" {
		return runningVersion{}, false
	}
	file, err := os.Open(path)
	if err != nil {
		return runningVersion{}, false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 4096))
	if err != nil {
		return runningVersion{}, false
	}
	return parseNixosVersion(string(data))
}

// parseNixosVersion splits <release>.<YYYYMMDD>.<rev>. The date token is found
// from the end so a release with dotted parts still parses.
func parseNixosVersion(version string) (runningVersion, bool) {
	fields := strings.Split(strings.TrimSpace(version), ".")
	if len(fields) < 3 {
		return runningVersion{}, false
	}
	rev := strings.TrimSpace(fields[len(fields)-1])
	if rev == "" {
		return runningVersion{}, false
	}
	for index := len(fields) - 2; index >= 0; index-- {
		token := fields[index]
		if len(token) != 8 || !allDigits(token) {
			continue
		}
		date, err := time.ParseInLocation("20060102", token, time.UTC)
		if err != nil {
			continue
		}
		release := strings.Join(fields[:index], ".")
		if release == "" {
			return runningVersion{}, false
		}
		return runningVersion{Release: release, Date: date, Rev: rev}, true
	}
	return runningVersion{}, false
}

func allDigits(value string) bool {
	for _, char := range value {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

func loadLock(path string) *flakeLock {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	lock := &flakeLock{}
	if err := json.Unmarshal(data, lock); err != nil {
		return nil
	}
	return lock
}

func (l *flakeLock) rootNode() (lockNode, bool) {
	if l == nil {
		return lockNode{}, false
	}
	root := l.Root
	if root == "" {
		root = "root"
	}
	node, ok := l.Nodes[root]
	return node, ok
}

func (l *flakeLock) rootInputNode(name string) (lockNode, bool) {
	root, ok := l.rootNode()
	if !ok {
		return lockNode{}, false
	}
	input, ok := root.Inputs[name]
	if !ok || input.Node == "" {
		return lockNode{}, false
	}
	node, ok := l.Nodes[input.Node]
	return node, ok
}

// matchingInput finds a root input whose locked rev starts with the running
// system's rev, preferring the canonical nixpkgs input.
func (l *flakeLock) matchingInput(rev string) (lockLocked, bool) {
	if strings.TrimSpace(rev) == "" {
		return lockLocked{}, false
	}
	root, ok := l.rootNode()
	if !ok {
		return lockLocked{}, false
	}
	if node, ok := l.rootInputNode("nixpkgs"); ok && revMatches(node.Locked.Rev, rev) {
		return node.Locked, true
	}
	names := make([]string, 0, len(root.Inputs))
	for name := range root.Inputs {
		if name != "nixpkgs" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		node, ok := l.rootInputNode(name)
		if ok && revMatches(node.Locked.Rev, rev) {
			return node.Locked, true
		}
	}
	return lockLocked{}, false
}

// revMatches reports whether the locked revision starts with the running one.
func revMatches(locked, running string) bool {
	locked = strings.ToLower(strings.TrimSpace(locked))
	running = strings.ToLower(strings.TrimSpace(running))
	return locked != "" && running != "" && strings.HasPrefix(locked, running)
}

func shortRev(rev string) string {
	rev = strings.TrimSpace(rev)
	if len(rev) > 7 {
		return rev[:7]
	}
	return rev
}

// readGeneration reads the active system generation, how many are kept, when
// the "system" symlink last flipped, and one entry per kept generation. It runs
// only when the card opens, so listing the profile directory costs nothing
// while the card is closed. Each numbered link keeps its own creation date
// even if a later switch points "system" back to that generation. Without a
// profiles directory the client stays isolated from the host and reports
// nothing.
func readGeneration(profilesDir string) (generation, count int, rebuilt time.Time, generations []Generation) {
	if profilesDir == "" {
		return 0, 0, time.Time{}, nil
	}
	if target, err := os.Readlink(filepath.Join(profilesDir, "system")); err == nil {
		generation = generationNumber(filepath.Base(target))
	}
	entries, err := os.ReadDir(profilesDir)
	if err == nil {
		for _, entry := range entries {
			number := generationNumber(entry.Name())
			if number <= 0 {
				continue
			}
			info, err := os.Lstat(filepath.Join(profilesDir, entry.Name()))
			if err != nil || info.Mode()&os.ModeSymlink == 0 {
				continue
			}
			generations = append(generations, Generation{
				Number:  number,
				Date:    info.ModTime(),
				Current: number == generation,
			})
		}
	}
	count = len(generations)
	// Newest first; entry names sort lexicographically, so numeric ordering is
	// explicit here.
	sort.SliceStable(generations, func(i, j int) bool {
		return generations[i].Number > generations[j].Number
	})
	if info, err := os.Lstat(filepath.Join(profilesDir, "system")); err == nil {
		rebuilt = info.ModTime()
	}
	return generation, count, rebuilt, generations
}

// generationNumber parses "system-<n>-link".
func generationNumber(name string) int {
	if !strings.HasPrefix(name, "system-") || !strings.HasSuffix(name, "-link") {
		return 0
	}
	number := 0
	digits := strings.TrimSuffix(strings.TrimPrefix(name, "system-"), "-link")
	if digits == "" {
		return 0
	}
	for _, char := range digits {
		if char < '0' || char > '9' {
			return 0
		}
		number = number*10 + int(char-'0')
	}
	return number
}

// readInputs lists the direct root inputs other than nixpkgs, oldest first. A
// followed input has no locked node and is skipped; TotalInputs keeps the full
// direct-input count.
func readInputs(lock *flakeLock, now time.Time) ([]InputInfo, int) {
	root, ok := lock.rootNode()
	if !ok {
		return nil, 0
	}
	inputs := make([]InputInfo, 0, len(root.Inputs))
	for name, input := range root.Inputs {
		if name == "nixpkgs" {
			continue
		}
		node, ok := lock.rootInputNode(name)
		if !ok || input.Node == "" {
			continue
		}
		info := InputInfo{Name: name, Rev: node.Locked.Rev}
		if node.Locked.LastModified > 0 {
			info.LastModified = time.Unix(node.Locked.LastModified, 0)
			info.Days = clampDays(daysSince(now, info.LastModified))
		}
		inputs = append(inputs, info)
	}
	sort.SliceStable(inputs, func(i, j int) bool {
		left, right := inputs[i].LastModified, inputs[j].LastModified
		// An input without a timestamp has no age; keep it at the end instead
		// of treating the zero time as the oldest possible entry.
		if left.IsZero() != right.IsZero() {
			return !left.IsZero()
		}
		if left.Equal(right) {
			return inputs[i].Name < inputs[j].Name
		}
		return left.Before(right)
	})
	return inputs, len(root.Inputs)
}

// daysSince truncates towards zero like the script's shell integer division.
// The script works in whole seconds, so 8.49 days is 8d.
func daysSince(now, modified time.Time) int {
	return int((now.Unix() - modified.Unix()) / 86400)
}

func clampDays(days int) int {
	if days < 0 {
		return 0
	}
	return days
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
	c.ensureWatches()
}

// watchMask covers every way the lock file, a profile symlink or a directory
// can be rewritten: in-place writes, utimes, and an editor, `nix flake update`
// or `nixos-rebuild switch` replacing an entry by rename.
const watchMask = unix.IN_MODIFY | unix.IN_ATTRIB | unix.IN_CLOSE_WRITE |
	unix.IN_CREATE | unix.IN_MOVED_TO | unix.IN_MOVED_FROM | unix.IN_DELETE |
	unix.IN_DELETE_SELF | unix.IN_MOVE_SELF | unix.IN_ONLYDIR

func (c *Client) ensureWatches() {
	c.ensureLockWatch()
	c.ensureProfilesWatch()
}

// ensureLockWatch (re)adds the lock directory watch. The kernel drops a watch
// when the directory is removed or replaced, so it is retried after a tick.
func (c *Client) ensureLockWatch() {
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

// ensureProfilesWatch watches the profile directory for the "system" symlink
// flip that nixos-rebuild performs on every switch.
func (c *Client) ensureProfilesWatch() {
	if c.inotifyFd < 0 || c.profilesDir == "" || c.profilesWatching {
		return
	}
	descriptor, err := unix.InotifyAddWatch(c.inotifyFd, c.profilesDir, watchMask)
	if err != nil {
		c.logWatcherError(fmt.Errorf("watch %s: %w", c.profilesDir, err))
		return
	}
	c.profilesWatchDescriptor = descriptor
	c.profilesWatching = true
	c.clearWatcherError()
}

func (c *Client) watchesArmed() bool {
	return c.watching && (c.profilesDir == "" || c.profilesWatching)
}

func (c *Client) dropLockWatch() {
	c.watching = false
	c.watchDescriptor = -1
}

func (c *Client) dropProfilesWatch() {
	c.profilesWatching = false
	c.profilesWatchDescriptor = -1
}

// rearmWatches retries the watches that are not armed, on the short delay near
// startup and on the long tick afterwards.
func (c *Client) rearmWatches(attempts int) (time.Time, int) {
	c.ensureWatches()
	if c.watchesArmed() || attempts >= watchRetryLimit {
		return time.Now().Add(refreshInterval), 0
	}
	return time.Now().Add(watchRetryDelay), attempts + 1
}

// recoverWatches retries a watch the kernel dropped. The directory may be
// mid-replacement, so a few one-second retries usually catch it; the 30 minute
// tick is the last resort. Close interrupts the wait.
func (c *Client) recoverWatches(lockLost, profilesLost bool) {
	for attempt := 0; attempt < 5 && c.inotifyFd >= 0; attempt++ {
		if lockLost {
			c.ensureLockWatch()
			lockLost = !c.watching
		}
		if profilesLost {
			c.ensureProfilesWatch()
			profilesLost = !c.profilesWatching
		}
		if !lockLost && !profilesLost {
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
	watchAttempts := 0
	if c.inotifyFd >= 0 && !c.watchesArmed() {
		// A watch did not arm; try again on a short first tick.
		next = time.Now().Add(watchRetryDelay)
		watchAttempts = 1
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
			next, watchAttempts = c.rearmWatches(watchAttempts)
			continue
		}

		if polled[1].Revents != 0 {
			return
		}
		if n == 0 {
			c.refresh()
			next, watchAttempts = c.rearmWatches(watchAttempts)
			continue
		}
		if polled[0].Revents&unix.POLLIN != 0 {
			refresh, lockLost, profilesLost := c.readEvents()
			if lockLost {
				c.dropLockWatch()
			}
			if profilesLost {
				c.dropProfilesWatch()
			}
			if lockLost || profilesLost {
				c.recoverWatches(lockLost, profilesLost)
				refresh = true
			}
			if refresh {
				c.refresh()
			}
		}
		if polled[0].Revents&(unix.POLLERR|unix.POLLHUP|unix.POLLNVAL) != 0 {
			c.dropLockWatch()
			c.dropProfilesWatch()
			c.recoverWatches(true, c.profilesDir != "")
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
// depends on happened, plus which watch the kernel dropped. refresh re-reads and
// filters out changes that do not move the visible status.
func (c *Client) readEvents() (refresh, lockLost, profilesLost bool) {
	buf := make([]byte, 4096)
	for {
		n, err := unix.Read(c.inotifyFd, buf)
		if err == unix.EAGAIN || err == unix.EINTR {
			return refresh, lockLost, profilesLost
		}
		if err != nil {
			c.logWatcherError(fmt.Errorf("read: %w", err))
			return true, true, true
		}
		if n <= 0 {
			return refresh, lockLost, profilesLost
		}
		for offset := 0; offset+unix.SizeofInotifyEvent <= n; {
			// The kernel writes this struct; x/sys has no decoder for it.
			event := (*unix.InotifyEvent)(unsafe.Pointer(&buf[offset]))
			length := int(event.Len)
			nameEnd := offset + unix.SizeofInotifyEvent + length
			if length < 0 || nameEnd > n {
				return true, lockLost, profilesLost
			}
			name := string(trimNul(buf[offset+unix.SizeofInotifyEvent : nameEnd]))
			offset = nameEnd
			descriptor := int(event.Wd)

			if event.Mask&unix.IN_Q_OVERFLOW != 0 {
				refresh = true
				continue
			}
			if c.watching && descriptor == c.watchDescriptor {
				switch {
				case event.Mask&unix.IN_IGNORED != 0:
					lockLost, refresh = true, true
				case event.Mask&(unix.IN_DELETE_SELF|unix.IN_MOVE_SELF|unix.IN_UNMOUNT) != 0:
					lockLost, refresh = true, true
				case event.Mask&unix.IN_ISDIR != 0:
				case name == c.name:
					refresh = true
				}
			}
			if c.profilesDir != "" && c.profilesWatching && descriptor == c.profilesWatchDescriptor {
				switch {
				case event.Mask&unix.IN_IGNORED != 0:
					profilesLost, refresh = true, true
				case event.Mask&(unix.IN_DELETE_SELF|unix.IN_MOVE_SELF|unix.IN_UNMOUNT) != 0:
					profilesLost, refresh = true, true
				case event.Mask&unix.IN_ISDIR != 0:
				case name == "system" || strings.HasPrefix(name, "system-"):
					// A switch creates system-<n>-link and flips the system
					// symlink; either event means the running system changed.
					refresh = true
				}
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

// refresh re-reads the running system and lock file and signals only on a
// visible change, so touching the file inside one day never repaints the bar.
func (c *Client) refresh() {
	status := readStatus(c.path, c.versionPath, time.Now())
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
