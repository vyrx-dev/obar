package system

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestCmdlineMatchesExact(t *testing.T) {
	tests := []struct {
		name    string
		cmdline string
		target  string
		want    bool
	}{
		{"gpu-screen-recorder path", "/usr/bin/gpu-screen-recorder\x00-w\x00DP-1\x00", "gpu-screen-recorder", true},
		{"gpu-screen-recorder copied", "/tmp/gpu-screen-recorder\x00", "gpu-screen-recorder", true},
		{"gpu-screen-recorder bare", "gpu-screen-recorder\x00-f\x0060\x00", "gpu-screen-recorder", true},
		{"wf-recorder path", "/usr/bin/wf-recorder\x00-w\x00DP-1\x00", "wf-recorder", true},
		{"wl-screenrec path", "/usr/bin/wl-screenrec\x00--output\x00DP-1\x00", "wl-screenrec", true},
		{"rejects wf-recorder-gui", "/usr/bin/wf-recorder-gui\x00", "wf-recorder", false},
		{"rejects gpu-screen-recorder-helper", "/usr/bin/gpu-screen-recorder-helper\x00", "gpu-screen-recorder", false},
		{"rejects wrapper shell", "bash\x00-c\x00gpu-screen-recorder -w portal\x00", "gpu-screen-recorder", false},
		{"rejects argv1 match", "/usr/bin/python3\x00/usr/bin/wf-recorder\x00", "wf-recorder", false},
		{"rejects split across args", "gpu-screen-\x00recorder", "gpu-screen-recorder", false},
		{"empty", "", "wf-recorder", false},
		{"only NUL", "\x00\x00", "wf-recorder", false},
	}
	for _, tt := range tests {
		if got := cmdlineMatchesExact([]byte(tt.cmdline), []byte(tt.target)); got != tt.want {
			t.Errorf("%s: cmdlineMatchesExact(%q, %q) = %v, want %v", tt.name, tt.cmdline, tt.target, got, tt.want)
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
			writeRecorderProc(t, root, "100", recorder.comm, recorder.cmdline, 1000, "S (sleeping)", "12345")
			_, active, err := newClient().recordingDetailForUID(root, 200, 1000)
			if err != nil {
				t.Fatalf("recordingDetailForUID() error = %v", err)
			}
			if !active {
				t.Errorf("recordingDetailForUID() = false while %s is running", recorder.name)
			}
		})
	}
}

func TestRecordingRunningRejectsFalsePositivesOtherUsersAndZombies(t *testing.T) {
	root := t.TempDir()
	// Unrelated executables with shared prefix.
	writeRecorderProc(t, root, "101", "wf-recorder-gui\n", "/usr/bin/wf-recorder-gui\x00", 1000, "S (sleeping)", "100")
	writeRecorderProc(t, root, "102", "gpu-screen-reco\n", "/usr/bin/gpu-screen-recorder-helper\x00", 1000, "S (sleeping)", "101")
	// Wrapper shell.
	writeRecorderProc(t, root, "103", "bash\n", "bash\x00-c\x00wf-recorder\x00", 1000, "S (sleeping)", "102")
	// Another user's recorder.
	writeRecorderProc(t, root, "104", "wf-recorder\n", "/usr/bin/wf-recorder\x00", 2000, "S (sleeping)", "103")
	// Zombie recorder owned by current user.
	writeRecorderProc(t, root, "105", "wl-screenrec\n", "/usr/bin/wl-screenrec\x00", 1000, "Z (zombie)", "104")

	_, active, err := newClient().recordingDetailForUID(root, 999, 1000)
	if err != nil {
		t.Fatalf("recordingDetailForUID() error = %v", err)
	}
	if active {
		t.Error("recordingDetailForUID() = true, want false for false-positives, other-UID, and zombie processes")
	}
}

func TestRecordingRunningSkipsSelf(t *testing.T) {
	root := t.TempDir()
	writeRecorderProc(t, root, "100", "gpu-screen-reco\n", "/usr/bin/gpu-screen-recorder\x00", 1000, "S (sleeping)", "100")
	writeRecorderProc(t, root, "200", "sleep\n", "sleep\x0010\x00", 1000, "S (sleeping)", "101")

	_, active, err := newClient().recordingDetailForUID(root, 100, 1000)
	if err != nil {
		t.Fatalf("recordingDetailForUID() error = %v", err)
	}
	if active {
		t.Error("recordingDetailForUID() = true with only obar's own pid matching")
	}
}

