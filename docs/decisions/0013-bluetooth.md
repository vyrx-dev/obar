# 0013 - Bluetooth module

Status: implemented 2026-11-18 on `phase-10.13-bluetooth`, with the PR opened
after the gate. Phase 10.13 in `TODO.md`; research and live facts in
`docs/research/bluetooth.md`; numbers in `PROGRESS.md`. The card in section 3 is
the owner-revised final layout; the 2026-11-13 draft is recorded in the revision
note below it.

Revision 2026-11-18: after the first live card the owner asked for a cleaner,
names-first layout and a header refresh action, so section 3 replaces the
sectioned card with kind glyphs, state words and a scan row that this record
first proposed. Sections 1, 2, 4 and 5 stand as built.

## Context

The owner's Waybar config has no Bluetooth module and the bar is a replica of it,
so Bluetooth is a new owner-requested extra like the AI usage bar. The owner
wants the same thing from a developer bar that Tide, Noctalia and Omarchy offer:
see the radio state at a glance, turn it on, connect a known device, pair a new
one, forget one, and read the battery when the device exposes it. All three
references keep Bluetooth out of the bar text and do the work in a card, and two
of three make the bar icon itself stateful.

The machine has real hardware: one `hci0` adapter (`50:5A:65:C8:AE:80`, powered,
pairable, not discoverable), a connected OnePlus Buds 4 at 30 % battery through
`org.bluez.Battery1`, and an unpaired Xbox gamepad cached in the object tree.
BlueZ 5.87 is running and Noctalia is live as its default pairing agent.

## Decision

### 1. One package, no new dependency

Add `internal/bluetooth` over the `godbus/dbus/v5` already used by UPower,
NetworkManager and the tray. No `bluetoothctl`, `bluez-tools`, `rfkill` call, C
library or new Go module is added.

The client keeps one system-bus connection and a cached snapshot:

- one `GetManagedObjects` at startup (`org.freedesktop.DBus.ObjectManager` at
  `/`), parsing only `org.bluez.Adapter1` at `/org/bluez/hciN` and
  `org.bluez.Device1` + optional `org.bluez.Battery1` below it;
- matches on `InterfacesAdded` / `InterfacesRemoved`, `PropertiesChanged`
  scoped to `/org/bluez`, and `NameOwnerChanged` for `org.bluez`;
- a coalesced update channel, no polling and no timer. The bar icon and an open
  card read the same snapshot, so a closed card costs nothing extra.

A device record holds path, address, `Alias` → `Name` → address, `Icon`,
`Class`, `Paired`, `Bonded`, `Trusted`, `Connected`, `RSSI` (present/absent),
battery percent (present/absent) and the local operation state. Adapter state
holds present, powered, discovering, discoverable, pairable, name and address.
`Paired || Bonded` is what makes a device "known"; mere presence in the object
tree does not, because discovered and cached devices sit there too.

Actions (`SetPowered`, `StartDiscovery`, `StopDiscovery`, `Pair`,
`CancelPairing`, `Connect`, `Disconnect`, `RemoveDevice`, `SetTrusted`) run on a
worker goroutine with a context deadline (30 s pair/connect, 10 s
disconnect/remove, 5 s property writes). One operation per device at a time;
a failure is one log line plus a short card error, never a raw D-Bus string.

### 2. Stateful bar glyph

`internal/modules/bluetooth.go` draws a glyph-only module immediately before
`wifi`, the network pair. It is hidden entirely when no adapter is present (one
log line), so no placeholder or gap is left:

| State | Glyph | Colour |
|---|---|---|
| adapter present, powered off | `U+F00B2` md-bluetooth_off | `#505050` |
| powered on, no device connected | `U+F00AF` md-bluetooth | `#d0d0d0` |
| at least one device connected | `U+F00B1` md-bluetooth_connect | `#d0d0d0` |

13 px CaskaydiaCove Nerd Font glyph, the same face and size the icon-label
branch draws its module glyphs with; all three codepoints and the row glyphs
below were checked against the installed 3.5.0 font with `fc-query`. The module
has its own hit box, opens the card on left click, and joins the no-drag set. It
has no right-click, wheel, text form or middle-click action. This is a
glyph-only module in the same icon set and a deliberate exception to "no icons
except `❄`", consistent with the icon-label branch this phase follows.

### 3. One in-bar card

Reuse the shared menu card and palette exactly as the Wi-Fi card draws them:
460 px wide, capped at 372 px, square, borderless on the bar side and 10 px
inset on its content at that edge. Flat 42 px one-line rows, no section labels.

