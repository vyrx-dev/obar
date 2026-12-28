package auto

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/workspaces"
)

type fakeSource struct {
	name      string
	syncFocus bool
	focused   chan uint64
	block     chan struct{}
	closed    atomic.Int32
}

func newFakeSource(name string, syncFocus bool) *fakeSource {
	return &fakeSource{
		name:      name,
		syncFocus: syncFocus,
		focused:   make(chan uint64, 4),
	}
}

func (f *fakeSource) Updates() <-chan struct{}                    { return nil }
func (f *fakeSource) WorkspacesFor(string) []workspaces.Workspace { return nil }
func (f *fakeSource) WorkspacesAll() []workspaces.Workspace       { return nil }
func (f *fakeSource) FocusedOutput() (string, bool)               { return "", false }
func (f *fakeSource) Focus(id uint64) error {
	if f.block != nil {
		<-f.block
	}
	f.focused <- id
	return nil
}
func (f *fakeSource) Close() error {
	f.closed.Add(1)
	return nil
}
func (f *fakeSource) SyncFocus() bool { return f.syncFocus }

func TestOpenPrecedence(t *testing.T) {
	tests := []struct {
		name         string
		env          map[string]string
		hasWayland   bool
		wantNiri     int
		wantSway     int
		wantWayland  int
		wantDisabled bool
		wantLogged   int
	}{
		{
			name:        "niri wins over sway and wayland",
			env:         map[string]string{"NIRI_SOCKET": "/tmp/niri.sock", "SWAYSOCK": "/tmp/sway.sock"},
			hasWayland:  true,
			wantNiri:    1,
			wantSway:    0,
			wantWayland: 0,
		},
		{
			name:        "sway wins over wayland",
			env:         map[string]string{"SWAYSOCK": "/tmp/sway.sock"},
			hasWayland:  true,
			wantNiri:    0,
			wantSway:    1,
			wantWayland: 0,
		},
		{
			name:        "wayland used when no native env set",
			env:         map[string]string{},
			hasWayland:  true,
			wantNiri:    0,
			wantSway:    0,
			wantWayland: 1,
		},
		{
			name:         "disabled fallback logs once when nothing available",
			env:          map[string]string{},
			hasWayland:   false,
			wantNiri:     0,
			wantSway:     0,
			wantWayland:  1,
			wantDisabled: true,
			wantLogged:   1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var niriCalls, swayCalls, waylandCalls, logCalls int
			var swayArg string

			niriSrc := newFakeSource("niri", false)
			swaySrc := newFakeSource("sway", false)
			wlSrc := newFakeSource("wayland", true)

			src := openWith(openDeps{
				getenv: func(k string) string { return tc.env[k] },
				newNiri: func() workspaces.Source {
					niriCalls++
					return niriSrc
				},
				newSway: func(sock string) workspaces.Source {
					swayCalls++
					swayArg = sock
					return swaySrc
				},
				newWayland: func() workspaces.Source {
					waylandCalls++
					if tc.hasWayland {
						return wlSrc
					}
					return nil
				},
				logNoAvail: func() { logCalls++ },
			})

			if niriCalls != tc.wantNiri {
				t.Fatalf("niriCalls = %d, want %d", niriCalls, tc.wantNiri)
			}
			if swayCalls != tc.wantSway {
				t.Fatalf("swayCalls = %d, want %d", swayCalls, tc.wantSway)
			}
			if tc.wantSway > 0 && swayArg != tc.env["SWAYSOCK"] {
				t.Fatalf("sway socket = %q, want %q", swayArg, tc.env["SWAYSOCK"])
			}
			if waylandCalls != tc.wantWayland {
				t.Fatalf("waylandCalls = %d, want %d", waylandCalls, tc.wantWayland)
			}
			if logCalls != tc.wantLogged {
				t.Fatalf("logCalls = %d, want %d", logCalls, tc.wantLogged)
			}

			_, isDisabled := src.(disabled)
			if isDisabled != tc.wantDisabled {
				t.Fatalf("disabled = %v, want %v (type %T)", isDisabled, tc.wantDisabled, src)
			}
			if isDisabled {
				if src.Updates() != nil {
					t.Fatal("disabled.Updates() != nil")
				}
				if got := src.WorkspacesFor("eDP-1"); got != nil {
					t.Fatalf("disabled.WorkspacesFor() = %v, want nil", got)
				}
				if got := src.WorkspacesAll(); got != nil {
					t.Fatalf("disabled.WorkspacesAll() = %v, want nil", got)
				}
				if out, ok := src.FocusedOutput(); ok || out != "" {
					t.Fatalf("disabled.FocusedOutput() = (%q, %v), want (\"\", false)", out, ok)
				}
				if err := src.Focus(1); err != nil {
					t.Fatalf("disabled.Focus() = %v, want nil", err)
				}
				if err := src.Close(); err != nil {
					t.Fatalf("disabled.Close() = %v, want nil", err)
				}
				if err := src.Close(); err != nil {
					t.Fatalf("second disabled.Close() = %v, want nil", err)
				}
			}
		})
	}
}