func TestRecordingRevalidatesCachedPID(t *testing.T) {
	root := t.TempDir()
	c := newClient()
	check := func(wantPID string) {
		t.Helper()
		_, active, err := c.recordingDetailForUID(root, 999, 1000)
		if err != nil || active != (wantPID != "") || c.recorderPID != wantPID {
			t.Fatalf("active=%v pid=%q err=%v, want pid %q", active, c.recorderPID, err, wantPID)
		}
	}
	writeRecorderProc(t, root, "100", "gpu-screen-reco\n", "/usr/bin/gpu-screen-recorder\x00", 1000, "S (sleeping)", "100")
	check("100")
	check("100")
	writeRecorderProc(t, root, "100", "gpu-screen-reco\n", "other\x00", 1000, "S (sleeping)", "100")
	writeRecorderProc(t, root, "200", "gpu-screen-reco\n", "/usr/bin/gpu-screen-recorder\x00", 1000, "S (sleeping)", "200")
	check("200")
	writeRecorderProc(t, root, "200", "gpu-screen-reco\n", "/usr/bin/gpu-screen-recorder\x00", 1000, "Z (zombie)", "200")
	check("")
}

func TestRecordingRunningHealthyProc(t *testing.T) {
	// The real /proc read is cheap and checks the path the ticker uses.
	if _, _, err := newClient().recordingDetail(procRootPath, os.Getpid()); err != nil {
		t.Fatalf("recordingDetail(%q) error = %v", procRootPath, err)
	}
}

func TestIsRecordingLiveRecheck(t *testing.T) {
	root := t.TempDir()
	active, err := isRecording(root, 999, 1000)
	if err != nil || active {
		t.Fatalf("empty proc: active=%v err=%v, want false, nil", active, err)
	}
	writeRecorderProc(t, root, "100", "wf-recorder\n", "/usr/bin/wf-recorder\x00", 1000, "S (sleeping)", "100")
	active, err = isRecording(root, 999, 1000)
	if err != nil || !active {
		t.Fatalf("live recorder: active=%v err=%v, want true, nil", active, err)
	}
	writeRecorderProc(t, root, "100", "wf-recorder\n", "/usr/bin/wf-recorder\x00", 1000, "Z (zombie)", "100")
	active, err = isRecording(root, 999, 1000)
	if err != nil || active {
		t.Fatalf("exited recorder: active=%v err=%v, want false, nil", active, err)
	}
}

type recordedSignal struct {
	pid int
	sig unix.Signal
}

type fakeRecorderTarget struct {
	procRoot  string
	pid       int
	pidText   string
	selfUID   int
	startTime string
	signalFn  func(int, unix.Signal) error
	buffer    []byte
}

func fakeProcStartTime(stat []byte) (string, bool) {
	closeParen := bytes.LastIndex(stat, []byte(") "))
	if closeParen < 0 {
		return "", false
	}
	fields := strings.Fields(string(stat[closeParen+2:]))
	if len(fields) <= 19 || fields[19] == "" {
		return "", false
	}
	return fields[19], true
}

func (t *fakeRecorderTarget) sameProcess() bool {
	if !procIsRecorder(t.procRoot, t.pidText, t.buffer) || !procOwnedAndAlive(t.procRoot, t.pidText, t.selfUID, t.buffer) {
		return false
	}
	startTime, ok := fakeProcStartTime(readProcFile(t.procRoot+"/"+t.pidText+"/stat", t.buffer))
	return ok && startTime == t.startTime
}

func (t *fakeRecorderTarget) Signal(sig unix.Signal) error {
	if !t.sameProcess() {
		return unix.ESRCH
	}
	return t.signalFn(t.pid, sig)
}

func (t *fakeRecorderTarget) Exited() bool {
	return !t.sameProcess()
}

func (t *fakeRecorderTarget) Close() {}

