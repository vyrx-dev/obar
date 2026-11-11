# dbusmenu research (Phase 10.5)

The protocol facts and live observations behind the in-bar tray menu. Sources:
the `com.canonical.dbusmenu` specification (v0.4, also shipped as the
`dbusmenu` D-Bus interface), the two live items on this machine, and the fake
provider in `internal/tray/dbusmenu_integration_test.go`.

## Where the menu lives

A StatusNotifierItem exposes its application menu as the `Menu` object-path
property. `Menu` is read from the same `GetAll` snapshot as `Id`, `IconName`
and the rest (`internal/tray/item.go`). Every live menu is served on the item's
own session-bus name, so the sender, path and interface form a tight match:

- KDE Connect: name `:1.35`, `Menu` `/MenuBar`, menu version 2.
- Vesktop: name `org.freedesktop.StatusNotifierItem-<pid>-1` (owner `:1.161` at
  the time of writing), `Menu` `/com/canonical/dbusmenu`, menu version 3.

An item can set `ItemIsMenu=true` when a *left* click should show the menu
instead of activating. Neither live item does.

## Methods

| Method | Signature | Reply | Use |
|---|---|---|---|
| `AboutToShow` | `i parent` | `b needUpdate` | Tells a lazy provider that the menu (or submenu) is about to be shown. |
| `GetLayout` | `i parent, i depth, as propertyNames` | `u revision, (ia{sv}av) layout` | `depth -1` returns the whole subtree. |
| `GetGroupProperties` | `ai ids, as propertyNames` | `a(ia{sv})` | Targeted property read; absent properties mean defaults. |
| `Event` | `i id, s event, v data, u timestamp` | none | `clicked` on a real user click. |

`GetLayout`'s layout struct is `(id, properties, children)` where `children` is
`av` of further layout structs. godbus decodes a struct as `[]any` (id, map,
children) and `av` as `[]dbus.Variant`, so the decoder walks
`variant.Value().([]any)` recursively. `GetGroupProperties` decodes as
`[][]any`, one `{id, map}` per node.

`Event` must only be sent for a real user click. Opening the card, hovering,
scrolling and focusing send nothing. The `data` argument is a variant; the
spec suggests the value the widget uses, and every live provider ignores it.
obar sends `int32(0)`, matching common hosts, with `uint32(now)` as timestamp.

## Properties

| Key | Type | Default | Meaning |
|---|---|---|---|
| `label` | `s` | `""` | Visible text; may contain a GTK mnemonic underscore. |
| `type` | `s` | `standard` | `standard` or `separator`. |
| `enabled` | `b` | `true` | Disabled rows stay visible, dim and non-interactive. |
| `visible` | `b` | `true` | A hidden row and its whole subtree disappear. |
| `toggle-type` | `s` | none | `checkmark` or `radio`. |
| `toggle-state` | `i` | `0` | 0 off, 1 on, 2 indeterminate. |
| `children-display` | `s` | none | `submenu` marks a nested menu. |
| `icon-name` | `s` | none | Named icon; parsed but not drawn in v1. |
| `icon-data` | `(iiay)` | none | Inline pixmap; kept as an opaque value, never decoded in v1. |

Mnemonics: a single `_` marks the accelerator character and is removed from the
label; `__` is a literal underscore. `_Open app` shows `Open app`, `CMF_` shows
`CMF`, `a__b` shows `a_b`.

Hidden filtering is applied to the visible children list, not to the decode:
`internal/tray.MenuSession.Items` skips a node whose `visible` is false, so its
subtree never appears even when a later property patch would show it again.
Disabled rows survive, and the menu card already draws them in the secondary
colour and ignores clicks.

## Signals

- `LayoutUpdated(u revision, i parent)` — the subtree under `parent` changed.
  The client dedupes by revision when the provider increments it; a provider
  that always reports revision 0 is still refetched on every signal.
- `ItemsPropertiesUpdated(a(ia{sv}) changed, a(ias) invalidated)` — property
  patches. Changed rows are patched in place; invalidated rows are re-read with
  `GetGroupProperties` for the listed ids.

Both signals are scoped to the item's sender, the `Menu` object path and
`com.canonical.dbusmenu` on a dedicated connection, so they never reach the
tray's `NameOwnerChanged`/unit-refresh loop. A signal from another sender or
another object path is ignored (covered by
`TestDBusMenuScopedSignalsIgnoreOtherSenders`).

## Live observations

- **KDE Connect** returned revision **31** with root 0: node 15 `Open app`, node
  16 `CMF ` (children-display `submenu`, icon `smartphonedisconnected` and an
  inline PNG in `icon-data`). The CMF submenu carried a disabled
  `Battery: 41%`, a disabled `Unknown | ~75%`, a separator, `Browse device`,
  `Send clipboard`, `Ring device`, `Send files` and `SMS Messages…`. The exact
  rows follow the phone's state; an earlier state of the same app had only
  `Open app` and the CMF submenu.
- **Vesktop** exposed a flat menu: `Open`, `About`, `Repair Vencord`,
  `Reset Vesktop`, a separator, `Restart`, `Quit`. It has no icons.
- `AboutToShow(0)` returned `false` for both and did not change the layout, but
  it is called anyway because lazy providers depend on it. A submenu open calls
  `AboutToShow(id)`; a `true` reply refetches that parent, and a parent with no
  cached visible children is fetched even when the reply is `false`. The card
  shows Back plus a disabled `loading…` row until the fetched rows arrive, so a
  stale parent page is never shown as the submenu. A page whose parent vanished
  on an update falls back to the root.
- KDE Connect labels arrive with a trailing mnemonic underscore (`CMF `), so
  the decoder must strip it or the card would reserve a phantom character.
- Icons are real and available (`icon-name` and inline `icon-data`), but the
  bar stays text-only in v1: no rasteriser, no decode and no extra cache.
- A direct `gdbus` `GetLayout` against Vesktop later returned
  `org.freedesktop.DBus.Error.Failed: error occurred in GetLayout`, while
  obar's own call at the same time still produced the seven-row card. Provider
  errors are therefore not hypothetical; the fallback exists for that reason.
- Right-clicking the icon opens the card at the icon; left-click still sends
  `Activate`. A left click on a temporary fake item was observed with
  `dbus-monitor` as `Activate(1910, 14)` in surface-local logical pixels.

## Bounds and failure behaviour

The live trees are tiny (2-10 nodes, two levels). A malformed or malicious
provider could return a deep or huge tree, so the decoder caps depth at 8 and
total decoded nodes at 200; deeper children are dropped rather than followed.
A duplicate node ID is kept once and its repeated subtree is skipped, which
also bounds a cyclic-looking layout.

Per-call timeout is 2 s. A missing `Menu` property, a `GetLayout` error, a short
reply or a layout with no visible rows all lead to exactly one
`ContextMenu(x, y)` fallback and no card. If a different card opened while the
read was in flight, the fallback is cancelled so an application popup can never
cover it.
