package aiusage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return data
}

func TestUsageParsesTheReport(t *testing.T) {
	data := fixture(t, "usage.json")
	var seen []string
	client := newWithRunner(func(_ context.Context, args ...string) ([]byte, error) {
		seen = append(seen, strings.Join(args, " "))
		return data, nil
	})

	report, err := client.Usage(context.Background())
	if err != nil {
		t.Fatalf("Usage() = %v", err)
	}
	if len(seen) != 1 || seen[0] != "usage --json" {
		t.Fatalf("commands = %v, want [usage --json]", seen)
	}
	if report.SchemaVersion != 1 {
		t.Fatalf("SchemaVersion = %d, want 1", report.SchemaVersion)
	}
	if len(report.Entries) != 3 {
		t.Fatalf("entries = %d, want 3", len(report.Entries))
	}

	alpha := report.Entries[0]
	if alpha.ID != "alpha" || alpha.DisplayName != "Alpha" ||
		alpha.Name != "alpha" || alpha.Plan != "pro" ||
		alpha.Status != "ready" || alpha.Stale {
		t.Fatalf("alpha = %+v", alpha)
	}
	wantFetched := time.Date(2026, 11, 27, 10, 15, 30, 123456789, time.UTC)
	if alpha.FetchedAt == nil || !alpha.FetchedAt.Equal(wantFetched) {
		t.Fatalf("alpha FetchedAt = %v, want %v", alpha.FetchedAt, wantFetched)
	}
	if len(alpha.Metrics) != 2 {
		t.Fatalf("alpha metrics = %d, want 2", len(alpha.Metrics))
	}

	session := alpha.Metrics[0]
	if session.Label != "session" || session.Percent != 12 {
		t.Fatalf("session = %+v", session)
	}
	wantReset := time.Date(2026, 11, 27, 13, 0, 0, 0, time.FixedZone("", 2*60*60))
	if session.ResetAt == nil || !session.ResetAt.Equal(wantReset) {
		t.Fatalf("session ResetAt = %v, want %v", session.ResetAt, wantReset)
	}
	if session.WindowSecs == nil || *session.WindowSecs != 18000 {
		t.Fatalf("session WindowSecs = %v, want 18000", session.WindowSecs)
	}

	weekly := alpha.Metrics[1]
	if weekly.ResetAt != nil {
		t.Fatalf("weekly ResetAt = %v, want nil", weekly.ResetAt)
	}
	if weekly.WindowSecs == nil || *weekly.WindowSecs != 604800 {
		t.Fatalf("weekly WindowSecs = %v, want 604800", weekly.WindowSecs)
	}

	beta := report.Entries[1]
	if !beta.Stale || beta.Plan != "" || beta.Status != "ready" {
		t.Fatalf("beta = %+v", beta)
	}
	wantBetaFetched := time.Date(2026, 11, 26, 8, 0, 0, 500000000, time.FixedZone("", 5*60*60+30*60))
	if beta.FetchedAt == nil || !beta.FetchedAt.Equal(wantBetaFetched) {
		t.Fatalf("beta FetchedAt = %v, want %v", beta.FetchedAt, wantBetaFetched)
	}
	if len(beta.Metrics) != 1 {
		t.Fatalf("beta metrics = %d, want 1", len(beta.Metrics))
	}
	monthly := beta.Metrics[0]
	wantMonthlyReset := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if monthly.ResetAt == nil || !monthly.ResetAt.Equal(wantMonthlyReset) {
		t.Fatalf("monthly ResetAt = %v, want %v", monthly.ResetAt, wantMonthlyReset)
	}
	if monthly.WindowSecs == nil || *monthly.WindowSecs != 2592000 {
		t.Fatalf("monthly WindowSecs = %v, want 2592000", monthly.WindowSecs)
	}

	gamma := report.Entries[2]
	if gamma.Status != "error" || gamma.FetchedAt != nil || len(gamma.Metrics) != 0 {
		t.Fatalf("gamma = %+v", gamma)
	}

	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("marshal report: %v", err)
	}
	if bytes.Contains(encoded, []byte(`"error":`)) {
		t.Fatalf("report kept the CLI error string: %s", encoded)
	}
}

func TestUsageDecodesBrandAndIgnoresIcon(t *testing.T) {
	data := []byte(`{"schema_version":1,"entries":[{"id":"x@team","brand":"openai","icon":"\uEC81","status":"ready","metrics":[]}]}`)
	report, err := parseUsage(data)
	if err != nil {
		t.Fatalf("parseUsage() = %v", err)
	}
	if len(report.Entries) != 1 || report.Entries[0].Brand != "openai" {
		t.Fatalf("brand = %+v, want openai", report.Entries)
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("marshal report: %v", err)
	}
	if bytes.Contains(encoded, []byte(`"icon"`)) {
		t.Fatalf("report kept the CLI icon field: %s", encoded)
	}
}

func TestMissingCLI(t *testing.T) {
	causes := map[string]error{
		"exec error": &exec.Error{Name: "ai-usagebar", Err: exec.ErrNotFound},
		"not found":  exec.ErrNotFound,
	}
	for name, cause := range causes {
		t.Run(name, func(t *testing.T) {
			client := newWithRunner(func(context.Context, ...string) ([]byte, error) {
				return nil, cause
			})
			_, err := client.Usage(context.Background())
			if !errors.Is(err, ErrNoCLI) {
				t.Fatalf("Usage() = %v, want ErrNoCLI", err)
			}
			if strings.Contains(err.Error(), "credentials") || strings.Contains(err.Error(), "stderr") {
				t.Fatalf("error leaked detail: %v", err)
			}
		})
	}
}

