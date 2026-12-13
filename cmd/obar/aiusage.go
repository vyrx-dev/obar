package main

import (
	"fmt"
	"image"
	"log"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/vyrx-dev/obar/internal/aiusage"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/theme"
)

// One log line per distinct CLI failure. The CLI client already drops stderr
// and report contents from its errors.
var aiFailureLog sync.Map

func logAIFailureOnce(err error) {
	if err == nil {
		return
	}
	if _, seen := aiFailureLog.LoadOrStore(err.Error(), struct{}{}); seen {
		return
	}
	log.Printf("obar: ai usage: %v", err)
}

// The AI card is a 460 px stack of square account boxes on one #121212
// surface, with no header and a footer carrying the refresh action.
const (
	aiRefreshID        = "ai:refresh"
	aiRefreshIcon rune = '\U000F0450'

	aiEmptyID  = "ai:empty"
	aiFooterID = "ai:footer"

	aiTopGapID    = "ai:gap:top"
	aiFooterGapID = "ai:gap:footer"
	aiBottomGapID = "ai:gap:bottom"

	// Account box geometry: 14 px top pad, 28 px header, 12 px gap, 34 px per
	// metric and 12 px bottom pad, so the box is 66 + 34n px tall plus 20 px per
	// model-pool heading. The tight pads keep three loaded accounts inside the
	// 640 px card cap without shrinking a single row.
	aiHeaderHeight      int32 = 28
	aiMetricHeight      int32 = 34
	aiPoolHeadingHeight int32 = 20
	aiBoxTopPad         int32 = 14
	aiBoxGap            int32 = 12
	aiBoxBottomPad      int32 = 12
	aiFooterHeight      int32 = 28
	// aiBarSideBand is the clear band on the bar-attached card edge;
	// aiScreenSideBand is the band on the screen-facing edge. aiBoxSpacing is the
	// gap between boxes and aiFooterGap the band above the footer.
	aiBarSideBand    int32 = 10
	aiScreenSideBand int32 = 12
	aiBoxSpacing     int32 = 12
	aiFooterGap      int32 = 14

	// aiRefreshTicks refreshes the report every 150th shared 2 s tick, which is
	// 5 minutes, the CLI's recommended vendor poll floor.
	aiRefreshTicks = 150
	// aiOpenRefreshFloor keeps a card open from re-running the CLI more often
	// than once a minute.
	aiOpenRefreshFloor = 60 * time.Second
)

// The provider glyphs are brand marks verified in the installed CaskaydiaCove
// 3.5.0 font. The robot is the same glyph as the bar module and the fallback
// for every brand the table does not know; nothing reads the CLI's `icon`
// field, whose codepoints mix PUA glyphs and slugs.
const (
	aiProviderRobotGlyph  rune = '\U000F16A3'
	aiProviderOpenAIGlyph rune = '\U0000EC81'
	aiProviderClaudeGlyph rune = '\U0000EC82'
	aiProviderCodeGlyph   rune = '\U0000F121'
)

var aiProviderGlyphs = map[string]rune{
	"openai":      aiProviderOpenAIGlyph,
	"anthropic":   aiProviderClaudeGlyph,
	"opencode-go": aiProviderCodeGlyph,
}

// aiMarkLoader returns the cached Antigravity mark at a physical pixel size.
// It is a variable so a test can force the rasterisation fallback.
var aiMarkLoader = theme.AntigravityMark

var aiMarkFailure sync.Once

// aiProviderHeader picks the account header's leading mark. Antigravity gets
// the official IDE image at the 13 px icon size per output scale; every other
// brand, and the fallback when rasterisation fails, keeps the rune glyph.
func aiProviderHeader(entry aiusage.Entry, scale int32) (rune, *image.NRGBA) {
	if aiAntigravityEntry(entry) {
		if scale <= 0 {
			scale = 1
		}
		if mark := aiMarkLoader(int(theme.ModuleIconSize * scale)); mark != nil {
			return 0, mark
		}
		aiMarkFailure.Do(func() {
			log.Printf("obar: ai usage: Antigravity mark unavailable, using the robot glyph")
		})
	}
	return aiProviderGlyph(entry), nil
}

