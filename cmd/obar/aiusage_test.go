package main

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/aiusage"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

func aiTestNow() time.Time {
	return time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
}

func aiInt64(value int64) *int64 { return &value }

func aiTestReport() aiusage.Report {
	now := aiTestNow()
	fetched := now.Add(-2 * time.Minute)
	sessionReset := now.Add(2*time.Hour + 14*time.Minute)
	return aiusage.Report{Entries: []aiusage.Entry{
		{
			ID: "codex", DisplayName: "Codex", Status: "ready", FetchedAt: &fetched,
			Metrics: []aiusage.Metric{{Label: "session", Percent: 0, WindowSecs: aiInt64(18000)}},
		},
		{
			ID: "opencode-go", DisplayName: "OpenCode Go", Plan: "pro", Status: "ready", FetchedAt: &fetched,
			Metrics: []aiusage.Metric{{Label: "monthly", Percent: 62, WindowSecs: aiInt64(2592000)}},
		},
		{
			ID: "alpha", DisplayName: "Alpha", Status: "ready", FetchedAt: &fetched,
			Metrics: []aiusage.Metric{
				{Label: "session", Percent: 12, ResetAt: &sessionReset, WindowSecs: aiInt64(18000)},
				{Label: "weekly", Percent: 45, WindowSecs: aiInt64(604800)},
			},
		},
		{ID: "broken", DisplayName: "Broken", Status: "error"},
		{ID: "empty", DisplayName: "Empty", Status: "ready"},
	}}
}

func aiTestView(t *testing.T, report aiusage.Report) aiCardView {
	t.Helper()
	return aiCardView{report: report, now: aiTestNow(), scale: 1}
}

// aiRow finds one row by ID.
func aiRow(t *testing.T, items []menu.Item, id string) menu.Item {
	t.Helper()
	for _, item := range items {
		if item.ID == id {
			return item
		}
	}
	t.Fatalf("row %q not found in %+v", id, items)
	return menu.Item{}
}

func TestAIUsageAutoAccountWinsTheBar(t *testing.T) {
	if percent, longPercent, ok := aiBarLabel(aiTestReport()); !ok || percent != 62 || longPercent != -1 {
		t.Fatalf("bar label = (%d, %d, %v), want (62, -1, true)", percent, longPercent, ok)
	}
	entry, ok := aiAutoEntry(aiTestReport())
	if !ok || entry.ID != "opencode-go" {
		t.Fatalf("auto account = %+v, want opencode-go", entry)
	}
	if _, _, ok := aiBarLabel(aiusage.Report{}); ok {
		t.Fatal("an empty report produced a bar label")
	}
}

func TestAIUsageTieKeepsReportOrder(t *testing.T) {
	first := aiusage.Report{Entries: []aiusage.Entry{
		{ID: "first", Status: "ready", Metrics: []aiusage.Metric{{Percent: 50}}},
		{ID: "second", Status: "ready", Metrics: []aiusage.Metric{{Percent: 50}}},
	}}
	if entry, _ := aiAutoEntry(first); entry.ID != "first" {
		t.Fatalf("tie = %q, want the first report entry", entry.ID)
	}
}

func TestAIUsageProviderGlyph(t *testing.T) {
	cases := []struct {
		name  string
		id    string
		brand string
		want  rune
	}{
		{"openai brand", "any", "openai", aiProviderOpenAIGlyph},
		{"openai case", "any", "OpenAI", aiProviderOpenAIGlyph},
		{"anthropic", "any", "anthropic", aiProviderClaudeGlyph},
		{"opencode", "any", "opencode-go", aiProviderCodeGlyph},
		{"brand wins over id", "anthropic", "openai", aiProviderOpenAIGlyph},
		{"id fallback", "opencode-go@team", "", aiProviderCodeGlyph},
		{"id fallback split", "anthropic@work", "", aiProviderClaudeGlyph},
		{"unknown brand", "any", "acme", aiProviderRobotGlyph},
		{"unknown id", "acme@team", "", aiProviderRobotGlyph},
		{"empty", "", "", aiProviderRobotGlyph},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := aiProviderGlyph(aiusage.Entry{ID: tc.id, Brand: tc.brand}); got != tc.want {
				t.Fatalf("glyph = %U, want %U", got, tc.want)
			}
		})
	}
}

func TestAIUsageAntigravityMark(t *testing.T) {
	report := aiAntigravityReport()
	report.Entries[0].Brand = "antigravity"
	view := aiTestView(t, report)
	view.scale = 2
	_, items := aiMenuItems(view)
	header := aiRow(t, items, "ai:account:0:header")
	if header.Image == nil {
		t.Fatal("Antigravity did not use its provider mark")
	}
	if header.Icon != 0 || !header.TightIcon {
		t.Fatalf("Antigravity header = %+v, want an image with a tight gap", header)
	}
	if bounds := header.Image.Bounds(); bounds.Dx() != int(theme.ModuleIconSize*2) || bounds.Dy() != int(theme.ModuleIconSize*2) {
		t.Fatalf("mark size = %dx%d, want %d", bounds.Dx(), bounds.Dy(), theme.ModuleIconSize*2)
	}

	// The id fallback resolves the brand when the report omits it.
	idOnly := aiusage.Entry{ID: "antigravity@team"}
	if icon, mark := aiProviderHeader(idOnly, 1); icon != 0 || mark == nil {
		t.Fatalf("id-only Antigravity header = glyph %U image %v, want the mark", icon, mark != nil)
	}

	// Other accounts keep their rune, and known brands keep their glyph.
	other := aiTestReport()
	other.Entries[1].Brand = "opencode-go"
	_, otherItems := aiMenuItems(aiTestView(t, other))
	if got := aiRow(t, otherItems, "ai:account:0:header"); got.Image != nil || got.Icon != aiProviderCodeGlyph {
		t.Fatalf("OpenCode Go header = %+v, want the rune", got)
	}
	if got := aiRow(t, otherItems, "ai:account:1:header"); got.Image != nil || got.Icon != aiProviderRobotGlyph {
		t.Fatalf("Codex header = %+v, want the robot rune", got)
	}
}

