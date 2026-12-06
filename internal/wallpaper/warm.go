package wallpaper

import (
	"context"
	"errors"
	"log"
	"time"
)

// The picker's base preview size. The warm pass scales it like the picker does
// so every entry key matches the request on every output.
const (
	WarmWidth  = 204
	WarmHeight = 115
	// WarmGap spaces the children out. With one child at a time plus this gap
	// the pass stays in the background instead of bursting at startup.
	WarmGap = 120 * time.Millisecond
	// warmPausePoll is how often a paused warm checks whether the picker
	// closed. It only runs while the picker is open.
	warmPausePoll = 100 * time.Millisecond
	// maxDiskCacheBytes bounds the on-disk preview cache. After a completed
	// scan, stale entries are pruned and the oldest survivors removed until the
	// cache is under this budget.
	maxDiskCacheBytes = 128 << 20
)

// PreviewSize is one cache size to fill, already scaled for an output.
type PreviewSize struct {
	Width  int
	Height int
}

// WarmOptions describes one startup pass over the resolved wallpaper
// directories. Sizes are the distinct physical sizes the live bars request;
// an empty list falls back to the scale-1 preview. Paused is polled before each
// file and while the picker is open; a nil Paused never pauses.
type WarmOptions struct {
	Dirs   []string
	Sizes  []PreviewSize
	Cache  *Cache
	Tool   *PreviewTool
	Paused func() bool
	Gap    time.Duration
	Logf   func(string, ...any)
}

// WarmStats is the one summary the pass logs when it completes. Warmed and
// Cached count cache entries; a file with two scales can add two entries.
type WarmStats struct {
	Files   int
	Cached  int
	Warmed  int
	Skipped int
	Failed  int
}

// Warm fills the preview cache out of process, one child at a time, skipping
// files that already have an entry for a requested size. It never decodes a
// source or the small JPEG in the bar: the child's bytes go straight to the
// disk cache. The pass runs once and returns, so a warm bar owns no timer
// afterwards. A nil tool is silent; the picker already logged it once.
func Warm(ctx context.Context, options WarmOptions) WarmStats {
	sizes := options.Sizes
	if len(sizes) == 0 {
		sizes = []PreviewSize{{Width: WarmWidth, Height: WarmHeight}}
	}
	gap := options.Gap
	if gap <= 0 {
		gap = WarmGap
	}
	logf := options.Logf
	if logf == nil {
		logf = log.Printf
	}
	var stats WarmStats
	if options.Tool == nil || options.Cache == nil {
		return stats
	}
	if len(options.Dirs) == 0 {
		logf("wallpaper: preview cache warm skipped: no wallpaper directory")
		return stats
	}

	startedAt := time.Now()
	candidates, _, err := listCandidates(options.Dirs)
	if err != nil {
		logf("wallpaper: preview cache warm: %v", err)
		return stats
	}
	stats.Files = len(candidates)
	expectedKeys := make(map[string]struct{})
	for fileIndex, candidate := range candidates {
		if ctx.Err() != nil {
			return stats
		}
		if !waitWhilePaused(ctx, options.Paused) {
			return stats
		}
		if _, ok := inspect(candidate); !ok {
			stats.Skipped++
			continue
		}
		for sizeIndex, size := range sizes {
			if ctx.Err() != nil {
				return stats
			}
			expectedKeys[cacheKey(candidate.path, candidate.modTime, candidate.size, size.Width, size.Height)] = struct{}{}
			warmed, err := options.Cache.Warm(ctx, candidate.path, size.Width, size.Height, options.Tool)
			if err != nil {
				if ctx.Err() != nil {
					return stats
				}
				if errors.Is(err, ErrCacheUnavailable) {
					stats.Skipped++
					break
				}
				stats.Failed++
			} else if warmed {
				stats.Warmed++
			} else {
				stats.Cached++
				continue
			}
			// Any child that ran earns the gap, including a failed one, but
			// the pass should not sleep after its very last entry.
			if fileIndex < len(candidates)-1 || sizeIndex < len(sizes)-1 {
				if !sleepCtx(ctx, gap) {
					return stats
				}
			}
		}
	}
	options.Cache.Prune(expectedKeys, maxDiskCacheBytes)
	logf("wallpaper: preview cache warm: %d files, %d new, %d cached, %d skipped, %d failed in %s",
		stats.Files, stats.Warmed, stats.Cached, stats.Skipped, stats.Failed, time.Since(startedAt).Round(time.Second))
	return stats
}

// waitWhilePaused sleeps in short steps while the picker is open and resumes as
// soon as it closes, so an open card never waits behind the backfill. A
// cancelled context returns false.
func waitWhilePaused(ctx context.Context, paused func() bool) bool {
	for paused != nil && paused() {
		if !sleepCtx(ctx, warmPausePoll) {
			return false
		}
	}
	return ctx.Err() == nil
}

func sleepCtx(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
