package system

import (
	"os"
	"testing"
)

func TestCmdlineHasRecorder(t *testing.T) {
	tests := []struct {
		name    string
		cmdline string
		want    bool
	}{
		{"binary path", "/usr/bin/gpu-screen-recorder\x00-w\x00DP-1\x00", true},
		{"copied binary", "/tmp/gpu-screen-recorder\x00", true},
		{"wrapper argument", "bash\x00-c\x00gpu-screen-recorder -w portal\x00", true},
		{"sleep", "sleep\x0010\x00", false},
		{"split across arguments", "gpu-screen-\x00recorder", false},
		{"empty", "", false},
		{"only trailing separators", "\x00\x00", false},
	}
	for _, tt := range tests {
		if got := cmdlineHasRecorder([]byte(tt.cmdline)); got != tt.want {
			t.Errorf("%s: cmdlineHasRecorder(%q) = %v, want %v", tt.name, tt.cmdline, got, tt.want)
		}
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
	writeProcFiles(t, root, "100", "gpu-screen-reco", recordingProcess)
	check("100")
	check("100")
	writeProcFiles(t, root, "100", "gpu-screen-reco", "other")
	writeProcFiles(t, root, "200", "gpu-screen-reco", recordingProcess)
	check("200")
	writeProcFiles(t, root, "200", "sleep", recordingProcess)
	check("")
}

func TestRecordingRunningNeedsBothNames(t *testing.T) {
	root := t.TempDir()
	writeProcFiles(t, root, "100", "bash\n", "/usr/bin/gpu-screen-recorder\x00")
	writeProcFiles(t, root, "200", "gpu-screen-reco\n", "bash\x00-c\x00true\x00")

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

func BenchmarkRecordingRunning(b *testing.B) {
	c := newClient()
	for b.Loop() {
		if _, err := c.recordingRunning(procRootPath, os.Getpid()); err != nil {
			b.Fatal(err)
		}
	}
}