// aiAntigravityEntry matches the brand the provider glyph table reads: the
// report's brand, or the id before `@` when the brand is absent.
func aiAntigravityEntry(entry aiusage.Entry) bool {
	brand := strings.TrimSpace(entry.Brand)
	if brand == "" {
		brand, _, _ = strings.Cut(entry.ID, "@")
	}
	return strings.EqualFold(strings.TrimSpace(brand), "antigravity")
}

// aiProviderGlyph picks the account header's leading glyph from the report's
// brand, falling back to the id before `@` when the brand is absent. Unknown
// brands keep the robot; this is a lookup table, not a provider-specific path.
func aiProviderGlyph(entry aiusage.Entry) rune {
	brand := strings.TrimSpace(entry.Brand)
	if brand == "" {
		brand, _, _ = strings.Cut(entry.ID, "@")
	}
	if glyph, ok := aiProviderGlyphs[strings.ToLower(strings.TrimSpace(brand))]; ok {
		return glyph
	}
	return aiProviderRobotGlyph
}

// aiLabelValue is the immutable snapshot a bar's draw callback reads. The main
// goroutine stores a new pointer when the report changes. Percent is the bar
// value (shortest positive window); LongPercent is the same account's
// long-horizon metric, -1 when there is none.
type aiLabelValue struct {
	Percent     int
	LongPercent int
	OK          bool
}

// aiCard is the session's AI usage state. The main goroutine owns it; the bars
// only see the atomic label snapshot.
type aiCard struct {
	report      aiusage.Report
	stale       bool
	unavailable bool
}

// aiCardView is the immutable input the row builders need, so the card can be
// tested with synthetic reports and without a live CLI. order freezes the panel
// sequence for one open; an empty order computes the initial one.
type aiCardView struct {
	report      aiusage.Report
	now         time.Time
	stale       bool
	unavailable bool
	spinning    bool
	order       []string
	scale       int32
}

func (c *aiCard) view(now time.Time, order []string, spinning bool) aiCardView {
	return aiCardView{
		report:      c.report,
		now:         now,
		stale:       c.stale,
		unavailable: c.unavailable,
		spinning:    spinning,
		order:       order,
	}
}

// aiMenuItems builds the full card: one box per ready account and a footer
// with the refresh action. The automatic account comes first and carries the
// active dot; the remaining ready accounts follow in report order.
func aiMenuItems(view aiCardView) (menu.Header, []menu.Item) {
	order := view.order
	if len(order) == 0 {
		order = aiInitialOrder(view.report)
	}
	// The card keeps the shared 10 px band at the bottom in both placements, so
	// a top bar does not mirror it: the boxes and footer stay at the top and
	// the band sits under the footer.
	topGap, bottomGap := aiScreenSideBand, aiBarSideBand
	ready := aiOrderedEntries(view.report, order)
	items := []menu.Item{spacer(aiTopGapID, topGap)}
	if len(ready) == 0 {
		label := "no accounts ready"
		detail := "ai-usagebar returned no ready accounts"
		if view.unavailable {
			label = "ai-usagebar unavailable"
			detail = "check the CLI."
		}
		items = append(items, menu.Item{
			ID:          aiEmptyID,
			Label:       label,
			Detail:      detail,
			DetailQuiet: true,
			Height:      theme.MenuDetailRowHeight,
			Static:      true,
			Disabled:    true,
		})
	} else {
		auto, _ := aiAutoEntry(view.report)
		for index, entry := range ready {
			items = append(items, aiAccountRows(entry, index, entry.ID == auto.ID, view)...)
			if index < len(ready)-1 {
				items = append(items, spacer(fmt.Sprintf("ai:gap:%d", index), aiBoxSpacing))
			}
		}
	}
	items = append(items,
		spacer(aiFooterGapID, aiFooterGap),
		menu.Item{
			ID:         aiFooterID,
			Footer:     true,
			FooterSpin: view.spinning,
			Label:      aiFooterLabel(view.report, view.stale, view.now),
			ActionID:   aiRefreshID,
			ActionIcon: aiRefreshIcon,
			Height:     aiFooterHeight,
		},
		spacer(aiBottomGapID, bottomGap),
	)
	return menu.Header{}, items
}

