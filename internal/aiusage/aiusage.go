// Package aiusage is a read-only client for the optional ai-usagebar CLI. It
// runs `usage --json` or `vendors --json`, parses selected fields, and never
// reads credentials, calls a vendor endpoint or logs the report.
package aiusage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"sync"
	"time"
)

// defaultTimeout bounds one CLI call when the caller's context has no deadline.
const defaultTimeout = 30 * time.Second

const (
	// maxCommandOutputBytes bounds one CLI reply, so a runaway report cannot
	// exhaust memory.
	maxCommandOutputBytes = 4 << 20
	// maxCommandStderrBytes bounds diagnostics; failures are classified by exit
	// code, never by their text.
	maxCommandStderrBytes = 64 << 10
	// commandWaitDelay bounds how long the CLI may linger after its pipes close
	// before Wait kills it, so an inherited pipe cannot hang the bar.
	commandWaitDelay = 2 * time.Second
)

var (
	// ErrNoCLI reports that the ai-usagebar binary is not installed.
	ErrNoCLI = errors.New("ai-usagebar is not installed")
	// ErrDecode reports malformed JSON, an unsupported schema version or a
	// timestamp that is not RFC 3339.
	ErrDecode = errors.New("ai-usagebar returned an invalid report")
)

// ExitError reports a non-zero CLI exit. It keeps only the exit code, never
// stderr or report contents.
type ExitError struct {
	Code int
}

func (e *ExitError) Error() string {
	return fmt.Sprintf("ai-usagebar exited with status %d", e.Code)
}

// Report is one `usage --json` document. Sections and unknown fields are
// ignored on purpose.
type Report struct {
	SchemaVersion int     `json:"schema_version"`
	Entries       []Entry `json:"entries"`
}

// Entry is one provider in a report. The CLI's per-entry error string is never
// decoded, so only Status can describe a failure.
type Entry struct {
	ID          string     `json:"id"`
	DisplayName string     `json:"display_name"`
	Name        string     `json:"name"`
	Brand       string     `json:"brand"`
	Plan        string     `json:"plan"`
	Status      string     `json:"status"`
	Stale       bool       `json:"stale"`
	FetchedAt   *time.Time `json:"fetched_at"`
	Metrics     []Metric   `json:"metrics"`
}

// Metric is one quota window of an entry. Percent is the provider's integer
// quota, truncated from the JSON number.
type Metric struct {
	Label      string     `json:"label"`
	Percent    int        `json:"percent"`
	ResetAt    *time.Time `json:"reset_at"`
	WindowSecs *int64     `json:"window_secs"`
}

type runnerFunc func(ctx context.Context, args ...string) ([]byte, error)

// Client runs the CLI one command at a time.
type Client struct {
	runner    runnerFunc
	commandMu sync.Mutex
}

// New returns a client that runs the ai-usagebar binary found on PATH.
func New() *Client {
	return newWithRunner(runCommand)
}

func newWithRunner(runner runnerFunc) *Client {
	return &Client{runner: runner}
}

func runCommand(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "ai-usagebar", args...)
	cmd.WaitDelay = commandWaitDelay
	stdout := &commandBuffer{limit: maxCommandOutputBytes}
	stderr := &commandBuffer{limit: maxCommandStderrBytes}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	err := cmd.Run()
	if stdout.overflow {
		return nil, errors.New("ai-usagebar output over the size cap")
	}
	return stdout.Bytes(), err
}

// commandBuffer is a bounded write sink. Once full it keeps draining without
// growing, and records overflow so the caller can fail instead of reading a
// truncated report as a real one.
type commandBuffer struct {
	limit    int
	buf      bytes.Buffer
	overflow bool
}

func (b *commandBuffer) Write(p []byte) (int, error) {
	if b.overflow {
		return len(p), nil
	}
	if b.buf.Len()+len(p) > b.limit {
		b.overflow = true
		return len(p), nil
	}
	return b.buf.Write(p)
}

func (b *commandBuffer) Bytes() []byte { return b.buf.Bytes() }

// Available reports whether ai-usagebar is on PATH.
func (c *Client) Available() bool {
	_, err := exec.LookPath("ai-usagebar")
	return err == nil
}

// Usage returns the current usage report. Calls are serialized, so the CLI
// never has two runs at once.
func (c *Client) Usage(ctx context.Context) (Report, error) {
	c.commandMu.Lock()
	defer c.commandMu.Unlock()

	output, err := c.call(ctx, "usage", "--json")
	if err != nil {
		return Report{}, fmt.Errorf("aiusage: usage: %w", err)
	}
	report, err := parseUsage(output)
	if err != nil {
		return Report{}, err
	}
	return report, nil
}

