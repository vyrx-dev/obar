package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/vyrx-dev/obar/internal/deps"
	"github.com/vyrx-dev/obar/internal/notify"
	"github.com/vyrx-dev/obar/internal/settings"
)

// Run once off the frame path. Manager.Add wakes the main loop just as it
// does for a D-Bus request. No Wayland objects are touched by this worker.
func firstRunSetup(owns func() bool, manager *notify.Manager, modules []settings.Module, clients deps.Clients) {
	dir := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(dir) {
		home, err := os.UserHomeDir()
		if err != nil {
			return
		}
		dir = filepath.Join(home, ".local", "state")
	}
	path := filepath.Join(dir, "obar", "setup-notified")
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return
	}
	n := 0
	if owns() {
		n = deps.MissingWithClients(modules, clients)
	}
	// Claim the one notification across concurrent Wayland sessions, even
	// when this first launch is healthy or another daemon owns the name.
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	file.Close()
	if n > 0 && owns() {
		manager.Add(0, notify.Content{
			AppName: "OBAR", Summary: fmt.Sprintf("obar setup: %d missing", n),
			Body: []string{"Run: obar --setup"}, Urgency: notify.UrgencyNormal, ExpireTimeout: 6000,
		}, time.Now())
	}
}