// aiFooterLabel is the quiet footer text: the last successful update and a
// stale marker only when the report or refresh is stale.
func aiFooterLabel(report aiusage.Report, stale bool, now time.Time) string {
	label := "updated --"
	if updated := aiReportUpdated(report); updated != nil {
		label = aiUpdatedText(updated, now)
	}
	if stale || aiReportStale(report) {
		label += " · stale"
	}
	return label
}

func aiReportStale(report aiusage.Report) bool {
	for _, entry := range report.Entries {
		if entry.Stale {
			return true
		}
	}
	return false
}

func aiReportUpdated(report aiusage.Report) *time.Time {
	var newest *time.Time
	for _, entry := range report.Entries {
		if entry.FetchedAt == nil {
			continue
		}
		if newest == nil || entry.FetchedAt.After(*newest) {
			value := *entry.FetchedAt
			newest = &value
		}
	}
	return newest
}

func aiUpdatedText(fetchedAt *time.Time, now time.Time) string {
	if fetchedAt == nil {
		return "updated --"
	}
	age := now.Sub(*fetchedAt)
	switch {
	case age < time.Minute:
		return "updated just now"
	case age < time.Hour:
		return fmt.Sprintf("updated %dm ago", int(age/time.Minute))
	case age < 24*time.Hour:
		return fmt.Sprintf("updated %dh ago", int(age/time.Hour))
	default:
		return "updated " + fetchedAt.In(now.Location()).Format("Mon 15:04")
	}
}

// aiInitialOrder puts the automatic account first, then the other ready
// accounts in stable report order.
func aiInitialOrder(report aiusage.Report) []string {
	auto, ok := aiAutoEntry(report)
	if !ok {
		return nil
	}
	order := []string{auto.ID}
	for _, entry := range aiReadyEntries(report) {
		if entry.ID != auto.ID {
			order = append(order, entry.ID)
		}
	}
	return order
}

// aiOrderedEntries applies a frozen order. Any account that appears after the
// card opened is appended in report order, so an update never reshuffles the
// existing panels.
func aiOrderedEntries(report aiusage.Report, order []string) []aiusage.Entry {
	entries := aiReadyEntries(report)
	if len(order) == 0 {
		return entries
	}
	byID := make(map[string]aiusage.Entry, len(entries))
	for _, entry := range entries {
		byID[entry.ID] = entry
	}
	ordered := make([]aiusage.Entry, 0, len(entries))
	seen := make(map[string]bool, len(entries))
	for _, id := range order {
		if entry, ok := byID[id]; ok && !seen[id] {
			ordered = append(ordered, entry)
			seen[id] = true
		}
	}
	for _, entry := range entries {
		if !seen[entry.ID] {
			ordered = append(ordered, entry)
		}
	}
	return ordered
}

// aiAccountRows builds one flat account section inside the menu's 1 px TUI
// box: the 28 px header starts the box, each 34 px metric continues it and the
// last metric closes it. The interior is the shared #202020 box fill; a 12 px
// gap separates boxes.
func aiAccountRows(entry aiusage.Entry, index int, selected bool, view aiCardView) []menu.Item {
	sectionID := fmt.Sprintf("ai:account:%d", index)
	topPad := menu.Item{
		ID:       sectionID + ":top",
		Spacer:   true,
		Height:   aiBoxTopPad,
		Box:      true,
		BoxStart: true,
	}
	icon, mark := aiProviderHeader(entry, view.scale)
	header := menu.Item{
		ID:             sectionID + ":header",
		Label:          aiEntryName(entry),
		QuietSecondary: aiPlanLabel(entry),
		Icon:           icon,
		Image:          mark,
		TightIcon:      true,
		TitleFace:      true,
		Height:         aiHeaderHeight,
		Static:         true,
		Box:            true,
	}
	if selected {
		header.EndDot = true
	}
	gap := menu.Item{
		ID:     sectionID + ":gap",
		Spacer: true,
		Height: aiBoxGap,
		Box:    true,
	}

	rows := []menu.Item{topPad, header, gap}
	poolIndex := 0
	for _, group := range aiMetricGroups(entry) {
		if group.pool != "" {
			rows = append(rows, menu.Item{
				ID:      fmt.Sprintf("%s:pool:%d", sectionID, poolIndex),
				Heading: true,
				Label:   aiTitleLabel(group.pool),
				Height:  aiPoolHeadingHeight,
				Static:  true,
				Box:     true,
			})
			poolIndex++
		}
		for _, row := range group.rows {
			metric := row.metric
			percent := aiClampPercent(metric.Percent)
			reset := aiResetDetail(metric, view.now)
			rows = append(rows, menu.Item{
				ID:             fmt.Sprintf("%s:metric:%d", sectionID, row.index),
				Meter:          true,
				Label:          aiMetricLabel(metric),
				Level:          percent,
				Trailing:       fmt.Sprintf("%d%%", percent),
				TrailingDetail: reset,
				DetailCritical: metric.Percent >= theme.AIUsageCriticalUsage,
				DetailWarning:  metric.Percent >= theme.AIUsageWarningUsage && metric.Percent < theme.AIUsageCriticalUsage,
				Height:         aiMetricHeight,
				Box:            true,
			})
		}
	}
	rows = append(rows, menu.Item{
		ID:     sectionID + ":bottom",
		Spacer: true,
		Height: aiBoxBottomPad,
		Box:    true,
		BoxEnd: true,
	})
	return rows
}

