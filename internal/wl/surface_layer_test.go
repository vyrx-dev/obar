package wl

import (
	"net"
	"path/filepath"
	"testing"

	"github.com/rajveermalviya/go-wayland/wayland/client"

	"github.com/vyrx-dev/obar/internal/wl/proto/layershell"
)

func TestSupportsSetLayerVersionGate(t *testing.T) {
	var nilClient *Client
	if nilClient.SupportsSetLayer() {
		t.Fatal("nil client reported SetLayer support")
	}
	client := &Client{}
	if client.SupportsSetLayer() {
		t.Fatal("v0 layer-shell reported SetLayer support")
	}
	client.Globals.LayerShellVersion = 1
	if client.SupportsSetLayer() {
		t.Fatal("v1 layer-shell reported SetLayer support")
	}
	client.Globals.LayerShellVersion = 2
	if !client.SupportsSetLayer() {
		t.Fatal("v2 layer-shell did not report SetLayer support")
	}

	// An unbound surface is a safe no-op rather than a crash.
	surface := &LayerSurface{client: client}
	if err := surface.SetLayer(LayerOverlay); err != nil {
		t.Fatalf("unbound SetLayer error = %v", err)
	}
}

type testWaylandSocket struct {
	ctx      *client.Context
	server   *net.UnixConn
	listener *net.UnixListener
}

func newTestWaylandSocket(t *testing.T) *testWaylandSocket {
	t.Helper()
	path := filepath.Join(t.TempDir(), "wl.sock")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatalf("listen unix: %v", err)
	}
	accepted := make(chan *net.UnixConn, 1)
	acceptErr := make(chan error, 1)
	go func() {
		conn, err := listener.AcceptUnix()
		if err != nil {
			acceptErr <- err
			return
		}
		accepted <- conn
	}()
	display, err := client.Connect(path)
	if err != nil {
		_ = listener.Close()
		t.Fatalf("connect test compositor: %v", err)
	}
	socket := &testWaylandSocket{ctx: display.Context(), listener: listener}
	select {
	case socket.server = <-accepted:
	case err := <-acceptErr:
		_ = display.Context().Close()
		_ = listener.Close()
		t.Fatalf("accept test compositor connection: %v", err)
	}
	t.Cleanup(func() {
		socket.closeServer()
		_ = display.Context().Close()
		_ = listener.Close()
	})
	return socket
}

func (s *testWaylandSocket) closeServer() {
	if s.server == nil {
		return
	}
	_ = s.server.Close()
	s.server = nil
}

func newSetLayerTestSurface(layerSocket, surfaceSocket *testWaylandSocket) *LayerSurface {
	if surfaceSocket == nil {
		surfaceSocket = layerSocket
	}
	return &LayerSurface{
		client:    &Client{Globals: Globals{LayerShellVersion: 2}},
		wlSurface: client.NewSurface(surfaceSocket.ctx),
		layerSurf: layershell.NewLayerSurface(layerSocket.ctx),
		layer:     LayerTop,
	}
}

func TestSetLayerUpdatesLayerOnSuccess(t *testing.T) {
	socket := newTestWaylandSocket(t)
	surface := newSetLayerTestSurface(socket, nil)
	if err := surface.SetLayer(LayerOverlay); err != nil {
		t.Fatalf("SetLayer(Overlay) error = %v", err)
	}
	if surface.layer != LayerOverlay {
		t.Fatalf("layer = %d after successful SetLayer, want %d", surface.layer, LayerOverlay)
	}
}

func TestSetLayerHiddenStoresRequestedLayer(t *testing.T) {
	socket := newTestWaylandSocket(t)
	surface := newSetLayerTestSurface(socket, nil)
	surface.hidden = true
	socket.closeServer()
	if err := surface.SetLayer(LayerOverlay); err != nil {
		t.Fatalf("hidden SetLayer error = %v", err)
	}
	if surface.layer != LayerOverlay {
		t.Fatalf("hidden layer = %d, want %d", surface.layer, LayerOverlay)
	}
}

func TestSetLayerErrorPreservesLayerForRetry(t *testing.T) {
	t.Run("set layer request", func(t *testing.T) {
		socket := newTestWaylandSocket(t)
		surface := newSetLayerTestSurface(socket, nil)
		socket.closeServer()
		if err := surface.SetLayer(LayerOverlay); err == nil {
			t.Fatal("SetLayer succeeded after the compositor connection closed")
		}
		if surface.layer != LayerTop {
			t.Fatalf("layer = %d after SetLayer error, want unchanged %d", surface.layer, LayerTop)
		}
	})

	t.Run("commit", func(t *testing.T) {
		layerSocket := newTestWaylandSocket(t)
		surfaceSocket := newTestWaylandSocket(t)
		surface := newSetLayerTestSurface(layerSocket, surfaceSocket)
		surfaceSocket.closeServer()
		if err := surface.SetLayer(LayerOverlay); err == nil {
			t.Fatal("SetLayer succeeded when the surface commit failed")
		}
		if surface.layer != LayerTop {
			t.Fatalf("layer = %d after commit error, want unchanged %d", surface.layer, LayerTop)
		}
	})
}
