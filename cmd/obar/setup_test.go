package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vyrx-dev/obar/internal/deps"
	"github.com/vyrx-dev/obar/internal/notify"
	"github.com/vyrx-dev/obar/internal/settings"
)

func TestSetupOnce(t *testing.T) {
	t.Setenv("PATH", "")
	for _, tc := range []struct {
		name                  string
		owner, enabled, toast bool
	}{
		{"missing", true, true, true}, {"disabled", true, false, false}, {"other owner", false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("XDG_STATE_HOME", dir)
			m := notify.NewManager()
			defer m.Close()
			layout := []settings.Module{{ID: "volume", Enabled: tc.enabled}}
			firstRunSetup(func() bool { return tc.owner }, m, layout, deps.Clients{})
			if _, err := os.Stat(filepath.Join(dir, "obar", "setup-notified")); err != nil {
				t.Fatal(err)
			}
			items := m.Display()
			if tc.toast {
				if len(items) != 1 || items[0].Summary != "obar setup: 2 missing" || items[0].Body[0] != "Run: obar --setup" {
					t.Fatal(items)
				}
				if !m.Dismiss(items[0].ID, notify.ReasonDismissed) {
					t.Fatal("not dismissible")
				}
			} else if len(items) != 0 {
				t.Fatal(items)
			}
			firstRunSetup(func() bool { t.Fatal("probed again"); return true }, m, layout, deps.Clients{})
		})
	}
}

func TestSetupReadsLayoutWithoutSeeding(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("PATH", "")
	t.Setenv("OBAR_INTER_FONT_DIR", "")
	t.Setenv("OBAR_NERD_FONT_DIR", "")
	t.Setenv("DBUS_SYSTEM_BUS_ADDRESS", "unix:path=/dev/null")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/dev/null")
	path := filepath.Join(dir, "obar", "config.toml")
	if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	for _, config := range []string{"[modules]\nleft=[]\ncenter=[]\nright=[\"ai\"]\n", "[broken"} {
		if err := os.WriteFile(path, []byte(config), 0600); err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := setupCommand(&buf, nil, false, true); err != nil {
			t.Fatal(err)
		}
		custom := config != "[broken"
		if strings.Contains(buf.String(), "ai-usagebar") != custom || strings.Contains(buf.String(), "wpctl") == custom {
			t.Fatal(buf.String())
		}
		if raw, err := os.ReadFile(path); err != nil || string(raw) != config {
			t.Fatal("config changed")
		}
	}
}
