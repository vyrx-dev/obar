package system

import (
	"context"
	"errors"
	"os"
	"strconv"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestCmdlineHasRecorder(t *testing.T) {
	tests := []struct {
		name    string
		cmdline string
		want    bool
	}{
		{"gpu-screen-recorder path", "/usr/bin/gpu-screen-recorder\x00-w\x00DP-1\x00", true},
		{"gpu-screen-recorder copied", "/tmp/gpu-screen-recorder\x00", true},
		{"gpu-screen-recorder wrapper", "bash\x00-c\x00gpu-screen-recorder -w portal\x00", true},
		{"wf-recorder path", "/usr/bin/wf-recorder\x00-w\x00DP-1\x00", true},
		{"wf-recorder wrapper", "bash\x00-c\x00wf-recorder -o DP-1\x00", true},
		{"wl-screenrec path", "/usr/bin/wl-screenrec\x00--output\x00DP-1\x00", true},
		{"sleep", "sleep\x0010\x00", false},
		{"gpu split across arguments", "gpu-screen-\x00recorder", false},
		{"wl-screenrec split", "wl-screen\x00rec", false},
		{"empty", "", false},
		{"only trailing separators", "\x00\x00", false},
	}
	for _, tt := range tests {
		if got := cmdlineHasRecorder([]byte(tt.cmdline)); got != tt.want {
			t.Errorf("%s: cmdlineHasRecorder(%q) = %v, want %v", tt.name, tt.cmdline, got, tt.want)
		}
	}
}

func TestRecordingRunningDetectsSupportedRecorders(t *testing.T) {
	recorders := []struct {
		name    string
		comm    string
		cmdline string
	}{
		{"gpu-screen-recorder", "gpu-screen-reco\n", "/usr/bin/gpu-screen-recorder\x00"},
		{"wf-recorder", "wf-recorder\n", "/usr/bin/wf-recorder\x00-w\x00DP-1\x00"},
		{"wl-screenrec", "wl-screenrec\n", "/usr/bin/wl-screenrec\x00--output\x00DP-1\x00"},
	}
	for _, recorder := range recorders {
		t.Run(recorder.name, func(t *testing.T) {
			root := t.TempDir()
			writeProcFiles(t, root, "100", recorder.comm, recorder.cmdline)
			active, err := newClient().recordingRunning(root, 200)
			if err != nil {
				t.Fatalf("recordingRunning() error = %v", err)
			}
			if !active {
				t.Errorf("recordingRunning() = false while %s is running", recorder.name)
			}
		})
	}
}

func TestRecordingRunningSkipsSelf(t *testing.T) {
	root := t.TempDir()
	writeProcFiles(t, root, "100", "gpu-screen-reco\n", "/usr/bin/gpu-screen-recorder\x00")
	writeProcFiles(t, root, "200", "sleep\n", "sleep\x0010\x00")

	active, err := newClient().recordingRunning(root, 100)
	if err != nil {
		t.Fatalf("recordingRunning() error = %v", err)
	}
	if active {
		t.Error("recordingRunning() = true with only obar's own pid matching")
	}
}

func TestRecordingRunningFindsOtherProcess(t *testing.T) {
	root := t.TempDir()
	writeProcFiles(t, root, "100", "gpu-screen-reco\n", "/usr/bin/gpu-screen-recorder\x00")
	writeProcFiles(t, root, "200", "sleep\n", "sleep\x0010\x00")

	active, err := newClient().recordingRunning(root, 200)
	if err != nil {
		t.Fatalf("recordingRunning() error = %v", err)
	}
	if !active {
		t.Error("recordingRunning() = false while another pid runs the recorder")
	}
}

func TestRecordingRevalidatesCachedPID(t *testing.T) {
	root := t.TempDir()
	c := newClient()
	check := func(wantPID string) {
		t.Helper()
		active, err := c.recordingRunning(root, 999)
		if err != nil || active != (wantPID != "") || c.recorderPID != wantPID {
			t.Fatalf("active=%v pid=%q err=%v, want pid %q", active, c.recorderPID, err, wantPID)
		}
	}
	writeProcFiles(t, root, "100", "gpu-screen-reco", "/usr/bin/gpu-screen-recorder\x00")
	check("100")
	check("100")
	writeProcFiles(t, root, "100", "gpu-screen-reco", "other")
	writeProcFiles(t, root, "200", "gpu-screen-reco", "/usr/bin/gpu-screen-recorder\x00")
	check("200")
	writeProcFiles(t, root, "200", "sleep", "/usr/bin/gpu-screen-recorder\x00")
	check("")
}

func TestRecordingRunningNeedsBothNames(t *testing.T) {
	root := t.TempDir()
	writeProcFiles(t, root, "100", "bash\n", "/usr/bin/gpu-screen-recorder\x00")
	writeProcFiles(t, root, "200", "gpu-screen-reco\n", "bash\x00-c\x00true\x00")
	writeProcFiles(t, root, "300", "wf-recorder\n", "bash\x00-c\x00true\x00")
	writeProcFiles(t, root, "400", "bash\n", "/usr/bin/wl-screenrec\x00")

	active, err := newClient().recordingRunning(root, 999)
	if err != nil {
		t.Fatalf("recordingRunning() error = %v", err)
	}
	if active {
		t.Error("recordingRunning() = true without both the process name and cmdline match")
	}
}

func TestRecordingRunningHealthyProc(t *testing.T) {
	// The real /proc read is cheap and checks the path the ticker uses.
	if _, err := newClient().recordingRunning(procRootPath, os.Getpid()); err != nil {
		t.Fatalf("recordingRunning(%q) error = %v", procRootPath, err)
	}
}

type recordedSignal struct {
	pid int
	sig unix.Signal
}

func TestStopRecordingNoRecorder(t *testing.T) {
	root := t.TempDir()
	writeProcFiles(t, root, "200", "sleep\n", "sleep\x0010\x00")
	writeProcStatus(t, root, "200", 1000)

	var signals []recordedSignal
	err := stopRecording(context.Background(), root, 999, 1000, func(pid int, sig unix.Signal) error {
		signals = append(signals, recordedSignal{pid, sig})
		return nil
	}, time.Millisecond, 50*time.Millisecond)
	if err != nil {
		t.Fatalf("stopRecording() error = %v", err)
	}
	if len(signals) != 0 {
		t.Errorf("signals = %v, want none", signals)
	}
}

func TestStopRecordingSkipsSelf(t *testing.T) {
	root := t.TempDir()
	writeProcFiles(t, root, "100", "wf-recorder\n", "/usr/bin/wf-recorder\x00")
	writeProcStatus(t, root, "100", 1000)

	var signals []recordedSignal
	err := stopRecording(context.Background(), root, 100, 1000, func(pid int, sig unix.Signal) error {
		signals = append(signals, recordedSignal{pid, sig})
		return nil
	}, time.Millisecond, 50*time.Millisecond)
	if err != nil {
		t.Fatalf("stopRecording() error = %v", err)
	}
	if len(signals) != 0 {
		t.Errorf("signals = %v, want self pid skipped", signals)
	}
}

func TestStopRecordingGracefulSIGINT(t *testing.T) {
	recorders := []struct {
		name    string
		comm    string
		cmdline string
	}{
		{"gpu-screen-recorder", "gpu-screen-reco\n", "/usr/bin/gpu-screen-recorder\x00"},
		{"wf-recorder", "wf-recorder\n", "/usr/bin/wf-recorder\x00-w\x00DP-1\x00"},
		{"wl-screenrec", "wl-screenrec\n", "/usr/bin/wl-screenrec\x00--output\x00DP-1\x00"},
	}
	for _, recorder := range recorders {
		t.Run(recorder.name, func(t *testing.T) {
			root := t.TempDir()
			writeProcFiles(t, root, "100", recorder.comm, recorder.cmdline)
			writeProcStatus(t, root, "100", 1000)

			var signals []recordedSignal
			err := stopRecording(context.Background(), root, 999, 1000, func(pid int, sig unix.Signal) error {
				signals = append(signals, recordedSignal{pid, sig})
				if sig == unix.SIGINT {
					if err := os.RemoveAll(root + "/100"); err != nil {
						t.Fatal(err)
					}
				}
				return nil
			}, time.Millisecond, 100*time.Millisecond)
			if err != nil {
				t.Fatalf("stopRecording() error = %v", err)
			}
			if len(signals) != 1 || signals[0] != (recordedSignal{100, unix.SIGINT}) {
				t.Errorf("signals = %v, want one SIGINT to pid 100", signals)
			}
		})
	}
}

func TestStopRecordingFiltersByUID(t *testing.T) {
	root := t.TempDir()
	// Another user's recorder must never be signaled.
	writeProcFiles(t, root, "100", "wf-recorder\n", "/usr/bin/wf-recorder\x00")
	writeProcStatus(t, root, "100", 2000)
	// Missing status data must be treated as not owned rather than signaled.
	writeProcFiles(t, root, "300", "wl-screenrec\n", "/usr/bin/wl-screenrec\x00")
	// Owned recorder should be signaled.
	writeProcFiles(t, root, "400", "gpu-screen-reco\n", "/usr/bin/gpu-screen-recorder\x00")
	writeProcStatus(t, root, "400", 1000)

	var signals []recordedSignal
	err := stopRecording(context.Background(), root, 999, 1000, func(pid int, sig unix.Signal) error {
		signals = append(signals, recordedSignal{pid, sig})
		if sig == unix.SIGINT {
			if err := os.RemoveAll(root + "/" + strconv.Itoa(pid)); err != nil {
				t.Fatal(err)
			}
		}
		return nil
	}, time.Millisecond, 100*time.Millisecond)
	if err != nil {
		t.Fatalf("stopRecording() error = %v", err)
	}
	if len(signals) != 1 || signals[0] != (recordedSignal{400, unix.SIGINT}) {
		t.Errorf("signals = %v, want only owned pid 400", signals)
	}
}

func TestStopRecordingEscalatesToSIGKILL(t *testing.T) {
	root := t.TempDir()
	writeProcFiles(t, root, "100", "wf-recorder\n", "/usr/bin/wf-recorder\x00")
	writeProcStatus(t, root, "100", 1000)

	var signals []recordedSignal
	err := stopRecording(context.Background(), root, 999, 1000, func(pid int, sig unix.Signal) error {
		signals = append(signals, recordedSignal{pid, sig})
		if sig == unix.SIGKILL {
			if err := os.RemoveAll(root + "/100"); err != nil {
				t.Fatal(err)
			}
		}
		return nil
	}, 2*time.Millisecond, 25*time.Millisecond)
	if err != nil {
		t.Fatalf("stopRecording() error = %v", err)
	}
	want := []recordedSignal{{100, unix.SIGINT}, {100, unix.SIGKILL}}
	if len(signals) != len(want) || signals[0] != want[0] || signals[1] != want[1] {
		t.Errorf("signals = %v, want %v", signals, want)
	}
}

func TestStopRecordingPIDReuseGuard(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(t *testing.T, root string)
	}{
		{
			name: "pid reused by non-recorder",
			mutate: func(t *testing.T, root string) {
				writeProcFiles(t, root, "100", "sleep\n", "sleep\x0010\x00")
			},
		},
		{
			name: "pid reused by another user",
			mutate: func(t *testing.T, root string) {
				writeProcStatus(t, root, "100", 2000)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			writeProcFiles(t, root, "100", "wf-recorder\n", "/usr/bin/wf-recorder\x00")
			writeProcStatus(t, root, "100", 1000)

			var signals []recordedSignal
			err := stopRecording(context.Background(), root, 999, 1000, func(pid int, sig unix.Signal) error {
				signals = append(signals, recordedSignal{pid, sig})
				if sig == unix.SIGINT {
					tt.mutate(t, root)
				}
				return nil
			}, 2*time.Millisecond, 20*time.Millisecond)
			if err != nil {
				t.Fatalf("stopRecording() error = %v", err)
			}
			if len(signals) != 1 || signals[0] != (recordedSignal{100, unix.SIGINT}) {
				t.Errorf("signals = %v, want only the initial SIGINT", signals)
			}
		})
	}
}

