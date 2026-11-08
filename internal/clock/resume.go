package clock

import (
	"fmt"
	"os"

	"github.com/godbus/dbus/v5"
)

// WatchResume returns a channel that fires once when the machine comes back
// from suspend. Go timers use CLOCK_MONOTONIC, which stops during suspend, so
// without this the bar can keep showing the pre-suspend minute until the next
// timer boundary. Returns nil when logind is unavailable; selecting on a nil
// channel is a no-op.
func WatchResume() <-chan struct{} {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		fmt.Fprintf(os.Stderr, "obar: logind resume watch: %v\n", err)
		return nil
	}
	if err := conn.AddMatchSignal(
		dbus.WithMatchSender("org.freedesktop.login1"),
		dbus.WithMatchObjectPath("/org/freedesktop/login1"),
		dbus.WithMatchInterface("org.freedesktop.login1.Manager"),
		dbus.WithMatchMember("PrepareForSleep"),
	); err != nil {
		fmt.Fprintf(os.Stderr, "obar: logind resume watch: %v\n", err)
		_ = conn.Close()
		return nil
	}

	updates := make(chan struct{}, 1)
	signals := make(chan *dbus.Signal, 4)
	conn.Signal(signals)
	go func() {
		for signal := range signals {
			if signal.Name != "org.freedesktop.login1.Manager.PrepareForSleep" || len(signal.Body) == 0 {
				continue
			}
			sleeping, ok := signal.Body[0].(bool)
			if !ok || sleeping {
				continue
			}
			select {
			case updates <- struct{}{}:
			default:
			}
		}
	}()
	return updates
}
