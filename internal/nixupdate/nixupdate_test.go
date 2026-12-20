package nixupdate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDaysSince(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	tests := []struct {
		name     string
		modified time.Time
		want     int
	}{
		{"just updated", now, 0},
		{"one second short of a day", now.Add(-86400*time.Second + time.Second), 0},
		{"exactly a day", now.Add(-86400 * time.Second), 1},
		{"eight days", now.Add(-8 * 24 * time.Hour), 8},
		{"thirteen days", now.Add(-13 * 24 * time.Hour), 13},
		{"fourteen days", now.Add(-14 * 24 * time.Hour), 14},
		{"future mtime truncates towards zero", now.Add(24 * time.Hour), -1},
	}
	for _, tt := range tests {
		if got := daysSince(now, tt.modified); got != tt.want {
			t.Errorf("%s: daysSince() = %d, want %d", tt.name, got, tt.want)
		}
	}
}

func TestClass(t *testing.T) {
	tests := []struct {
		name   string
		status Status
		want   Class
	}{
		{"zero", Status{Days: 0}, ClassOK},
		{"six days", Status{Days: 6}, ClassOK},
		{"seven days", Status{Days: 7}, ClassWarning},
		{"thirteen days", Status{Days: 13}, ClassWarning},
		{"fourteen days", Status{Days: 14}, ClassCritical},
		{"missing", Status{Missing: true}, ClassCritical},
	}
	for _, tt := range tests {
		if got := tt.status.Class(); got != tt.want {
			t.Errorf("%s: Class() = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flake.lock")
	c := NewSystem(path, "", "")
	defer c.Close()

	if got := c.Snapshot(); !got.Missing {
		t.Fatalf("Snapshot() = %+v, want Missing", got)
	}
	if got := c.Snapshot().Class(); got != ClassCritical {
		t.Fatalf("Class() = %v, want ClassCritical", got)
	}
}

func TestWatchPicksUpNewFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "flake.lock")
	c := NewSystem(path, "", "")
	defer c.Close()

	modified := time.Now().Add(-8*24*time.Hour - time.Hour)
	writeLock(t, path, modified)

	want := Status{Days: daysSince(time.Now(), modified)}
	waitForStatus(t, c, want)
}

func TestWatchPicksUpMtimeChange(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "flake.lock")
	modified := time.Now().Add(-3 * 24 * time.Hour)
	writeLock(t, path, modified)

	c := NewSystem(path, "", "")
	defer c.Close()
	waitForStatus(t, c, Status{Days: daysSince(time.Now(), modified)})

	// utimes is how `nix flake update` is simulated here: the content does not
	// change, only the timestamp.
	updated := time.Now().Add(-14*24*time.Hour - time.Hour)
	if err := os.Chtimes(path, updated, updated); err != nil {
		t.Fatal(err)
	}
	waitForStatus(t, c, Status{Days: daysSince(time.Now(), updated)})
}

func TestSameDayMtimeChangeDoesNotSignal(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "flake.lock")
	modified := time.Now().Add(-8*24*time.Hour - time.Hour)
	writeLock(t, path, modified)

	c := NewSystem(path, "", "")
	defer c.Close()
	waitForStatus(t, c, Status{Days: daysSince(time.Now(), modified)})
	drain(c)
	// waitForStatus may return just before the convergence signal is queued.
	time.Sleep(20 * time.Millisecond)
	drain(c)

	sameDay := modified.Add(-time.Hour)
	if got, want := daysSince(time.Now(), sameDay), daysSince(time.Now(), modified); got != want {
		t.Fatalf("test timestamps straddle a day boundary: %d != %d", got, want)
	}
	if err := os.Chtimes(path, sameDay, sameDay); err != nil {
		t.Fatal(err)
	}
	select {
	case <-c.Updates():
		t.Fatal("same-day mtime change repainted the bar")
	case <-time.After(250 * time.Millisecond):
	}
}

func TestWatchPicksUpRename(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "flake.lock")
	c := NewSystem(path, "", "")
	defer c.Close()

	replacement := filepath.Join(dir, "flake.lock.tmp")
	modified := time.Now().Add(-10*24*time.Hour - time.Hour)
	writeLock(t, replacement, modified)
	if err := os.Rename(replacement, path); err != nil {
		t.Fatal(err)
	}

	want := Status{Days: daysSince(time.Now(), modified)}
	waitForStatus(t, c, want)
}

func TestWatchIgnoresOtherFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "flake.lock")
	modified := time.Now().Add(-8 * 24 * time.Hour)
	writeLock(t, path, modified)

	c := NewSystem(path, "", "")
	defer c.Close()
	waitForStatus(t, c, Status{Days: daysSince(time.Now(), modified)})
	drain(c)

	if err := os.WriteFile(filepath.Join(dir, "flake.nix"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case <-c.Updates():
		t.Fatal("update signalled for an unrelated file")
	case <-time.After(250 * time.Millisecond):
	}
}

func TestWatchRecoversAfterDirectoryReplacement(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "nixos")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "flake.lock")
	initial := time.Now().Add(-3 * 24 * time.Hour)
	writeLock(t, path, initial)

	c := NewSystem(path, "", "")
	defer c.Close()
	waitForStatus(t, c, Status{Days: daysSince(time.Now(), initial)})

	// The kernel keeps the watch on the renamed directory, so the client has to
	// notice and watch the new one at the same path.
	if err := os.Rename(dir, filepath.Join(parent, "nixos.old")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	replaced := time.Now().Add(-9*24*time.Hour - time.Hour)
	writeLock(t, path, replaced)

	waitForStatus(t, c, Status{Days: daysSince(time.Now(), replaced)})
}

func TestWatchArmsAfterDirectoryAppears(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "nixos")
	path := filepath.Join(dir, "flake.lock")
	c := NewSystem(path, "", "")
	defer c.Close()

	// The initial watch had no directory to attach to; the short first tick has
	// to arm it instead of waiting the full refresh interval.
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	modified := time.Now().Add(-5*24*time.Hour - time.Hour)
	writeLock(t, path, modified)

	waitForStatus(t, c, Status{Days: daysSince(time.Now(), modified)})
}

func TestCloseIsIdempotent(t *testing.T) {
	c := NewSystem(filepath.Join(t.TempDir(), "flake.lock"), "", "")
	c.Close()
	c.Close()

	select {
	case <-c.Updates():
		t.Fatal("update arrived after Close")
	default:
	}
}

func writeLock(t *testing.T, path string, modified time.Time) {
	t.Helper()
	if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, modified, modified); err != nil {
		t.Fatal(err)
	}
}

