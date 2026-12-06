package notify

import (
	"bufio"
	"bytes"
	"context"
	"image"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/vyrx-dev/obar/internal/testutil"
)

func startPrivateSessionBus(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("dbus-daemon"); err != nil {
		t.Skip("dbus-daemon is not installed")
	}
	socket := filepath.Join(testutil.ShortTempDir(t), "bus")
	command := exec.Command("dbus-daemon", "--session", "--print-address=1", "--nofork", "--nopidfile", "--address=unix:path="+socket)
	output, err := command.StdoutPipe()
	if err != nil {
		t.Fatalf("dbus-daemon stdout: %v", err)
	}
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		t.Fatalf("start dbus-daemon: %v", err)
	}
	t.Cleanup(func() {
		if command.Process == nil {
			return
		}
		_ = command.Process.Signal(syscall.SIGTERM)
		waited := make(chan struct{})
		go func() {
			_ = command.Wait()
			close(waited)
		}()
		select {
		case <-waited:
		case <-time.After(5 * time.Second):
			_ = command.Process.Kill()
			<-waited
		}
	})
	address, err := bufio.NewReader(output).ReadString('\n')
	if err != nil {
		t.Fatalf("read dbus-daemon address: %v (%s)", err, stderr.String())
	}
	address = strings.TrimSpace(address)
	if address == "" {
		t.Fatalf("dbus-daemon printed no address (%s)", stderr.String())
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", address)
	return address
}

func waitFor(t *testing.T, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func newTestServer(t *testing.T) *Server {
	t.Helper()
	updates := make(chan struct{}, 8)
	server := NewServer("test-version", func() {
		select {
		case updates <- struct{}{}:
		default:
		}
	}, nil)
	t.Cleanup(server.Close)
	waitFor(t, "notification name", server.Owns)
	return server
}

func TestServerAnswersFreedesktopMethods(t *testing.T) {
	startPrivateSessionBus(t)
	server := newTestServer(t)

	client, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	object := client.Object(notificationsBus, dbus.ObjectPath(notificationsPath))

	var capabilities []string
	if err := object.Call(notificationsInterface+".GetCapabilities", 0).Store(&capabilities); err != nil {
		t.Fatalf("GetCapabilities: %v", err)
	}
	if len(capabilities) != 3 || capabilities[0] != "body" || capabilities[1] != "actions" || capabilities[2] != "icon-static" {
		t.Fatalf("capabilities = %q", capabilities)
	}

	var name, vendor, version, spec string
	if err := object.Call(notificationsInterface+".GetServerInformation", 0).Store(&name, &vendor, &version, &spec); err != nil {
		t.Fatalf("GetServerInformation: %v", err)
	}
	if name != "obar" || vendor != "vyrx-dev" || version != "test-version" || spec != "1.2" {
		t.Fatalf("server info = %q %q %q %q", name, vendor, version, spec)
	}

	var id uint32
	actions := []string{"default", "Open", "reply", "Reply"}
	hints := map[string]dbus.Variant{
		"urgency":       dbus.MakeVariant(byte(2)),
		"category":      dbus.MakeVariant("im"),
		"resident":      dbus.MakeVariant(false),
		"desktop-entry": dbus.MakeVariant("org.example.App.desktop"),
	}
	if err := object.Call(notificationsInterface+".Notify", 0, "app", uint32(0), "icon", "hello", "body", actions, hints, int32(-1)).Store(&id); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if id == 0 {
		t.Fatal("Notify returned id 0")
	}
	waitFor(t, "toast in model", func() bool { return server.Manager().Total() == 1 })
	visible := server.Manager().Display()
	if visible[0].Summary != "hello" || visible[0].Urgency != UrgencyCritical || len(visible[0].Actions) != 2 {
		t.Fatalf("toast = %+v", visible[0])
	}

	if err := object.Call(notificationsInterface+".CloseNotification", 0, id).Err; err != nil {
		t.Fatalf("CloseNotification: %v", err)
	}
	signals := server.Manager().TakeSignals()
	if len(signals) != 1 || signals[0].ID != id || signals[0].Reason != ReasonClosed {
		t.Fatalf("close signals = %+v", signals)
	}
	server.EmitSignals(signals)
}

func TestServerEmitsSignalsToClients(t *testing.T) {
	startPrivateSessionBus(t)
	server := newTestServer(t)

	client, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	if err := client.AddMatchSignal(dbus.WithMatchInterface(notificationsInterface)); err != nil {
		t.Fatal(err)
	}
	signals := make(chan *dbus.Signal, 16)
	client.Signal(signals)
	object := client.Object(notificationsBus, dbus.ObjectPath(notificationsPath))

	var id uint32
	if err := object.Call(notificationsInterface+".Notify", 0, "app", uint32(0), "", "hello", "body",
		[]string{"default", "Open"}, map[string]dbus.Variant{}, int32(0)).Store(&id); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	waitFor(t, "toast in model", func() bool { return server.Manager().Total() == 1 })

	server.Manager().Activate(id, "default")
	server.EmitSignals(server.Manager().TakeSignals())

	var closed, invoked bool
	deadline := time.After(5 * time.Second)
	for !closed || !invoked {
		select {
		case <-deadline:
			t.Fatalf("signals closed=%v invoked=%v", closed, invoked)
		case signal := <-signals:
			if signal == nil || len(signal.Body) < 2 {
				continue
			}
			switch signal.Name {
			case notificationsInterface + ".ActionInvoked":
				if signal.Body[0].(uint32) == id && signal.Body[1].(string) == "default" {
					invoked = true
				}
			case notificationsInterface + ".NotificationClosed":
				if signal.Body[0].(uint32) == id && signal.Body[1].(uint32) == uint32(ReasonDismissed) {
					closed = true
				}
			}
		}
	}
}

func TestServerWaitsForAnotherOwnerAndTakesOver(t *testing.T) {
	startPrivateSessionBus(t)

	holder, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	reply, err := holder.RequestName(notificationsBus, dbus.NameFlagDoNotQueue)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("holder RequestName = %v, %v", reply, err)
	}

	server := NewServer("test-version", nil, nil)
	t.Cleanup(server.Close)
	time.Sleep(50 * time.Millisecond)
	if server.Owns() {
		t.Fatal("server stole the name from its holder")
	}

	holder.Close()
	waitFor(t, "takeover after the owner left", server.Owns)

	client, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	var capabilities []string
	if err := client.Object(notificationsBus, dbus.ObjectPath(notificationsPath)).
		Call(notificationsInterface+".GetCapabilities", 0).Store(&capabilities); err != nil {
		t.Fatalf("GetCapabilities after takeover: %v", err)
	}
	if len(capabilities) != 3 {
		t.Fatalf("capabilities = %q", capabilities)
	}
}

