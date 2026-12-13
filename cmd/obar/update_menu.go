package main

import (
	"fmt"
	"time"

	"github.com/vyrx-dev/obar/internal/lastupdate"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/modules"
	"github.com/vyrx-dev/obar/internal/nixupdate"
	"github.com/vyrx-dev/obar/internal/render"
)

// The card is strictly read-only: every row is static, there is no copy row and
// no shell action, and a closed card owns no reads or timers.
const (
	updateHeroReleaseID = "updates:hero:release"
	updateHeroDaysID    = "updates:hero:days"
	updateHeroPendingID = "updates:hero:pending"
	updateGenerationID  = "updates:generations"
	updateDistroID      = "updates:distro"
	updateLastID        = "updates:last"
)

// updateMenuItems picks the detailed NixOS card or the compact universal card.
// faces is optional so a test can build the card without loading a font; the
// production caller passes it so the icon honours the distro fallback chain.
func updateMenuItems(detail lastupdate.Detail, now time.Time, faces ...*render.FaceSet) (menu.Header, []menu.Item) {
	var faceSet *render.FaceSet
	if len(faces) > 0 {
		faceSet = faces[0]
	}
	if detail.Nix != nil {
		return updateNixMenuItems(*detail.Nix, now, faceSet)
	}
	return menu.Header{}, compactUpdateMenuItems(detail, faceSet)
}

func updateMenuIcon(faces *render.FaceSet, distro lastupdate.Distro) rune {
	if faces == nil {
		return modules.DistroGlyph(distro)
	}
	return modules.UpdateIcon(faces, distro)
}

// updateNixMenuItems keeps the NixOS card: a frosted status box, a hairline and
// one generation line. The old flake-input list is deliberately gone because
// upstream input commit dates are misleading after `nix flake update`.
func updateNixMenuItems(detail nixupdate.Detail, now time.Time, faces *render.FaceSet) (menu.Header, []menu.Item) {
	items := []menu.Item{{Spacer: true, Height: 6}}
	items = append(items, updateNixStatusRows(detail, faces)...)
	if detail.GenerationCount > 0 {
		items = append(items, menu.Item{Separator: true, Height: 9})
		items = append(items, updateGenerationRow(detail))
	}
	items = append(items, menu.Item{Spacer: true, Height: 6})
	return menu.Header{}, items
}

// updateNixStatusRows draws the hero box. The accent rail marks a current
// system whose nixpkgs input is inside the OK window; a warning, a missing lock
// or a pending rebuild keeps the plain frosted pane.
func updateNixStatusRows(detail nixupdate.Detail, faces *render.FaceSet) []menu.Item {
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
		ID:        updateHeroReleaseID,
		Label:     release,
		Trailing:  generation,
		Icon:      updateMenuIcon(faces, lastupdate.Distro{ID: "nixos", Family: lastupdate.FamilyNixOS}),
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
		ID:       updateHeroDaysID,
		Label:    label,
		Trailing: updateDayText(status),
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
			ID:            updateHeroPendingID,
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

// updateDayText is the compact age shown beside the running revision.
func updateDayText(status nixupdate.Status) string {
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

// updateGenerationRow is one quiet metadata line: how many system generations
// are kept and when the active one was built.
func updateGenerationRow(detail nixupdate.Detail) menu.Item {
	trailing := fmt.Sprintf("%d kept", detail.GenerationCount)
	if !detail.LastRebuild.IsZero() {
		trailing += " · " + detail.LastRebuild.Format("Jan 2")
	}
	return menu.Item{
		ID:       updateGenerationID,
		Label:    "generations",
		Trailing: trailing,
		Height:   24,
		Static:   true,
	}
}

// compactUpdateMenuItems is the clean, ultra-compact card for every non-NixOS
// distribution: one identity row with the age and one date row.
func compactUpdateMenuItems(detail lastupdate.Detail, faces *render.FaceSet) []menu.Item {
	status := detail.Status
	name := status.Distro.DisplayName
	if name == "" {
		name = "Linux"
	}
	identity := menu.Item{
		ID:        updateDistroID,
		Label:     name,
		Trailing:  updateAgeText(status),
		Icon:      updateMenuIcon(faces, status.Distro),
		TightIcon: true,
		Height:    28,
		Static:    true,
	}
	if !status.Missing {
		switch status.Class() {
		case lastupdate.ClassWarning:
			identity.DetailWarning = true
		case lastupdate.ClassCritical:
			identity.DetailCritical = true
		}
	}

	last := menu.Item{
		ID:     updateLastID,
		Label:  "last updated",
		Height: 22,
		Static: true,
	}
	if status.Missing || status.LastUpdate.IsZero() {
		last.Label = "last update unavailable"
	} else {
		last.Trailing = status.LastUpdate.Format("Jan 2, 2006")
	}

	return []menu.Item{
		{Spacer: true, Height: 6},
		identity,
		last,
		{Spacer: true, Height: 6},
	}
}

// updateAgeText renders the compact "today", "3d ago" or "--" trailing label.
// Missing is never guessed as zero days.
func updateAgeText(status lastupdate.Status) string {
	if status.Missing {
		return "--"
	}
	switch {
	case status.Days <= 0:
		return "today"
	case status.Days == 1:
		return "1d ago"
	default:
		return fmt.Sprintf("%dd ago", status.Days)
	}
}
