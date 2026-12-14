package main

import (
	"fmt"
	"strconv"
	"time"

	"github.com/vyrx-dev/obar/internal/lastupdate"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/modules"
	"github.com/vyrx-dev/obar/internal/nixupdate"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// The card is strictly read-only: every row is static, there is no copy row and
// no shell action, and a closed card owns no reads or timers.
const (
	updateDistroID              = "updates:distro"
	updateLastID                = "updates:last"
	updateHeroPendingID         = "updates:hero:pending"
	updateGenerationID          = "updates:generations"
	updateGenerationRowIDPrefix = "updates:generation:"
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

// updateNixMenuItems is the NixOS card: an unboxed identity and nixpkgs
// revision timestamp pinned above a smoothly scrolling generation list. The
// revision timestamp is distinct from each generation's creation date. The
// relative day age is deliberately absent; the bar module already shows it.
func updateNixMenuItems(detail nixupdate.Detail, now time.Time, faces *render.FaceSet) (menu.Header, []menu.Item) {
	status := detail.Status
	items := []menu.Item{{Spacer: true, Height: 6, Pinned: true}}

	name := "NixOS"
	if detail.Release != "" {
		name += " " + detail.Release
	}
	warn := status.Class() == nixupdate.ClassWarning
	crit := status.Class() == nixupdate.ClassCritical
	items = append(items, updateIdentityAndDateRows(
		updateMenuIcon(faces, lastupdate.Distro{ID: "nixos", Family: lastupdate.FamilyNixOS}),
		name, nixUpdateDateLabel(detail), detail.LastUpdate, status.Missing, warn, crit, true)...)

	if status.RebuildPending {
		items = append(items, menu.Item{
			ID:            updateHeroPendingID,
			Label:         "rebuild pending",
			Trailing:      "●",
			Height:        20,
			Static:        true,
			Pinned:        true,
			DetailWarning: true,
		})
	}

	if len(detail.Generations) > 0 {
		items = append(items, menu.Item{Separator: true, Height: 9, Pinned: true})
		items = append(items, menu.Item{
			ID:       updateGenerationID,
			Label:    "generations",
			Trailing: strconv.Itoa(detail.GenerationCount),
			Heading:  true,
			Static:   true,
			Pinned:   true,
			Height:   20,
		})
		for _, generation := range detail.Generations {
			items = append(items, updateGenerationRow(generation, now))
		}
	}

	items = append(items, menu.Item{Spacer: true, Height: 6})
	return menu.Header{}, items
}

// nixUpdateDateLabel names where the NixOS card's date row came from.
func nixUpdateDateLabel(detail nixupdate.Detail) string {
	switch {
	case detail.Status.Missing:
		return "nixpkgs"
	case detail.RunningRev != "":
		return "nixpkgs revision"
	case detail.UsingLockMtime:
		return "flake.lock modified"
	default:
		return "locked nixpkgs"
	}
}

// updateIdentityAndDateRows is the shared top of both update cards: one distro
// identity line and one exact timestamp line. The day age is never repeated
// here because the bar module already carries it.
func updateIdentityAndDateRows(icon rune, distroName, dateLabel string, date time.Time, missing bool, warn, crit, pinned bool) []menu.Item {
	identity := menu.Item{
		ID:        updateDistroID,
		Label:     distroName,
		Icon:      icon,
		TightIcon: true,
		Height:    24,
		Static:    true,
		Pinned:    pinned,
	}

	last := menu.Item{
		ID:     updateLastID,
		Label:  dateLabel,
		Height: 20,
		Static: true,
		Pinned: pinned,
	}
	if missing || date.IsZero() {
		last.Trailing = "unavailable"
	} else {
		last.Trailing = date.Format("Jan 2, 2006")
	}
	if warn {
		last.DetailWarning = true
	}
	if crit {
		last.DetailCritical = true
	}
	return []menu.Item{identity, last}
}

// updateGenerationRow is one quiet generation line: the number, a small dot on
// the running generation, and the date its numbered profile link was created.
func updateGenerationRow(generation nixupdate.Generation, now time.Time) menu.Item {
	row := menu.Item{
		ID:             updateGenerationRowIDPrefix + strconv.Itoa(generation.Number),
		Label:          fmt.Sprintf("#%d", generation.Number),
		Trailing:       updateGenerationDate(generation.Date, now),
		LeadingDotSlot: true,
		Height:         22,
		Static:         true,
	}
	if generation.Current {
		row.Label = fmt.Sprintf("#%d  current", generation.Number)
		row.LeadingDot = theme.ActiveGreen
	} else {
		row.Disabled = true
	}
	return row
}

// updateGenerationDate drops the year for the current year and keeps it for an
// older generation, so the row stays exact without clutter.
func updateGenerationDate(date time.Time, now time.Time) string {
	if date.IsZero() {
		return ""
	}
	if date.Year() != now.Year() {
		return date.Format("Jan 2, 2006")
	}
	return date.Format("Jan 2")
}

// compactUpdateMenuItems is the clean, ultra-compact card for every non-NixOS
// distribution: one identity row and one exact date row.
func compactUpdateMenuItems(detail lastupdate.Detail, faces *render.FaceSet) []menu.Item {
	status := detail.Status
	name := status.Distro.DisplayName
	if name == "" {
		name = "Linux"
	}
	warn, crit := false, false
	if !status.Missing {
		warn = status.Class() == lastupdate.ClassWarning
		crit = status.Class() == lastupdate.ClassCritical
	}
	rows := []menu.Item{{Spacer: true, Height: 6}}
	rows = append(rows, updateIdentityAndDateRows(
		updateMenuIcon(faces, status.Distro),
		name, "last updated", status.LastUpdate, status.Missing, warn, crit, false)...)
	if status.Missing || status.LastUpdate.IsZero() {
		rows[2].Label = "last update unavailable"
		rows[2].Trailing = ""
	}
	rows = append(rows, menu.Item{Spacer: true, Height: 6})
	return rows
}