func TestAIUsageAntigravityMarkFallsBack(t *testing.T) {
	previous := aiMarkLoader
	aiMarkLoader = func(int) *image.NRGBA { return nil }
	defer func() { aiMarkLoader = previous }()

	icon, mark := aiProviderHeader(aiusage.Entry{ID: "antigravity", Brand: "antigravity"}, 1)
	if mark != nil || icon != aiProviderRobotGlyph {
		t.Fatalf("failed mark = glyph %U image %v, want the robot rune", icon, mark != nil)
	}
}

func TestAIUsageProviderGlyphsExist(t *testing.T) {
	primary, err := render.LoadFace(theme.ModuleFontPattern, float64(theme.FontSize))
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	icon, err := render.LoadFace(theme.NerdFontPattern, float64(theme.ModuleIconSize))
	if err != nil {
		t.Skipf("icon font unavailable: %v", err)
	}
	faces := &render.FaceSet{Primary: primary, Bold: primary, Icon: icon}
	for _, glyph := range []rune{aiProviderRobotGlyph, aiProviderOpenAIGlyph, aiProviderClaudeGlyph, aiProviderCodeGlyph} {
		if !faces.HasIcon(glyph) {
			t.Fatalf("the installed Nerd font has no %U glyph", glyph)
		}
	}
}

func TestAIUsageHeaderIconAndMetricsStayPut(t *testing.T) {
	report := aiTestReport()
	report.Entries[1].Brand = "opencode-go"
	_, items := aiMenuItems(aiTestView(t, report))
	header := aiRow(t, items, "ai:account:0:header")
	if header.Icon != aiProviderCodeGlyph || !header.TightIcon || header.Height != 28 || !header.Box || !header.EndDot {
		t.Fatalf("account header = %+v", header)
	}
	if row := aiRow(t, items, "ai:account:0:metric:0"); row.Height != 34 || row.Trailing != "62%" {
		t.Fatalf("metric row moved: %+v", row)
	}
	// The other accounts use the robot until their brand matches the table.
	if got := aiRow(t, items, "ai:account:1:header").Icon; got != aiProviderRobotGlyph {
		t.Fatalf("Codex glyph = %U, want the robot fallback", got)
	}
}

func TestAIUsageCardShowsEveryReadyAccountPrimaryFirst(t *testing.T) {
	header, items := aiMenuItems(aiTestView(t, aiTestReport()))
	if header.Title != "" || header.Icon != 0 {
		t.Fatalf("the AI card grew a header: %+v", header)
	}
	if gap := aiRow(t, items, aiTopGapID); !gap.Spacer || gap.Height != 12 {
		t.Fatalf("screen-facing top gap = %+v, want 12", gap)
	}

	// Primary first, then report order; error and metric-less entries are gone.
	firstAccount := aiRow(t, items, "ai:account:0:header")
	secondAccount := aiRow(t, items, "ai:account:1:header")
	thirdAccount := aiRow(t, items, "ai:account:2:header")
	if firstAccount.Label != "OpenCode Go" || secondAccount.Label != "Codex" || thirdAccount.Label != "Alpha" {
		t.Fatalf("account order = %q, %q, %q", firstAccount.Label, secondAccount.Label, thirdAccount.Label)
	}
	if firstAccount.QuietSecondary != "pro" {
		t.Fatalf("primary plan = %q, want pro", firstAccount.QuietSecondary)
	}
	if firstAccount.Detail != "" || firstAccount.Secondary != "" || secondAccount.Detail != "" {
		t.Fatalf("a per-account status line survived: %+v / %+v", firstAccount, secondAccount)
	}
	if !firstAccount.EndDot {
		t.Fatalf("primary marker = %+v", firstAccount)
	}
	if secondAccount.EndDot || thirdAccount.EndDot {
		t.Fatal("a non-primary account drew the active dot")
	}
	if len(aiReadyEntries(aiTestReport())) != 3 {
		t.Fatalf("ready entries = %d, want 3", len(aiReadyEntries(aiTestReport())))
	}
}

func TestAIUsagePlanOnlyWhenInformative(t *testing.T) {
	cases := []struct {
		name  string
		entry aiusage.Entry
		want  string
	}{
		{"distinct", aiusage.Entry{DisplayName: "Codex", Plan: "ChatGPT Plus"}, "ChatGPT Plus"},
		{"distinct OpenAI", aiusage.Entry{DisplayName: "OpenAI", Plan: "ChatGPT Plus"}, "ChatGPT Plus"},
		{"equal", aiusage.Entry{DisplayName: "OpenCode Go", Plan: "OpenCode Go"}, ""},
		{"name contains plan", aiusage.Entry{DisplayName: "OpenCode Go", Plan: "Go"}, ""},
		{"plan contains name", aiusage.Entry{DisplayName: "Codex", Plan: "Codex CLI"}, ""},
		{"short name suffix", aiusage.Entry{DisplayName: "X", Plan: "X Premium"}, ""},
		{"punctuation case space", aiusage.Entry{DisplayName: "OpenCode-Go", Plan: " opencode   go "}, ""},
		{"same words reordered", aiusage.Entry{DisplayName: "OpenCode Go", Plan: "Go OpenCode"}, ""},
		{"empty", aiusage.Entry{DisplayName: "Codex"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := aiPlanLabel(tc.entry); got != tc.want {
				t.Fatalf("plan label = %q, want %q", got, tc.want)
			}
		})
	}

	for _, id := range []string{"opencode-go", "codex", "anthropic", "openai", "x", "custom-provider"} {
		t.Run("id "+id, func(t *testing.T) {
			duplicate := aiusage.Entry{ID: id, DisplayName: "Acme Cloud", Plan: "acme cloud"}
			if got := aiPlanLabel(duplicate); got != "" {
				t.Fatalf("%s duplicate plan = %q, want empty", id, got)
			}
			distinct := aiusage.Entry{ID: id, DisplayName: "Acme Cloud", Plan: "Team Plan"}
			if got := aiPlanLabel(distinct); got != "Team Plan" {
				t.Fatalf("%s distinct plan = %q, want Team Plan", id, got)
			}
		})
	}

	report := aiTestReport()
	report.Entries[1].Plan = "OpenCode Go"
	_, items := aiMenuItems(aiTestView(t, report))
	if header := aiRow(t, items, "ai:account:0:header"); header.QuietSecondary != "" {
		t.Fatalf("duplicate plan reached the header: %+v", header)
	}
}

