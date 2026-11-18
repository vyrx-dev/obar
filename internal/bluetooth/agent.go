package bluetooth

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	agentPath      = dbus.ObjectPath("/org/obar/BluetoothAgent")
	agentInterface = "org.bluez.Agent1"
	// KeyboardDisplay lets BlueZ show a passkey and ask for one.
	agentCapability = "KeyboardDisplay"

	canceledError = "org.bluez.Error.Canceled"

	// agentRegisterTimeout bounds register/unregister so a wedged BlueZ or a
	// missing daemon cannot stall the caller.
	agentRegisterTimeout = 5 * time.Second
)

// RequestKind is what BlueZ asks the agent to do.
type RequestKind int

const (
	RequestConfirmation RequestKind = iota
	RequestAuthorization
	RequestPinCode
	RequestPasskey
	AuthorizeService
)

// Request is one pending agent call. Accept or Reject answers BlueZ; a closed
// card rejects every request it did not answer.
type Request struct {
	ID      uint64
	Kind    RequestKind
	Device  dbus.ObjectPath
	Code    string
	Service string

	reply chan Reply
}

// Accept answers the request. secret carries a PIN or passkey; other kinds
// ignore it.
func (r Request) Accept(secret string) {
	select {
	case r.reply <- Reply{Accept: true, Secret: secret}:
	default:
	}
}

// Reject answers with org.bluez.Error.Canceled.
func (r Request) Reject() {
	select {
	case r.reply <- Reply{Cancel: true}:
	default:
	}
}

// Reply is the user's answer to one agent request.
type Reply struct {
	Accept bool
	Secret string
	Cancel bool
}

// Notice is an informational DisplayPinCode/DisplayPasskey code. BlueZ does
// not wait for an answer.
type Notice struct {
	Device  dbus.ObjectPath
	Code    string
	Entered uint16
}

// Agent exports org.bluez.Agent1 on its own system-bus connection while a card
// is open. It never calls RequestDefaultAgent, so a default agent such as
// Noctalia keeps inbound pairing and stays intact.
type Agent struct {
	conn      *dbus.Conn
	done      chan struct{}
	closeOnce sync.Once

	mu       sync.Mutex
	nextID   uint64
	waiting  map[uint64]chan Reply
	requests chan Request
	notices  chan Notice
}

// OpenAgent registers a card-scoped agent. The caller closes it when the card
// closes; there is no registration while no card is open.
func OpenAgent() (*Agent, error) {
	return openAgent(systemBus)
}

func openAgent(connect func() (*dbus.Conn, error)) (*Agent, error) {
	conn, err := connect()
	if err != nil {
		return nil, fmt.Errorf("bluetooth agent: system bus: %w", err)
	}
	agent := &Agent{
		conn:     conn,
		done:     make(chan struct{}),
		waiting:  make(map[uint64]chan Reply),
		requests: make(chan Request, 4),
		notices:  make(chan Notice, 4),
	}
	if err := conn.Export(agent, agentPath, agentInterface); err != nil {
		conn.Close()
		return nil, fmt.Errorf("bluetooth agent: export: %w", err)
	}
	manager := conn.Object(service, agentManagerPath)
	if err := callWithTimeout(manager, agentManagerInterface+".RegisterAgent", agentRegisterTimeout, agentPath, agentCapability); err != nil {
		conn.Close()
		return nil, fmt.Errorf("bluetooth agent: register: %w", err)
	}
	return agent, nil
}

// Requests carries the calls that need a confirmation or a code from the card.
func (a *Agent) Requests() <-chan Request { return a.requests }

// Notices carries DisplayPinCode/DisplayPasskey codes. They need no answer.
func (a *Agent) Notices() <-chan Notice { return a.notices }

// Close rejects anything still waiting, unregisters the agent and drops its
// connection. It is safe to call twice.
func (a *Agent) Close() {
	a.closeOnce.Do(func() {
		close(a.done)
		a.mu.Lock()
		waiting := a.waiting
		a.waiting = make(map[uint64]chan Reply)
		a.mu.Unlock()
		for _, reply := range waiting {
			select {
			case reply <- Reply{Cancel: true}:
			default:
			}
		}
		manager := a.conn.Object(service, agentManagerPath)
		_ = callWithTimeout(manager, agentManagerInterface+".UnregisterAgent", agentRegisterTimeout, agentPath)
		a.conn.Close()
	})
}