// aiReadyEntries keeps the report order but drops error entries and entries
// without metrics: only those can draw a panel or win the bar label.
func aiReadyEntries(report aiusage.Report) []aiusage.Entry {
	ready := make([]aiusage.Entry, 0, len(report.Entries))
	for _, entry := range report.Entries {
		if aiReadyEntry(entry) {
			ready = append(ready, entry)
		}
	}
	return ready
}

func aiReadyEntry(entry aiusage.Entry) bool {
	return strings.EqualFold(strings.TrimSpace(entry.Status), "ready") && len(entry.Metrics) > 0
}

// aiPrimaryMetric is the account metric the bar follows: the shortest positive
// window (rolling 5h over weekly/monthly), falling back to the first metric
// when no positive window is supplied.
func aiPrimaryMetric(entry aiusage.Entry) (aiusage.Metric, bool) {
	if len(entry.Metrics) == 0 {
		return aiusage.Metric{}, false
	}
	primary := entry.Metrics[0]
	shortest := int64(-1)
	for _, metric := range entry.Metrics {
		if metric.WindowSecs == nil || *metric.WindowSecs <= 0 {
			continue
		}
		if shortest < 0 || *metric.WindowSecs < shortest {
			primary, shortest = metric, *metric.WindowSecs
		}
	}
	return primary, true
}

// aiShortestWindowPercent is the bar value aiPrimaryMetric selects, clamped to
// 0-100; -1 when the entry has no metric.
func aiShortestWindowPercent(entry aiusage.Entry) int {
	metric, ok := aiPrimaryMetric(entry)
	if !ok {
		return -1
	}
	return aiClampPercent(metric.Percent)
}

// aiEntryLongPercent returns the highest percent among the entry's metrics that
// carry no positive window, or -1 when every metric has a real one. A metric
// without a window is the account's long-horizon (monthly or balance) reading:
// the bar glyph takes its zone while the value keeps the shortest window, so
// the colour never restates the number beside it.
func aiEntryLongPercent(entry aiusage.Entry) int {
	longPercent := -1
	for _, metric := range entry.Metrics {
		if metric.WindowSecs != nil && *metric.WindowSecs > 0 {
			continue
		}
		if percent := aiClampPercent(metric.Percent); percent > longPercent {
			longPercent = percent
		}
	}
	return longPercent
}

// aiAutoEntry picks the ready account the bar follows from each account's
// shortest-window percent, with ties staying in report order.
func aiAutoEntry(report aiusage.Report) (aiusage.Entry, bool) {
	var best aiusage.Entry
	bestPercent := -1
	for _, entry := range aiReadyEntries(report) {
		percent := aiShortestWindowPercent(entry)
		if percent > bestPercent {
			best, bestPercent = entry, percent
		}
	}
	return best, bestPercent >= 0
}

// aiBarLabel is the automatic account's shortest-window percent plus its
// long-horizon percent (-1 when it has none). A stale account keeps its
// numbers; no ready account reads `--`.
func aiBarLabel(report aiusage.Report) (percent int, longPercent int, ok bool) {
	entry, ok := aiAutoEntry(report)
	if !ok {
		return 0, -1, false
	}
	return aiShortestWindowPercent(entry), aiEntryLongPercent(entry), true
}

