package main

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/wallpaper"
)

func TestStartWallpaperWarmWithoutToolIsSilent(t *testing.T) {
	done := make(chan struct{})
	go func() {
		startWallpaperWarm(context.Background(), nil, nil, []string{t.TempDir()}, &atomic.Bool{}, []int32{1})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the warm waited for a preview tool that is missing")
	}
}

func TestWallpaperPreviewSizesFollowBarScales(t *testing.T) {
	got := wallpaperPreviewSizes([]int32{1, 2, 2, 0})
	want := []wallpaper.PreviewSize{
		{Width: 204, Height: 115},
		{Width: 408, Height: 230},
	}
	if len(got) != len(want) {
		t.Fatalf("sizes = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("sizes = %+v, want %+v", got, want)
		}
	}
}