// callWithTimeout runs one method call under a deadline so a silent daemon
// cannot hold the caller forever.
func callWithTimeout(object dbus.BusObject, method string, timeout time.Duration, args ...interface{}) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return object.CallWithContext(ctx, method, 0, args...).Err
}

// ask queues one request and waits for the card's answer or for Close. BlueZ's
// own call deadline bounds a request the card never answers.
func (a *Agent) ask(kind RequestKind, device dbus.ObjectPath, code, service string) Reply {
	a.mu.Lock()
	a.nextID++
	request := Request{
		ID:      a.nextID,
		Kind:    kind,
		Device:  device,
		Code:    code,
		Service: service,
		reply:   make(chan Reply, 1),
	}
	a.waiting[request.ID] = request.reply
	a.mu.Unlock()

	defer func() {
		a.mu.Lock()
		delete(a.waiting, request.ID)
		a.mu.Unlock()
	}()

	select {
	case a.requests <- request:
	case <-a.done:
		return Reply{Cancel: true}
	}
	select {
	case reply := <-request.reply:
		return reply
	case <-a.done:
		return Reply{Cancel: true}
	}
}

func (a *Agent) notice(device dbus.ObjectPath, code string, entered uint16) {
	select {
	case a.notices <- Notice{Device: device, Code: code, Entered: entered}:
	default:
	}
}

func canceled() *dbus.Error {
	return dbus.NewError(canceledError, nil)
}

// Release is BlueZ dropping the agent; pending calls stay with the card.
func (a *Agent) Release() *dbus.Error { return nil }

// Cancel rejects every pending request.
func (a *Agent) Cancel() *dbus.Error {
	a.mu.Lock()
	waiting := a.waiting
	a.waiting = make(map[uint64]chan Reply)
	a.mu.Unlock()
	for _, reply := range waiting {
		select {
		case reply <- Reply{Cancel: true}:
		default:
		}
	}
	return nil
}

// RequestConfirmation shows the six-digit code and asks the owner to confirm.
func (a *Agent) RequestConfirmation(device dbus.ObjectPath, passkey uint32) *dbus.Error {
	reply := a.ask(RequestConfirmation, device, fmt.Sprintf("%06d", passkey), "")
	if reply.Cancel || !reply.Accept {
		return canceled()
	}
	return nil
}

// RequestAuthorization asks the owner to accept a pairing without a code.
func (a *Agent) RequestAuthorization(device dbus.ObjectPath) *dbus.Error {
	reply := a.ask(RequestAuthorization, device, "", "")
	if reply.Cancel || !reply.Accept {
		return canceled()
	}
	return nil
}

// RequestPinCode asks for the PIN shown on the device.
func (a *Agent) RequestPinCode(device dbus.ObjectPath) (string, *dbus.Error) {
	reply := a.ask(RequestPinCode, device, "", "")
	if reply.Cancel || !reply.Accept {
		return "", canceled()
	}
	return reply.Secret, nil
}

// RequestPasskey asks for the six-digit passkey shown on the device.
func (a *Agent) RequestPasskey(device dbus.ObjectPath) (uint32, *dbus.Error) {
	reply := a.ask(RequestPasskey, device, "", "")
	if reply.Cancel || !reply.Accept {
		return 0, canceled()
	}
	passkey, err := strconv.ParseUint(reply.Secret, 10, 32)
	if err != nil {
		return 0, canceled()
	}
	return uint32(passkey), nil
}

// DisplayPinCode shows a PIN the user types on the device.
func (a *Agent) DisplayPinCode(device dbus.ObjectPath, pincode string) *dbus.Error {
	a.notice(device, pincode, 0)
	return nil
}

// DisplayPasskey shows a passkey and how many digits have been entered.
func (a *Agent) DisplayPasskey(device dbus.ObjectPath, passkey uint32, entered uint16) *dbus.Error {
	a.notice(device, fmt.Sprintf("%06d", passkey), entered)
	return nil
}

// AuthorizeService asks whether a service may use the pairing.
func (a *Agent) AuthorizeService(device dbus.ObjectPath, uuid string) *dbus.Error {
	reply := a.ask(AuthorizeService, device, "", uuid)
	if reply.Cancel || !reply.Accept {
		return canceled()
	}
	return nil
}