func aiClampPercent(percent int) int {
	if percent < 0 {
		return 0
	}
	if percent > 100 {
		return 100
	}
	return percent
}

func aiEntryName(entry aiusage.Entry) string {
	switch {
	case entry.DisplayName != "":
		return entry.DisplayName
	case entry.Name != "":
		return entry.Name
	case entry.ID != "":
		return entry.ID
	default:
		return "unknown provider"
	}
}

// aiPlanLabel keeps the plan only when it says something beyond the account
// name. The comparison ignores case, punctuation and spacing, and treats a plan
// that is the name, contains the name, is contained by it or uses the same
// words as the name as redundant.
func aiPlanLabel(entry aiusage.Entry) string {
	plan := strings.TrimSpace(entry.Plan)
	if plan == "" {
		return ""
	}
	name := aiNormalizedName(aiEntryName(entry))
	normalizedPlan := aiNormalizedName(plan)
	if normalizedPlan == "" {
		return plan
	}
	if name == "" {
		return plan
	}
	if name == normalizedPlan ||
		strings.Contains(name, normalizedPlan) ||
		strings.Contains(normalizedPlan, name) ||
		aiSameWords(name, normalizedPlan) {
		return ""
	}
	return plan
}

func aiNormalizedName(value string) string {
	cleaned := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return ' '
	}, value)
	return strings.Join(strings.Fields(cleaned), " ")
}

func aiSameWords(first, second string) bool {
	left := strings.Fields(first)
	right := strings.Fields(second)
	if len(left) != len(right) {
		return false
	}
	sort.Strings(left)
	sort.Strings(right)
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

// aiResetDetail is the compact value before the percent: a countdown, the
// local weekday/time beyond a day, or the local time once the reset has
// passed. No "resets" prefix is appended; a missing reset draws nothing.
func aiResetDetail(metric aiusage.Metric, now time.Time) string {
	if metric.ResetAt == nil {
		return ""
	}
	remaining := metric.ResetAt.Sub(now)
	if remaining <= 0 {
		return metric.ResetAt.In(now.Location()).Format("15:04")
	}
	if remaining >= 24*time.Hour {
		return metric.ResetAt.In(now.Location()).Format("Mon 15:04")
	}
	return aiShortDuration(remaining)
}

func aiShortDuration(remaining time.Duration) string {
	if remaining < time.Minute {
		return "<1m"
	}
	days := int(remaining / (24 * time.Hour))
	hours := int((remaining % (24 * time.Hour)) / time.Hour)
	minutes := int((remaining % time.Hour) / time.Minute)
	switch {
	case days > 0:
		if hours == 0 {
			return fmt.Sprintf("%dd", days)
		}
		return fmt.Sprintf("%dd %dh", days, hours)
	case hours > 0:
		if minutes == 0 {
			return fmt.Sprintf("%dh", hours)
		}
		return fmt.Sprintf("%dh %dm", hours, minutes)
	default:
		return fmt.Sprintf("%dm", minutes)
	}
}

// aiMetricGroups groups one account's metrics by model pool. A pool is a real
// metric label reused across at least two windows (Antigravity reports Gemini
// and Claude & GPT OSS on both its 5 h and weekly metrics). Two or more such
// pools get a quiet heading each, in first-appearance order, with the windows
// keeping their report order inside. An account whose labels are one per window
// (Codex's `Codex 5h` / `Codex weekly`) or generic session/week/month words
// stays one unlabelled group, so it renders exactly as before.
type aiMetricGroup struct {
	pool string
	rows []aiMetricRow
}

type aiMetricRow struct {
	index  int
	metric aiusage.Metric
}

func aiMetricGroups(entry aiusage.Entry) []aiMetricGroup {
	counts := make(map[string]int, len(entry.Metrics))
	pools := make([]string, 0, len(entry.Metrics))
	for _, metric := range entry.Metrics {
		pool := aiPoolLabel(metric)
		if pool == "" {
			continue
		}
		if counts[pool] == 0 {
			pools = append(pools, pool)
		}
		counts[pool]++
	}
	repeatedPool := false
	for _, pool := range pools {
		if counts[pool] > 1 {
			repeatedPool = true
			break
		}
	}
	if !repeatedPool || len(pools) < 2 {
		rows := make([]aiMetricRow, 0, len(entry.Metrics))
		for index, metric := range entry.Metrics {
			rows = append(rows, aiMetricRow{index: index, metric: metric})
		}
		return []aiMetricGroup{{rows: rows}}
	}
	groups := make([]aiMetricGroup, 0, len(pools)+1)
	groupIndex := make(map[string]int, len(pools))
	for index, metric := range entry.Metrics {
		pool := aiPoolLabel(metric)
		group, ok := groupIndex[pool]
		if !ok {
			group = len(groups)
			groupIndex[pool] = group
			groups = append(groups, aiMetricGroup{pool: pool})
		}
		groups[group].rows = append(groups[group].rows, aiMetricRow{index: index, metric: metric})
	}
	return groups
}

// aiPoolLabel is the metric label when it names a pool on a windowed metric.
// A label with no window, an empty label, a generic window word or the window
// phrase itself is not a pool.
func aiPoolLabel(metric aiusage.Metric) string {
	phrase, hasWindow := aiWindowPhrase(metric)
	if !hasWindow {
		return ""
	}
	label := strings.TrimSpace(metric.Label)
	if label == "" || aiWindowWord(label) || strings.EqualFold(label, phrase) {
		return ""
	}
	return label
}

// aiMetricLabel turns the provider's window into the card's compact row name:
// Rolling (5h), Weekly (7d), Monthly, or the provider's own label when the
// window does not map. Pool context lives in the heading above the rows.
func aiMetricLabel(metric aiusage.Metric) string {
	if phrase, ok := aiWindowPhrase(metric); ok {
		return phrase
	}
	return aiFallbackMetricLabel(strings.TrimSpace(metric.Label))
}

func aiWindowPhrase(metric aiusage.Metric) (string, bool) {
	if metric.WindowSecs == nil {
		return "", false
	}
	seconds := *metric.WindowSecs
	switch {
	case seconds > 0 && seconds <= 86400:
		return "Rolling (" + aiShortWindow(seconds) + ")", true
	case seconds == 604800:
		return "Weekly (7d)", true
	case seconds >= 2419200 && seconds <= 2678400:
		return "Monthly", true
	}
	return "", false
}

// aiWindowWord reports whether the label is one of the generic window names
// rather than a pool name.
func aiWindowWord(label string) bool {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "session", "hour", "rolling", "week", "weekly", "month", "monthly":
		return true
	}
	return false
}