func waitForStatus(t *testing.T, c *Client, want Status) {
	t.Helper()
	deadline := time.Now().Add(6 * time.Second)
	for {
		if got := c.Snapshot(); got == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("Snapshot() = %+v, want %+v", c.Snapshot(), want)
		}
		select {
		case <-c.Updates():
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func drain(c *Client) {
	for {
		select {
		case <-c.Updates():
		default:
			return
		}
	}
}

// testInput is one direct root input other than nixpkgs for the lock fixtures.
type testInput struct {
	name         string
	rev          string
	lastModified int64
}

// flakeLockJSON mirrors the real Nix flake.lock v7 shape: each input is a
// string naming a node (or an array for a followed input), never an object.
// It also carries a transitive node with a followed input so the parser is
// exercised on shapes it must ignore without aborting the whole file.
func flakeLockJSON(nixpkgsRev string, nixpkgsModified int64, inputs []testInput) string {
	var body strings.Builder
	body.WriteString(`{"nodes":{"root":{"inputs":{"nixpkgs":"nixpkgs_4"`)
	for index, input := range inputs {
		fmt.Fprintf(&body, `,"%s":"input-%d"`, input.name, index)
	}
	body.WriteString(`}}`)
	fmt.Fprintf(&body, `,"nixpkgs_4":{"locked":{"rev":"%s","lastModified":%d}}`,
		nixpkgsRev, nixpkgsModified)
	for index, input := range inputs {
		fmt.Fprintf(&body, `,"input-%d":{"locked":{"rev":"%s","lastModified":%d}}`,
			index, input.rev, input.lastModified)
	}
	body.WriteString(`,"flake-parts":{"inputs":{"nixpkgs-lib":["toofan","nixpkgs"],"systems":"systems"}}`)
	body.WriteString(`,"systems":{"locked":{"rev":"deadbee","lastModified":1700000000}}`)
	body.WriteString(`},"root":"root","version":7}`)
	return body.String()
}

func writeFlakeLock(t *testing.T, path, nixpkgsRev string, nixpkgsModified int64, inputs []testInput) {
	t.Helper()
	if err := os.WriteFile(path, []byte(flakeLockJSON(nixpkgsRev, nixpkgsModified, inputs)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeVersion(t *testing.T, path, version string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(version+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func nixosVersionText(release string, date time.Time, rev string) string {
	return release + "." + date.Format("20060102") + "." + rev
}

// versionDate is the UTC midnight the version line carries. Expectations use it
// instead of the pre-format time so a local zone cannot shift the day count.
func versionDate(t *testing.T, version string) time.Time {
	t.Helper()
	parsed, ok := parseNixosVersion(version)
	if !ok {
		t.Fatalf("parseNixosVersion(%q) failed", version)
	}
	return parsed.Date
}

func TestParseNixosVersion(t *testing.T) {
	version, ok := parseNixosVersion("26.11.20261121.2786a2a\n")
	if !ok {
		t.Fatal("parseNixosVersion rejected a real version line")
	}
	if version.Release != "26.11" || version.Rev != "2786a2a" {
		t.Fatalf("parsed %+v, want release 26.11 and rev 2786a2a", version)
	}
	if want := time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC); !version.Date.Equal(want) {
		t.Fatalf("date = %v, want %v", version.Date, want)
	}
	for _, bad := range []string{"", "26.11", "26.11.notadate.abcdef1", ".20261121.abcdef1"} {
		if _, ok := parseNixosVersion(bad); ok {
			t.Errorf("parseNixosVersion(%q) accepted an invalid line", bad)
		}
	}
}

// TestRebuildKeepsDaysWhenOnlyTheLockIsRewritten is the regression test for the
// false 0d reset: nixos-rebuild rewrites flake.lock (new mtime, unrelated input
// bumps, even git checkout) while the running nixpkgs revision is unchanged.
func TestRebuildKeepsDaysWhenOnlyTheLockIsRewritten(t *testing.T) {
	dir := t.TempDir()
	lockPath := filepath.Join(dir, "flake.lock")
	versionPath := filepath.Join(dir, "nixos-version")
	lockedAt := time.Now().Add(-15*24*time.Hour - time.Hour)

	writeVersion(t, versionPath, nixosVersionText("26.11", time.Now().Add(-15*24*time.Hour), "2786a2a"))
	writeFlakeLock(t, lockPath, "2786a2a1234", lockedAt.Unix(), nil)
	// The file was written just now even though the nixpkgs input is old: this
	// is exactly the state a rebuild leaves behind.
	if err := os.Chtimes(lockPath, time.Now(), time.Now()); err != nil {
		t.Fatal(err)
	}

	c := NewSystem(lockPath, versionPath, "")
	defer c.Close()

	want := Status{Days: 15}
	if got := c.Snapshot(); got != want {
		t.Fatalf("Snapshot() = %+v, want %+v", got, want)
	}
	drain(c)
	// waitForStatus may return just before the convergence signal is queued.
	time.Sleep(20 * time.Millisecond)
	drain(c)

	// A rebuild touching the lock and bumping one unrelated input must not
	// move the day count or repaint the bar.
	writeFlakeLock(t, lockPath, "2786a2a1234", lockedAt.Unix(), []testInput{
		{name: "home-manager", rev: "1111111", lastModified: time.Now().Unix()},
	})
	select {
	case <-c.Updates():
		t.Fatal("lock rewrite repainted the bar")
	case <-time.After(250 * time.Millisecond):
	}
	if got := c.Snapshot(); got != want {
		t.Fatalf("Snapshot() after rewrite = %+v, want %+v", got, want)
	}
}

// TestLockAheadOfRunningSystemKeepsTheRunningDays covers a flake update that
// has not been switched to yet: the count stays on the running generation and
// the card carries the rebuild-pending flag.
func TestLockAheadOfRunningSystemKeepsTheRunningDays(t *testing.T) {
	dir := t.TempDir()
	lockPath := filepath.Join(dir, "flake.lock")
	versionPath := filepath.Join(dir, "nixos-version")
	runningDate := time.Now().Add(-10 * 24 * time.Hour)

	version := nixosVersionText("26.11", runningDate, "bbbbbbb")
	writeVersion(t, versionPath, version)
	// The lock already holds a newer nixpkgs revision, updated today.
	writeFlakeLock(t, lockPath, "cccccccc9999", time.Now().Unix(), nil)

	c := NewSystem(lockPath, versionPath, "")
	defer c.Close()

	want := Status{Days: daysSince(time.Now(), versionDate(t, version)), RebuildPending: true}
	if got := c.Snapshot(); got != want {
		t.Fatalf("Snapshot() = %+v, want %+v", got, want)
	}
	if want.Days == 0 {
		t.Fatal("test timestamps straddle a day boundary")
	}
}

// TestSystemSymlinkFlipUpdatesStatus proves the second watch catches a switch:
// the nixos-version file and the system symlink change, and the pending flag
// clears with the count moving to the new nixpkgs age.
func TestSystemSymlinkFlipUpdatesStatus(t *testing.T) {
	root := t.TempDir()
	profiles := filepath.Join(root, "profiles")
	if err := os.Mkdir(profiles, 0o755); err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(root, "flake.lock")
	versionPath := filepath.Join(root, "nixos-version")

	runningDate := time.Now().Add(-5 * 24 * time.Hour)
	version := nixosVersionText("26.11", runningDate, "aaaaaaa")
	writeVersion(t, versionPath, version)
	lockedAt := time.Now().Add(-2*24*time.Hour - time.Hour)
	writeFlakeLock(t, lockPath, "cccccccc9999", lockedAt.Unix(), nil)
	if err := os.Symlink("system-1-link", filepath.Join(profiles, "system")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/nix/store/old-system", filepath.Join(profiles, "system-1-link")); err != nil {
		t.Fatal(err)
	}

	c := NewSystem(lockPath, versionPath, profiles)
	defer c.Close()
	waitForStatus(t, c, Status{Days: daysSince(time.Now(), versionDate(t, version)), RebuildPending: true})

	// A switch creates the next generation link and atomically flips system.
	if err := os.Symlink("/nix/store/new-system", filepath.Join(profiles, "system-2-link")); err != nil {
		t.Fatal(err)
	}
	writeVersion(t, versionPath, nixosVersionText("26.11", time.Now(), "cccccccc"))
	replacement := filepath.Join(profiles, "system.tmp")
	if err := os.Symlink("system-2-link", replacement); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacement, filepath.Join(profiles, "system")); err != nil {
		t.Fatal(err)
	}

	waitForStatus(t, c, Status{Days: daysSince(time.Now(), time.Unix(lockedAt.Unix(), 0))})
}

func TestDetailParsesSystemAndInputs(t *testing.T) {
	root := t.TempDir()
	profiles := filepath.Join(root, "profiles")
	if err := os.Mkdir(profiles, 0o755); err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(root, "flake.lock")
	versionPath := filepath.Join(root, "nixos-version")
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

	writeVersion(t, versionPath, nixosVersionText("26.11", now.Add(-2*24*time.Hour), "2786a2a"))
	writeFlakeLock(t, lockPath, "2786a2a1234", now.Add(-2*24*time.Hour).Unix(), []testInput{
		{name: "sops-nix", rev: "aaaaaaa111", lastModified: now.Add(-20 * 24 * time.Hour).Unix()},
		{name: "home-manager", rev: "bbbbbbb222", lastModified: now.Add(-1 * 24 * time.Hour).Unix()},
		{name: "disko", rev: "ccccccc333", lastModified: now.Add(-8 * 24 * time.Hour).Unix()},
	})
	for generation := 1; generation <= 3; generation++ {
		if err := os.Symlink(fmt.Sprintf("/nix/store/system-%d", generation),
			filepath.Join(profiles, fmt.Sprintf("system-%d-link", generation))); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("system-3-link", filepath.Join(profiles, "system")); err != nil {
		t.Fatal(err)
	}

	c := NewSystem(lockPath, versionPath, profiles)
	defer c.Close()

	detail := c.Detail(now)
	if detail.Status != (Status{Days: 2}) {
		t.Fatalf("Status = %+v, want 2d", detail.Status)
	}
	if detail.Release != "26.11" || detail.RunningRev != "2786a2a" || detail.LockedRev != "2786a2a" {
		t.Fatalf("release/revs = %q/%q/%q", detail.Release, detail.RunningRev, detail.LockedRev)
	}
	if detail.UsingLockMtime {
		t.Fatal("matching lock timestamp was mislabeled as a lock mtime fallback")
	}
	if detail.Generation != 3 || detail.GenerationCount != 3 {
		t.Fatalf("generations = %d/%d, want 3/3", detail.Generation, detail.GenerationCount)
	}
	if len(detail.Generations) != 3 {
		t.Fatalf("generation list = %+v, want three entries", detail.Generations)
	}
	for index, want := range []int{3, 2, 1} {
		generation := detail.Generations[index]
		if generation.Number != want {
			t.Fatalf("generation %d = #%d, want #%d (newest first)", index, generation.Number, want)
		}
		if generation.Current != (want == 3) {
			t.Fatalf("generation #%d current = %v", want, generation.Current)
		}
		if generation.Date.IsZero() {
			t.Fatalf("generation #%d has no symlink date", want)
		}
	}
	if detail.LastRebuild.IsZero() {
		t.Fatal("LastRebuild = zero, want the system symlink mtime")
	}
	if detail.TotalInputs != 4 || len(detail.Inputs) != 3 {
		t.Fatalf("inputs = %d/%d, want 3 of 4", len(detail.Inputs), detail.TotalInputs)
	}
	wantOrder := []string{"sops-nix", "disko", "home-manager"}
	wantDays := []int{20, 8, 1}
	for index, input := range detail.Inputs {
		if input.Name != wantOrder[index] || input.Days != wantDays[index] {
			t.Fatalf("input %d = %+v, want %s/%dd", index, input, wantOrder[index], wantDays[index])
		}
	}
	if detail.Inputs[0].Rev != "aaaaaaa111" {
		t.Fatalf("input rev = %q, want the full locked rev", detail.Inputs[0].Rev)
	}
}

func TestCanonicalPendingIsNotHiddenByASecondaryMatchingInput(t *testing.T) {
	dir := t.TempDir()
	lockPath := filepath.Join(dir, "flake.lock")
	versionPath := filepath.Join(dir, "nixos-version")
	now := time.Now()

	writeVersion(t, versionPath, nixosVersionText("26.11", now.Add(-2*24*time.Hour), "run1234"))
	writeFlakeLock(t, lockPath, "canon999", now.Add(-20*24*time.Hour).Unix(), []testInput{
		{name: "other", rev: "run1234abc", lastModified: now.Add(-24 * time.Hour).Unix()},
	})

	c := NewSystem(lockPath, versionPath, "")
	defer c.Close()

	status := c.Snapshot()
	if status.Days != 1 {
		t.Fatalf("status = %+v, want the secondary input's one day", status)
	}
	if !status.RebuildPending {
		t.Fatal("pending canonical nixpkgs update was hidden by a secondary matching input")
	}
}

func TestDetailKeepsRevisionTimestampSeparateFromRebuildDate(t *testing.T) {
	root := t.TempDir()
	profiles := filepath.Join(root, "profiles")
	if err := os.Mkdir(profiles, 0o755); err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(root, "flake.lock")
	versionPath := filepath.Join(root, "nixos-version")
	now := time.Now().Truncate(time.Second)
	lockedAt := now.Add(-4 * 24 * time.Hour)
	writeVersion(t, versionPath, nixosVersionText("26.11", now.Add(-10*24*time.Hour), "2786a2a"))
	writeFlakeLock(t, lockPath, "2786a2a1234", lockedAt.Unix(), nil)
	if err := os.Symlink("/nix/store/system-1", filepath.Join(profiles, "system-1-link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("system-1-link", filepath.Join(profiles, "system")); err != nil {
		t.Fatal(err)
	}

	c := NewSystem(lockPath, versionPath, profiles)
	defer c.Close()

	detail := c.Detail(now)
	if detail.UsingLockMtime {
		t.Fatal("matching lock timestamp was mislabeled as a lock mtime fallback")
	}
	if detail.LastUpdate.Unix() != lockedAt.Unix() {
		t.Fatalf("LastUpdate = %v, want the nixpkgs revision timestamp %v", detail.LastUpdate, lockedAt)
	}
	if detail.Status != (Status{Days: 4}) {
		t.Fatalf("Status = %+v, want the revision's four days", detail.Status)
	}
	if detail.LastRebuild.IsZero() {
		t.Fatal("LastRebuild = zero, want the generation switch time")
	}
	if !detail.LastRebuild.After(detail.LastUpdate) {
		t.Fatalf("LastRebuild = %v, want it distinct from and after the revision timestamp %v",
			detail.LastRebuild, detail.LastUpdate)
	}
}

func TestDetailUsesRunningVersionDateWithoutMatchingLock(t *testing.T) {
	dir := t.TempDir()
	lockPath := filepath.Join(dir, "flake.lock")
	versionPath := filepath.Join(dir, "nixos-version")
	now := time.Now().Truncate(time.Second)
	runningDate := now.Add(-10 * 24 * time.Hour)
	version := nixosVersionText("26.11", runningDate, "bbbbbbb")
	writeVersion(t, versionPath, version)
	writeFlakeLock(t, lockPath, "cccccccc9999", now.Unix(), nil)

	c := NewSystem(lockPath, versionPath, "")
	defer c.Close()

	detail := c.Detail(now)
	want := versionDate(t, version)
	if detail.UsingLockMtime {
		t.Fatal("running version date was mislabeled as a lock mtime fallback")
	}
	if !detail.LastUpdate.Equal(want) {
		t.Fatalf("LastUpdate = %v, want the running version date %v", detail.LastUpdate, want)
	}
	if detail.Status.Days != daysSince(now, want) || !detail.Status.RebuildPending {
		t.Fatalf("Status = %+v, want the running version age with rebuild pending", detail.Status)
	}
}

func TestDetailLockOnlyUsesLockedTimestamp(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "flake.lock")
	now := time.Now().Truncate(time.Second)
	lockedAt := now.Add(-9*24*time.Hour - time.Hour)
	writeFlakeLock(t, lockPath, "2786a2a1234", lockedAt.Unix(), nil)
	if err := os.Chtimes(lockPath, now, now); err != nil {
		t.Fatal(err)
	}

	c := NewSystem(lockPath, "", "")
	defer c.Close()

	detail := c.Detail(now)
	if detail.UsingLockMtime {
		t.Fatal("lock-only timestamp was mislabeled as a lock mtime fallback")
	}
	if detail.LastUpdate.Unix() != lockedAt.Unix() {
		t.Fatalf("LastUpdate = %v, want the locked nixpkgs timestamp %v", detail.LastUpdate, lockedAt)
	}
	if detail.Status != (Status{Days: 9}) {
		t.Fatalf("Status = %+v, want nine days from the locked timestamp", detail.Status)
	}
}

func TestDetailMtimeFallbackFlagsUsingLockMtime(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "flake.lock")
	modified := time.Now().Add(-7 * 24 * time.Hour).Truncate(time.Second)
	writeFlakeLock(t, lockPath, "2786a2a1234", 0, nil)
	if err := os.Chtimes(lockPath, modified, modified); err != nil {
		t.Fatal(err)
	}
	now := modified.Add(7 * 24 * time.Hour)

	c := NewSystem(lockPath, "", "")
	defer c.Close()

	detail := c.Detail(now)
	if !detail.UsingLockMtime {
		t.Fatal("flake.lock mtime fallback did not set UsingLockMtime")
	}
	if detail.LastUpdate.Unix() != modified.Unix() {
		t.Fatalf("LastUpdate = %v, want the lock file mtime %v", detail.LastUpdate, modified)
	}
	if detail.Status != (Status{Days: 7}) {
		t.Fatalf("Status = %+v, want seven days from the lock mtime", detail.Status)
	}
}

func TestInvalidLockDoesNotFallBackToMtime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flake.lock")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	modified := time.Now().Add(-10 * 24 * time.Hour)
	if err := os.Chtimes(path, modified, modified); err != nil {
		t.Fatal(err)
	}

	c := NewSystem(path, "", "")
	defer c.Close()
	if status := c.Snapshot(); !status.Missing {
		t.Fatalf("invalid lock = %+v, want Missing", status)
	}
}

func TestDetailMissingLock(t *testing.T) {
	c := NewSystem(filepath.Join(t.TempDir(), "flake.lock"), "", t.TempDir())
	defer c.Close()

	detail := c.Detail(time.Now())
	if !detail.Status.Missing {
		t.Fatalf("Status = %+v, want Missing", detail.Status)
	}
	if len(detail.Inputs) != 0 || detail.TotalInputs != 0 {
		t.Fatalf("inputs = %+v/%d, want none", detail.Inputs, detail.TotalInputs)
	}
	if detail.Generation != 0 || detail.GenerationCount != 0 {
		t.Fatalf("generations = %d/%d, want 0/0", detail.Generation, detail.GenerationCount)
	}
}

// TestLockTimestampWinsWithoutVersionFile keeps New's lock-only path honest:
// the nixpkgs lastModified is used before the file's own mtime.
func TestLockTimestampWinsWithoutVersionFile(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "flake.lock")
	lockedAt := time.Now().Add(-9*24*time.Hour - time.Hour)
	writeFlakeLock(t, lockPath, "2786a2a1234", lockedAt.Unix(), nil)
	if err := os.Chtimes(lockPath, time.Now(), time.Now()); err != nil {
		t.Fatal(err)
	}

	c := NewSystem(lockPath, "", "")
	defer c.Close()

	if got, want := c.Snapshot(), (Status{Days: 9}); got != want {
		t.Fatalf("Snapshot() = %+v, want %+v", got, want)
	}
}

// TestLoadLockRealWorldInputShapes pins the flake.lock v7 encoding: root inputs
// are strings, followed inputs are arrays, and neither may abort the parse.
func TestLoadLockRealWorldInputShapes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flake.lock")
	body := `{
	  "nodes": {
	    "root": {
	      "inputs": {
	        "home-manager": "home-manager",
	        "nixpkgs": "nixpkgs_4",
	        "flake-parts": "flake-parts"
	      }
	    },
	    "flake-parts": {
	      "inputs": {
	        "nixpkgs-lib": ["toofan", "nixpkgs"],
	        "systems": "systems"
	      },
	      "locked": {"rev": "17c9d6c", "lastModified": 1782949081}
	    },
	    "home-manager": {
	      "inputs": {"nixpkgs": "nixpkgs_4"},
	      "locked": {"rev": "abc1234", "lastModified": 1796000000}
	    },
	    "nixpkgs_4": {
	      "locked": {"rev": "2786a2a", "lastModified": 1796395110}
	    },
	    "systems": {
	      "locked": {"rev": "deadbee", "lastModified": 1700000000}
	    },
	    "toofan": {
	      "inputs": {"nixpkgs": "nixpkgs_4"},
	      "locked": {"rev": "9999999", "lastModified": 1795000000}
	    }
	  },
	  "root": "root",
	  "version": 7
	}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	lock := loadLock(path)
	if lock == nil {
		t.Fatal("loadLock rejected a real flake.lock v7 file")
	}
	nixpkgs, ok := lock.rootInputNode("nixpkgs")
	if !ok || nixpkgs.Locked.Rev != "2786a2a" {
		t.Fatalf("nixpkgs = %+v/%v, want rev 2786a2a", nixpkgs, ok)
	}
	// A followed input is not a node and must resolve to nothing.
	if _, ok := lock.rootInputNode("nixpkgs-lib"); ok {
		t.Fatal("a followed array input resolved to a node")
	}
	inputs, total := readInputs(lock, time.Unix(1796395110, 0))
	if total != 3 || len(inputs) != 2 {
		t.Fatalf("inputs = %d of %d, want 2 of 3", len(inputs), total)
	}
	if inputs[0].Name != "flake-parts" || inputs[1].Name != "home-manager" {
		t.Fatalf("inputs = %+v, want flake-parts then home-manager", inputs)
	}
}

// TestLoadLockHostFile checks the actual machine's lockfile when it exists, so
// a real-world shape the fixtures miss fails here instead of in the bar.
func TestLoadLockHostFile(t *testing.T) {
	const path = "/etc/nixos/flake.lock"
	if _, err := os.Stat(path); err != nil {
		t.Skip("no /etc/nixos/flake.lock on this host")
	}
	if loadLock(path) == nil {
		t.Fatalf("loadLock rejected %s", path)
	}
}

func TestReadInputsTieBreaksByName(t *testing.T) {
	lock := &flakeLock{
		Root: "root",
		Nodes: map[string]lockNode{
			"root": {
				Inputs: map[string]lockInput{
					"nixpkgs": {Node: "np"},
					"zeta":    {Node: "z"},
					"alpha":   {Node: "a"},
				},
			},
			"np": {Locked: lockLocked{Rev: "np", LastModified: 100}},
			"z":  {Locked: lockLocked{Rev: "z", LastModified: 200}},
			"a":  {Locked: lockLocked{Rev: "a", LastModified: 200}},
		},
	}
	inputs, total := readInputs(lock, time.Unix(300, 0))
	if total != 3 || len(inputs) != 2 {
		t.Fatalf("inputs = %d of %d, want 2 of 3", len(inputs), total)
	}
	if inputs[0].Name != "alpha" || inputs[1].Name != "zeta" {
		t.Fatalf("inputs = %+v, want alpha then zeta", inputs)
	}
}

// TestDetailWithoutProfilesDirStaysIsolated keeps NewSystem(lockPath, "", "")
// off the host profile directory: an empty profilesDir reports no generations
// at all.
func TestDetailWithoutProfilesDirStaysIsolated(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "flake.lock")
	writeFlakeLock(t, lockPath, "2786a2a1234", time.Now().Add(-3*24*time.Hour).Unix(), nil)

	c := NewSystem(lockPath, "", "")
	defer c.Close()

	detail := c.Detail(time.Now())
	if detail.Generation != 0 || detail.GenerationCount != 0 || len(detail.Generations) != 0 || !detail.LastRebuild.IsZero() {
		t.Fatalf("generation = %d/%d %+v %v, want an isolated zero",
			detail.Generation, detail.GenerationCount, detail.Generations, detail.LastRebuild)
	}
}

// TestReadGenerationListsSymlinkTimesNewestFirst checks the card's generation
// list: numeric descending order, the current marker from the "system" symlink,
// and each entry's own symlink mtime instead of a followed /nix/store target.
func TestReadGenerationListsSymlinkTimesNewestFirst(t *testing.T) {
	profiles := t.TempDir()
	before := time.Now().Add(-time.Second)
	for _, number := range []int{2, 10, 3} {
		if err := os.Symlink(fmt.Sprintf("/nix/store/system-%d", number),
			filepath.Join(profiles, fmt.Sprintf("system-%d-link", number))); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("system-10-link", filepath.Join(profiles, "system")); err != nil {
		t.Fatal(err)
	}
	// Decoys that a profile directory also holds.
	if err := os.Symlink("/nix/store/system-x", filepath.Join(profiles, "system-link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/nix/store/home", filepath.Join(profiles, "home-manager-link")); err != nil {
		t.Fatal(err)
	}
	after := time.Now().Add(time.Second)

	generation, count, rebuilt, generations := readGeneration(profiles)
	if generation != 10 || count != 3 {
		t.Fatalf("active/count = %d/%d, want 10/3", generation, count)
	}
	if rebuilt.IsZero() {
		t.Fatal("rebuilt = zero, want the system symlink mtime")
	}
	if len(generations) != 3 {
		t.Fatalf("generations = %+v, want three entries", generations)
	}
	for index, want := range []int{10, 3, 2} {
		entry := generations[index]
		if entry.Number != want {
			t.Fatalf("generation %d = #%d, want #%d", index, entry.Number, want)
		}
		if entry.Current != (want == 10) {
			t.Fatalf("generation #%d current = %v", want, entry.Current)
		}
		if entry.Date.Before(before) || entry.Date.After(after) {
			t.Fatalf("generation #%d date = %v, want the symlink creation time", want, entry.Date)
		}
	}
}