func fakeOpener(signalFn func(int, unix.Signal) error) targetOpener {
	return func(procRoot string, pid, selfUID int, buffer []byte) (recordingTarget, error) {
		pidText := strconv.Itoa(pid)
		if !procIsRecorder(procRoot, pidText, buffer) || !procOwnedAndAlive(procRoot, pidText, selfUID, buffer) {
			return nil, nil
		}
		startTime, ok := fakeProcStartTime(readProcFile(procRoot+"/"+pidText+"/stat", buffer))
		if !ok {
			return nil, nil
		}
		return &fakeRecorderTarget{
			procRoot:  procRoot,
			pid:       pid,
			pidText:   pidText,
			selfUID:   selfUID,
			startTime: startTime,
			signalFn:  signalFn,
			buffer:    make([]byte, 4096),
		}, nil
	}
}

func TestStopRecordingNoRecorder(t *testing.T) {
	root := t.TempDir()
	writeRecorderProc(t, root, "200", "sleep\n", "sleep\x0010\x00", 1000, "S (sleeping)", "100")

	var signals []recordedSignal
	err := stopRecording(context.Background(), root, 999, 1000, fakeOpener(func(pid int, sig unix.Signal) error {
		signals = append(signals, recordedSignal{pid, sig})
		return nil
	}), time.Millisecond, 50*time.Millisecond)
	if err != nil {
		t.Fatalf("stopRecording() error = %v", err)
	}
	if len(signals) != 0 {
		t.Errorf("signals = %v, want none", signals)
	}
}

