package main

import (
	"fmt"
	"time"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/nixupdate"
)

// nixMenuIcon is the Nix logo from the Nerd Font private-use area, the same
// U+F2DC the bar module draws.
const nixMenuIcon rune = '\uf2dc'

// The card is strictly read-only: every row is static, there is no copy row and
// no shell action, and a closed card owns no reads or timers.
const (
	nixHeroReleaseID = "nix:hero:release"
	nixHeroDaysID    = "nix:hero:days"
	nixHeroPendingID = "nix:hero:pending"
	nixGenerationID  = "nix:generations"
	nixInputsHeadID  = "nix:inputs:heading"
)

// nixMenuItems builds the compact Nix card: a frosted status box, a hairline,
// one generation line and the flake inputs, oldest first. detail is read on
// demand when the card opens.
func nixMenuItems(detail nixupdate.Detail, now time.Time) (menu.Header, []menu.Item) {
	items := []menu.Item{{Spacer: true, Height: 6}}
	items = append(items, nixStatusRows(detail)...)
	items = append(items, menu.Item{Separator: true, Height: 9})
	if detail.GenerationCount > 0 {
		items = append(items, nixGenerationRow(detail))
	}
	if len(detail.Inputs) > 0 {
		items = append(items, nixInputRows(detail, now)...)
	}
	items = append(items, menu.Item{Spacer: true, Height: 6})
	return menu.Header{}, items
}

// nixStatusRows draws the hero box. The accent rail marks a current system
// whose nixpkgs input is inside the OK window; a warning, a missing lock or a
// pending rebuild keeps the plain frosted pane.
func nixStatusRows(detail nixupdate.Detail) []menu.Item {
	status := detail.Status
	accent := !status.Missing && status.Class() == nixupdate.ClassOK && !status.RebuildPending

	release := "NixOS"
	if detail.Release != "" {
		release += " " + detail.Release
	}
	generation := ""
	if detail.Generation > 0 {
		generation = fmt.Sprintf("gen #%d", detail.Generation)
	}
	rows := []menu.Item{{
		ID:        nixHeroReleaseID,
		Label:     release,
		Trailing:  generation,
		Icon:      nixMenuIcon,
		TightIcon: true,
		Height:    24,
		Static:    true,
		Box:       true,
		BoxStart:  true,
		BoxAccent: accent,
	}}

	label := "flake.lock"
	if detail.RunningRev != "" {
		label = "nixpkgs " + detail.RunningRev
	}
	days := menu.Item{
		ID:       nixHeroDaysID,
		Label:    label,
		Trailing: nixDayText(status),
		Height:   20,
		Static:   true,
		Box:      true,
	}
	switch status.Class() {
	case nixupdate.ClassWarning:
		days.DetailWarning = true
	case nixupdate.ClassCritical:
		days.DetailCritical = true
	}
	rows = append(rows, days)

	if status.RebuildPending {
		pending := menu.Item{
			ID:            nixHeroPendingID,
			Label:         "rebuild pending",
			Trailing:      "locked " + detail.LockedRev,
			Height:        20,
			Static:        true,
			Box:           true,
			DetailWarning: true,
		}
		if detail.LockedRev == "" {
			pending.Trailing = ""
		}
		rows = append(rows, pending)
	}
	rows[len(rows)-1].BoxEnd = true
	return rows
}

// nixDayText is the compact age shown beside the running revision.
func nixDayText(status nixupdate.Status) string {
	switch {
	case status.Missing:
		return "missing"
	case status.Days <= 0:
		return "today"
	case status.Days == 1:
		return "1d ago"
	default:
		return fmt.Sprintf("%dd ago", status.Days)
	}
}

// nixGenerationRow is one quiet metadata line: how many system generations are
// kept and when the active one was built.
func nixGenerationRow(detail nixupdate.Detail) menu.Item {
	trailing := fmt.Sprintf("%d kept", detail.GenerationCount)
	if !detail.LastRebuild.IsZero() {
		trailing += " · " + detail.LastRebuild.Format("Jan 2")
	}
	return menu.Item{
		ID:       nixGenerationID,
		Label:    "generations",
		Trailing: trailing,
		Height:   24,
		Static:   true,
	}
}

// nixInputRows draws the flake-input section: a quiet heading with the total
// count and at most four oldest-first input rows.
func nixInputRows(detail nixupdate.Detail, now time.Time) []menu.Item {
	heading := menu.Item{
		ID:      nixInputsHeadID,
		Label:   "flake inputs",
		Height:  20,
		Static:  true,
		Heading: true,
	}
	if detail.TotalInputs > 4 {
		heading.Trailing = fmt.Sprintf("%d total", detail.TotalInputs)
	}
	rows := []menu.Item{heading}

	limit := len(detail.Inputs)
	if limit > 4 {
		limit = 4
	}
	for _, input := range detail.Inputs[:limit] {
		rows = append(rows, menu.Item{
			ID:       "nix:input:" + input.Name,
			Label:    input.Name,
			Trailing: nixInputAge(input, now),
			Height:   24,
			Static:   true,
		})
	}
	return rows
}

// nixInputAge prefers the timestamp over the precomputed day count so the row
// stays correct if the card is rebuilt with a newer now.
func nixInputAge(input nixupdate.InputInfo, now time.Time) string {
	days := input.Days
	if !input.LastModified.IsZero() {
		days = int(now.Sub(input.LastModified) / (24 * time.Hour))
	}
	if days <= 0 {
		return "today"
	}
	return fmt.Sprintf("%dd", days)
}
