package tray

import (
	"bufio"
	"bytes"
	"errors"
	"image/color"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/vyrx-dev/obar/internal/testutil"
)

func TestWatcherRoleFollowsItemsOnPrivateBus(t *testing.T) {
	startPrivateSessionBus(t)
	icons := isolateIconDirs(t)
	writeTestPNG(t, filepath.Join(icons, "hicolor", "48x48", "apps", "tray-png.png"), color.NRGBA{R: 200, G: 100, A: 255})
	writeTestSVG(t, filepath.Join(icons, "hicolor", "scalable", "apps", "tray-svg.svg"))

	client := New(false)
	t.Cleanup(client.Close)
	waitFor(t, "watcher role", func() bool { return client.currentRole() == roleWatcher })

	pngItem := startFakeItem(t, "org.kde.StatusNotifierItem-png", testItemPath)
	pngItem.setIconName("tray-png")
	pngItem.register(t)

	waitFor(t, "one item", func() bool { return len(client.Entries(1)) == 1 })
	// The disk icon loads off the paint path: the first paint returns a
	// placeholder and the sprite arrives on a later pass.
	waitFor(t, "png icon loaded", func() bool {
		if len(client.Entries(1)) != 1 {
			return false
		}
		entry := client.Entries(1)[0]
		return entry.Icon != nil && !entry.Placeholder
	})
	entry := client.Entries(1)[0]
	if entry.ID != pngItem.id || entry.Icon == nil || entry.Placeholder {
		t.Fatalf("entry = %+v", entry)
	}
	if entry.Target.Service != "org.kde.StatusNotifierItem-png" {
		t.Fatalf("target = %+v", entry.Target)
	}

	svgItem := startFakeItem(t, "org.kde.StatusNotifierItem-svg", testItemPath)
	svgItem.setIconName("tray-svg")
	svgItem.register(t)
	waitFor(t, "two items", func() bool { return len(client.Entries(1)) == 2 })

	pixmapItem := startFakeItem(t, "org.kde.StatusNotifierItem-pixmap", testItemPath)
	pixmapItem.setPixmap(solidPixmap(8, 8, 0xff, 0x40, 0x20))
	pixmapItem.register(t)
	waitFor(t, "three items", func() bool { return len(client.Entries(1)) == 3 })

	// A title change arrives as PropertiesChanged and must update the cached
	// entry.
	pngItem.setTitle("renamed")
	waitFor(t, "title update", func() bool {
		for _, candidate := range client.Entries(1) {
			if candidate.Target.Service == "org.kde.StatusNotifierItem-png" {
				return candidate.Title == "renamed"
			}
		}
		return false
	})

	// NewIcon names an icon that does not exist, but the item still stays
	// visible with the old sprite until a real replacement arrives.
	svgItem.emitNewIcon()
	time.Sleep(50 * time.Millisecond)
	if got := len(client.Entries(1)); got != 3 {
		t.Fatalf("NewIcon removed an item: %d entries", got)
	}

	// Clicks reach the item methods; ItemIsMenu is false here.
	target := entry.Target
	client.Activate(target, 11, 7)
	waitFor(t, "Activate call", func() bool { return pngItem.hasCall("Activate") })
	client.ContextMenu(target, 11, 7)
	waitFor(t, "ContextMenu call", func() bool { return pngItem.hasCall("ContextMenu") })
	client.SecondaryActivate(target, 11, 7)
	waitFor(t, "SecondaryActivate call", func() bool { return pngItem.hasCall("SecondaryActivate") })

	// The application exits: NameOwnerChanged must drop its icon without a
	// timer.
	pngItem.close()
	waitFor(t, "item removal", func() bool { return len(client.Entries(1)) == 2 })
	waitFor(t, "item removal by owner", func() bool {
		for _, candidate := range client.Entries(1) {
			if candidate.Target.Service == "org.kde.StatusNotifierItem-png" {
				return false
			}
		}
		return true
	})

	// A restarted application registers the same well-known name again.
	restarted := startFakeItem(t, "org.kde.StatusNotifierItem-png", testItemPath)
	restarted.setTitle("restarted")
	restarted.register(t)
	waitFor(t, "restarted item", func() bool { return len(client.Entries(1)) == 3 })

	// An unregistered signal removes the item immediately too.
	client.emit(watcherPath, watcherInterface, "StatusNotifierItemUnregistered", restarted.registration())
	waitFor(t, "three items after restart", func() bool { return len(client.Entries(1)) == 2 })
}