func TestStopRecordingSkipsSelfAndFalsePositives(t *testing.T) {
	root := t.TempDir()
	writeRecorderProc(t, root, "100", "wf-recorder\n", "/usr/bin/wf-recorder\x00", 1000, "S (sleeping)", "100")
	writeRecorderProc(t, root, "101", "wf-recorder-gui\n", "/usr/bin/wf-recorder-gui\x00", 1000, "S (sleeping)", "101")
	writeRecorderProc(t, root, "102", "gpu-screen-reco\n", "/usr/bin/gpu-screen-recorder-helper\x00", 1000, "S (sleeping)", "102")

	var signals []recordedSignal
	err := stopRecording(context.Background(), root, 100, 1000, fakeOpener(func(pid int, sig unix.Signal) error {
		signals = append(signals, recordedSignal{pid, sig})
		return nil
	}), time.Millisecond, 50*time.Millisecond)
	if err != nil {
		t.Fatalf("stopRecording() error = %v", err)
	}
	if len(signals) != 0 {
		t.Errorf("signals = %v, want none", signals)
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
			writeRecorderProc(t, root, "100", recorder.comm, recorder.cmdline, 1000, "S (sleeping)", "100")

			var signals []recordedSignal
			err := stopRecording(context.Background(), root, 999, 1000, fakeOpener(func(pid int, sig unix.Signal) error {
				signals = append(signals, recordedSignal{pid, sig})
				if sig == unix.SIGINT {
					if err := os.RemoveAll(root + "/100"); err != nil {
						t.Fatal(err)
					}
				}
				return nil
			}), time.Millisecond, 100*time.Millisecond)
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
	writeRecorderProc(t, root, "100", "wf-recorder\n", "/usr/bin/wf-recorder\x00", 2000, "S (sleeping)", "100")
	writeProcFiles(t, root, "300", "wl-screenrec\n", "/usr/bin/wl-screenrec\x00")
	writeRecorderProc(t, root, "400", "gpu-screen-reco\n", "/usr/bin/gpu-screen-recorder\x00", 1000, "S (sleeping)", "400")

	var signals []recordedSignal
	err := stopRecording(context.Background(), root, 999, 1000, fakeOpener(func(pid int, sig unix.Signal) error {
		signals = append(signals, recordedSignal{pid, sig})
		if sig == unix.SIGINT {
			if err := os.RemoveAll(root + "/" + strconv.Itoa(pid)); err != nil {
				t.Fatal(err)
			}
		}
		return nil
	}), time.Millisecond, 100*time.Millisecond)
	if err != nil {
		t.Fatalf("stopRecording() error = %v", err)
	}
	if len(signals) != 1 || signals[0] != (recordedSignal{400, unix.SIGINT}) {
		t.Errorf("signals = %v, want only owned pid 400", signals)
	}
}

func TestStopRecordingEscalatesToSIGKILL(t *testing.T) {
	root := t.TempDir()
	writeRecorderProc(t, root, "100", "wf-recorder\n", "/usr/bin/wf-recorder\x00", 1000, "S (sleeping)", "100")

	var signals []recordedSignal
	err := stopRecording(context.Background(), root, 999, 1000, fakeOpener(func(pid int, sig unix.Signal) error {
		signals = append(signals, recordedSignal{pid, sig})
		if sig == unix.SIGKILL {
			if err := os.RemoveAll(root + "/100"); err != nil {
				t.Fatal(err)
			}
		}
		return nil
	}), 2*time.Millisecond, 25*time.Millisecond)
	if err != nil {
		t.Fatalf("stopRecording() error = %v", err)
	}
	want := []recordedSignal{{100, unix.SIGINT}, {100, unix.SIGKILL}}
	if len(signals) != len(want) || signals[0] != want[0] || signals[1] != want[1] {
		t.Errorf("signals = %v, want %v", signals, want)
	}
}

func TestStopRecordingTreatsZombieAsExitedWithoutWaiting(t *testing.T) {
	root := t.TempDir()
	writeRecorderProc(t, root, "100", "wf-recorder\n", "/usr/bin/wf-recorder\x00", 1000, "S (sleeping)", "100")

	start := time.Now()
	var signals []recordedSignal
	err := stopRecording(context.Background(), root, 999, 1000, fakeOpener(func(pid int, sig unix.Signal) error {
		signals = append(signals, recordedSignal{pid, sig})
		if sig == unix.SIGINT {
			writeRecorderProc(t, root, "100", "wf-recorder\n", "/usr/bin/wf-recorder\x00", 1000, "Z (zombie)", "100")
		}
		return nil
	}), time.Millisecond, 2*time.Second)
	if err != nil {
		t.Fatalf("stopRecording() error = %v", err)
	}
	if time.Since(start) >= 500*time.Millisecond {
		t.Fatalf("stopRecording() waited %v for a zombie process", time.Since(start))
	}
	if len(signals) != 1 || signals[0] != (recordedSignal{100, unix.SIGINT}) {
		t.Errorf("signals = %v, want only SIGINT", signals)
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
				writeRecorderProc(t, root, "100", "sleep\n", "sleep\x0010\x00", 1000, "S (sleeping)", "100")
			},
		},
		{
			name: "pid reused by another user",
			mutate: func(t *testing.T, root string) {
				writeRecorderProc(t, root, "100", "wf-recorder\n", "/usr/bin/wf-recorder\x00", 2000, "S (sleeping)", "100")
			},
		},
		{
			name: "pid reused by newly spawned same-UID recorder",
			mutate: func(t *testing.T, root string) {
				writeRecorderProc(t, root, "100", "wf-recorder\n", "/usr/bin/wf-recorder\x00", 1000, "S (sleeping)", "99999")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			writeRecorderProc(t, root, "100", "wf-recorder\n", "/usr/bin/wf-recorder\x00", 1000, "S (sleeping)", "100")

			var signals []recordedSignal
			err := stopRecording(context.Background(), root, 999, 1000, fakeOpener(func(pid int, sig unix.Signal) error {
				signals = append(signals, recordedSignal{pid, sig})
				if sig == unix.SIGINT {
					tt.mutate(t, root)
				}
				return nil
			}), 2*time.Millisecond, 200*time.Millisecond)
			if err != nil {
				t.Fatalf("stopRecording() error = %v", err)
			}
			if len(signals) != 1 || signals[0] != (recordedSignal{100, unix.SIGINT}) {
				t.Errorf("signals = %v, want only the initial SIGINT", signals)
			}
		})
	}
}

