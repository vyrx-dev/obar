package notify

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/vyrx-dev/obar/internal/theme"
)

// ServerInfo is the GetServerInformation tuple.
const (
	serverName        = "obar"
	serverVendor      = "vyrx-dev"
	specVersion       = "1.2"
	requestNameFlags  = dbus.NameFlagAllowReplacement | dbus.NameFlagDoNotQueue
	ownershipDeadline = 2 * time.Second
)

var capabilities = []string{"body", "actions", "icon-static"}

// Server owns the session-bus name, exports the freedesktop object and holds
// the model. One goroutine drains the connection; it never touches Wayland
// state, and it never emits a signal from inside a method handler.
type Server struct {
	version string
	icon    IconResolver
	cache   *iconCache
	manager *Manager

	conn      *dbus.Conn
	signals   chan *dbus.Signal
	done      chan struct{}
	closeOnce sync.Once

	mu         sync.Mutex
	uniqueName string
	owned      bool
	lastLog    string
}

// NewServer connects to the session bus and asks for the notification name.
// If another process owns it, obar keeps the connection idle and waits for
// NameOwnerChanged instead of queueing or fighting for the name.
func NewServer(version string, post func(), icon IconResolver) *Server {
	server := &Server{
		version: version,
		icon:    icon,
		cache:   newIconCache(),
		manager: NewManager(),
		signals: make(chan *dbus.Signal, 32),
		done:    make(chan struct{}),
	}
	server.manager.SetPost(post)
	if err := server.connect(); err != nil {
		server.logFailure(err.Error())
	}
	return server
}

// Manager exposes the model to the main loop.
func (s *Server) Manager() *Manager { return s.manager }

// Owns reports whether this process currently owns the notification name.
func (s *Server) Owns() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.owned
}

func (s *Server) connect() error {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return fmt.Errorf("session bus: %w", err)
	}
	if err := conn.AddMatchSignal(
		dbus.WithMatchSender("org.freedesktop.DBus"),
		dbus.WithMatchObjectPath(dbus.ObjectPath("/org/freedesktop/DBus")),
		dbus.WithMatchInterface("org.freedesktop.DBus"),
		dbus.WithMatchMember("NameOwnerChanged"),
	); err != nil {
		conn.Close()
		return fmt.Errorf("match NameOwnerChanged: %w", err)
	}
	conn.Signal(s.signals)
	if names := conn.Names(); len(names) > 0 {
		s.mu.Lock()
		s.uniqueName = names[0]
		s.mu.Unlock()
	}
	if err := conn.Export(&notificationObject{server: s}, dbus.ObjectPath(notificationsPath), notificationsInterface); err != nil {
		conn.Close()
		return fmt.Errorf("export %s: %w", notificationsPath, err)
	}
	s.conn = conn
	s.claim()
	go s.watch()
	return nil
}

// claim asks for the well-known name without queueing. A non-primary reply is
// expected while Noctalia or another daemon is still starting; the watch takes
// over as soon as the owner disappears.
func (s *Server) claim() bool {
	if s.conn == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), ownershipDeadline)
	defer cancel()
	var reply uint32
	err := s.conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.RequestName", 0,
		notificationsBus, uint32(requestNameFlags)).Store(&reply)
	if err != nil {
		s.logFailure(fmt.Sprintf("request name: %v", err))
		return false
	}
	switch reply {
	case uint32(dbus.RequestNameReplyPrimaryOwner), uint32(dbus.RequestNameReplyAlreadyOwner):
		s.mu.Lock()
		first := !s.owned
		s.owned = true
		s.mu.Unlock()
		if first {
			s.logFailure("")
			log.Printf("obar: notifications: owning %s", notificationsBus)
		}
		return true
	}
	s.mu.Lock()
	s.owned = false
	s.mu.Unlock()
	s.logFailure(fmt.Sprintf("%s is owned by another process; waiting", notificationsBus))
	return false
}