func TestHostRegistersWithExistingWatcherAndTakesOver(t *testing.T) {
	startPrivateSessionBus(t)

	watcher := New(false)
	t.Cleanup(watcher.Close)
	waitFor(t, "first watcher role", func() bool { return watcher.currentRole() == roleWatcher })

	host := New(false)
	t.Cleanup(host.Close)
	waitFor(t, "host role", func() bool { return host.currentRole() == roleHost })
	waitFor(t, "host registration", func() bool {
		object := watcher.watcherObject()
		if object == nil {
			return false
		}
		object.mu.Lock()
		defer object.mu.Unlock()
		_, ok := object.hosts[host.hostName]
		return ok
	})

	item := startFakeItem(t, "org.kde.StatusNotifierItem-hosted", testItemPath)
	item.register(t)
	waitFor(t, "host sees item", func() bool { return len(host.Entries(1)) == 1 })

	// The original watcher exits. The remaining host must acquire the watcher
	// name and keep the item that was already on screen.
	watcher.Close()
	waitFor(t, "host becomes watcher", func() bool { return host.currentRole() == roleWatcher })

	second := startFakeItem(t, "org.kde.StatusNotifierItem-second", testItemPath)
	second.register(t)
	waitFor(t, "taken-over watcher sees new item", func() bool { return len(host.Entries(1)) == 2 })
}

func TestItemIsMenuUsesContextMenuForLeftClick(t *testing.T) {
	startPrivateSessionBus(t)

	client := New(false)
	t.Cleanup(client.Close)
	waitFor(t, "watcher role", func() bool { return client.currentRole() == roleWatcher })

	item := startFakeItem(t, "org.kde.StatusNotifierItem-menu", testItemPath)
	item.setItemIsMenu(true)
	item.register(t)
	waitFor(t, "one item", func() bool { return len(client.Entries(1)) == 1 })

	target := client.Entries(1)[0].Target
	client.Activate(target, 5, 6)
	waitFor(t, "ContextMenu for ItemIsMenu", func() bool { return item.hasCall("ContextMenu") })
	if item.hasCall("Activate") {
		t.Fatal("ItemIsMenu item received Activate")
	}
}

func startPrivateSessionBus(t *testing.T) {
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
}

const testItemPath = dbus.ObjectPath("/StatusNotifierItem")

type fakeItem struct {
	mu sync.Mutex

	id            string
	title         string
	status        string
	iconName      string
	iconThemePath string
	iconPixmap    []Pixmap
	itemIsMenu    bool
	menu          dbus.ObjectPath
	calls         []string

	name string
	conn *dbus.Conn
}

func startFakeItem(t *testing.T, name string, path dbus.ObjectPath) *fakeItem {
	t.Helper()
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatalf("fake item connection: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	item := &fakeItem{
		id:     name,
		title:  "Fake item",
		status: "Active",
		name:   name,
		conn:   conn,
	}
	for _, iface := range []string{itemInterface, itemFallback, propertiesIface} {
		if err := conn.Export(item, path, iface); err != nil {
			t.Fatalf("export fake item %s: %v", iface, err)
		}
	}
	reply, err := conn.RequestName(name, dbus.NameFlagDoNotQueue)
	if err != nil {
		t.Fatalf("request %s: %v", name, err)
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("request %s: reply %v", name, reply)
	}
	return item
}

func (f *fakeItem) registration() string {
	return f.name + string(testItemPath)
}

func (f *fakeItem) register(t *testing.T) {
	t.Helper()
	object := f.conn.Object(watcherName, watcherPath)
	if err := object.Call(watcherInterface+".RegisterStatusNotifierItem", 0, f.registration()).Err; err != nil {
		t.Fatalf("register item: %v", err)
	}
}

func (f *fakeItem) close() {
	_ = f.conn.Close()
}