func aiFallbackMetricLabel(label string) string {
	label = strings.TrimSpace(label)
	if label == "" {
		return "Usage"
	}
	switch strings.ToLower(label) {
	case "session", "hour", "rolling":
		return "Rolling"
	case "week", "weekly":
		return "Weekly"
	case "month", "monthly":
		return "Monthly"
	}
	return aiTitleLabel(label)
}

func aiTitleLabel(label string) string {
	runes := []rune(label)
	if len(runes) == 0 {
		return label
	}
	return string(unicode.ToUpper(runes[0])) + string(runes[1:])
}

func aiShortWindow(seconds int64) string {
	switch {
	case seconds%3600 == 0:
		return fmt.Sprintf("%dh", seconds/3600)
	default:
		return fmt.Sprintf("%dm", seconds/60)
	}
}

// aiRefreshTick reports whether a shared 2 s tick is the 5-minute refresh.
func aiRefreshTick(tick int) bool {
	return tick > 0 && tick%aiRefreshTicks == 0
}

// aiShouldRefreshOnOpen applies the 60 s floor to the card-open read and never
// retries a failed read before the 5-minute tick. Zero timestamps mean neither
// a success nor an attempt has happened yet.
func aiShouldRefreshOnOpen(lastSuccess, lastAttempt, now time.Time) bool {
	if lastSuccess.IsZero() && lastAttempt.IsZero() {
		return true
	}
	if lastAttempt.After(lastSuccess) {
		// The newest attempt has not succeeded; the 5-minute tick owns the
		// retry so a broken CLI is not spawned on every card open.
		return false
	}
	return now.Sub(lastSuccess) >= aiOpenRefreshFloor
}
