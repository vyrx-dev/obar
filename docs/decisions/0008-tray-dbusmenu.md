# 0008: Tray application menus render in the bar

Date: 2026-11-12
Status: implemented on `phase-10.5-tray-dbusmenu`, awaiting review

## Context

Phase 9's tray delegates a right click to the item's `ContextMenu` method and
the application draws its own popup. On Wayland that popup may be an XDG
surface, an X11 window or nothing at all, and it never matches the bar's card.
The Phase 10.5 brief is to render the application's
`com.canonical.dbusmenu` in the existing in-bar card, with the same palette,
morph and behaviour as the Wi-Fi and battery cards.

## Decision

- **One dbusmenu session per open card.** `internal/tray/dbusmenu.go` opens a
  second session-bus connection when a menu is requested and closes it when the
  card closes, the app disappears or the click is sent. Its signal match is
  scoped to the item's sender (unique owner name when known), the `Menu` object
  path and `com.canonical.dbusmenu`; it can never collide with the tray's item
  refresh loop.
- **Read full, then patch.** `AboutToShow(0)` then one `GetLayout(0, -1, [])`
  produces the decoded tree. `LayoutUpdated` refetches the affected parent's
  subtree (falling back to a full read for an unknown parent) and dedupes by
  revision, while `ItemsPropertiesUpdated` patches rows in place and re-reads
  invalidated properties with `GetGroupProperties`. All reads happen on the
  session's watch goroutine, never on the Wayland dispatch path, with 2 s
  per-call timeouts.
- **Lazy submenus load before the page is presented.** Opening a submenu calls
  `AboutToShow(id)`; when its `needUpdate` reply is true, or the parent has no
  cached visible children, the watch goroutine fetches that parent's layout and
  splices it in before firing an update. The card shows the inline Back row plus
  a disabled `loading…` row until then, so the parent rows are never presented
  as the submenu. A page whose parent disappears on an update falls back to the
  root; a card with no rows at all closes.
- **Submenus stay in one card.** The generic menu gains separator rows, check
  and radio glyphs, a submenu chevron and a Back row; `main` keeps a stack of
  node IDs and calls `SetItems` for a child page. The card height changes in
  place, there is no second surface, and the parent stack survives only while
  the card is open.
- **Text-only v1.** `icon-name` and `icon-data` are parsed and preserved but not
  drawn. This keeps the phase free of an image decoder and a new cache; text,
  separators, toggles and the chevron are enough for both live apps.
- **Selection sends `Event` and closes.** Action rows stay open until the main
  loop has queued the click on the still-connected session, then the card
  closes; submenu and Back rows keep it open. Opening never sends an `Event`.
  The session sends `clicked`, `int32(0)` and a timestamp, then closes itself.
- **Fallback is exactly one `ContextMenu`.** A missing `Menu`, a `GetLayout`
  error, a short reply or an empty visible tree asks the item to show its own
  menu once, with the original click coordinates. The fallback is skipped when
  another card opened while the read was in flight, so an application popup can
  never cover a card.
- **Bounds and cleanup.** The decoder caps depth at 8 and rows at 200. Clicks
  and menu reads add no timer; the only wakeups are the two dbusmenu signals.
  Outside click, Escape, a second tray click, a bar drag, an edge change, an
  output removal or shutdown closes the card and the session.
- **Escape closes any card.** The menu keyboard handler now dismisses a card on
  Escape when no password prompt is open, matching the "Escape or outside
  click" rule; previously Escape only worked inside the Wi-Fi prompt.

## Consequences

- The bar owns the menu surface and its look. Applications with dbusmenu work
  even when their native popup would not appear under niri.
- A provider that only supports `ContextMenu` still works through the fallback.
- The tray now opens a short-lived bus connection per menu. Idle cost is
  unchanged because a closed card owns no connection.
- Icon columns in application menus are blank in v1, so checkmarks and radio
  marks are drawn as Nerd Font glyphs in the leading column and item icons are
  not shown. Inline PNG payloads are kept only as opaque data.
- The card shows one page at a time; opening a submenu collapses the top-level
  rows rather than keeping them visible beside it. This follows Tide's card
  shape and keeps the 260 px width readable.
- Deeply nested or huge menus are truncated. A provider that changes its tree
  without emitting either signal leaves the open card showing the last read.
- There is no keyboard navigation inside an application menu yet: pointer
  selection, scrolling, Back and Escape only.
