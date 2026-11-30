package niri

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"time"
)

// niriActionTimeout bounds one action round trip. Actions are one-shot and
// short-lived, so a stuck socket never blocks the caller or leaves a goroutine
// behind.
const niriActionTimeout = 2 * time.Second

// focusFailureOnce keeps a broken socket from logging on every click. The
// workspace action is best-effort; the event stream reports its own failures.
var focusFailureOnce sync.Once

// FocusWorkspace asks niri to activate and focus workspace id. It opens a
// short-lived connection, sends one action line and validates the reply; the
// event stream that feeds the bar is untouched. A failure is logged once.
func FocusWorkspace(id uint64) error {
	err := focusWorkspace(id)
	if err != nil {
		focusFailureOnce.Do(func() {
			fmt.Fprintf(os.Stderr, "obar: niri focus workspace: %v\n", err)
		})
	}
	return err
}

func focusWorkspace(id uint64) error {
	socket := os.Getenv("NIRI_SOCKET")
	if socket == "" {
		return fmt.Errorf("NIRI_SOCKET is not set")
	}
	dialer := net.Dialer{Timeout: niriActionTimeout}
	conn, err := dialer.Dial("unix", socket)
	if err != nil {
		return fmt.Errorf("dial niri socket: %w", err)
	}
	defer conn.Close()

	if err := conn.SetDeadline(time.Now().Add(niriActionTimeout)); err != nil {
		return fmt.Errorf("set niri deadline: %w", err)
	}
	request := fmt.Sprintf("{\"Action\":{\"FocusWorkspace\":{\"reference\":{\"Id\":%d}}}}\n", id)
	if _, err := io.WriteString(conn, request); err != nil {
		return fmt.Errorf("write niri action: %w", err)
	}
	reply, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return fmt.Errorf("read niri reply: %w", err)
	}
	return validateActionReply(reply)
}

// FocusedOutputName asks niri which output has the focused workspace, over one
// short-lived connection. Unlike the event-stream Client it needs no state to
// settle, which suits a one-shot CLI that exits immediately.
func FocusedOutputName() (string, bool) {
	socket := os.Getenv("NIRI_SOCKET")
	if socket == "" {
		return "", false
	}
	dialer := net.Dialer{Timeout: niriActionTimeout}
	conn, err := dialer.Dial("unix", socket)
	if err != nil {
		return "", false
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(niriActionTimeout)); err != nil {
		return "", false
	}
	if _, err := io.WriteString(conn, "\"FocusedOutput\"\n"); err != nil {
		return "", false
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return "", false
	}
	var reply struct {
		Ok *struct {
			FocusedOutput struct {
				Name string `json:"name"`
			} `json:"FocusedOutput"`
		} `json:"Ok"`
	}
	if err := json.Unmarshal([]byte(line), &reply); err != nil || reply.Ok == nil {
		return "", false
	}
	name := reply.Ok.FocusedOutput.Name
	return name, name != ""
}

// validateActionReply accepts niri's {"Ok":"Handled"} answer and turns an
// {"Err":"..."} line into an error.
func validateActionReply(line string) error {
	var reply struct {
		Ok  *string `json:"Ok"`
		Err string  `json:"Err"`
	}
	if err := json.Unmarshal([]byte(line), &reply); err != nil {
		return fmt.Errorf("niri reply %q: %w", strings.TrimSpace(line), err)
	}
	if reply.Err != "" {
		return fmt.Errorf("niri: %s", reply.Err)
	}
	if reply.Ok == nil {
		return fmt.Errorf("niri reply %q has no Ok or Err", strings.TrimSpace(line))
	}
	if *reply.Ok != "Handled" {
		return fmt.Errorf("niri replied %q, want Handled", *reply.Ok)
	}
	return nil
}