func TestNotifySendOnPrivateBus(t *testing.T) {
	if _, err := exec.LookPath("notify-send"); err != nil {
		t.Skip("notify-send is not installed")
	}
	startPrivateSessionBus(t)
	server := newTestServer(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "notify-send", "--app-name=obar-test", "hello", "body")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("notify-send: %v (%s)", err, output)
	}
	waitFor(t, "notify-send toast", func() bool { return server.Manager().Total() == 1 })
	visible := server.Manager().Display()
	if visible[0].Summary != "hello" {
		t.Fatalf("summary = %q", visible[0].Summary)
	}
}

func TestServerSurvivesMissingBus(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+filepath.Join(t.TempDir(), "missing"))
	server := NewServer("test-version", nil, nil)
	t.Cleanup(server.Close)
	if server.Owns() {
		t.Fatal("server claims a name without a bus")
	}
	if server.Manager().Add(0, Content{Summary: "x"}, time.Now()) == 0 {
		t.Fatal("model unusable without a bus")
	}
}

func TestServerLosesNameAndRecovers(t *testing.T) {
	startPrivateSessionBus(t)
	server := newTestServer(t)
	server.Manager().Add(0, Content{Summary: "old toast", Urgency: UrgencyNormal}, time.Now())
	server.Manager().Dismiss(1, ReasonDismissed)

	thief, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	reply, err := thief.RequestName(notificationsBus, dbus.NameFlagReplaceExisting|dbus.NameFlagDoNotQueue)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("thief RequestName = %v, %v", reply, err)
	}
	waitFor(t, "name stolen", func() bool { return !server.Owns() })
	waitFor(t, "model cleared after name loss", func() bool {
		return server.Manager().Total() == 0 && server.Manager().History() == 0 &&
			len(server.Manager().TakeSignals()) == 0
	})

	if server.Manager().Add(0, Content{Summary: "queued"}, time.Now()) == 0 {
		t.Fatal("model stopped after losing the name")
	}
	thief.Close()
	waitFor(t, "name recovered", server.Owns)
}

