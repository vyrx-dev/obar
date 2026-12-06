package powerprofile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// installShim puts a fake powerprofilesctl first on PATH. It never touches the
// real power profiles; each test drives it through environment variables.
func installShim(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	logPath := filepath.Join(dir, "set.log")
	script := `#!/bin/sh
case "$1" in
  list)
    printf '%s' "$POWERPROFILE_LIST"
    ;;
  get)
    printf '%s' "$POWERPROFILE_GET"
    ;;
  set)
    if [ -n "$POWERPROFILE_SET_FAIL" ]; then
      printf '%s\n' "$POWERPROFILE_SET_FAIL" >&2
      exit 1
    fi
    printf '%s\n' "$2" >> "$POWERPROFILE_SET_LOG"
    ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "powerprofilesctl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("POWERPROFILE_SET_LOG", logPath)
	return logPath
}

func TestListParsesTheStarredProfile(t *testing.T) {
	installShim(t)
	t.Setenv("POWERPROFILE_LIST", "* performance:\n  balanced:\n  power-saver:\n")

	profiles, current, err := List()
	if err != nil {
		t.Fatalf("List() = %v", err)
	}
	want := []string{"performance", "balanced", "power-saver"}
	if strings.Join(profiles, ",") != strings.Join(want, ",") {
		t.Fatalf("profiles = %v, want %v", profiles, want)
	}
	if current != "performance" {
		t.Fatalf("current = %q, want performance", current)
	}
}

func TestListFallsBackToGetWithoutAStar(t *testing.T) {
	installShim(t)
	t.Setenv("POWERPROFILE_LIST", "  balanced:\n  power-saver:\n")
	t.Setenv("POWERPROFILE_GET", "balanced\n")

	profiles, current, err := List()
	if err != nil {
		t.Fatalf("List() = %v", err)
	}
	if len(profiles) != 2 || profiles[0] != "balanced" || profiles[1] != "power-saver" {
		t.Fatalf("profiles = %v", profiles)
	}
	if current != "balanced" {
		t.Fatalf("current = %q, want the get fallback", current)
	}
}

func TestListRejectsEmptyAndMalformedOutput(t *testing.T) {
	installShim(t)
	for name, output := range map[string]string{
		"empty":     "",
		"malformed": "Degraded: no profiles at all\n",
		"header":    "Profiles:\n\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("POWERPROFILE_LIST", output)
			profiles, current, err := List()
			if err == nil {
				t.Fatalf("List() = %v, %q; want an error", profiles, current)
			}
			if !strings.Contains(err.Error(), "no profiles") {
				t.Fatalf("error = %v, want a no-profiles error", err)
			}
		})
	}
}

func TestListAcceptsProfilesWithDashesAndDigits(t *testing.T) {
	installShim(t)
	t.Setenv("POWERPROFILE_LIST", "* power-saver-2:\n")

	profiles, current, err := List()
	if err != nil {
		t.Fatalf("List() = %v", err)
	}
	if len(profiles) != 1 || profiles[0] != "power-saver-2" || current != "power-saver-2" {
		t.Fatalf("parsed = %v, %q", profiles, current)
	}
}

func TestSetPassesTheProfileAndReportsFailure(t *testing.T) {
	logPath := installShim(t)
	if err := Set("balanced"); err != nil {
		t.Fatalf("Set(balanced) = %v", err)
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(data)); got != "balanced" {
		t.Fatalf("logged profile = %q, want balanced", got)
	}

	t.Setenv("POWERPROFILE_SET_FAIL", "unknown profile")
	err = Set("bogus")
	if err == nil {
		t.Fatal("Set(bogus) succeeded")
	}
	if !strings.Contains(err.Error(), "powerprofilesctl set bogus") || !strings.Contains(err.Error(), "unknown profile") {
		t.Fatalf("error = %v, want the profile and child message", err)
	}
}