func (f *fakeItem) GetAll(interfaceName string) (map[string]dbus.Variant, *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	properties := map[string]dbus.Variant{
		"Id":                  dbus.MakeVariant(f.id),
		"Title":               dbus.MakeVariant(f.title),
		"Status":              dbus.MakeVariant(f.status),
		"IconName":            dbus.MakeVariant(f.iconName),
		"IconThemePath":       dbus.MakeVariant(f.iconThemePath),
		"IconPixmap":          dbus.MakeVariant(f.iconPixmap),
		"AttentionIconName":   dbus.MakeVariant(""),
		"AttentionIconPixmap": dbus.MakeVariant([]Pixmap{}),
		"ItemIsMenu":          dbus.MakeVariant(f.itemIsMenu),
		"Category":            dbus.MakeVariant("ApplicationStatus"),
	}
	if f.menu != "" {
		properties["Menu"] = dbus.MakeVariant(f.menu)
	}
	return properties, nil
}

func (f *fakeItem) Get(interfaceName, propertyName string) (dbus.Variant, *dbus.Error) {
	properties, err := f.GetAll(interfaceName)
	if err != nil {
		return dbus.Variant{}, err
	}
	value, ok := properties[propertyName]
	if !ok {
		return dbus.Variant{}, dbus.MakeFailedError(errors.New("unknown property"))
	}
	return value, nil
}

func (f *fakeItem) Activate(x, y int32) *dbus.Error {
	f.record("Activate")
	return nil
}

func (f *fakeItem) ContextMenu(x, y int32) *dbus.Error {
	f.record("ContextMenu")
	return nil
}

func (f *fakeItem) SecondaryActivate(x, y int32) *dbus.Error {
	f.record("SecondaryActivate")
	return nil
}

func (f *fakeItem) record(method string) {
	f.mu.Lock()
	f.calls = append(f.calls, method)
	f.mu.Unlock()
}

func (f *fakeItem) hasCall(method string) bool {
	return f.callCount(method) > 0
}

func (f *fakeItem) callCount(method string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	count := 0
	for _, call := range f.calls {
		if call == method {
			count++
		}
	}
	return count
}

func (f *fakeItem) setStatusSilently(status string) {
	f.mu.Lock()
	f.status = status
	f.mu.Unlock()
}

// setStatus changes the cached status and emits the SNI NewStatus signal.
func (f *fakeItem) setStatus(status string) {
	f.setStatusSilently(status)
	_ = f.conn.Emit(testItemPath, itemInterface+".NewStatus", status)
}

// setStatusProperty changes the status through PropertiesChanged instead.
func (f *fakeItem) setStatusProperty(status string) {
	f.setStatusSilently(status)
	f.emitProperties(map[string]dbus.Variant{"Status": dbus.MakeVariant(status)}, nil)
}

func (f *fakeItem) setTitle(title string) {
	f.mu.Lock()
	f.title = title
	f.mu.Unlock()
	f.emitProperties(map[string]dbus.Variant{"Title": dbus.MakeVariant(title)}, nil)
}

func (f *fakeItem) setIconName(name string) {
	f.mu.Lock()
	f.iconName = name
	f.mu.Unlock()
}

func (f *fakeItem) setPixmap(pixmap Pixmap) {
	f.mu.Lock()
	f.iconPixmap = []Pixmap{pixmap}
	f.mu.Unlock()
}

func (f *fakeItem) setItemIsMenu(value bool) {
	f.mu.Lock()
	f.itemIsMenu = value
	f.mu.Unlock()
}

func (f *fakeItem) setMenu(path dbus.ObjectPath) {
	f.mu.Lock()
	f.menu = path
	f.mu.Unlock()
}

func (f *fakeItem) emitNewIcon() {
	f.emitProperties(map[string]dbus.Variant{}, []string{"IconName"})
}

func (f *fakeItem) emitProperties(changed map[string]dbus.Variant, invalidated []string) {
	_ = f.conn.Emit(testItemPath, propertiesIface+".PropertiesChanged", itemInterface, changed, invalidated)
}

func solidPixmap(width, height int32, alpha, green, blue byte) Pixmap {
	data := make([]byte, int(width*height)*4)
	for index := 0; index < len(data); index += 4 {
		data[index+0] = alpha
		data[index+1] = 0xff
		data[index+2] = green
		data[index+3] = blue
	}
	return Pixmap{Width: width, Height: height, Data: data}
}

func waitFor(t *testing.T, what string, predicate func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if predicate() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}