- header: `bluetooth` + `U+F00AF`, a 28 px refresh button 6 px to the right of
  the title, and the 36x20 power switch bound to `Adapter1.Powered`. The switch
  keeps the card open (`Header.SwitchKeepOpen`), and the refresh button is a
  KeepOpen action too; Wi-Fi's header switch is unchanged;
- refresh button: starts or stops discovery and does not close the card. It spins
  only while BlueZ reports `Discovering`, with no fake minimum: a smooth 270° arc
  (7.5 px radius, 1.8 px stroke, anti-aliased, one turn per 850 ms) drawn per
  frame while the card is open and discovering, and the static `U+F0450` glyph
  otherwise. There is no frame loop and no timer while the card is closed;
- rows: one line, the device name only, with the kind glyph in the icon column
  (headphones `U+F02CB`, headset `U+F02CE`, earbuds `U+F184F`, speaker
  `U+F04C3`, keyboard `U+F030C`, mouse `U+F037D`, gamepad `U+F0297`, phone
  `U+F011C`, computer `U+F0322`, fallback `U+F00AF`). Connected devices come
  first with a trailing tick `U+F00C`; battery is a compact right-aligned `NN%`
  where `Battery1` exists, never a `--`; the forget icon `U+F1F8` appears on
  known rows only, behind `forget this device?`. No second line, no state word,
  and no address for a named device;
- row click is the single action: disconnect when connected, connect when
  `Paired || Bonded`, pair when available. A pending operation is the row's
  trailing text (`pairing…`, `connecting…`, `disconnecting…`) and disables only
  that row; the card stays open through every action;
- nameless nearby devices collapse behind one `show N unnamed devices` row with
  a chevron. Expanding it replaces that row with `hide unnamed devices` plus the
  address rows, so an unnamed device stays reachable and pairable; hiding them
  outright would make them unpairable.

A device is named only when BlueZ's resolved name is not its address (ignoring
`:` versus `-`); the merge prefers a non-address `Alias`, else a non-empty
`Name`, else the address. Connected or paired address-only devices still appear.
Battery is shown only where BlueZ exposes `Battery1`; RSSI and signal percent
were dropped from the card with the sectioned layout.

States: adapter missing → the module and card do not exist; powered off → one
static `bluetooth is off` row and a live switch; discovering with no devices →
one static `no devices found` row; a failed action → one critical row plus one
log line. No dialog, toast, TUI or external launcher.

Forget disconnects first when the device is connected, then `RemoveDevice`,
matching the Wi-Fi card's forget and Omarchy. After a successful pair, set
`Trusted = true` then `Connect`, matching all three references; trust is not a
separate UI toggle in v1. Live evidence: card x=1323 y=28, 460x93 with one
connected row; 460x129 collapsed and 460x301 expanded for the unnamed devices;
screenshots `docs/reference/phase10.13-bluetooth-*.png`.

### 4. Pairing is card-scoped

Obar exports `org.bluez.Agent1` at `/org/obar/BluetoothAgent` with capability
`KeyboardDisplay` and calls `AgentManager1.RegisterAgent` when the card opens.
The agent runs on its own bus connection, so a hung pairing call cannot stall the
shared BlueZ client; `RegisterAgent` and `UnregisterAgent` use a 5 s
`CallWithContext`, and one pending request is held at a time with accept/reject
channels. It **never calls `RequestDefaultAgent`**, unregisters on close, and
rejects a pending request with `org.bluez.Error.Canceled` when the card closes
(or on `Cancel`); closing also calls `CancelPairing` on the device and stops
discovery if obar started it.

The agent maps BlueZ's requests onto the two existing compact sub-cards:

- `RequestConfirmation`, `RequestAuthorization` → confirm `pair with <name>?`,
  with the 6-digit code as the detail line;
- `RequestPinCode`, `RequestPasskey` → the existing prompt with an unmasked
  numeric field (6 digits for a passkey, up to 16 for a PIN);
- `DisplayPinCode`, `DisplayPasskey` → a code line with the entered count and a
  single close/cancel;
- `AuthorizeService` → confirm `allow <service>?`, naming the common audio/HID
  services from a small constant map and `this service` otherwise; no UUID
  table, no per-service policy;
- `Release` / `Cancel` clear the pending request.

Nothing is auto-accepted. A pairing runs only while the card is open and only
after a click on a row, so an inbound pairing never opens an obar surface. The
compact prompt/confirm gain one optional detail/code line and an unmasked input
mode; the outer card style, palette and motion do not change.

