package tray

import (
	"errors"
	"sync"

	"github.com/godbus/dbus/v5"
)

// watcherObject is the org.kde.StatusNotifierWatcher implementation exported
// only while this process owns the watcher name. Method calls arrive on the
// bus connection's read loop, so it keeps its own small lock and hands new
// registrations to the client goroutine instead of doing D-Bus reads here.
type watcherObject struct {
	client *Client

	mu    sync.Mutex
	items []string
	hosts map[string]struct{}
}

func newWatcherObject(client *Client) *watcherObject {
	return &watcherObject{
		client: client,
		hosts:  make(map[string]struct{}),
	}
}

func (w *watcherObject) seed(registrations []string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.items = append([]string(nil), registrations...)
}

func (w *watcherObject) addHost(name string) {
	if name == "" {
		return
	}
	w.mu.Lock()
	_, known := w.hosts[name]
	if !known {
		w.hosts[name] = struct{}{}
	}
	w.mu.Unlock()
	if known {
		return
	}
	w.client.emit(watcherPath, watcherInterface, "StatusNotifierHostRegistered")
	w.emitProperty("IsStatusNotifierHostRegistered")
}

func (w *watcherObject) removeHost(name string) {
	if name == "" {
		return
	}
	w.mu.Lock()
	_, known := w.hosts[name]
	if known {
		delete(w.hosts, name)
	}
	w.mu.Unlock()
	if known {
		w.emitProperty("IsStatusNotifierHostRegistered")
	}
}

func (w *watcherObject) hostRegistered() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.hosts) > 0
}

func (w *watcherObject) registeredItems() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.items...)
}

// RegisterStatusNotifierItem follows the watcher spec: a bare service gets the
// default object path, a service/path pair is kept, and a leading slash means
// the caller's own unique name.
func (w *watcherObject) RegisterStatusNotifierItem(sender dbus.Sender, service string) *dbus.Error {
	if service == "" {
		service = string(sender)
	}
	registration := normalizeRegistration(service, string(sender))
	if registration == "" {
		return dbus.MakeFailedError(errors.New("invalid item registration"))
	}
	w.mu.Lock()
	known := false
	for _, existing := range w.items {
		if existing == registration {
			known = true
			break
		}
	}
	if !known {
		w.items = append(w.items, registration)
	}
	w.mu.Unlock()
	if !known {
		w.client.emit(watcherPath, watcherInterface, "StatusNotifierItemRegistered", registration)
		w.emitProperty("RegisteredStatusNotifierItems")
	}
	w.client.queueRegistration(registration)
	return nil
}

func (w *watcherObject) RegisterStatusNotifierHost(sender dbus.Sender, service string) *dbus.Error {
	name := service
	if name == "" {
		name = string(sender)
	}
	w.addHost(name)
	return nil
}

func (w *watcherObject) GetAll(interfaceName string) (map[string]dbus.Variant, *dbus.Error) {
	if interfaceName != watcherInterface {
		return map[string]dbus.Variant{}, nil
	}
	return map[string]dbus.Variant{
		"RegisteredStatusNotifierItems":  dbus.MakeVariant(w.registeredItems()),
		"IsStatusNotifierHostRegistered": dbus.MakeVariant(w.hostRegistered()),
		"ProtocolVersion":                dbus.MakeVariant(watcherVersion),
	}, nil
}

func (w *watcherObject) Get(interfaceName, propertyName string) (dbus.Variant, *dbus.Error) {
	properties, err := w.GetAll(interfaceName)
	if err != nil {
		return dbus.Variant{}, err
	}
	value, ok := properties[propertyName]
	if !ok {
		return dbus.Variant{}, dbus.MakeFailedError(errors.New("unknown property " + propertyName))
	}
	return value, nil
}

func (w *watcherObject) emitProperty(name string) {
	properties, _ := w.GetAll(watcherInterface)
	value, ok := properties[name]
	if !ok {
		return
	}
	w.client.emitPropertiesChanged(watcherPath, watcherInterface, map[string]dbus.Variant{name: value}, nil)
}