func TestStopRecordingContextCancellationAndMultiRecorder(t *testing.T) {
	root := t.TempDir()
	writeRecorderProc(t, root, "100", "gpu-screen-reco\n", "/usr/bin/gpu-screen-recorder\x00", 1000, "S (sleeping)", "100")
	writeRecorderProc(t, root, "200", "wf-recorder\n", "/usr/bin/wf-recorder\x00", 1000, "S (sleeping)", "200")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var signals []recordedSignal
	err := stopRecording(ctx, root, 999, 1000, fakeOpener(func(pid int, sig unix.Signal) error {
		signals = append(signals, recordedSignal{pid, sig})
		cancel()
		return nil
	}), time.Millisecond, 0)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("stopRecording() error = %v, want context.Canceled", err)
	}
	if len(signals) != 1 {
		t.Errorf("signals = %v, want cancellation to prevent signaling second recorder or escalating", signals)
	}
}

func TestStopRecordingPropagatesNonESRCHErrorAndHandlesZeroIntervals(t *testing.T) {
	root := t.TempDir()
	writeRecorderProc(t, root, "100", "wf-recorder\n", "/usr/bin/wf-recorder\x00", 1000, "S (sleeping)", "100")

	err := stopRecording(context.Background(), root, 999, 1000, fakeOpener(func(pid int, sig unix.Signal) error {
		return unix.EPERM
	}), 0, -time.Second)
	if !errors.Is(err, unix.EPERM) {
		t.Fatalf("stopRecording() error = %v, want EPERM", err)
	}
}