func TestAIUsageFlatSections(t *testing.T) {
	_, items := aiMenuItems(aiTestView(t, aiTestReport()))

	topPad := aiRow(t, items, "ai:account:0:top")
	if topPad.Height != aiBoxTopPad || !topPad.Spacer || !topPad.Box || !topPad.BoxStart {
		t.Fatalf("account top pad = %+v", topPad)
	}
	header := aiRow(t, items, "ai:account:0:header")
	if header.Height != 28 || !header.TitleFace || !header.Box || header.BoxStart || header.BoxEnd {
		t.Fatalf("account header box = %+v", header)
	}
	if gap := aiRow(t, items, "ai:account:0:gap"); gap.Height != 12 || !gap.Box {
		t.Fatalf("account inner gap = %+v", gap)
	}
	firstMetric := aiRow(t, items, "ai:account:0:metric:0")
	if firstMetric.Height != 34 || !firstMetric.Box || firstMetric.BoxStart || firstMetric.BoxEnd {
		t.Fatalf("single metric box = %+v", firstMetric)
	}
	bottomPad := aiRow(t, items, "ai:account:0:bottom")
	if bottomPad.Height != aiBoxBottomPad || !bottomPad.Box || !bottomPad.BoxEnd {
		t.Fatalf("account bottom pad = %+v", bottomPad)
	}
	firstOfTwo := aiRow(t, items, "ai:account:2:metric:0")
	lastOfTwo := aiRow(t, items, "ai:account:2:metric:1")
	if !firstOfTwo.Box || firstOfTwo.BoxEnd || !lastOfTwo.Box || lastOfTwo.BoxEnd {
		t.Fatalf("two-metric box ends = %+v / %+v", firstOfTwo, lastOfTwo)
	}
	twoBottom := aiRow(t, items, "ai:account:2:bottom")
	if !twoBottom.BoxEnd {
		t.Fatalf("two-metric box bottom = %+v", twoBottom)
	}
	oneHeight := topPad.Height + header.Height + aiRow(t, items, "ai:account:0:gap").Height +
		firstMetric.Height + bottomPad.Height
	wantOne := aiBoxTopPad + aiHeaderHeight + aiBoxGap + aiMetricHeight + aiBoxBottomPad
	if oneHeight != wantOne {
		t.Fatalf("one-metric box height = %d, want %d", oneHeight, wantOne)
	}
	twoHeight := topPad.Height + header.Height + aiRow(t, items, "ai:account:2:gap").Height +
		firstOfTwo.Height + lastOfTwo.Height + twoBottom.Height
	wantTwo := wantOne + aiMetricHeight
	if twoHeight != wantTwo {
		t.Fatalf("two-metric box height = %d, want %d", twoHeight, wantTwo)
	}
	three := aiusage.Report{Entries: []aiusage.Entry{{
		ID: "three", Status: "ready",
		Metrics: []aiusage.Metric{{Percent: 4, WindowSecs: aiInt64(18000)}, {Percent: 8, WindowSecs: aiInt64(604800)}, {Label: "monthly", Percent: 66}},
	}}}
	_, threeItems := aiMenuItems(aiTestView(t, three))
	threeHeight := int32(0)
	for _, id := range []string{"ai:account:0:top", "ai:account:0:header", "ai:account:0:gap", "ai:account:0:metric:0", "ai:account:0:metric:1", "ai:account:0:metric:2", "ai:account:0:bottom"} {
		threeHeight += aiRow(t, threeItems, id).Height
	}
	wantThree := wantTwo + aiMetricHeight
	if threeHeight != wantThree {
		t.Fatalf("three-metric box height = %d, want %d", threeHeight, wantThree)
	}
	for _, item := range items {
		if item.Panel != "" || item.StartsPanel || item.PanelHeight != 0 || item.Separator {
			t.Fatalf("a panel or separator survived: %+v", item)
		}
	}
	if gap := aiRow(t, items, "ai:gap:0"); !gap.Spacer || gap.Height != 12 {
		t.Fatalf("account gap = %+v", gap)
	}
	if gap := aiRow(t, items, aiFooterGapID); gap.Height != 14 {
		t.Fatalf("footer gap = %+v", gap)
	}
	footer := aiRow(t, items, aiFooterID)
	if !footer.Footer || footer.Box || footer.BoxStart || footer.BoxEnd {
		t.Fatalf("footer row = %+v", footer)
	}
	if aiRow(t, items, aiBottomGapID).Height != 10 {
		t.Fatalf("bar-side bottom gap = %+v, want 10", aiRow(t, items, aiBottomGapID))
	}

	single := aiusage.Report{Entries: []aiusage.Entry{aiTestReport().Entries[1]}}
	_, singleItems := aiMenuItems(aiTestView(t, single))
	bodyHeight := int32(0)
	for _, item := range singleItems {
		bodyHeight += item.Height
	}
	if bodyHeight != 164 {
		t.Fatalf("one-account body height = %d, want 164", bodyHeight)
	}
}