func (s *Server) watch() {
	for {
		select {
		case <-s.done:
			return
		case signal, ok := <-s.signals:
			if !ok {
				return
			}
			if signal == nil || signal.Name != "org.freedesktop.DBus.NameOwnerChanged" || len(signal.Body) < 3 {
				continue
			}
			name, _ := signal.Body[0].(string)
			newOwner, _ := signal.Body[2].(string)
			if name != notificationsBus {
				continue
			}
			if newOwner == "" {
				s.claim()
				continue
			}
			s.mu.Lock()
			mine := newOwner == s.uniqueName
			if !mine {
				s.owned = false
			}
			s.mu.Unlock()
			if !mine {
				s.logFailure(fmt.Sprintf("%s was taken by %s; waiting", notificationsBus, newOwner))
			}
		}
	}
}

// Close releases the bus connection and stops any deadline timer. It is safe to
// call more than once.
func (s *Server) Close() {
	s.closeOnce.Do(func() {
		close(s.done)
		s.manager.Close()
		if s.conn != nil {
			s.conn.Close()
		}
	})
}

// EmitSignals sends the queued emissions from the main loop. ActionInvoked is
// emitted before NotificationClosed for a click that invokes an action.
func (s *Server) EmitSignals(signals []Signal) {
	if s.conn == nil {
		return
	}
	for _, signal := range signals {
		if signal.HasAction {
			if err := s.conn.Emit(dbus.ObjectPath(notificationsPath), notificationsInterface+".ActionInvoked",
				signal.ID, signal.Action); err != nil {
				s.logFailure(fmt.Sprintf("emit ActionInvoked: %v", err))
			}
		}
		if signal.Reason != 0 {
			if err := s.conn.Emit(dbus.ObjectPath(notificationsPath), notificationsInterface+".NotificationClosed",
				signal.ID, uint32(signal.Reason)); err != nil {
				s.logFailure(fmt.Sprintf("emit NotificationClosed: %v", err))
			}
		}
	}
}

// logFailure logs one line per distinct state. An empty message clears the
// record so a failure that returns later is logged again.
func (s *Server) logFailure(message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if message == "" {
		s.lastLog = ""
		return
	}
	if message == s.lastLog {
		return
	}
	s.lastLog = message
	log.Printf("obar: notifications: %s", message)
}

// notificationObject is the exported org.freedesktop.Notifications interface.
// godbus requires the final return value to be *dbus.Error.
type notificationObject struct {
	server *Server
}

func (o *notificationObject) Notify(appName string, replacesID uint32, appIcon, summary, body string,
	actions []string, hints map[string]dbus.Variant, expireTimeout int32) (uint32, *dbus.Error) {
	return o.server.notify(appName, replacesID, appIcon, summary, body, actions, hints, expireTimeout), nil
}

func (o *notificationObject) CloseNotification(id uint32) *dbus.Error {
	o.server.manager.Dismiss(id, ReasonClosed)
	return nil
}

func (o *notificationObject) GetCapabilities() ([]string, *dbus.Error) {
	return append([]string(nil), capabilities...), nil
}

func (o *notificationObject) GetServerInformation() (string, string, string, string, *dbus.Error) {
	return serverName, serverVendor, o.server.version, specVersion, nil
}

func (s *Server) notify(appName string, replacesID uint32, appIcon, summary, body string,
	actions []string, hints map[string]dbus.Variant, expireTimeout int32) uint32 {
	values := hintsFrom(hints)
	image := values.ImageData
	if image == nil && values.ImagePath != "" {
		image = imagePathImage(values.ImagePath, s.icon, s.cache)
	}
	if image == nil {
		image = appIconImage(appIcon, values.DesktopEntry, s.icon, s.cache)
	}
	content := Content{
		AppName:       capText(strings.TrimSpace(prepareText(appName)), theme.NotifyTextBytes),
		Summary:       summaryText(summary),
		Body:          bodyLines(body),
		Actions:       parseActions(actions),
		Image:         image,
		Urgency:       values.Urgency,
		Resident:      values.Resident,
		ExpireTimeout: expireTimeout,
	}
	return s.manager.Add(replacesID, content, time.Now())
}
