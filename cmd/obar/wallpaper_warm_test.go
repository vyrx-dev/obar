package main

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestStartWallpaperWarmStopsDuringTheStartupDelay(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		startWallpaperWarm(ctx, time.Hour, nil, nil, []string{t.TempDir()}, &atomic.Bool{})
		close(done)
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the warm kept waiting after its context was cancelled")
	}
}