func TestAIUsageCardKeepsTheBottomBand(t *testing.T) {
	// The card shares its bands with every other card: 12 px above the boxes
	// and the shared 10 px band under the footer, in both placements, so a top
	// bar does not mirror them.
	view := aiTestView(t, aiusage.Report{Entries: []aiusage.Entry{aiTestReport().Entries[1]}})
	_, items := aiMenuItems(view)
	if top := aiRow(t, items, aiTopGapID).Height; top != aiScreenSideBand {
		t.Fatalf("top gap = %d, want %d", top, aiScreenSideBand)
	}
	if bottom := aiRow(t, items, aiBottomGapID).Height; bottom != aiBarSideBand {
		t.Fatalf("bottom gap = %d, want %d", bottom, aiBarSideBand)
	}
	body := int32(0)
	for _, item := range items {
		body += item.Height
	}
	if body != 164 {
		t.Fatalf("one-account card body = %d, want 164", body)
	}

	// The reference two-account card (three and two metrics) stays one compact
	// stack: 378 px of rows plus the 1 px border.
	two := aiusage.Report{Entries: []aiusage.Entry{
		{ID: "a", Status: "ready", Metrics: []aiusage.Metric{
			{Percent: 11, WindowSecs: aiInt64(18000)},
			{Percent: 13, WindowSecs: aiInt64(604800)},
			{Label: "monthly", Percent: 66},
		}},
		{ID: "b", Status: "ready", Metrics: []aiusage.Metric{
			{Percent: 0, WindowSecs: aiInt64(18000)},
			{Percent: 0, WindowSecs: aiInt64(604800)},
		}},
	}}
	_, items = aiMenuItems(aiTestView(t, two))
	body = 0
	for _, item := range items {
		body += item.Height
	}
	if body != 378 {
		t.Fatalf("two-account card body = %d, want 378 (379 with the border)", body)
	}
}

func TestAIUsageMetricBlocks(t *testing.T) {
	_, items := aiMenuItems(aiTestView(t, aiTestReport()))
	rolling := aiRow(t, items, "ai:account:2:metric:0")
	if !rolling.Meter || rolling.Height != 34 || rolling.Level != 12 || rolling.Trailing != "12%" {
		t.Fatalf("rolling row = %+v", rolling)
	}
	if rolling.Label != "Rolling (5h)" || rolling.TrailingDetail != "2h 14m" {
		t.Fatalf("rolling detail = %+v", rolling)
	}
	weekly := aiRow(t, items, "ai:account:2:metric:1")
	if weekly.Label != "Weekly (7d)" || weekly.Trailing != "45%" || weekly.DetailCritical || weekly.DetailWarning {
		t.Fatalf("weekly row = %+v", weekly)
	}
	monthly := aiRow(t, items, "ai:account:0:metric:0")
	if monthly.Label != "Monthly" || monthly.Trailing != "62%" {
		t.Fatalf("monthly row = %+v", monthly)
	}
}

func TestAIUsagePercentClamped(t *testing.T) {
	report := aiusage.Report{Entries: []aiusage.Entry{{
		ID: "provider", Status: "ready",
		Metrics: []aiusage.Metric{{Percent: 150, WindowSecs: aiInt64(18000)}, {Percent: -5, WindowSecs: aiInt64(18000)}},
	}}}
	_, items := aiMenuItems(aiTestView(t, report))
	if over := aiRow(t, items, "ai:account:0:metric:0"); over.Level != 100 || over.Trailing != "100%" {
		t.Fatalf("over-100 metric = %+v", over)
	}
	if under := aiRow(t, items, "ai:account:0:metric:1"); under.Level != 0 || under.Trailing != "0%" {
		t.Fatalf("negative metric = %+v", under)
	}
}

func TestAIUsageCriticalThreshold(t *testing.T) {
	report := aiusage.Report{Entries: []aiusage.Entry{{
		ID: "provider", Status: "ready",
		Metrics: []aiusage.Metric{
			{Percent: theme.AIUsageCriticalUsage, WindowSecs: aiInt64(18000)},
			{Percent: theme.AIUsageCriticalUsage - 1, WindowSecs: aiInt64(18000)},
		},
	}}}
	_, items := aiMenuItems(aiTestView(t, report))
	if row := aiRow(t, items, "ai:account:0:metric:0"); !row.DetailCritical || row.DetailWarning {
		t.Fatalf("critical metric = %+v", row)
	}
	if row := aiRow(t, items, "ai:account:0:metric:1"); row.DetailCritical || !row.DetailWarning {
		t.Fatalf("metric below critical should be a warning: %+v", row)
	}
}

func TestAIUsageWarningThreshold(t *testing.T) {
	report := aiusage.Report{Entries: []aiusage.Entry{{
		ID: "provider", Status: "ready",
		Metrics: []aiusage.Metric{
			{Percent: theme.AIUsageWarningUsage, WindowSecs: aiInt64(18000)},
			{Percent: theme.AIUsageWarningUsage - 1, WindowSecs: aiInt64(18000)},
		},
	}}}
	_, items := aiMenuItems(aiTestView(t, report))
	if row := aiRow(t, items, "ai:account:0:metric:0"); !row.DetailWarning || row.DetailCritical {
		t.Fatalf("warning metric = %+v", row)
	}
	if row := aiRow(t, items, "ai:account:0:metric:1"); row.DetailWarning || row.DetailCritical {
		t.Fatalf("normal metric = %+v", row)
	}
}

