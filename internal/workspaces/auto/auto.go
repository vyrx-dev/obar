// Package auto selects the active compositor workspace backend.
package auto

import (
	"fmt"
	"os"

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
	newNiri    func() workspaces.Source
	newSway    func(string) workspaces.Source
	newWayland func() workspaces.Source
	logNoAvail func()
}

// Open selects one workspace backend using strict precedence:
//  1. Native niri IPC when NIRI_SOCKET is set.
//  2. Native Sway i3-IPC when SWAYSOCK is set.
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
		getenv:  os.Getenv,
		newNiri: func() workspaces.Source { return niri.NewClient() },
		newSway: func(sock string) workspaces.Source { return sway.NewClient(sock) },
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
	if deps.getenv("NIRI_SOCKET") != "" {
		return deps.newNiri()
	}
	if sock := deps.getenv("SWAYSOCK"); sock != "" {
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
