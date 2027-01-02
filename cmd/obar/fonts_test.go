package main

import (
	"errors"
	"fmt"
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

type recordingFaceLoader struct {
	calls []faceKey
	faces map[faceKey]*render.Face
	errs  map[faceKey]error
}

func newRecordingFaceLoader() *recordingFaceLoader {
	return &recordingFaceLoader{
		faces: make(map[faceKey]*render.Face),
		errs:  make(map[faceKey]error),
	}
}

func (r *recordingFaceLoader) load(pattern string, sizePx float64) (*render.Face, error) {
	key := faceKey{pattern: pattern, pixels: int32(sizePx)}
	r.calls = append(r.calls, key)
	if err := r.errs[key]; err != nil {
		return nil, err
	}
	if face := r.faces[key]; face != nil {
		return face, nil
	}
	face := &render.Face{}
	r.faces[key] = face
	return face, nil
}

func (r *recordingFaceLoader) count(key faceKey) int {
	count := 0
	for _, call := range r.calls {
		if call == key {
			count++
		}
	}
	return count
}

func (r *recordingFaceLoader) face(pattern string, pixels int32) *render.Face {
	return r.faces[faceKey{pattern: pattern, pixels: pixels}]
}

func TestFontLoaderBarFacesLoadsOnlyStartupFaces(t *testing.T) {
	loader := newRecordingFaceLoader()
	fonts := newFontLoader(loader.load)

	bar, err := fonts.facesFor(1)
	if err != nil {
		t.Fatalf("facesFor(1): %v", err)
	}
	wantKeys := []faceKey{
		{theme.WorkspaceFontPattern, theme.FontSize},
		{theme.ModuleFontPattern, theme.FontSize},
		{theme.NerdFontPattern, theme.FontSize},
		{theme.NerdFontPattern, theme.ModuleIconSize},
		{theme.NerdFontPattern, theme.TrayChevronSize},
	}
	if len(loader.calls) != len(wantKeys) {
		t.Fatalf("loader calls = %v, want %v", loader.calls, wantKeys)
	}
	for _, key := range wantKeys {
		if loader.count(key) != 1 {
			t.Errorf("loader count for %+v = %d, want 1", key, loader.count(key))
		}
	}
	if bar.Primary != loader.face(theme.WorkspaceFontPattern, theme.FontSize) {
		t.Error("bar Primary did not use the workspace font face")
	}
	if bar.Bold != loader.face(theme.ModuleFontPattern, theme.FontSize) {
		t.Error("bar Bold did not use the module font face")
	}
	if bar.Fallback != loader.face(theme.NerdFontPattern, theme.FontSize) {
		t.Error("bar Fallback did not use the 12 px nerd font face")
	}
	if bar.EventIcon != bar.Fallback {
		t.Error("bar EventIcon must share the fallback face")
	}
	if bar.Icon != loader.face(theme.NerdFontPattern, theme.ModuleIconSize) {
		t.Error("bar Icon did not use the module icon face")
	}
	if bar.Chevron != loader.face(theme.NerdFontPattern, theme.TrayChevronSize) {
		t.Error("bar Chevron did not use the tray chevron face")
	}
	if bar.Title != nil || bar.TitleRegular != nil || bar.Small != nil || bar.Tiny != nil ||
		bar.Large != nil || bar.Action != nil || bar.Placeholder != nil {
		t.Fatalf("bar faces loaded card-only fonts: %+v", bar)
	}

	again, err := fonts.facesFor(1)
	if err != nil {
		t.Fatalf("facesFor(1) second call: %v", err)
	}
	if again != bar {
		t.Error("facesFor did not return the cached bar FaceSet")
	}
	if len(loader.calls) != len(wantKeys) {
		t.Fatalf("second facesFor loaded more faces: %v", loader.calls)
	}
}

func TestFontLoaderNotifyFacesLoadsOnlyTitleAndSharesBarFaces(t *testing.T) {
	loader := newRecordingFaceLoader()
	fonts := newFontLoader(loader.load)

	bar, err := fonts.facesFor(1)
	if err != nil {
		t.Fatalf("facesFor(1): %v", err)
	}
	notify := fonts.notifyFacesFor(1)
	if notify == nil {
		t.Fatal("notifyFacesFor(1) returned nil")
	}
	if notify == bar {
		t.Fatal("notifyFacesFor must not return the bar FaceSet")
	}
	titleKey := faceKey{theme.ModuleFontPattern, 13}
	if len(loader.calls) != 6 {
		t.Fatalf("loader calls after notify = %v, want 6 total", loader.calls)
	}
	if loader.count(titleKey) != 1 {
		t.Fatalf("title loader count = %d, want 1", loader.count(titleKey))
	}
	if notify.Title != loader.face(theme.ModuleFontPattern, 13) {
		t.Error("notify Title did not use the 13 px module font face")
	}
	if notify.Primary != bar.Primary || notify.Bold != bar.Bold ||
		notify.Fallback != bar.Fallback || notify.EventIcon != bar.EventIcon ||
		notify.Icon != bar.Icon || notify.Chevron != bar.Chevron {
		t.Error("notify faces did not reuse the bar face pointers")
	}
	if notify.TitleRegular != nil || notify.Small != nil || notify.Tiny != nil ||
		notify.Large != nil || notify.Action != nil || notify.Placeholder != nil {
		t.Fatalf("notify faces loaded card-only fonts: %+v", notify)
	}
	if bar.Title != nil || bar.TitleRegular != nil || bar.Small != nil || bar.Tiny != nil ||
		bar.Large != nil || bar.Action != nil || bar.Placeholder != nil {
		t.Fatalf("notifyFacesFor mutated the bar FaceSet: %+v", bar)
	}

	if again := fonts.notifyFacesFor(1); again != notify {
		t.Error("notifyFacesFor did not return the cached notification FaceSet")
	}
	if len(loader.calls) != 6 {
		t.Fatalf("second notifyFacesFor loaded more faces: %v", loader.calls)
	}
}

func TestFontLoaderCardFacesLoadsRemainingAndSharesLoadedFaces(t *testing.T) {
	loader := newRecordingFaceLoader()
	fonts := newFontLoader(loader.load)

	bar, err := fonts.facesFor(1)
	if err != nil {
		t.Fatalf("facesFor(1): %v", err)
	}
	notify := fonts.notifyFacesFor(1)
	card := fonts.cardFacesFor(1)
	if card == nil {
		t.Fatal("cardFacesFor(1) returned nil")
	}
	if card == bar || card == notify {
		t.Fatal("cardFacesFor must not return the bar or notification FaceSet")
	}

	wantKeys := []faceKey{
		{theme.WorkspaceFontPattern, theme.FontSize},
		{theme.ModuleFontPattern, theme.FontSize},
		{theme.NerdFontPattern, theme.FontSize},
		{theme.NerdFontPattern, theme.ModuleIconSize},
		{theme.NerdFontPattern, theme.TrayChevronSize},
		{theme.ModuleFontPattern, 13},
		{theme.WorkspaceFontPattern, 13},
		{theme.WorkspaceFontPattern, 11},
		{theme.WorkspaceFontPattern, 10},
		{theme.NerdFontPattern, 16},
		{theme.NerdFontPattern, 14},
		{theme.NerdFontPattern, 24},
	}
	if len(loader.calls) != len(wantKeys) {
		t.Fatalf("loader calls = %v, want %v", loader.calls, wantKeys)
	}
	for _, key := range wantKeys {
		if loader.count(key) != 1 {
			t.Errorf("loader count for %+v = %d, want 1", key, loader.count(key))
		}
	}

	if card.Primary != bar.Primary || card.Bold != bar.Bold ||
		card.Fallback != bar.Fallback || card.EventIcon != bar.EventIcon ||
		card.Icon != bar.Icon || card.Chevron != bar.Chevron {
		t.Error("card faces did not reuse the bar face pointers")
	}
	if card.Title != notify.Title {
		t.Error("card Title did not reuse the notification title face")
	}
	if card.TitleRegular != loader.face(theme.WorkspaceFontPattern, 13) {
		t.Error("card TitleRegular did not use the 13 px workspace face")
	}
	if card.Small != loader.face(theme.WorkspaceFontPattern, 11) {
		t.Error("card Small did not use the 11 px workspace face")
	}
	if card.Tiny != loader.face(theme.WorkspaceFontPattern, 10) {
		t.Error("card Tiny did not use the 10 px workspace face")
	}
	if card.Large != loader.face(theme.NerdFontPattern, 16) {
		t.Error("card Large did not use the 16 px nerd font face")
	}
	if card.Action != loader.face(theme.NerdFontPattern, 14) {
		t.Error("card Action did not use the 14 px nerd font face")
	}
	if card.Placeholder != loader.face(theme.NerdFontPattern, 24) {
		t.Error("card Placeholder did not use the 24 px nerd font face")
	}

	if bar.Title != nil || bar.TitleRegular != nil || bar.Small != nil || bar.Tiny != nil ||
		bar.Large != nil || bar.Action != nil || bar.Placeholder != nil {
		t.Fatalf("cardFacesFor mutated the bar FaceSet: %+v", bar)
	}
	if notify.TitleRegular != nil || notify.Small != nil || notify.Tiny != nil ||
		notify.Large != nil || notify.Action != nil || notify.Placeholder != nil {
		t.Fatalf("cardFacesFor mutated the notification FaceSet: %+v", notify)
	}

	if again := fonts.cardFacesFor(1); again != card {
		t.Error("cardFacesFor did not return the cached card FaceSet")
	}
	if len(loader.calls) != len(wantKeys) {
		t.Fatalf("second cardFacesFor loaded more faces: %v", loader.calls)
	}
}

func TestFontLoaderCardAndNotifyShareTitleEitherOrder(t *testing.T) {
	loader := newRecordingFaceLoader()
	fonts := newFontLoader(loader.load)

	if _, err := fonts.facesFor(1); err != nil {
		t.Fatalf("facesFor(1): %v", err)
	}
	card := fonts.cardFacesFor(1)
	titleKey := faceKey{theme.ModuleFontPattern, 13}
	if loader.count(titleKey) != 1 {
		t.Fatalf("title loader count after card = %d, want 1", loader.count(titleKey))
	}
	callsAfterCard := len(loader.calls)
	notify := fonts.notifyFacesFor(1)
	if notify.Title != card.Title {
		t.Error("notify Title did not reuse the card title face")
	}
	if len(loader.calls) != callsAfterCard {
		t.Fatalf("notify loaded another face after card: %v", loader.calls)
	}
}

func TestFontLoaderFailedOptionalLoadIsNegativelyCachedAndLoggedOnce(t *testing.T) {
	loader := newRecordingFaceLoader()
	titleKey := faceKey{theme.ModuleFontPattern, 13}
	loader.errs[titleKey] = errors.New("fc-match failed")
	fonts := newFontLoader(loader.load)
	var logs []string
	fonts.logf = func(format string, args ...any) {
		logs = append(logs, fmt.Sprintf(format, args...))
	}

	notify := fonts.notifyFacesFor(1)
	if notify == nil {
		t.Fatal("notifyFacesFor(1) returned nil")
	}
	if notify.Title != notify.Bold {
		t.Fatalf("failed title face should fall back to Bold (%p), got %p", notify.Bold, notify.Title)
	}
	if loader.count(titleKey) != 1 {
		t.Fatalf("failed title loader count = %d, want 1", loader.count(titleKey))
	}
	if len(logs) != 1 {
		t.Fatalf("failed title log count = %d, want 1: %v", len(logs), logs)
	}

	if again := fonts.notifyFacesFor(1); again != notify {
		t.Error("notifyFacesFor did not return the cached notification FaceSet")
	}
	card := fonts.cardFacesFor(1)
	if card == nil {
		t.Fatal("cardFacesFor(1) returned nil")
	}
	if card.Title != nil {
		t.Fatal("failed title face should stay nil on the card FaceSet")
	}
	if loader.count(titleKey) != 1 {
		t.Fatalf("failed title was reloaded: count = %d, want 1", loader.count(titleKey))
	}
	if len(logs) != 1 {
		t.Fatalf("failed title was logged again: %v", logs)
	}
}

func TestFontLoaderFailedRequiredLoadIsCached(t *testing.T) {
	loader := newRecordingFaceLoader()
	primaryKey := faceKey{theme.WorkspaceFontPattern, theme.FontSize}
	loader.errs[primaryKey] = errors.New("missing workspace font")
	fonts := newFontLoader(loader.load)

	if _, err := fonts.facesFor(1); err == nil {
		t.Fatal("facesFor(1) succeeded with a missing required face")
	}
	if _, err := fonts.facesFor(1); err == nil {
		t.Fatal("second facesFor(1) succeeded with a missing required face")
	}
	if loader.count(primaryKey) != 1 {
		t.Fatalf("failed required loader count = %d, want 1", loader.count(primaryKey))
	}
	if len(loader.calls) != 1 {
		t.Fatalf("loader calls = %v, want only the failed required load", loader.calls)
	}
}

func TestFontLoaderScalesFacesByOutputScale(t *testing.T) {
	loader := newRecordingFaceLoader()
	fonts := newFontLoader(loader.load)

	if _, err := fonts.facesFor(2); err != nil {
		t.Fatalf("facesFor(2): %v", err)
	}
	wantKeys := []faceKey{
		{theme.WorkspaceFontPattern, theme.FontSize * 2},
		{theme.ModuleFontPattern, theme.FontSize * 2},
		{theme.NerdFontPattern, theme.FontSize * 2},
		{theme.NerdFontPattern, theme.ModuleIconSize * 2},
		{theme.NerdFontPattern, theme.TrayChevronSize * 2},
	}
	if len(loader.calls) != len(wantKeys) {
		t.Fatalf("loader calls = %v, want %v", loader.calls, wantKeys)
	}
	for _, key := range wantKeys {
		if loader.count(key) != 1 {
			t.Errorf("loader count for %+v = %d, want 1", key, loader.count(key))
		}
	}
}

func TestFontLoaderNormalizesNonPositiveScale(t *testing.T) {
	loader := newRecordingFaceLoader()
	fonts := newFontLoader(loader.load)

	barZero, err := fonts.facesFor(0)
	if err != nil {
		t.Fatalf("facesFor(0): %v", err)
	}
	barNeg, err := fonts.facesFor(-3)
	if err != nil {
		t.Fatalf("facesFor(-3): %v", err)
	}
	barOne, err := fonts.facesFor(1)
	if err != nil {
		t.Fatalf("facesFor(1): %v", err)
	}
	if barZero != barOne || barNeg != barOne {
		t.Fatal("nonpositive scales did not share scale 1 FaceSet")
	}
	if fonts.notifyFacesFor(0) != fonts.notifyFacesFor(1) {
		t.Fatal("notifyFacesFor(0) did not share scale 1 FaceSet")
	}
	if fonts.cardFacesFor(-1) != fonts.cardFacesFor(1) {
		t.Fatal("cardFacesFor(-1) did not share scale 1 FaceSet")
	}
}

func TestFontLoaderNotifyTitleFallsBackToPrimaryWhenBoldMissing(t *testing.T) {
	loader := newRecordingFaceLoader()
	loader.errs[faceKey{theme.ModuleFontPattern, theme.FontSize}] = errors.New("no semibold")
	loader.errs[faceKey{theme.ModuleFontPattern, 13}] = errors.New("no 13px semibold")
	fonts := newFontLoader(loader.load)
	fonts.logf = func(string, ...any) {}

	notify := fonts.notifyFacesFor(1)
	if notify == nil {
		t.Fatal("notifyFacesFor(1) returned nil")
	}
	if notify.Title != notify.Primary {
		t.Fatalf("notify Title = %p, want Primary %p when Bold is missing", notify.Title, notify.Primary)
	}
}

func TestFontLoaderSourceCachingSkipsResolveOnInteractivePaths(t *testing.T) {
	resolveCalls := 0
	openCalls := 0
	allowResolve := true

	fonts := newSourceFontLoader(
		func(pattern string, sizePx float64) (render.FaceSource, error) {
			if !allowResolve {
				t.Fatalf("unexpected interactive resolve(%q, %.0f) after startup", pattern, sizePx)
			}
			resolveCalls++
			return render.FaceSource{}, nil
		},
		func(_ render.FaceSource, _ float64) (*render.Face, error) {
			openCalls++
			return &render.Face{}, nil
		},
	)

	if _, err := fonts.facesFor(1); err != nil {
		t.Fatalf("facesFor(1): %v", err)
	}
	if resolveCalls != 3 {
		t.Fatalf("startup resolve calls = %d, want 3 (one per pattern)", resolveCalls)
	}
	if openCalls != 5 {
		t.Fatalf("startup open calls = %d, want 5", openCalls)
	}

	// Simulate fc-match becoming slow/unavailable after startup: interactive
	// notify/card/HiDPI font opens must never re-invoke resolve.
	allowResolve = false
	if notify := fonts.notifyFacesFor(1); notify == nil || notify.Title == nil {
		t.Fatalf("notifyFacesFor(1) = %+v", notify)
	}
	if card := fonts.cardFacesFor(1); card == nil || card.Large == nil || card.Placeholder == nil {
		t.Fatalf("cardFacesFor(1) = %+v", card)
	}
	if bar2, err := fonts.facesFor(2); err != nil || bar2.Primary == nil {
		t.Fatalf("facesFor(2) = %+v, %v", bar2, err)
	}
	if resolveCalls != 3 {
		t.Fatalf("interactive resolve calls = %d, want 3", resolveCalls)
	}
}
