package island

import (
	"image"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// WallpaperItem is one scanned wallpaper entry kept independently from the
// comparable media snapshot. Path is the complete filesystem path; Name is the
// sanitised display label.
type WallpaperItem struct {
	Path    string
	Name    string
	Size    int64
	ModTime int64
}

// WallpaperPreview is one immutable prepared wallpaper pair: a tightly packed
// centre view (192x108 physical) and side view (128x72 physical) drawn without
// decoding, scaling or allocating during paint.
type WallpaperPreview struct {
	Large *image.NRGBA
	Small *image.NRGBA
}

// WallpaperKey identifies one prepared wallpaper preview. Scale is part of the
// key because the views are physical-pixel sized.
type WallpaperKey struct {
	Path    string
	Size    int64
	ModTime int64
	Scale   int32
}

// wallpaperKey is the internal spelling used by state maps and tests.
type wallpaperKey = WallpaperKey

const (
	wallpaperVisibleSlots   = 5
	wallpaperWindowSize     = 7
	wallpaperDemandCapacity = wallpaperWindowSize + 2
	wallpaperMaxSlot        = 4
	wallpaperSearchLimit    = 64
	wallpaperSlotRange      = 4
)

var (
	wallpaperRequestOffsets    = [wallpaperWindowSize]int{0, -1, 1, -2, 2, -3, 3}
	wallpaperTransitionOffsets = [wallpaperDemandCapacity - wallpaperWindowSize]int{-4, 4}
	wallpaperSnapshotSlots     = [wallpaperSlotRange*2 + 1]int{-4, -3, -2, -1, 0, 1, 2, 3, 4}
	wallpaperShortSlotOrder    = [wallpaperSlotRange*2 + 1]int{0, 1, -1, 2, -2, 3, -3, 4, -4}
)

const (
	wallpaperPlaceholderText = "Search wallpapers…"
	wallpaperLoadingText     = "Loading wallpapers…"
	wallpaperEmptyText       = "No wallpapers found"
	wallpaperNoMatchesText   = "No matching wallpapers"
	wallpaperCheckGlyph      = '\uf00c'
	wallpaperImageGlyph      = '\uf03e'
	wallpaperClearGlyph      = '\uf00d'
	wallpaperSearchGlyph     = '\uf002'
)

// WallpaperDemand is the immutable request snapshot the main loop reads after
// each WallpaperViewChanges wake. Keys is fixed-size and ordered by priority
// (centre, immediate neighbours, then outer neighbours).
type WallpaperDemand struct {
	Session  uint64
	Revision uint64
	Open     bool
	Visible  bool
	Scale    int32
	Count    int
	Keys     [wallpaperDemandCapacity]WallpaperKey
	// Present reports whether the island already holds each requested key's
	// decoded preview or recorded failure. Missing prepared keys are
	// republished by the coordinator under the current revision.
	Present [wallpaperDemandCapacity]bool
}

// wallpaperCaption holds pre-fitted captions for one item at the current
// physical scale and layout width.
type wallpaperCaption struct {
	Focal string
	Side  string
}

// wallpaperSlotView is one immutable slot snapshot. Large and Small are
// immutable prepared preview pointers; no complete result list is retained in
// HitRects or paintedGeom.
type wallpaperSlotView struct {
	Slot      int
	Present   bool
	Path      string
	Name      string
	Key       WallpaperKey
	Large     *image.NRGBA
	Small     *image.NRGBA
	Loaded    bool
	Failed    bool
	Active    bool
	Hover     bool
	FocalText string
	SideText  string
}

// wallpaperFrame is the fixed-size immutable presentation snapshot painted by
// Draw. It contains the visible slots and transition neighbours only.
type wallpaperFrame struct {
	Visible   bool
	Session   uint64
	Revision  uint64
	Keyboard  bool
	Searching bool
	Loading   bool
	Scanning  bool
	HasItems  bool
	HasMatch  bool
	Query     string
	ErrorText string
	HoverSlot int
	HasHover  bool
	Offset    float64
	Animating bool
	Slots     [wallpaperSlotRange*2 + 1]wallpaperSlotView
}

// wallpaperAnimation tracks one scroll snap in slot units. The offset starts
// at a bounded from value and eases to zero with EaseOutCubic.
type wallpaperAnimation struct {
	active  bool
	from    float64
	started time.Time
}

func (a wallpaperAnimation) offsetAt(now time.Time) float64 {
	if !a.active {
		return 0
	}
	if a.started.IsZero() || now.Before(a.started) {
		return boundWallpaperOffset(a.from)
	}
	elapsed := now.Sub(a.started)
	duration := theme.IslandWallpaperSnapDuration
	if duration <= 0 || elapsed >= duration {
		return 0
	}
	progress := float64(elapsed) / float64(duration)
	return boundWallpaperOffset(a.from * (1 - render.EaseOutCubic(progress)))
}

func boundWallpaperOffset(value float64) float64 {
	if value > 2 {
		return 2
	}
	if value < -2 {
		return -2
	}
	if math.Abs(value) < 1e-6 {
		return 0
	}
	return value
}

// wallpaperState owns selection, filter, search, prepared view cache and snap
// animation. It is never part of the comparable media snapshot or priority
// state.
type wallpaperState struct {
	session  uint64
	revision uint64

	items   []WallpaperItem
	folded  []string
	matches []int
	index   int

	query     string
	searching bool
	scanning  bool
	errorText string

	activePath string
	hoverSlot  int
	hasHover   bool

	previews map[wallpaperKey]*WallpaperPreview
	failed   map[wallpaperKey]struct{}

	animation wallpaperAnimation

	applying bool
	applyID  uint64

	// Caption cache is rebuilt only when the visible window, width or scale
	// changes; EllipsizeMiddle allocates its rune/width slices.
	captionRevision uint64
	captionScale    int32
	captionFocalW   int32
	captionSideW    int32
	captions        map[string]wallpaperCaption
}

func newWallpaperState(session uint64) *wallpaperState {
	return &wallpaperState{
		session:  session,
		revision: 1,
		previews: make(map[wallpaperKey]*WallpaperPreview),
		failed:   make(map[wallpaperKey]struct{}),
		captions: make(map[string]wallpaperCaption),
	}
}

func wallPaperKeyFor(item WallpaperItem, scale int32) WallpaperKey {
	if scale < 1 {
		scale = 1
	}
	return WallpaperKey{
		Path:    item.Path,
		Size:    item.Size,
		ModTime: item.ModTime,
		Scale:   scale,
	}
}

func sanitizeWallpaperName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	var builder strings.Builder
	builder.Grow(len(name))
	lastSpace := false
	for _, r := range name {
		if r == utf8.RuneError {
			continue
		}
		if unicode.IsControl(r) || !unicode.IsPrint(r) {
			if !lastSpace {
				builder.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		builder.WriteRune(r)
		lastSpace = r == ' '
	}
	return strings.TrimSpace(builder.String())
}

func wallpaperQueryRuneCount(query string) int {
	return utf8.RuneCountInString(query)
}

// appendWallpaperQueryRune appends one printable Unicode rune while enforcing
// the 64-rune search bound. Control runes are rejected.
func appendWallpaperQueryRune(query string, r rune) (string, bool) {
	if r == utf8.RuneError || !unicode.IsPrint(r) || unicode.IsControl(r) {
		return query, false
	}
	if wallpaperQueryRuneCount(query) >= wallpaperSearchLimit {
		return query, false
	}
	return query + string(r), true
}

// backspaceWallpaperQuery removes one UTF-8 rune from the end of query.
func backspaceWallpaperQuery(query string) (string, bool) {
	if query == "" {
		return query, false
	}
	_, size := utf8.DecodeLastRuneInString(query)
	if size <= 0 {
		return "", true
	}
	return query[:len(query)-size], true
}

// setItems replaces the scanned file list, preferring the active path when it
// is in the filtered list, then the previously selected path on a rescan, and
// otherwise selecting the first match.
func (s *wallpaperState) setItems(files []WallpaperItem, activePath string) {
	previous := s.selectedPath()
	s.items = append(s.items[:0], files...)
	if cap(s.folded) < len(files) {
		s.folded = make([]string, 0, len(files))
	} else {
		s.folded = s.folded[:0]
	}
	for i := range s.items {
		s.items[i].Name = sanitizeWallpaperName(s.items[i].Name)
		s.folded = append(s.folded, strings.ToLower(s.items[i].Name))
	}
	s.activePath = activePath
	s.rebuildMatches()
	s.index = 0
	if activePath != "" {
		if found := s.matchIndexForPath(activePath); found >= 0 {
			s.index = found
		} else if previous != "" {
			if found := s.matchIndexForPath(previous); found >= 0 {
				s.index = found
			}
		}
	} else if previous != "" {
		if found := s.matchIndexForPath(previous); found >= 0 {
			s.index = found
		}
	}
	s.revision++
	s.animation = wallpaperAnimation{}
	s.prunePreviews()
	s.captions = make(map[string]wallpaperCaption)
	s.captionRevision = 0
}

func (s *wallpaperState) matchIndexForPath(path string) int {
	if path == "" {
		return -1
	}
	for i, match := range s.matches {
		if s.items[match].Path == path {
			return i
		}
	}
	return -1
}

func (s *wallpaperState) rebuildMatches() {
	query := strings.ToLower(s.query)
	matches := s.matches[:0]
	if cap(s.matches) < len(s.items) {
		matches = make([]int, 0, len(s.items))
	}
	for i := range s.items {
		if query == "" || strings.Contains(s.folded[i], query) {
			matches = append(matches, i)
		}
	}
	s.matches = matches
	if len(matches) == 0 {
		s.index = 0
		return
	}
	if s.index >= len(matches) {
		s.index = len(matches) - 1
	}
	if s.index < 0 {
		s.index = 0
	}
}

// setQuery applies a new substring filter while preserving the focused path
// when it remains matched and otherwise selecting the first match.
func (s *wallpaperState) setQuery(query string) bool {
	if s.query == query {
		return false
	}
	current := ""
	if path := s.selectedPath(); path != "" {
		current = path
	}
	s.query = query
	s.errorText = ""
	s.rebuildMatches()
	s.index = 0
	if current != "" {
		if found := s.matchIndexForPath(current); found >= 0 {
			s.index = found
		}
	}
	s.revision++
	s.animation = wallpaperAnimation{}
	s.hasHover = false
	s.hoverSlot = 0
	s.prunePreviews()
	s.captions = make(map[string]wallpaperCaption)
	s.captionRevision = 0
	return true
}

// WallpaperSelection returns the current open session, revision, selected
// path and whether the wallpaper panel still owns the island. It lets the main
// loop revalidate interactive apply requests before dispatch.
func (i *Island) WallpaperSelection() (session, revision uint64, path string, open bool) {
	session, revision, item, open := i.WallpaperSelectionItem()
	return session, revision, item.Path, open
}

// WallpaperSelectionItem returns the current open session, revision and
// selected item metadata so the main loop can revalidate apply requests and
// the worker can verify the source file still matches the scanned entry.
func (i *Island) WallpaperSelectionItem() (session, revision uint64, item WallpaperItem, open bool) {
	if i == nil {
		return 0, 0, WallpaperItem{}, false
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.closed || i.state == nil || i.wallpaper == nil || i.state.Panel() != PanelWallpaper {
		return i.wallpaperSession, 0, WallpaperItem{}, false
	}
	state := i.wallpaper
	path := state.selectedPath()
	if path == "" {
		return state.session, state.revision, WallpaperItem{}, false
	}
	for _, match := range state.matches {
		if state.items[match].Path == path {
			return state.session, state.revision, state.items[match], true
		}
	}
	return state.session, state.revision, WallpaperItem{Path: path}, true
}

func (s *wallpaperState) selectedPath() string {
	if s == nil || len(s.matches) == 0 || s.index < 0 || s.index >= len(s.matches) {
		return ""
	}
	item := s.items[s.matches[s.index]]
	return item.Path
}

// slotMatch maps a relative slot around the selected match to a match index.
// Longer lists wrap circularly through every slot so both neighbours populate
// and wrapping is continuous. Short lists (1-4) assign every distinct match to
// a single nearest slot, preferring the right-hand slot on a tie.
func (s *wallpaperState) slotMatch(slot int) (int, bool) {
	if s == nil || len(s.matches) == 0 {
		return -1, false
	}
	count := len(s.matches)
	if count >= wallpaperVisibleSlots {
		return wrapWallpaperIndex(s.index, slot, count), true
	}
	var seen [wallpaperVisibleSlots - 1]int
	seenCount := 0
	for _, candidate := range wallpaperShortSlotOrder {
		matchIndex := wrapWallpaperIndex(s.index, candidate, count)
		duplicate := false
		for i := 0; i < seenCount; i++ {
			if seen[i] == matchIndex {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		if candidate == slot {
			return matchIndex, true
		}
		seen[seenCount] = matchIndex
		seenCount++
		if seenCount == count {
			break
		}
	}
	return -1, false
}

func (s *wallpaperState) slotItem(slot int) (WallpaperItem, int, bool) {
	matchIndex, ok := s.slotMatch(slot)
	if !ok {
		return WallpaperItem{}, -1, false
	}
	return s.items[s.matches[matchIndex]], matchIndex, true
}

func (s *wallpaperState) slotMatchForPath(path string) int {
	if path == "" || len(s.matches) == 0 {
		return -1
	}
	for i, match := range s.matches {
		if s.items[match].Path == path {
			return i
		}
	}
	return -1
}

func (s *wallpaperState) transitionSlotNeeded(slot int) bool {
	if s == nil || !s.animation.active {
		return false
	}
	switch slot {
	case -4:
		return s.animation.from > 1.0
	case 4:
		return s.animation.from < -1.0
	default:
		return false
	}
}

func (s *wallpaperState) demandKeys(scale int32) ([wallpaperDemandCapacity]WallpaperKey, int) {
	var keys [wallpaperDemandCapacity]WallpaperKey
	count := 0
	add := func(slot int) {
		item, _, ok := s.slotItem(slot)
		if !ok {
			return
		}
		key := wallPaperKeyFor(item, scale)
		for i := 0; i < count; i++ {
			if keys[i] == key {
				return
			}
		}
		if count < len(keys) {
			keys[count] = key
			count++
		}
	}
	for _, slot := range wallpaperRequestOffsets {
		add(slot)
	}
	if s.animation.active {
		for _, slot := range wallpaperTransitionOffsets {
			if s.transitionSlotNeeded(slot) {
				add(slot)
			}
		}
	}
	return keys, count
}

func (s *wallpaperState) prunePreviews() {
	if s == nil {
		return
	}
	type itemID struct {
		path          string
		size, modTime int64
	}
	allowed := make(map[itemID]struct{}, wallpaperDemandCapacity)
	addAllowed := func(slot int) {
		item, _, ok := s.slotItem(slot)
		if !ok {
			return
		}
		allowed[itemID{path: item.Path, size: item.Size, modTime: item.ModTime}] = struct{}{}
	}
	for slot := -3; slot <= 3; slot++ {
		addAllowed(slot)
	}
	for _, slot := range wallpaperTransitionOffsets {
		if s.transitionSlotNeeded(slot) {
			addAllowed(slot)
		}
	}
	for key := range s.previews {
		if _, ok := allowed[itemID{path: key.Path, size: key.Size, modTime: key.ModTime}]; !ok {
			delete(s.previews, key)
		}
	}
	// Failure keys stay for the session so scrolling away and back never
	// retries the same broken preview.
}

func wrapWallpaperIndex(index, delta, count int) int {
	if count <= 0 {
		return 0
	}
	index = (index + delta) % count
	if index < 0 {
		index += count
	}
	return index
}

func (s *wallpaperState) startAnimation(from float64, now time.Time) {
	from = boundWallpaperOffset(from)
	if math.Abs(from) < 1e-6 || theme.IslandWallpaperSnapDuration <= 0 {
		s.animation = wallpaperAnimation{}
		return
	}
	s.animation = wallpaperAnimation{active: true, from: from, started: now}
}

func (s *wallpaperState) stepAnimation(now time.Time) (wasActive, active bool) {
	wasActive = s.animation.active
	if !wasActive {
		return false, false
	}
	if s.animation.started.IsZero() || now.Before(s.animation.started) {
		return true, true
	}
	if now.Sub(s.animation.started) >= theme.IslandWallpaperSnapDuration {
		s.animation = wallpaperAnimation{}
		s.prunePreviews()
		return true, false
	}
	return true, true
}

func (s *wallpaperState) stopAnimation() {
	if s.animation.active {
		s.animation = wallpaperAnimation{}
		s.prunePreviews()
	}
}

// selectIndex selects newIndex, starting an eased snap when animate is true
// and logicalStep is within the two-slot bounded transition. The live offset
// is captured for retargeting so repeated steps never jump.
func (s *wallpaperState) selectIndex(newIndex int, logicalStep float64, now time.Time, animate bool) bool {
	if s == nil || len(s.matches) == 0 {
		return false
	}
	if newIndex < 0 {
		newIndex = 0
	} else if newIndex >= len(s.matches) {
		newIndex = len(s.matches) - 1
	}
	if newIndex == s.index {
		return false
	}
	live := s.animation.offsetAt(now)
	s.index = newIndex
	s.revision++
	s.hasHover = false
	s.hoverSlot = 0
	s.captions = make(map[string]wallpaperCaption)
	s.captionRevision = 0
	if animate && math.Abs(logicalStep) <= 2 && math.Abs(logicalStep) > 0 {
		from := boundWallpaperOffset(live + logicalStep)
		s.startAnimation(from, now)
	} else {
		s.animation = wallpaperAnimation{}
	}
	s.prunePreviews()
	return true
}

// moveBy advances the selection by delta with wrap-around. animate controls
// whether the movement eases; larger discontinuous jumps snap.
func (s *wallpaperState) moveBy(delta int, now time.Time, animate bool) bool {
	if s == nil || len(s.matches) == 0 || delta == 0 {
		return false
	}
	if len(s.matches) == 1 {
		return false
	}
	newIndex := wrapWallpaperIndex(s.index, delta, len(s.matches))
	if newIndex == s.index {
		return false
	}
	if delta > 2 || delta < -2 {
		return s.selectIndex(newIndex, 0, now, false)
	}
	return s.selectIndex(newIndex, float64(delta), now, animate)
}

func (s *wallpaperState) jumpTo(index int, now time.Time) bool {
	if s == nil || len(s.matches) == 0 {
		return false
	}
	if index < 0 {
		index = 0
	} else if index >= len(s.matches) {
		index = len(s.matches) - 1
	}
	return s.selectIndex(index, 0, now, false)
}

// updateCaptions precomputes fitted captions for the current visible window.
// It reuses one map and only runs when revision, width or scale changes.
func (s *wallpaperState) updateCaptions(faces *render.FaceSet, scale int32, focalW, sideW int32) {
	if s == nil {
		return
	}
	if scale < 1 {
		scale = 1
	}
	focalPx := focalW * scale
	sidePx := sideW * scale
	if s.captions == nil {
		s.captions = make(map[string]wallpaperCaption)
	}
	if s.captionRevision == s.revision && s.captionScale == scale &&
		s.captionFocalW == focalPx && s.captionSideW == sidePx {
		return
	}
	s.captionRevision = s.revision
	s.captionScale = scale
	s.captionFocalW = focalPx
	s.captionSideW = sidePx
	if faces == nil || faces.Primary == nil {
		return
	}
	focalSet := titleFaceSet(faces)
	sideSet := smallFaceSet(faces)
	for _, slot := range wallpaperSnapshotSlots {
		item, _, ok := s.slotItem(slot)
		if !ok {
			continue
		}
		caption := wallpaperCaption{
			Focal: render.EllipsizeMiddle(func(r rune) int32 {
				if focalSet != nil && focalSet.Primary != nil {
					return int32(focalSet.Primary.Advance(r))
				}
				return 0
			}, item.Name, focalPx),
			Side: render.EllipsizeMiddle(func(r rune) int32 {
				if sideSet != nil && sideSet.Primary != nil {
					return int32(sideSet.Primary.Advance(r))
				}
				return 0
			}, item.Name, sidePx),
		}
		s.captions[item.Path] = caption
	}
}

// buildSlotView assembles one slot view from state and precomputed captions.
func (s *wallpaperState) buildSlotView(slot int, scale int32) wallpaperSlotView {
	view := wallpaperSlotView{Slot: slot}
	item, _, ok := s.slotItem(slot)
	if !ok {
		return view
	}
	key := wallPaperKeyFor(item, scale)
	view.Present = true
	view.Path = item.Path
	view.Name = item.Name
	view.Key = key
	view.Active = s.activePath != "" && s.activePath == item.Path
	if caption, ok := s.captions[item.Path]; ok {
		view.FocalText = caption.Focal
		view.SideText = caption.Side
	}
	if preview := s.previews[key]; preview != nil {
		view.Large = preview.Large
		view.Small = preview.Small
		view.Loaded = preview.Large != nil || preview.Small != nil
	}
	if _, failed := s.failed[key]; failed {
		view.Failed = true
	}
	if s.hasHover && s.hoverSlot == slot {
		view.Hover = true
	}
	return view
}

func (s *wallpaperState) snapshot(now time.Time, scale int32, searching bool, errorText string) wallpaperFrame {
	frame := wallpaperFrame{
		Session:   s.session,
		Revision:  s.revision,
		Searching: searching,
		Loading:   s.scanning && len(s.items) == 0,
		Scanning:  s.scanning,
		HasItems:  len(s.items) > 0,
		HasMatch:  len(s.matches) > 0,
		Query:     s.query,
		ErrorText: errorText,
		HoverSlot: s.hoverSlot,
		HasHover:  s.hasHover,
		Offset:    0,
		Animating: s.animation.active,
	}
	if s.errorText != "" {
		frame.ErrorText = s.errorText
	}
	offset := s.animation.offsetAt(now)
	frame.Offset = offset
	if math.Abs(offset) < 1e-6 {
		frame.Animating = false
	}
	if scale < 1 {
		scale = 1
	}
	for i, slot := range wallpaperSnapshotSlots {
		frame.Slots[i] = s.buildSlotView(slot, scale)
	}
	return frame
}

// wallpaperTargetWidth resolves the final wide pill width for a surface
// logical width, never using the animated shell width.
func wallpaperTargetWidth(surfaceLogicalWidth float64) float64 {
	return targetPillForPanel(ModeExpanded, PanelWallpaper, 0, false, surfaceLogicalWidth).w
}

func wallpaperGeometrySettled(frame Frame, surfaceLogicalWidth float64) bool {
	target := targetPillForPanel(frame.Mode, effectivePanel(frame), len(frame.Workspaces), frame.Recording, surfaceLogicalWidth)
	const epsilon = 0.01
	return math.Abs(frame.PillW-target.w) < epsilon &&
		math.Abs(frame.PillH-target.h) < epsilon &&
		math.Abs(frame.PillRadius-target.r) < epsilon
}

// sanitizeErrorMessage keeps one short display line for backend failures.
func sanitizeErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	msg := sanitizeWallpaperName(err.Error())
	if msg == "" {
		return "wallpaper unavailable"
	}
	const max = 96
	if len(msg) > max {
		cut := max
		for cut > 0 && !utf8.RuneStart(msg[cut]) {
			cut--
		}
		msg = msg[:cut] + "…"
	}
	return msg
}