func TestStopRecordingContextCancellation(t *testing.T) {
	root := t.TempDir()
	writeProcFiles(t, root, "100", "gpu-screen-reco\n", "/usr/bin/gpu-screen-recorder\x00")
	writeProcStatus(t, root, "100", 1000)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var signals []recordedSignal
	err := stopRecording(ctx, root, 999, 1000, func(pid int, sig unix.Signal) error {
		signals = append(signals, recordedSignal{pid, sig})
		if sig == unix.SIGINT {
			cancel()
		}
		return nil
	}, time.Millisecond, time.Second)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("stopRecording() error = %v, want context.Canceled", err)
	}
	if len(signals) != 1 || signals[0] != (recordedSignal{100, unix.SIGINT}) {
		t.Errorf("signals = %v, want only SIGINT without escalation", signals)
	}
}

func writeProcFiles(t *testing.T, root, pid, comm, cmdline string) {
	t.Helper()
	dir := root + "/" + pid
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/comm", []byte(comm), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/cmdline", []byte(cmdline), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeProcStatus(t *testing.T, root, pid string, uid int) {
	t.Helper()
	dir := root + "/" + pid
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	status := "Name:\t" + pid + "\nUid:\t" + strconv.Itoa(uid) + "\t" + strconv.Itoa(uid) + "\t" + strconv.Itoa(uid) + "\t" + strconv.Itoa(uid) + "\n"
	if err := os.WriteFile(dir+"/status", []byte(status), 0o644); err != nil {
		t.Fatal(err)
	}
}

func BenchmarkRecordingRunning(b *testing.B) {
	c := newClient()
	for b.Loop() {
		if _, err := c.recordingRunning(procRootPath, os.Getpid()); err != nil {
			b.Fatal(err)
		}
	}
}