func TestStopRecordingPidfdOpenErrors(t *testing.T) {
	tests := []struct {
		name    string
		openErr error
		wantErr error
	}{
		{"ESRCH tolerated as already exited", unix.ESRCH, nil},
		{"ENOSYS fails closed", unix.ENOSYS, unix.ENOSYS},
		{"EMFILE propagates error", unix.EMFILE, unix.EMFILE},
		{"EPERM propagates error", unix.EPERM, unix.EPERM},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			writeRecorderProc(t, root, "100", "wf-recorder\n", "/usr/bin/wf-recorder\x00", 1000, "S (sleeping)", "100")

			opener := func(procRoot string, pid, selfUID int, buffer []byte) (recordingTarget, error) {
				return openPidfdRecorderTarget(procRoot, pid, selfUID, func(int, int) (int, error) {
					return -1, tt.openErr
				}, buffer)
			}
			err := stopRecording(context.Background(), root, 999, 1000, opener, time.Millisecond, 50*time.Millisecond)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("stopRecording() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestRecordingStartBootTickRatesAndOverflowBounds(t *testing.T) {
	for _, ticks := range []int64{100, 250, 1000} {
		startTicks := uint64(123456)
		got, ok := recordingStartBoot(startTicks, ticks)
		if !ok {
			t.Fatalf("recordingStartBoot(%d, %d) rejected", startTicks, ticks)
		}
		seconds := startTicks / uint64(ticks)
		remainder := startTicks % uint64(ticks)
		want := time.Duration(seconds)*time.Second + time.Duration(remainder*1_000_000_000/uint64(ticks))
		if got != want {
			t.Fatalf("ticks %d: startBoot = %v, want %v", ticks, got, want)
		}
	}
	for _, ticks := range []int64{0, -100, int64(maxClockTicksPerSecond) + 1} {
		if _, ok := recordingStartBoot(100, ticks); ok {
			t.Fatalf("recordingStartBoot accepted invalid tick rate %d", ticks)
		}
	}
	if _, ok := recordingStartBoot(^uint64(0), 100); ok {
		t.Fatal("recordingStartBoot accepted overflowing tick count")
	}
}

func TestClockTicksPerSecondReadsAuxvOnceAndValidates(t *testing.T) {
	oldAuxv := auxvReader
	defer func() {
		auxvReader = oldAuxv
		resetClockTicksCache()
	}()
	calls := 0
	auxvReader = func() ([][2]uintptr, error) {
		calls++
		return [][2]uintptr{{uintptr(unix.AT_CLKTCK), 250}}, nil
	}
	resetClockTicksCache()
	if ticks, ok := clockTicksPerSecond(); !ok || ticks != 250 {
		t.Fatalf("clockTicksPerSecond = (%d, %v), want (250, true)", ticks, ok)
	}
	if ticks, ok := clockTicksPerSecond(); !ok || ticks != 250 || calls != 1 {
		t.Fatalf("cached clockTicksPerSecond = (%d, %v) calls=%d", ticks, ok, calls)
	}

	auxvReader = func() ([][2]uintptr, error) { return [][2]uintptr{}, nil }
	resetClockTicksCache()
	if _, ok := clockTicksPerSecond(); ok {
		t.Fatal("missing AT_CLKTCK reported known")
	}
	auxvReader = func() ([][2]uintptr, error) { return nil, errors.New("auxv unavailable") }
	resetClockTicksCache()
	if _, ok := clockTicksPerSecond(); ok {
		t.Fatal("auxv error reported known tick rate")
	}
	for _, value := range []uintptr{0, uintptr(maxClockTicksPerSecond + 1)} {
		auxvReader = func() ([][2]uintptr, error) {
			return [][2]uintptr{{uintptr(unix.AT_CLKTCK), value}}, nil
		}
		resetClockTicksCache()
		if tick, ok := clockTicksPerSecond(); ok {
			t.Fatalf("invalid AT_CLKTCK %d reported (%d, true)", value, tick)
		}
	}
}

func TestRecordingDetailIdentityStartTimeReplacementAndUnknownTicks(t *testing.T) {
	oldAuxv := auxvReader
	defer func() {
		auxvReader = oldAuxv
		resetClockTicksCache()
	}()
	auxvReader = func() ([][2]uintptr, error) {
		return [][2]uintptr{{uintptr(unix.AT_CLKTCK), 100}}, nil
	}
	resetClockTicksCache()

	root := t.TempDir()
	writeRecorderProc(t, root, "100", "wf-recorder\n", "/usr/bin/wf-recorder\x00", 1000, "S (sleeping)", "12345")
	writeRecorderProc(t, root, "200", "gpu-screen-reco\n", "/usr/bin/gpu-screen-recorder\x00", 1000, "S (sleeping)", "99999")
	c := newClient()
	info, active, err := c.recordingDetailForUID(root, 999, 1000)
	if err != nil || !active {
		t.Fatalf("recordingDetailForUID active=%v err=%v", active, err)
	}
	if info.PID != 100 && info.PID != 200 {
		t.Fatalf("detail PID = %d", info.PID)
	}
	if !info.StartKnown || info.StartTicks == 0 || info.StartBoot <= 0 {
		t.Fatalf("detail start info = %+v, want known", info)
	}
	// Same cached PID with a new start time replaces identity (PID reuse by a
	// new recorder instance).
	pidText := strconv.Itoa(info.PID)
	comm := "wf-recorder\n"
	cmdline := "/usr/bin/wf-recorder\x00"
	if info.PID == 200 {
		comm = "gpu-screen-reco\n"
		cmdline = "/usr/bin/gpu-screen-recorder\x00"
	}
	writeRecorderProc(t, root, pidText, comm, cmdline, 1000, "S (sleeping)", "54321")
	info2, active, err := c.recordingDetailForUID(root, 999, 1000)
	if err != nil || !active || info2.PID != info.PID || info2.StartTicks != 54321 || info2.StartBoot == info.StartBoot {
		t.Fatalf("reused identity = %+v active=%v err=%v, old=%+v", info2, active, err, info)
	}
	// Malformed stat preserves active recording with unknown start time.
	if err := os.WriteFile(root+"/"+pidText+"/stat", []byte("broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	info3, active, err := c.recordingDetailForUID(root, 999, 1000)
	if err != nil || !active || info3.PID != info.PID || info3.StartKnown {
		t.Fatalf("malformed stat detail = %+v active=%v err=%v", info3, active, err)
	}
	// Snapshot publishes recording and detail together.
	c.setRecording(true, info2)
	if snap := c.Snapshot(); !snap.Recording || snap.RecordingInfo != info2 {
		t.Fatalf("snapshot = %+v, want recording %+v", snap, info2)
	}

	// Unknown AT_CLKTCK leaves StartKnown false but keeps the active flag.
	auxvReader = func() ([][2]uintptr, error) { return [][2]uintptr{}, nil }
	resetClockTicksCache()
	writeRecorderProc(t, root, pidText, comm, cmdline, 1000, "S (sleeping)", "54321")
	info4, active, err := c.recordingDetailForUID(root, 999, 1000)
	if err != nil || !active || info4.PID != info.PID || info4.StartKnown {
		t.Fatalf("unknown ticks detail = %+v active=%v err=%v", info4, active, err)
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

func writeRecorderProc(t *testing.T, root, pid, comm, cmdline string, uid int, state, startTime string) {
	t.Helper()
	writeProcFiles(t, root, pid, comm, cmdline)
	dir := root + "/" + pid
	status := "Name:\t" + strings.TrimSpace(comm) + "\nState:\t" + state + "\nUid:\t" + strconv.Itoa(uid) + "\t" + strconv.Itoa(uid) + "\t" + strconv.Itoa(uid) + "\t" + strconv.Itoa(uid) + "\n"
	if err := os.WriteFile(dir+"/status", []byte(status), 0o644); err != nil {
		t.Fatal(err)
	}
	// /proc/<pid>/stat has 19 fields between ") " and starttime (field 22).
	stat := pid + " (" + strings.TrimSpace(comm) + ") S 1 1 1 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 " + startTime + " 0 0\n"
	if err := os.WriteFile(dir+"/stat", []byte(stat), 0o644); err != nil {
		t.Fatal(err)
	}
}

func BenchmarkRecordingDetail(b *testing.B) {
	c := newClient()
	for b.Loop() {
		if _, _, err := c.recordingDetail(procRootPath, os.Getpid()); err != nil {
			b.Fatal(err)
		}
	}
}

func TestRecordingDetailIdentityReplacementAndUnknownTicks(t *testing.T) {
	root := t.TempDir()
	writeRecorderProc(t, root, "100", "wf-recorder\n", "/usr/bin/wf-recorder\x00", 1000, "S (sleeping)", "12345")
	writeRecorderProc(t, root, "200", "gpu-screen-reco\n", "/usr/bin/gpu-screen-recorder\x00", 1000, "S (sleeping)", "99999")
	c := newClient()
	info, active, err := c.recordingDetailForUID(root, 999, 1000)
	if err != nil || !active {
		t.Fatalf("recordingDetailForUID active=%v err=%v", active, err)
	}
	if info.PID != 100 && info.PID != 200 {
		t.Fatalf("detail PID = %d", info.PID)
	}
	if info.StartTicks == 0 {
		t.Fatalf("detail start info = %+v, want nonzero raw ticks", info)
	}
	// Same cached PID with a new start time replaces identity (PID reuse by a
	// new recorder instance).
	pidText := strconv.Itoa(info.PID)
	comm := "wf-recorder\n"
	cmdline := "/usr/bin/wf-recorder\x00"
	if info.PID == 200 {
		comm = "gpu-screen-reco\n"
		cmdline = "/usr/bin/gpu-screen-recorder\x00"
	}
	writeRecorderProc(t, root, pidText, comm, cmdline, 1000, "S (sleeping)", "54321")
	info2, active, err := c.recordingDetailForUID(root, 999, 1000)
	if err != nil || !active || info2.PID != info.PID || info2.StartTicks != 54321 {
		t.Fatalf("reused identity = %+v active=%v err=%v, old=%+v", info2, active, err, info)
	}
	// Malformed stat preserves active recording with unknown start ticks.
	if err := os.WriteFile(root+"/"+pidText+"/stat", []byte("broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	info3, active, err := c.recordingDetailForUID(root, 999, 1000)
	if err != nil || !active || info3.PID != info.PID || info3.StartTicks != 0 {
		t.Fatalf("malformed stat detail = %+v active=%v err=%v", info3, active, err)
	}
	// Snapshot publishes recording and raw identity together.
	c.setRecording(true, info2)
	if snap := c.Snapshot(); !snap.Recording || snap.RecordingInfo != info2 {
		t.Fatalf("snapshot = %+v, want recording %+v", snap, info2)
	}
}

func TestStopRecordingTargetOnlySignalsDisplayedInstance(t *testing.T) {
	root := t.TempDir()
	writeRecorderProc(t, root, "100", "wf-recorder\n", "/usr/bin/wf-recorder\x00", 1000, "S (sleeping)", "111")
	writeRecorderProc(t, root, "200", "gpu-screen-reco\n", "/usr/bin/gpu-screen-recorder\x00", 1000, "S (sleeping)", "222")

	var signals []recordedSignal
	opener := fakeOpener(func(pid int, sig unix.Signal) error {
		signals = append(signals, recordedSignal{pid, sig})
		if sig == unix.SIGINT && pid == 100 {
			if err := os.RemoveAll(root + "/100"); err != nil {
				t.Fatal(err)
			}
		}
		return nil
	})
	if err := stopRecordingTarget(context.Background(), root, 999, 1000, 100, 111, opener, time.Millisecond, 50*time.Millisecond); err != nil {
		t.Fatalf("stopRecordingTarget error = %v", err)
	}
	if len(signals) != 1 || signals[0] != (recordedSignal{100, unix.SIGINT}) {
		t.Fatalf("signals = %v, want only SIGINT to displayed pid 100", signals)
	}
	// PID 200 was never signaled.
	for _, sig := range signals {
		if sig.pid == 200 {
			t.Fatal("targeted stop signaled another recorder")
		}
	}

	// Wrong expected start ticks rejects without signaling.
	signals = nil
	if err := stopRecordingTarget(context.Background(), root, 999, 1000, 200, 111, opener, time.Millisecond, 20*time.Millisecond); err != nil {
		t.Fatalf("mismatched identity error = %v", err)
	}
	if len(signals) != 0 {
		t.Fatalf("mismatched identity signaled: %v", signals)
	}

	// Identity change between open and revalidation prevents signaling.
	signals = nil
	mutatingOpener := func(procRoot string, pid, selfUID int, buffer []byte) (recordingTarget, error) {
		target, err := opener(procRoot, pid, selfUID, buffer)
		if err != nil || target == nil {
			return target, err
		}
		writeRecorderProc(t, procRoot, strconv.Itoa(pid), "gpu-screen-reco\n", "/usr/bin/gpu-screen-recorder\x00", 1000, "S (sleeping)", "303")
		return target, nil
	}
	if err := stopRecordingTarget(context.Background(), procRootWithPid(t, "200", "222"), 999, 1000, 200, 222, mutatingOpener, time.Millisecond, 20*time.Millisecond); err != nil {
		t.Fatalf("post-open identity change error = %v", err)
	}
	if len(signals) != 0 {
		t.Fatalf("post-open identity change signaled: %v", signals)
	}

	// Failure to obtain a pidfd propagates instead of falling back to a numeric PID.
	fdErr := stopRecordingTarget(context.Background(), root, 999, 1000, 200, 222, func(string, int, int, []byte) (recordingTarget, error) {
		return nil, unix.ENOSYS
	}, time.Millisecond, 20*time.Millisecond)
	if !errors.Is(fdErr, unix.ENOSYS) {
		t.Fatalf("pidfd open failure = %v, want ENOSYS", fdErr)
	}
	// Missing identity fails closed.
	if err := stopRecordingTarget(context.Background(), root, 999, 1000, 200, 0, opener, time.Millisecond, 20*time.Millisecond); !errors.Is(err, ErrRecordingIdentityUnavailable) {
		t.Fatalf("missing start ticks error = %v, want identity unavailable", err)
	}
}

func procRootWithPid(t *testing.T, pid, startTime string) string {
	t.Helper()
	root := t.TempDir()
	name := "gpu-screen-reco\n"
	cmdline := "/usr/bin/gpu-screen-recorder\x00"
	if pid == "100" {
		name = "wf-recorder\n"
		cmdline = "/usr/bin/wf-recorder\x00"
	}
	writeRecorderProc(t, root, pid, name, cmdline, 1000, "S (sleeping)", startTime)
	return root
}

func TestStopOrRunRecordingTargetRevalidatesOverrideIdentity(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "ran")
	t.Setenv("OBAR_RECORD_CMD", "touch "+marker)
	if err := StopOrRunRecordingTarget(context.Background(), 999999, 12345); err != nil {
		t.Fatalf("StopOrRunRecordingTarget error = %v", err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("override ran without matching recorder identity: %v", err)
	}
}