func TestAIUsageEmptyAndUnavailable(t *testing.T) {
	now := aiTestNow()
	empty := aiCardView{report: aiusage.Report{Entries: []aiusage.Entry{{ID: "x", Status: "error"}}},
		now: now}
	_, items := aiMenuItems(empty)
	row := aiRow(t, items, aiEmptyID)
	if row.Label != "no accounts ready" || row.Detail != "ai-usagebar returned no ready accounts" ||
		!row.Static || !row.Disabled || !row.DetailQuiet {
		t.Fatalf("empty row = %+v", row)
	}

	unavailable := empty
	unavailable.unavailable = true
	_, items = aiMenuItems(unavailable)
	row = aiRow(t, items, aiEmptyID)
	if row.Label != "ai-usagebar unavailable" || row.Detail != "check the CLI." {
		t.Fatalf("unavailable row = %+v", row)
	}
	if _, _, ok := aiBarLabel(unavailable.report); ok {
		t.Fatal("an unavailable report produced a bar label")
	}
}

func TestAIUsageFooter(t *testing.T) {
	view := aiTestView(t, aiTestReport())
	_, items := aiMenuItems(view)
	footer := aiRow(t, items, aiFooterID)
	if !footer.Footer || footer.FooterSpin || footer.ActionID != aiRefreshID ||
		footer.ActionIcon != aiRefreshIcon {
		t.Fatalf("footer = %+v", footer)
	}
	if footer.Label != "updated 2m ago" {
		t.Fatalf("footer label = %q", footer.Label)
	}
	if strings.Contains(footer.Label, "unavailable") || strings.Contains(footer.Label, "account") {
		t.Fatalf("footer kept a removed marker: %q", footer.Label)
	}

	view.stale = true
	_, staleItems := aiMenuItems(view)
	if stale := aiRow(t, staleItems, aiFooterID); stale.Label != "updated 2m ago · stale" {
		t.Fatalf("stale footer = %q", stale.Label)
	}

	view.stale = false
	view.spinning = true
	_, spinningItems := aiMenuItems(view)
	if spin := aiRow(t, spinningItems, aiFooterID); !spin.FooterSpin {
		t.Fatal("the footer did not spin while a read was in flight")
	}
}

func TestAIUsageFrozenOrderOnlyMovesTheMarker(t *testing.T) {
	first := aiTestReport()
	order := aiInitialOrder(first)
	if len(order) != 3 || order[0] != "opencode-go" || order[1] != "codex" || order[2] != "alpha" {
		t.Fatalf("initial order = %v", order)
	}

	// Alpha's 5h metric jumps to 80% on the next report; the frozen order must
	// not move, only the dot.
	updated := aiTestReport()
	updated.Entries[2].Metrics[0].Percent = 80
	view := aiTestView(t, updated)
	view.order = order
	_, items := aiMenuItems(view)
	if aiRow(t, items, "ai:account:0:header").Label != "OpenCode Go" {
		t.Fatal("a usage update reordered the open card")
	}
	if !aiRow(t, items, "ai:account:2:header").EndDot {
		t.Fatal("the active dot did not move to the new highest account")
	}
}

func TestAIUsageResetFormatting(t *testing.T) {
	now := aiTestNow()
	if got := aiResetDetail(aiusage.Metric{}, now); got != "" {
		t.Fatalf("missing reset = %q", got)
	}
	soon := now.Add(2*time.Hour + 14*time.Minute)
	for _, percent := range []int{5, 60, 55} {
		metric := aiusage.Metric{Percent: percent, ResetAt: &soon, WindowSecs: aiInt64(18000)}
		if got := aiResetDetail(metric, now); got != "2h 14m" {
			t.Fatalf("%d%% reset = %q, want the bare countdown", percent, got)
		}
	}

	later := now.Add(30 * time.Hour)
	long := aiusage.Metric{Percent: 50, ResetAt: &later, WindowSecs: aiInt64(604800)}
	wantLong := later.In(now.Location()).Format("Mon 15:04")
	if got := aiResetDetail(long, now); got != wantLong {
		t.Fatalf("long reset = %q, want %q", got, wantLong)
	}
	monthly := now.Add(10 * 24 * time.Hour)
	wantMonthly := monthly.In(now.Location()).Format("Mon 15:04")
	if got := aiResetDetail(aiusage.Metric{Percent: 50, ResetAt: &monthly}, now); got != wantMonthly {
		t.Fatalf("monthly reset = %q, want %q", got, wantMonthly)
	}
	past := now.Add(-time.Minute)
	if got := aiResetDetail(aiusage.Metric{Percent: 1, ResetAt: &past, WindowSecs: aiInt64(18000)}, now); got != "11:59" {
		t.Fatalf("passed reset = %q", got)
	}
}

func TestAIUsageMetricRowResets(t *testing.T) {
	now := aiTestNow()
	soon := now.Add(3*time.Hour + 15*time.Minute)
	report := aiusage.Report{Entries: []aiusage.Entry{{
		ID: "provider", Status: "ready",
		Metrics: []aiusage.Metric{
			{Percent: 10, ResetAt: &soon, WindowSecs: aiInt64(18000)},
			{Percent: 10},
		},
	}}}
	_, items := aiMenuItems(aiTestView(t, report))
	resetting := aiRow(t, items, "ai:account:0:metric:0")
	if resetting.TrailingDetail != "3h 15m" || resetting.Height != 34 {
		t.Fatalf("resetting metric = %+v", resetting)
	}
	noReset := aiRow(t, items, "ai:account:0:metric:1")
	if noReset.TrailingDetail != "" {
		t.Fatalf("missing reset drew text: %+v", noReset)
	}
}

