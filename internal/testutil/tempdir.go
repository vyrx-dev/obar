// Package testutil holds small test helpers shared by the obar test suites.
package testutil

import (
	"os"
	"testing"
)

// ShortTempDir creates a short temp directory under /tmp so socket paths stay
// well under Linux's 108-byte sun_path limit even when TMPDIR itself is long.
// It fails the test directly on error rather than silently falling back to a
// long path.
func ShortTempDir(t testing.TB) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "obar-*")
	if err != nil {
		t.Fatalf("short temp dir: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}
