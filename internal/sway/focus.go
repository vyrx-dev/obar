package sway

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

const workspaceCommandPrefix = "workspace --no-auto-back-and-forth "

// Focus asks Sway to switch to workspace id on a short-lived one-shot
// connection. The persistent subscription connection is never written to.
func (c *Client) Focus(id uint64) error {
	err := c.focus(id)
	if err != nil {
		c.logFocusFailure(err)
	}
	return err
}

func (c *Client) focus(id uint64) error {
	c.mu.Lock()
	if err := c.ctx.Err(); err != nil {
		c.mu.Unlock()
		return err
	}
	target, ok := c.targets[id]
	c.mu.Unlock()
	if !ok {
		return fmt.Errorf("sway workspace %d is no longer present", id)
	}
	command, err := workspaceCommand(target.name, target.num, target.uniqueNum)
	if err != nil {
		return err
	}

	dialer := net.Dialer{Timeout: ipcTimeout}
	conn, err := dialer.DialContext(c.ctx, "unix", c.socket)
	if err != nil {
		return fmt.Errorf("dial sway socket: %w", err)
	}
	defer func() { _ = conn.Close() }()

	if err := conn.SetDeadline(time.Now().Add(ipcTimeout)); err != nil {
		return fmt.Errorf("set sway deadline: %w", err)
	}
	if err := writeMessage(conn, ipcRunCommand, []byte(command)); err != nil {
		return fmt.Errorf("send sway run_command: %w", err)
	}
	for {
		typ, payload, err := readMessage(conn)
		if err != nil {
			return fmt.Errorf("read sway run_command reply: %w", err)
		}
		if typ == ipcRunCommand {
			return validateRunCommandReply(payload)
		}
		if typ&ipcEventBit != 0 {
			continue
		}
		return fmt.Errorf("unexpected sway message type 0x%x while running command", typ)
	}
}

func (c *Client) logFocusFailure(err error) {
	message := err.Error()
	c.focusMu.Lock()
	if message != c.lastFocusErr {
		c.lastFocusErr = message
		fmt.Fprintf(os.Stderr, "obar: sway focus workspace: %v\n", err)
	}
	c.focusMu.Unlock()
}

type runCommandResult struct {
	Success bool   `json:"success"`
	Error   string `json:"error"`
}

func validateRunCommandReply(payload []byte) error {
	var results []runCommandResult
	if err := json.Unmarshal(payload, &results); err != nil {
		return fmt.Errorf("decode sway run_command reply: %w", err)
	}
	if len(results) == 0 {
		return errors.New("sway run_command returned no results")
	}
	if len(results) > 1 {
		return fmt.Errorf("sway run_command returned %d results, want 1", len(results))
	}
	result := results[0]
	if !result.Success {
		if result.Error != "" {
			return fmt.Errorf("sway run_command failed: %s", result.Error)
		}
		return errors.New("sway run_command failed")
	}
	return nil
}

func workspaceCommand(name string, num int, uniqueNum bool) (string, error) {
	if num >= 0 && uniqueNum && hasExactDecimalPrefix(name, num) {
		return workspaceCommandPrefix + "number " + strconv.Itoa(num), nil
	}
	quoted, err := quoteWorkspaceName(name)
	if err != nil {
		return "", err
	}
	return workspaceCommandPrefix + quoted, nil
}

// hasExactDecimalPrefix reports whether name starts with num's decimal form
// and does not continue that number with another decimal digit. This rejects
// leading-zero labels such as "01" and "00" so they stay named workspaces.
func hasExactDecimalPrefix(name string, num int) bool {
	if num < 0 {
		return false
	}
	decimal := strconv.Itoa(num)
	if !strings.HasPrefix(name, decimal) {
		return false
	}
	if len(name) == len(decimal) {
		return true
	}
	next := name[len(decimal)]
	return next < '0' || next > '9'
}

var reservedWorkspaceNames = map[string]struct{}{
	"next":                     {},
	"prev":                     {},
	"current":                  {},
	"next_on_output":           {},
	"prev_on_output":           {},
	"back_and_forth":           {},
	"number":                   {},
	"output":                   {},
	"gaps":                     {},
	"--no-auto-back-and-forth": {},
}

func quoteWorkspaceName(name string) (string, error) {
	if name == "" {
		return "", errors.New("sway workspace name is empty")
	}
	for i := 0; i < len(name); i++ {
		if b := name[i]; b < 0x20 || b == 0x7f {
			return "", fmt.Errorf("sway workspace name %q contains a control byte", name)
		}
	}
	if _, reserved := reservedWorkspaceNames[strings.ToLower(strings.TrimSpace(name))]; reserved {
		return "", fmt.Errorf("sway workspace name %q is a reserved selector", name)
	}
	if err := validateWorkspaceBackslashes(name); err != nil {
		return "", err
	}

	var b strings.Builder
	flush := func(segment string) {
		if segment == "" {
			return
		}
		b.WriteByte('"')
		for i := 0; i < len(segment); i++ {
			if segment[i] == '$' {
				b.WriteString("$$")
			} else {
				b.WriteByte(segment[i])
			}
		}
		b.WriteByte('"')
	}
	start := 0
	for i := 0; i < len(name); i++ {
		if name[i] == '"' {
			flush(name[start:i])
			b.WriteString(`'"'`)
			start = i + 1
		}
	}
	flush(name[start:])
	return b.String(), nil
}

// validateWorkspaceBackslashes rejects placements that Sway's command parser
// could interpret as escapes or that would escape our generated quote
// boundaries. Unsupported names return an error instead of sending an
// approximate command.
func validateWorkspaceBackslashes(name string) error {
	for i := 0; i < len(name); i++ {
		if name[i] != '\\' {
			continue
		}
		if i+1 < len(name) {
			switch name[i+1] {
			case '"', '\'', '$':
				return fmt.Errorf("sway workspace name %q has an ambiguous backslash escape", name)
			}
		}
	}
	trailing := 0
	for i := len(name) - 1; i >= 0 && name[i] == '\\'; i-- {
		trailing++
	}
	if trailing%2 != 0 {
		return fmt.Errorf("sway workspace name %q has an ambiguous trailing backslash", name)
	}
	return nil
}