func TestAIUsageRowsCarryOnlyResetAndPercent(t *testing.T) {
	report := aiTestReport()
	_, items := aiMenuItems(aiTestView(t, report))
	for _, item := range items {
		for _, text := range []string{item.TrailingDetail, item.Label, item.Detail} {
			if strings.Contains(text, "pts ") || strings.Contains(text, "resets") {
				t.Fatalf("derived reset text survived in %q: %+v", item.ID, item)
			}
		}
	}
}

func TestAIUsageShortestWindowSelection(t *testing.T) {
	report := aiusage.Report{Entries: []aiusage.Entry{
		{ID: "monthly-heavy", Status: "ready", Metrics: []aiusage.Metric{
			{Percent: 4, WindowSecs: aiInt64(18000)},
			{Percent: 65, WindowSecs: aiInt64(2592000)},
		}},
		{ID: "rolling-ten", Status: "ready", Metrics: []aiusage.Metric{
			{Percent: 10, WindowSecs: aiInt64(18000)},
		}},
	}}
	entry, ok := aiAutoEntry(report)
	if !ok || entry.ID != "rolling-ten" {
		t.Fatalf("auto account = %+v, want rolling-ten", entry)
	}
	if percent, longPercent, ok := aiBarLabel(report); !ok || percent != 10 || longPercent != -1 {
		t.Fatalf("bar label = (%d, %d, %v), want (10, -1, true)", percent, longPercent, ok)
	}

	single := aiusage.Report{Entries: []aiusage.Entry{report.Entries[0]}}
	if percent, longPercent, ok := aiBarLabel(single); !ok || percent != 4 || longPercent != -1 {
		t.Fatalf("single-account bar = (%d, %d, %v), want (4, -1, true)", percent, longPercent, ok)
	}
	noWindow := aiusage.Report{Entries: []aiusage.Entry{{ID: "nowindow", Status: "ready",
		Metrics: []aiusage.Metric{{Percent: 7}, {Percent: 90}}}}}
	if percent, longPercent, ok := aiBarLabel(noWindow); !ok || percent != 7 || longPercent != 90 {
		t.Fatalf("no-window fallback = (%d, %d, %v), want the first metric 7 and long 90", percent, longPercent, ok)
	}
	order := aiInitialOrder(report)
	if len(order) != 2 || order[0] != "rolling-ten" {
		t.Fatalf("active-first order = %v", order)
	}
}

func TestAIUsageLongWindowZone(t *testing.T) {
	report := aiusage.Report{Entries: []aiusage.Entry{{
		ID: "live", Status: "ready",
		Metrics: []aiusage.Metric{
			{Label: "session", Percent: 8, WindowSecs: aiInt64(18000)},
			{Label: "monthly", Percent: 78},
		},
	}}}
	if percent, longPercent, ok := aiBarLabel(report); !ok || percent != 8 || longPercent != 78 {
		t.Fatalf("bar label = (%d, %d, %v), want (8, 78, true)", percent, longPercent, ok)
	}

	multiple := aiusage.Report{Entries: []aiusage.Entry{{
		ID: "live", Status: "ready",
		Metrics: []aiusage.Metric{
			{Percent: 8, WindowSecs: aiInt64(18000)},
			{Label: "balance", Percent: 40},
			{Label: "monthly", Percent: 90},
		},
	}}}
	if _, longPercent, _ := aiBarLabel(multiple); longPercent != 90 {
		t.Fatalf("long-horizon pick = %d, want the highest no-window metric 90", longPercent)
	}

	// A monthly metric that carries a positive 30-day window is a normal row;
	// only the no-window shape is the long-horizon zone source.
	positive := aiusage.Report{Entries: []aiusage.Entry{{
		ID: "live", Status: "ready",
		Metrics: []aiusage.Metric{
			{Percent: 8, WindowSecs: aiInt64(18000)},
			{Label: "monthly", Percent: 95, WindowSecs: aiInt64(2592000)},
		},
	}}}
	if percent, longPercent, _ := aiBarLabel(positive); percent != 8 || longPercent != -1 {
		t.Fatalf("positive-window monthly = (%d, %d), want (8, -1)", percent, longPercent)
	}

	if longPercent := aiEntryLongPercent(aiusage.Entry{}); longPercent != -1 {
		t.Fatalf("metric-less entry long = %d, want -1", longPercent)
	}
}

func TestAIUsageLongWindowCardZone(t *testing.T) {
	cases := []struct {
		percent      int
		wantWarning  bool
		wantCritical bool
	}{
		{theme.AIUsageWarningUsage - 1, false, false},
		{theme.AIUsageWarningUsage, true, false},
		{theme.AIUsageCriticalUsage - 1, true, false},
		{theme.AIUsageCriticalUsage, false, true},
	}
	for _, tc := range cases {
		report := aiusage.Report{Entries: []aiusage.Entry{{
			ID: "provider", Status: "ready",
			Metrics: []aiusage.Metric{
				{Percent: 4, WindowSecs: aiInt64(18000)},
				{Label: "monthly", Percent: tc.percent},
			},
		}}}
		_, items := aiMenuItems(aiTestView(t, report))
		row := aiRow(t, items, "ai:account:0:metric:1")
		if row.Label != "Monthly" || row.Trailing != fmt.Sprintf("%d%%", tc.percent) {
			t.Fatalf("monthly row = %+v", row)
		}
		if row.DetailWarning != tc.wantWarning || row.DetailCritical != tc.wantCritical {
			t.Fatalf("monthly %d%% zone = warning %v critical %v", tc.percent, row.DetailWarning, row.DetailCritical)
		}
	}
}

