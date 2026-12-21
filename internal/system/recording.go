package system

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

// RecordingInfo carries the raw /proc identity of one detected recorder.
type RecordingInfo struct {
	PID        int
	StartTicks uint64
}

// ErrRecordingIdentityUnavailable reports that a targeted stop was requested
// without a usable, validated recorder identity.
var ErrRecordingIdentityUnavailable = errors.New("recording identity unavailable")

// inspectRecorder reads one matched recorder's /proc/<pid>/stat start time.
func (c *Client) inspectRecorder(root, pidText string) RecordingInfo {
	info := RecordingInfo{}
	if c.procBuffer == nil {
		c.procBuffer = make([]byte, 4096)
	}
	pid, err := strconv.Atoi(pidText)
	if err != nil || pid <= 0 {
		return info
	}
	info.PID = pid
	line := readProcFile(root+"/"+pidText+"/stat", c.procBuffer)
	if len(line) == 0 {
		return info
	}
	proc, ok := parseProcStatLine(string(line))
	if !ok {
		return info
	}
	info.StartTicks = proc.startTime
	return info
}

func recorderIdentityMatches(root string, pid, selfUID int, startTicks uint64, buffer []byte) bool {
	if pid <= 0 || startTicks == 0 {
		return false
	}
	pidText := strconv.Itoa(pid)
	if !procIsRecorder(root, pidText, buffer) || !procOwnedAndAlive(root, pidText, selfUID, buffer) {
		return false
	}
	line := readProcFile(root+"/"+pidText+"/stat", buffer)
	if len(line) == 0 {
		return false
	}
	proc, ok := parseProcStatLine(string(line))
	return ok && proc.startTime == startTicks
}

// RecordingIdentityMatches revalidates that pid still refers to the supported
// screen recorder instance started at startTicks.
func RecordingIdentityMatches(pid int, startTicks uint64) bool {
	if pid <= 0 || pid == os.Getpid() || startTicks == 0 {
		return false
	}
	return recorderIdentityMatches(procRootPath, pid, os.Getuid(), startTicks, make([]byte, 4096))
}

// StopRecordingTarget stops only the specific recorder process instance
// identified by pid and startTicks. Identity is revalidated before and after
// opening a pidfd, and no unverified numeric PID signal is ever sent.
func StopRecordingTarget(ctx context.Context, pid int, startTicks uint64) error {
	return stopRecordingTarget(ctx, procRootPath, os.Getpid(), os.Getuid(), pid, startTicks,
		openLiveRecorderTarget, 100*time.Millisecond, 5*time.Second)
}

func stopRecordingTarget(
	ctx context.Context,
	procRoot string,
	selfPID, selfUID, pid int,
	startTicks uint64,
	openTarget targetOpener,
	pollInterval, gracePeriod time.Duration,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if pid <= 0 || startTicks == 0 {
		return ErrRecordingIdentityUnavailable
	}
	if pid == selfPID {
		return nil
	}
	if pollInterval <= 0 {
		pollInterval = 100 * time.Millisecond
	}
	if gracePeriod < 0 {
		gracePeriod = 0
	}
	buffer := make([]byte, 4096)
	if !recorderIdentityMatches(procRoot, pid, selfUID, startTicks, buffer) {
		return nil
	}
	target, err := openTarget(procRoot, pid, selfUID, buffer)
	if err != nil {
		return err
	}
	if target == nil {
		return nil
	}
	defer target.Close()
	// The pidfd pins the exact struct pid; rechecking the recorded start time
	// after open guarantees it belongs to the displayed instance.
	if !recorderIdentityMatches(procRoot, pid, selfUID, startTicks, buffer) {
		return nil
	}
	return stopRecordingTargets(ctx, []recordingTarget{target}, pollInterval, gracePeriod)
}

// StopOrRunRecordingTarget honors OBAR_RECORD_CMD while revalidating the
// displayed recorder identity immediately before invoking the override, and
// otherwise stops only the displayed recorder instance natively.
func StopOrRunRecordingTarget(ctx context.Context, pid int, startTicks uint64) error {
	if command := strings.TrimSpace(os.Getenv("OBAR_RECORD_CMD")); command != "" {
		if !RecordingIdentityMatches(pid, startTicks) {
			return nil
		}
		runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return RunRecordCommand(runCtx, command)
	}
	runCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return StopRecordingTarget(runCtx, pid, startTicks)
}