On this machine Noctalia is the default agent. A non-default obar agent may
therefore not receive the confirmation request for a pair obar starts; the card
must then show the device in its `pairing…` state without inventing a prompt,
and the live check in Phase 10.13 decides whether that is acceptable or whether
the owner approves a different coexistence rule. Taking the default agent and
releasing it again is **not** part of this design because it can leave Noctalia
without a default agent until it re-registers.

### 5. Scan ownership

`Discovering` is adapter-global. Obar records whether it started the scan. On
open, an already-running scan shows on the spinning refresh arc but is not owned,
and closing the card leaves it alone. A scan obar started is stopped on close and
when `Discovering` turns false. No auto-stop timer is added: the card lifetime
bounds it, and the refresh button stops it sooner. If a one-shot timeout is
wanted later, it runs only while the card is open.

### 6. Failure, performance and scope

- No BlueZ or no adapter: the module is hidden, the rest of the bar is
  unchanged, one log line per distinct failure.
- Closed card: no agent registration, no discovery, no timer, no extra
  connection beyond the client's one system-bus link. The icon repaints only on
  an adapter or device property change.
- One popup at a time via the existing `closeMenus`; the card opens on the
  clicked output and every output draws the same glyph from the same snapshot.
- No `layout.json` field, no new config file, no persisted selection. The Phase
  13 editor and the Phase 14 icon list are untouched.
- Out of scope: OBEX/file transfer, tethering/PAN/NetworkServer, codec and
  profile selection, device rename, per-device auto-connect policy, connection
  notifications, a discoverable/pairable switch, UPower battery fallback,
  explicit audio-sink switching (WirePlumber already does it on this host), and
  rfkill persistence of the off state.

## Alternatives considered

- **Shell out to `bluetoothctl`** (Omarchy's helper scripts). Rejected: pairing
  needs an interactive agent, the output has to be parsed, and there is no
  signal stream; obar already links godbus and every other module is a direct
  D-Bus client. `bluetoothctl` also owns its own agent, which would collide with
  Noctalia's more visibly than a scoped one.
- **Use Noctalia's agent and only drive BlueZ.** Rejected as the primary design:
  the bar cannot guarantee a confirmation UI for a pair started from its own
  card, and it would couple obar to another shell being present.
- **`RequestDefaultAgent` while the card is open.** Rejected: it steals pairing
  prompts from Noctalia and can leave no default agent after close.
- **Poll `GetManagedObjects` on the 2 s tick.** Rejected: BlueZ already emits
  `InterfacesAdded`/`Removed` and `PropertiesChanged`; polling would break the
  idle contract and add work for a closed card.
- **A pinned current block like Wi-Fi.** Rejected: connected devices are already
  the first section, and repeating one would duplicate a row. The Wi-Fi block
  exists because the current network is special and not repeated in its list.
- **Copy Tide's toast and Noctalia's auto-reconnect/notification settings.**
  Rejected: the owner asked for a bar module and a card, not island toasts or a
  second policy layer. Trust is set automatically, as all three do.

## Consequences and open questions

- Implemented as `internal/bluetooth` (client and `agent.go`),
  `internal/modules/bluetooth.go`, `cmd/obar/bluetooth.go` plus their tests;
  no new Go dependency, and BlueZ stays an optional runtime dependency
  (`DEPENDENCIES.md`). A missing BlueZ or adapter hides the module, and
  `NameOwnerChanged` recovers it when BlueZ returns.
- `AGENTS.md` records the glyph states, the final card, the right-chain slot and
  the agent rule; `PROGRESS.md` records the decision log, the ledger row and the
  known issues. Ledger: 23.33 MB, 0.18 % idle CPU, 11 ticks, 2,614 context
  switches, 15 threads, an 11.62 MB binary and a 162.835 ms first frame; ten
  open/close cycles grew VmRSS by 344 kB and flattened from cycle 6.
- Live checks on 2026-11-18: the three glyph states on the real adapter and
  Buds, the card, scan start/stop (`Discovering: no` within about 2 s of close),
  the unnamed expand/collapse, and Escape after each. Pairing, forgetting,
  connecting and the power toggle were **not** exercised on the owner's adapter;
  the private-bus fake `org.bluez` covers those paths.
- Open: BlueZ routes a confirmation to Noctalia's default agent on this host, so
  a pair obar starts may show no prompt in obar; obar will not take the default.
  Also open whether "off" should survive a reboot (an rfkill path), whether a
  discoverable toggle is wanted, and whether the available list's churn needs a
  stable sort. There is no `layout.json` field and no persisted selection.
- The phase's ordering note is superseded: it ran after the merged icon labels
  (PR #37) and before 10.9 clock calendar, not after 10.9.
