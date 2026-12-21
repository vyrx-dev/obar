package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/wallpaper"
)

func TestStartWallpaperWarmWithoutToolIsSilent(t *testing.T) {
	done := make(chan struct{})
	go func() {
		startWallpaperWarm(context.Background(), nil, nil, []string{t.TempDir()}, wallpaper.NewPauseGate())
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the warm waited for a preview tool that is missing")
	}
}

func TestStartWallpaperWarmUsesCanonicalDimensionsOnce(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "one.png")
	writeTestWallpaper(t, dir, "one.png")

	shimDir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "calls.log")
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$*\" >> \"$PREVIEW_LOG\"\n" +
		"exit 1\n"
	if err := os.WriteFile(filepath.Join(shimDir, "magick"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shimDir+":"+os.Getenv("PATH"))
	t.Setenv("PREVIEW_LOG", logPath)
	tool := wallpaper.NewPreviewTool()
	if tool == nil {
		t.Fatal("fake magick not found")
	}
	startWallpaperWarm(context.Background(), wallpaper.NewCacheAt(t.TempDir()), tool, []string{dir}, wallpaper.NewPauseGate())
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	args := string(data)
	if !strings.Contains(args, "-extent 204x115") || !strings.Contains(args, "-thumbnail 204x115^") {
		t.Fatalf("warm child args = %q, want canonical 204x115 thumbnail/extent", args)
	}
	if strings.Contains(args, "-extent 408x230") || strings.Contains(args, "-thumbnail 408x230^") {
		t.Fatalf("warm child args = %q, unexpectedly used a scale-dependent output size", args)
	}
	_ = source
}