func TestExitErrorKeepsOnlyTheCode(t *testing.T) {
	client := newWithRunner(func(ctx context.Context, _ ...string) ([]byte, error) {
		return exec.CommandContext(ctx, "sh", "-c", "echo secret-stderr >&2; exit 2").Output()
	})
	_, err := client.Usage(context.Background())
	if err == nil {
		t.Fatal("Usage() accepted a non-zero exit")
	}
	var exit *ExitError
	if !errors.As(err, &exit) || exit.Code != 2 {
		t.Fatalf("Usage() = %v, want exit code 2", err)
	}
	if strings.Contains(err.Error(), "secret-stderr") {
		t.Fatalf("error leaked stderr: %v", err)
	}
	if got, want := err.Error(), "aiusage: usage: ai-usagebar exited with status 2"; got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
}

func TestDecodeAndSchemaErrors(t *testing.T) {
	cases := map[string]string{
		"malformed":      `{"schema_version": 1, "entries": [`,
		"wrong schema":   `{"schema_version": 2, "entries": []}`,
		"missing schema": `{"entries": []}`,
		"bad timestamp":  `{"schema_version": 1, "entries": [{"fetched_at": "yesterday"}]}`,
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			client := newWithRunner(func(context.Context, ...string) ([]byte, error) {
				return []byte(data), nil
			})
			_, err := client.Usage(context.Background())
			if !errors.Is(err, ErrDecode) {
				t.Fatalf("Usage() = %v, want ErrDecode", err)
			}
		})
	}
}

func TestOneUsageCallInFlight(t *testing.T) {
	data := fixture(t, "usage.json")
	release := make(chan struct{})
	started := make(chan struct{}, 8)
	var inFlight int32
	var peak int32
	client := newWithRunner(func(context.Context, ...string) ([]byte, error) {
		current := atomic.AddInt32(&inFlight, 1)
		for {
			previous := atomic.LoadInt32(&peak)
			if current <= previous || atomic.CompareAndSwapInt32(&peak, previous, current) {
				break
			}
		}
		started <- struct{}{}
		<-release
		atomic.AddInt32(&inFlight, -1)
		return data, nil
	})

	var wait sync.WaitGroup
	var failures int32
	for i := 0; i < 3; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			if _, err := client.Usage(context.Background()); err != nil {
				atomic.AddInt32(&failures, 1)
			}
		}()
	}

	<-started
	select {
	case <-started:
		close(release)
		wait.Wait()
		t.Fatalf("a second usage call started while the first was in flight (peak %d)", peak)
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	wait.Wait()

	if failures != 0 {
		t.Fatalf("%d usage calls failed", failures)
	}
	if peak != 1 {
		t.Fatalf("peak in-flight calls = %d, want 1", peak)
	}
}

func TestDefaultTimeout(t *testing.T) {
	data := fixture(t, "usage.json")

	t.Run("added when the caller has none", func(t *testing.T) {
		client := newWithRunner(func(ctx context.Context, _ ...string) ([]byte, error) {
			deadline, ok := ctx.Deadline()
			if !ok {
				return nil, errors.New("no deadline")
			}
			remaining := time.Until(deadline)
			if remaining < 25*time.Second || remaining > 31*time.Second {
				return nil, errors.New("deadline is not about 30 seconds")
			}
			return data, nil
		})
		if _, err := client.Usage(context.Background()); err != nil {
			t.Fatalf("Usage() = %v", err)
		}
	})

	t.Run("caller deadline wins", func(t *testing.T) {
		client := newWithRunner(func(ctx context.Context, _ ...string) ([]byte, error) {
			deadline, ok := ctx.Deadline()
			if !ok {
				return nil, errors.New("no deadline")
			}
			remaining := time.Until(deadline)
			if remaining < 3*time.Second || remaining > 5*time.Second {
				return nil, errors.New("caller deadline was replaced")
			}
			return data, nil
		})
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := client.Usage(ctx); err != nil {
			t.Fatalf("Usage() = %v", err)
		}
	})
}

func TestAvailableUsesPath(t *testing.T) {
	directory := t.TempDir()
	t.Setenv("PATH", directory)
	if New().Available() {
		t.Fatal("Available() found a binary in an empty PATH")
	}

	binary := filepath.Join(directory, "ai-usagebar")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write shim: %v", err)
	}
	if !New().Available() {
		t.Fatal("Available() missed the binary on PATH")
	}
}

func TestNewRunsTheBinaryWithExactArgsAndInheritedEnv(t *testing.T) {
	directory := t.TempDir()
	logPath := filepath.Join(directory, "calls.log")
	t.Setenv("PATH", directory)
	t.Setenv("OBAR_AI_TEST_LOG", logPath)
	t.Setenv("OBAR_AI_TEST_ENV", "inherited")

	script := `#!/bin/sh
{
  printf 'argv=%s\n' "$*"
  printf 'env=%s\n' "$OBAR_AI_TEST_ENV"
} >> "$OBAR_AI_TEST_LOG"
printf '%s' '{"schema_version":1,"entries":[]}'
`
	binary := filepath.Join(directory, "ai-usagebar")
	if err := os.WriteFile(binary, []byte(script), 0o755); err != nil {
		t.Fatalf("write shim: %v", err)
	}

	client := New()
	if !client.Available() {
		t.Fatal("Available() missed the temporary shim")
	}
	if _, err := client.Usage(context.Background()); err != nil {
		t.Fatalf("Usage() = %v", err)
	}

	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read call log: %v", err)
	}
	want := "argv=usage --json\nenv=inherited\n"
	if string(data) != want {
		t.Fatalf("calls = %q, want %q", data, want)
	}
}