func TestRequestFocus(t *testing.T) {
	// Nil and disabled must be silent no-ops.
	RequestFocus(nil, 1)
	RequestFocus(disabled{}, 2)

	// Synchronous source runs inline before RequestFocus returns.
	syncSrc := newFakeSource("wayland", true)
	RequestFocus(syncSrc, 42)
	select {
	case id := <-syncSrc.focused:
		if id != 42 {
			t.Fatalf("sync focus id = %d, want 42", id)
		}
	default:
		t.Fatal("sync RequestFocus did not invoke Focus synchronously")
	}

	// Asynchronous source must return without waiting for a blocking Focus.
	asyncSrc := newFakeSource("niri", false)
	asyncSrc.block = make(chan struct{})
	returned := make(chan struct{})
	go func() {
		RequestFocus(asyncSrc, 99)
		close(returned)
	}()
	select {
	case <-returned:
	case <-time.After(time.Second):
		close(asyncSrc.block)
		t.Fatal("async RequestFocus blocked waiting for Focus to finish")
	}
	close(asyncSrc.block)
	select {
	case id := <-asyncSrc.focused:
		if id != 99 {
			t.Fatalf("async focus id = %d, want 99", id)
		}
	case <-time.After(time.Second):
		t.Fatal("async RequestFocus did not invoke Focus")
	}
}

func TestOpenSkipsUnreachableSockets(t *testing.T) {
	swaySrc := newFakeSource("sway", false)
	wlSrc := newFakeSource("wayland", true)

	src := openWith(openDeps{
		getenv: func(k string) string {
			switch k {
			case "NIRI_SOCKET":
				return "/tmp/stale-niri.sock"
			case "SWAYSOCK":
				return "/tmp/live-sway.sock"
			default:
				return ""
			}
		},
		socketLive: func(path string) bool { return path == "/tmp/live-sway.sock" },
		newNiri:    func() workspaces.Source { t.Fatal("stale NIRI_SOCKET should not be selected"); return nil },
		newSway:    func(string) workspaces.Source { return swaySrc },
		newWayland: func() workspaces.Source { return wlSrc },
	})
	if src != swaySrc {
		t.Fatalf("got %v, want live swaySrc when NIRI_SOCKET is stale", src)
	}

	src = openWith(openDeps{
		getenv: func(k string) string {
			if k == "SWAYSOCK" {
				return "/tmp/stale-sway.sock"
			}
			return ""
		},
		socketLive: func(string) bool { return false },
		newSway:    func(string) workspaces.Source { t.Fatal("stale SWAYSOCK should not be selected"); return nil },
		newWayland: func() workspaces.Source { return wlSrc },
	})
	if src != wlSrc {
		t.Fatalf("got %v, want wlSrc when SWAYSOCK is stale", src)
	}
}
