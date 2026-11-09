package mpris

import (
	"bufio"
	"bytes"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

func TestClientFollowsPlayersOnPrivateBus(t *testing.T) {
	startPrivateSessionBus(t)

	mpd := startFakePlayer(t, "org.mpris.MediaPlayer2.mpd", "Paused", []string{"kensuke ushio"}, "in the pool")
	client := New()
	t.Cleanup(client.Close)

	waitForState(t, client, State{Text: "kensuke ushio • in the pool", Paused: true, Visible: true})

	mpd.set("Playing", []string{"kensuke ushio"}, "in the pool")
	waitForState(t, client, State{Text: "kensuke ushio • in the pool", Visible: true})

	mpd.set("Playing", []string{"kensuke ushio"}, "the other side")
	waitForState(t, client, State{Text: "kensuke ushio • the other side", Visible: true})

	// Players sometimes send Metadata only as an invalidated key; the client
	// must re-read it with GetAll.
	mpd.setSilent("Playing", []string{"kensuke ushio"}, "silent update")
	mpd.emitInvalidatedMetadata()
	waitForState(t, client, State{Text: "kensuke ushio • silent update", Visible: true})

	mpd.set("Stopped", []string{"kensuke ushio"}, "silent update")
	waitForState(t, client, State{})

	mpd.set("Playing", []string{"kensuke ushio"}, "back again")
	waitForState(t, client, State{Text: "kensuke ushio • back again", Visible: true})

	// Closing the connection removes the name; the label must not keep the
	// dead player's metadata.
	mpd.conn.Close()
	waitForState(t, client, State{})

	// A player may own the same well-known name again on a new connection.
	restarted := startFakePlayer(t, "org.mpris.MediaPlayer2.mpd", "Paused", []string{"restarted"}, "track")
	waitForState(t, client, State{Text: "restarted • track", Paused: true, Visible: true})
	restarted.conn.Close()
	waitForState(t, client, State{})
}

func TestClientFollowsMultiplePlayersOnPrivateBus(t *testing.T) {
	startPrivateSessionBus(t)

	mpd := startFakePlayer(t, "org.mpris.MediaPlayer2.mpd", "Paused", []string{"kensuke ushio"}, "in the pool")
	phone := startFakePlayer(t, "org.mpris.MediaPlayer2.kdeconnect.phone", "Playing", []string{"phone"}, "notification")

	client := New()
	t.Cleanup(client.Close)

	// KDE Connect publishes a player for phone notifications. A real player
	// wins even while it is only paused.
	waitForState(t, client, State{Text: "kensuke ushio • in the pool", Paused: true, Visible: true})

	mpd.set("Stopped", []string{"kensuke ushio"}, "in the pool")
	waitForState(t, client, State{Text: "phone • notification", Visible: true})

	// The real player starts again and takes the label back even though KDE
	// Connect reported more recent activity.
	mpd.set("Playing", []string{"kensuke ushio"}, "in the pool")
	waitForState(t, client, State{Text: "kensuke ushio • in the pool", Visible: true})

	// With the real player stopped, KDE Connect is eligible again; when it
	// exits too, the label hides instead of keeping stale metadata.
	mpd.set("Stopped", []string{"kensuke ushio"}, "in the pool")
	waitForState(t, client, State{Text: "phone • notification", Visible: true})
	phone.conn.Close()
	waitForState(t, client, State{})
}

func startPrivateSessionBus(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("dbus-daemon"); err != nil {
		t.Skip("dbus-daemon is not installed")
	}
	// Keep the socket in the test's own temporary directory, so a run cannot
	// leave a /tmp/dbus-* file behind, and let SIGTERM unlink it normally.
	socket := filepath.Join(t.TempDir(), "bus")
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
}

type fakePlayer struct {
	mu      sync.Mutex
	status  string
	artists []string
	title   string
	conn    *dbus.Conn
}

func startFakePlayer(t *testing.T, name, status string, artists []string, title string) *fakePlayer {
	t.Helper()
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatalf("fake player connection: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	fake := &fakePlayer{status: status, artists: artists, title: title, conn: conn}
	if err := conn.Export(fake, mprisPath, propertiesInterface); err != nil {
		t.Fatalf("export fake player: %v", err)
	}
	reply, err := conn.RequestName(name, dbus.NameFlagDoNotQueue)
	if err != nil {
		t.Fatalf("request %s: %v", name, err)
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("request %s: reply %v", name, reply)
	}
	return fake
}

func (f *fakePlayer) GetAll(interfaceName string) (map[string]dbus.Variant, *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if interfaceName != playerInterface {
		return map[string]dbus.Variant{}, nil
	}
	return map[string]dbus.Variant{
		"PlaybackStatus": dbus.MakeVariant(f.status),
		"Metadata":       dbus.MakeVariant(f.metadataLocked()),
	}, nil
}

func (f *fakePlayer) metadataLocked() map[string]dbus.Variant {
	artists := f.artists
	if artists == nil {
		artists = []string{}
	}
	return map[string]dbus.Variant{
		"xesam:artist": dbus.MakeVariant(artists),
		"xesam:title":  dbus.MakeVariant(f.title),
	}
}

func (f *fakePlayer) set(status string, artists []string, title string) {
	f.setSilent(status, artists, title)
	f.emitChanged()
}

func (f *fakePlayer) setSilent(status string, artists []string, title string) {
	f.mu.Lock()
	f.status, f.artists, f.title = status, artists, title
	f.mu.Unlock()
}

func (f *fakePlayer) emitChanged() {
	f.mu.Lock()
	changed := map[string]dbus.Variant{
		"PlaybackStatus": dbus.MakeVariant(f.status),
		"Metadata":       dbus.MakeVariant(f.metadataLocked()),
	}
	f.mu.Unlock()
	_ = f.conn.Emit(mprisPath, propertiesInterface+".PropertiesChanged", playerInterface, changed, []string{})
}

func (f *fakePlayer) emitInvalidatedMetadata() {
	_ = f.conn.Emit(mprisPath, propertiesInterface+".PropertiesChanged", playerInterface, map[string]dbus.Variant{}, []string{"Metadata"})
}

func waitForState(t *testing.T, client *Client, want State) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if got := client.Snapshot(); got == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("state = %+v, want %+v", client.Snapshot(), want)
}
