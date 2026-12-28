// Package auto selects the active compositor workspace backend.
package auto

import (
	"fmt"
	"net"
	"os"
	"time"

	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/sway"
	"github.com/vyrx-dev/obar/internal/wl"
	"github.com/vyrx-dev/obar/internal/workspaces"
)

// syncFocuser is implemented by workspace sources whose Focus writes directly
// onto an already-open non-blocking transport (such as the shared Wayland
// connection) rather than dialing a separate IPC socket.
type syncFocuser interface {
	SyncFocus() bool
}

// waylandWorkspaceProvider is the subset of *wl.Client needed for lazy generic
// workspace binding.
type waylandWorkspaceProvider interface {
	WorkspaceSource() workspaces.Source
}

type openDeps struct {
	getenv     func(string) string
	socketLive func(string) bool
	newNiri    func() workspaces.Source
	newSway    func(string) workspaces.Source
	newWayland func() workspaces.Source
	logNoAvail func()
}

// probeUnixSocket checks whether path points to a live Unix socket so a stale
// inherited NIRI_SOCKET or SWAYSOCK from another session does not mask the
// active compositor's backend.
func probeUnixSocket(path string) bool {
	conn, err := net.DialTimeout("unix", path, 50*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// Open selects one workspace backend using strict precedence:
//  1. Native niri IPC when NIRI_SOCKET is set and reachable.
//  2. Native Sway i3-IPC when SWAYSOCK is set and reachable.
//  3. Generic Wayland ext_workspace_manager_v1 on wlClient.
//  4. A zero-allocation disabled fallback that disables workspaces cleanly.
//
// Only the winning backend is instantiated or bound.
func Open(wlClient *wl.Client) workspaces.Source {
	var provider waylandWorkspaceProvider
	if wlClient != nil {
		provider = wlClient
	}
	return openWith(openDeps{
		getenv:     os.Getenv,
		socketLive: probeUnixSocket,
		newNiri:    func() workspaces.Source { return niri.NewClient() },
		newSway:    func(sock string) workspaces.Source { return sway.NewClient(sock) },
		newWayland: func() workspaces.Source {
			if provider == nil {
				return nil
			}
			return provider.WorkspaceSource()
		},
		logNoAvail: func() {
			fmt.Fprintln(os.Stderr, "obar: no workspace backend available, running without workspaces")
		},
	})
}

func openWith(deps openDeps) workspaces.Source {
	isLive := func(path string) bool {
		if path == "" {
			return false
		}
		if deps.socketLive == nil {
			return true
		}
		return deps.socketLive(path)
	}
	if sock := deps.getenv("NIRI_SOCKET"); isLive(sock) {
		return deps.newNiri()
	}
	if sock := deps.getenv("SWAYSOCK"); isLive(sock) {
		return deps.newSway(sock)
	}
	if deps.newWayland != nil {
		if src := deps.newWayland(); src != nil {
			return src
		}
	}
	if deps.logNoAvail != nil {
		deps.logNoAvail()
	}
	return disabled{}
}

// RequestFocus activates workspace id on source. Sources that perform focus
// directly over an already-open Wayland connection run inline with zero extra
// goroutines; socket-dialing IPC backends run asynchronously so pointer clicks
// and scroll events never stall the main loop.
func RequestFocus(source workspaces.Source, id uint64) {
	if source == nil {
		return
	}
	if _, ok := source.(disabled); ok {
		return
	}
	if sf, ok := source.(syncFocuser); ok && sf.SyncFocus() {
		_ = source.Focus(id)
		return
	}
	go func() {
		_ = source.Focus(id)
	}()
}

// disabled is a zero-sized no-op workspaces.Source used when no compositor
// workspace backend is available.
type disabled struct{}

var _ workspaces.Source = disabled{}

func (disabled) Updates() <-chan struct{}                    { return nil }
func (disabled) WorkspacesFor(string) []workspaces.Workspace { return nil }
func (disabled) WorkspacesAll() []workspaces.Workspace       { return nil }
func (disabled) FocusedOutput() (string, bool)               { return "", false }
func (disabled) Focus(uint64) error                          { return nil }
func (disabled) Close() error                                { return nil }
func (disabled) SyncFocus() bool                             { return true }