func (c *Client) call(ctx context.Context, args ...string) ([]byte, error) {
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultTimeout)
		defer cancel()
	}

	output, err := c.runner(ctx, args...)
	if err == nil {
		return output, nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	return nil, commandError(err)
}

// commandError keeps only the failure class: a missing binary, an exit code or
// an unrecognized start failure. Stderr and stdout are dropped.
func commandError(err error) error {
	if errors.Is(err, ErrNoCLI) || errors.Is(err, exec.ErrNotFound) {
		return ErrNoCLI
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return &ExitError{Code: exit.ExitCode()}
	}
	return fmt.Errorf("run ai-usagebar: %w", err)
}

type wireReport struct {
	SchemaVersion int         `json:"schema_version"`
	Entries       []wireEntry `json:"entries"`
}

type wireEntry struct {
	ID          string       `json:"id"`
	DisplayName string       `json:"display_name"`
	Name        string       `json:"name"`
	Brand       string       `json:"brand"`
	Plan        string       `json:"plan"`
	Status      string       `json:"status"`
	Stale       bool         `json:"stale"`
	FetchedAt   *string      `json:"fetched_at"`
	Metrics     []wireMetric `json:"metrics"`
}

type wireMetric struct {
	Label      string  `json:"label"`
	Percent    float64 `json:"percent"`
	ResetAt    *string `json:"reset_at"`
	WindowSecs *int64  `json:"window_secs"`
}

func parseUsage(data []byte) (Report, error) {
	var wire wireReport
	if err := json.Unmarshal(data, &wire); err != nil {
		return Report{}, fmt.Errorf("aiusage: usage: %w: %v", ErrDecode, err)
	}
	if wire.SchemaVersion != 1 {
		return Report{}, fmt.Errorf("aiusage: usage: %w: schema_version %d", ErrDecode, wire.SchemaVersion)
	}

	report := Report{
		SchemaVersion: wire.SchemaVersion,
		Entries:       make([]Entry, 0, len(wire.Entries)),
	}
	for _, source := range wire.Entries {
		fetchedAt, err := parseTimestamp("fetched_at", source.FetchedAt)
		if err != nil {
			return Report{}, fmt.Errorf("aiusage: usage: %w: %v", ErrDecode, err)
		}
		entry := Entry{
			ID:          source.ID,
			DisplayName: source.DisplayName,
			Name:        source.Name,
			Brand:       source.Brand,
			Plan:        source.Plan,
			Status:      source.Status,
			Stale:       source.Stale,
			FetchedAt:   fetchedAt,
			Metrics:     make([]Metric, 0, len(source.Metrics)),
		}
		for _, sourceMetric := range source.Metrics {
			resetAt, err := parseTimestamp("reset_at", sourceMetric.ResetAt)
			if err != nil {
				return Report{}, fmt.Errorf("aiusage: usage: %w: %v", ErrDecode, err)
			}
			entry.Metrics = append(entry.Metrics, Metric{
				Label:      sourceMetric.Label,
				Percent:    int(sourceMetric.Percent),
				ResetAt:    resetAt,
				WindowSecs: sourceMetric.WindowSecs,
			})
		}
		report.Entries = append(report.Entries, entry)
	}
	return report, nil
}

// parseTimestamp accepts the RFC 3339 forms the CLI emits, including fractional
// seconds and numeric offsets. Absent and null fields become nil.
func parseTimestamp(field string, raw *string) (*time.Time, error) {
	if raw == nil || *raw == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, *raw)
	if err != nil {
		return nil, fmt.Errorf("%s is not an RFC 3339 timestamp", field)
	}
	return &parsed, nil
}

// Configured checks the local vendor catalog without fetching quota data or
// contacting providers. Disabled accounts cannot populate the module.
func (c *Client) Configured(ctx context.Context) (bool, error) {
	c.commandMu.Lock()
	defer c.commandMu.Unlock()
	data, err := c.call(ctx, "vendors", "--json")
	if err != nil {
		return false, err
	}
	var catalog struct {
		Vendors []struct{ Enabled, Configured bool }
	}
	if json.Unmarshal(data, &catalog) != nil || catalog.Vendors == nil {
		return false, ErrDecode
	}
	for _, v := range catalog.Vendors {
		if v.Enabled && v.Configured {
			return true, nil
		}
	}
	return false, nil
}