func TestAIUsageMetricLabels(t *testing.T) {
	cases := []struct {
		metric aiusage.Metric
		want   string
	}{
		{aiusage.Metric{WindowSecs: aiInt64(18000)}, "Rolling (5h)"},
		{aiusage.Metric{WindowSecs: aiInt64(86400)}, "Rolling (24h)"},
		{aiusage.Metric{WindowSecs: aiInt64(604800)}, "Weekly (7d)"},
		{aiusage.Metric{WindowSecs: aiInt64(2592000)}, "Monthly"},
		{aiusage.Metric{Label: "credits"}, "Credits"},
		{aiusage.Metric{Label: "session", WindowSecs: aiInt64(18000)}, "Rolling (5h)"},
		{aiusage.Metric{Label: "weekly", WindowSecs: aiInt64(604800)}, "Weekly (7d)"},
		{aiusage.Metric{Label: "Rolling (5h)", WindowSecs: aiInt64(18000)}, "Rolling (5h)"},
		{aiusage.Metric{Label: " rolling (5H) ", WindowSecs: aiInt64(18000)}, "Rolling (5h)"},
		{aiusage.Metric{Label: "Monthly", WindowSecs: aiInt64(2592000)}, "Monthly"},
		{aiusage.Metric{Label: "gemini", WindowSecs: aiInt64(18000)}, "Rolling (5h)"},
	}
	for _, tc := range cases {
		if got := aiMetricLabel(tc.metric); got != tc.want {
			t.Fatalf("label = %q, want %q", got, tc.want)
		}
	}
}

func aiAntigravityReport() aiusage.Report {
	return aiusage.Report{Entries: []aiusage.Entry{{
		ID: "antigravity", DisplayName: "Antigravity", Status: "ready",
		Metrics: []aiusage.Metric{
			{Label: "Gemini", Percent: 12, WindowSecs: aiInt64(18000)},
			{Label: "Gemini", Percent: 45, WindowSecs: aiInt64(604800)},
			{Label: "Claude & GPT OSS", Percent: 4, WindowSecs: aiInt64(18000)},
			{Label: "Claude & GPT OSS", Percent: 65, WindowSecs: aiInt64(604800)},
		},
	}}}
}

func TestAIUsagePoolHeadings(t *testing.T) {
	// Antigravity reports its pools as metric labels with the same two windows,
	// so each pool gets one quiet heading and its rows keep only the window.
	_, items := aiMenuItems(aiTestView(t, aiAntigravityReport()))
	want := []struct {
		id      string
		label   string
		heading bool
	}{
		{"ai:account:0:pool:0", "Gemini", true},
		{"ai:account:0:metric:0", "Rolling (5h)", false},
		{"ai:account:0:metric:1", "Weekly (7d)", false},
		{"ai:account:0:pool:1", "Claude & GPT OSS", true},
		{"ai:account:0:metric:2", "Rolling (5h)", false},
		{"ai:account:0:metric:3", "Weekly (7d)", false},
	}
	bodyHeight := int32(0)
	for _, item := range items {
		if strings.HasPrefix(item.ID, "ai:account:0:") {
			bodyHeight += item.Height
		}
		for _, tc := range want {
			if item.ID != tc.id {
				continue
			}
			if item.Label != tc.label || item.Heading != tc.heading {
				t.Fatalf("row %q = %+v, want label %q heading %v", tc.id, item, tc.label, tc.heading)
			}
			if tc.heading && item.Height != aiPoolHeadingHeight {
				t.Fatalf("heading %q height = %d, want %d", tc.label, item.Height, aiPoolHeadingHeight)
			}
		}
	}
	// 66 px fixed (pads, header, gap) + 4 × 34 px rows + 2 × 20 px headings.
	wantBox := aiBoxTopPad + aiHeaderHeight + aiBoxGap + 4*aiMetricHeight + 2*aiPoolHeadingHeight + aiBoxBottomPad
	if bodyHeight != wantBox {
		t.Fatalf("two-pool box height = %d, want %d", bodyHeight, wantBox)
	}

	// A single-pool or generic account grows no heading.
	for _, entry := range aiTestReport().Entries[:3] {
		_, accountItems := aiMenuItems(aiTestView(t, aiusage.Report{Entries: []aiusage.Entry{entry}}))
		for _, item := range accountItems {
			if item.Heading {
				t.Fatalf("account %q grew a pool heading: %+v", entry.ID, item)
			}
		}
	}

	// Codex labels each window once (`Codex 5h`, `Codex weekly`), so those
	// labels are not pools and the rows keep the plain window names.
	codex := aiusage.Report{Entries: []aiusage.Entry{{
		ID: "openai", DisplayName: "Codex", Status: "ready",
		Metrics: []aiusage.Metric{
			{Label: "Codex 5h", Percent: 0, WindowSecs: aiInt64(18000)},
			{Label: "Codex weekly", Percent: 2, WindowSecs: aiInt64(604800)},
		},
	}}}
	_, codexItems := aiMenuItems(aiTestView(t, codex))
	for _, item := range codexItems {
		if item.Heading {
			t.Fatalf("Codex grew a pool heading: %+v", item)
		}
	}
	if rolling := aiRow(t, codexItems, "ai:account:0:metric:0"); rolling.Label != "Rolling (5h)" {
		t.Fatalf("Codex rolling label = %q, want Rolling (5h)", rolling.Label)
	}
	if weekly := aiRow(t, codexItems, "ai:account:0:metric:1"); weekly.Label != "Weekly (7d)" {
		t.Fatalf("Codex weekly label = %q, want Weekly (7d)", weekly.Label)
	}

	// The bar keeps the highest shortest window of the same report.
	if percent, _, ok := aiBarLabel(aiAntigravityReport()); !ok || percent != 12 {
		t.Fatalf("pool report bar label = %d, %v; want 12", percent, ok)
	}
}