type imageDataFixture struct {
	Width      int32
	Height     int32
	RowStride  int32
	HasAlpha   bool
	BitsSample int32
	Channels   int32
	Data       []byte
}

func TestImageJobsAreBoundedAndDropWhenBusy(t *testing.T) {
	var active, peak atomic.Int32
	release := make(chan struct{})
	server := &Server{
		images:    make(chan ImageResult, 8),
		imageSlot: make(chan struct{}, 1),
		done:      make(chan struct{}),
	}
	server.setDecoder(func(any) *image.NRGBA {
		now := active.Add(1)
		for {
			seen := peak.Load()
			if now <= seen || peak.CompareAndSwap(seen, now) {
				break
			}
		}
		<-release
		active.Add(-1)
		return image.NewNRGBA(image.Rect(0, 0, 10, 10))
	})

	// Every job is submitted while the first decode still holds the only slot,
	// so they all take the drop path instead of queueing goroutines.
	for id := 0; id < 100; id++ {
		server.startImageJob(imageJob{ID: uint32(id + 1), Created: time.Now(), Data: struct{}{}})
	}
	close(release)

	select {
	case result := <-server.Images():
		if result.ID == 0 || result.Image == nil {
			t.Fatalf("result = %+v", result)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the first image job never finished")
	}
	if got := peak.Load(); got != 1 {
		t.Fatalf("concurrent decodes = %d, want at most one", got)
	}
	deadline := time.Now().Add(time.Second)
	for len(server.imageSlot) != 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if len(server.imageSlot) != 0 {
		t.Fatal("the decode slot was not released")
	}
	select {
	case result := <-server.Images():
		t.Fatalf("a dropped job still produced %+v", result)
	default:
	}
	close(server.done)
}

func TestNotifyReplyDoesNotWaitForImageDecode(t *testing.T) {
	startPrivateSessionBus(t)
	server := newTestServer(t)
	server.setDecoder(func(any) *image.NRGBA {
		time.Sleep(250 * time.Millisecond)
		return image.NewNRGBA(image.Rect(0, 0, 80, 80))
	})

	client, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	object := client.Object(notificationsBus, dbus.ObjectPath(notificationsPath))
	hint := dbus.MakeVariantWithSignature(imageDataFixture{
		Width: 1, Height: 1, RowStride: 4, HasAlpha: true, BitsSample: 8, Channels: 4,
		Data: []byte{0xff, 0x20, 0x30, 0x40},
	}, dbus.ParseSignatureMust("(iiibiiay)"))

	started := time.Now()
	var id uint32
	if err := object.Call(notificationsInterface+".Notify", 0, "app", uint32(0), "icon", "slow image", "body",
		[]string{}, map[string]dbus.Variant{"image-data": hint}, int32(0)).Store(&id); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if elapsed := time.Since(started); elapsed > 100*time.Millisecond {
		t.Fatalf("Notify reply waited %v for the image decode", elapsed)
	}
	if id == 0 {
		t.Fatal("no id")
	}
	select {
	case result := <-server.Images():
		if result.ID != id || result.Image == nil {
			t.Fatalf("image result = %+v", result)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("image decode never finished")
	}
}

func TestNotifyClearsImageColumnWhenSlotBusy(t *testing.T) {
	manager, _ := newTestManager()
	server := &Server{
		manager:   manager,
		images:    make(chan ImageResult, 8),
		imageSlot: make(chan struct{}, 1),
		done:      make(chan struct{}),
	}
	server.scale.Store(2)
	// Occupy the only decode slot so the image job is dropped.
	server.imageSlot <- struct{}{}

	id := server.notify("app", 0, "icon", "summary", "body", []string{}, nil, int32(0))
	if id == 0 {
		t.Fatal("Notify returned no id")
	}
	visible := server.manager.Display()
	if len(visible) != 1 {
		t.Fatalf("toasts = %d", len(visible))
	}
	if visible[0].HasImage {
		t.Fatalf("busy slot left a reserved image column: %+v", visible[0])
	}
	<-server.imageSlot
	close(server.done)
}