func TestAIUsagePoolCardScrollsPastTheCap(t *testing.T) {
	metrics := make([]aiusage.Metric, 0, 14)
	for pool := 0; pool < 7; pool++ {
		label := fmt.Sprintf("Pool %d", pool)
		metrics = append(metrics,
			aiusage.Metric{Label: label, Percent: 10, WindowSecs: aiInt64(18000)},
			aiusage.Metric{Label: label, Percent: 20, WindowSecs: aiInt64(604800)})
	}
	report := aiusage.Report{Entries: []aiusage.Entry{{
		ID: "many", Status: "ready", Metrics: metrics,
	}}}
	_, items := aiMenuItems(aiTestView(t, report))
	body := int32(0)
	headings, rows := 0, 0
	for _, item := range items {
		body += item.Height
		if item.Heading {
			headings++
		}
		if item.Meter {
			rows++
		}
	}
	if body <= theme.AIMenuMaxHeight {
		t.Fatalf("seven-pool body = %d px, want above the %d px cap so the card scrolls", body, theme.AIMenuMaxHeight)
	}
	if headings != 7 || rows != 14 {
		t.Fatalf("seven-pool card = %d headings and %d rows, want 7 and 14", headings, rows)
	}
}

func TestAIUsageThreeProviderCardFitsTheCap(t *testing.T) {
	// The everyday report: Antigravity's two model pools with four metrics,
	// Codex's two windows and OpenCode Go's three windows. One pixel over the
	// 640 px cap would give the card a scrollbar on every open.
	report := aiusage.Report{Entries: []aiusage.Entry{
		{
			ID: "antigravity", DisplayName: "Antigravity", Status: "ready",
			Metrics: []aiusage.Metric{
				{Label: "Gemini", Percent: 12, WindowSecs: aiInt64(18000)},
				{Label: "Claude & GPT OSS", Percent: 30, WindowSecs: aiInt64(18000)},
				{Label: "Gemini", Percent: 42, WindowSecs: aiInt64(604800)},
				{Label: "Claude & GPT OSS", Percent: 8, WindowSecs: aiInt64(604800)},
			},
		},
		{
			ID: "codex", DisplayName: "Codex", Status: "ready",
			Metrics: []aiusage.Metric{
				{Label: "Codex 5h", Percent: 0, WindowSecs: aiInt64(18000)},
				{Label: "Codex weekly", Percent: 2, WindowSecs: aiInt64(604800)},
			},
		},
		{
			ID: "opencode-go", DisplayName: "OpenCode Go", Status: "ready",
			Metrics: []aiusage.Metric{
				{Label: "session", Percent: 5, WindowSecs: aiInt64(18000)},
				{Label: "weekly", Percent: 22, WindowSecs: aiInt64(604800)},
				{Label: "monthly", Percent: 62, WindowSecs: aiInt64(2592000)},
			},
		},
	}}
	_, items := aiMenuItems(aiTestView(t, report))
	body := int32(0)
	for _, item := range items {
		body += item.Height
	}
	if body > theme.AIMenuMaxHeight {
		t.Fatalf("three-provider body = %d px, want at most %d px so no scrollbar appears",
			body, theme.AIMenuMaxHeight)
	}

	// A fourth loaded account pushes the card past the cap again, so it scrolls
	// instead of clipping.
	report.Entries = append(report.Entries, aiusage.Entry{
		ID: "alpha", DisplayName: "Alpha", Status: "ready",
		Metrics: []aiusage.Metric{
			{Label: "session", Percent: 12, WindowSecs: aiInt64(18000)},
			{Label: "weekly", Percent: 45, WindowSecs: aiInt64(604800)},
		},
	})
	_, items = aiMenuItems(aiTestView(t, report))
	body = 0
	for _, item := range items {
		body += item.Height
	}
	if body <= theme.AIMenuMaxHeight {
		t.Fatalf("four-provider body = %d px, want above the %d px cap so the card scrolls",
			body, theme.AIMenuMaxHeight)
	}
}

func TestAIUsageNoTabsOrProviders(t *testing.T) {
	_, items := aiMenuItems(aiTestView(t, aiTestReport()))
	for _, item := range items {
		if strings.HasPrefix(item.ID, "ai:provider") || strings.Contains(item.ID, "tab:") {
			t.Fatalf("a provider or tab row survived: %+v", item)
		}
		if strings.Contains(item.Label, "on bar") {
			t.Fatalf("an on-bar marker survived: %+v", item)
		}
	}
}

func TestAIRefreshCadence(t *testing.T) {
	if aiRefreshTicks != 150 {
		t.Fatalf("refresh cadence = %d ticks, want 150", aiRefreshTicks)
	}
	for _, tick := range []int{0, 1, 149, 151, 299} {
		if aiRefreshTick(tick) {
			t.Fatalf("tick %d triggered the 5-minute refresh", tick)
		}
	}
	for _, tick := range []int{150, 300, 450} {
		if !aiRefreshTick(tick) {
			t.Fatalf("tick %d did not trigger the 5-minute refresh", tick)
		}
	}

	now := aiTestNow()
	if !aiShouldRefreshOnOpen(time.Time{}, time.Time{}, now) {
		t.Fatal("the first card open did not read")
	}
	if aiShouldRefreshOnOpen(now.Add(-59*time.Second), now.Add(-59*time.Second), now) {
		t.Fatal("a card open inside the 60 s floor read again")
	}
	if !aiShouldRefreshOnOpen(now.Add(-60*time.Second), now.Add(-60*time.Second), now) {
		t.Fatal("a card open at the 60 s floor did not read")
	}
	if aiShouldRefreshOnOpen(now.Add(-5*time.Minute), now.Add(-time.Minute), now) {
		t.Fatal("a card open after a failed read retried before the 5-minute tick")
	}
}
