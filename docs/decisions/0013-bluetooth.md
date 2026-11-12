# 0013 - Bluetooth module

Status: designed 2026-11-13, not implemented. Phase 10.13 in `TODO.md`; research
and live facts in `docs/research/bluetooth.md`.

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
460 px wide, capped at 372 px, with the card's own radius, border and
bar-side attachment rules rather than a Bluetooth exception. 40 px header,
42 px rows, the existing section-label and scroll rules. Page content:

- header: `bluetooth` + `U+F00AF`, and the Wi-Fi-style switch action bound to
  `Adapter1.Powered`;
- a scan row: `scan for devices` while idle, `scanning for devices…` while
  `Discovering`; clicking starts or stops discovery. It is static (no stop
  action) when another client owns the scan;
- sections `connected`, `paired`, `available` (the last only while discovering);
- rows: kind glyph in the icon column, alias, second line `battery NN%` when
  exposed plus `connected` or `paired`, or for an available row `available` and
  its `signal NN%` when BlueZ reports RSSI; a trailing tick on connected rows,
  and the Wi-Fi forget icon `U+F1F8` as `ActionID2` on paired rows, gated by
  `forget this device?` in the compact confirmation;
- row click is the single action: disconnect when connected, connect when
  paired, pair when available. A pending operation shows `pairing…`,
  `connecting…` or `disconnecting…` in place of the state and blocks only that
  row.

Kind glyphs (all verified present): headphones `U+F02CB`, headset `U+F02CE`,
earbuds `U+F184F`, speaker `U+F04C3`, keyboard `U+F030C`, mouse `U+F037D`,
gamepad `U+F0297`, phone `U+F011C`, computer `U+F0322`, fallback `U+F00AF`.
Signal is shown only when BlueZ reports RSSI for an available device, using the
documented `-100..-40 dBm → 0..100 %` linear map; a connected classic device
usually has no RSSI and shows only its state. Battery is omitted when the device
has no `Battery1` (the Xbox pad), never a `--`.

States: adapter missing → the module and card do not exist; powered off → one
static `bluetooth is off` row and a live switch; discovering with no devices →
one `no devices found` row; a failed action → one critical row plus one log
line. No dialog, toast, TUI or external launcher.

Forget disconnects first when the device is connected, then `RemoveDevice`,
matching the Wi-Fi card's forget and Omarchy. After a successful pair, set
`Trusted = true` then `Connect`, matching all three references; trust is not a
separate UI toggle in v1.

### 4. Pairing is card-scoped

Obar exports `org.bluez.Agent1` at `/org/obar/BluetoothAgent` with capability
`KeyboardDisplay` and calls `AgentManager1.RegisterAgent` when the card opens.
It **never calls `RequestDefaultAgent`**, unregisters on close, and rejects a
pending request with `org.bluez.Error.Canceled` when the card closes. Closing
the card also calls `CancelPairing` on the device and stops discovery if obar
started it.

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
open, an already-running scan is shown as `scanning…` but not owned, and closing
the card leaves it alone. A scan obar started is stopped on close and when
`Discovering` turns false. No auto-stop timer is added: the card lifetime bounds
it, and the row can be clicked to stop sooner. If a one-shot timeout is wanted
later, it runs only while the card is open.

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

- New package `internal/bluetooth`, `internal/modules/bluetooth.go`,
  `cmd/obar/bluetooth.go` (wiring and card mapping) and tests; no new Go
  dependency. `bluez` becomes an optional runtime dependency
  (`DEPENDENCIES.md`), and the module is hidden when it is absent.
- `AGENTS.md` gains the glyph state, the card layout, the right-chain slot and
  the agent rule; `PROGRESS.md` records the design as not implemented.
- The phase is gated on the `bar-icon-labels` branch merging, because both touch
  module drawing and the right-chain gaps. It runs after 10.9 clock calendar;
  10.10-10.12 keep their place in the list.
- Open: which agent Noctalia/BlueZ routes the confirmation to on this host;
  whether a 30 s operation deadline without a timeout timer reads correctly;
  whether the owner expects "off" to survive a reboot (rfkill); whether a
  discoverable toggle is wanted later; whether signal percent is useful on a
  connected device (BlueZ usually has no RSSI there).
- Live tests must stay read-only: read the three icon states from the real
  adapter and Buds, open the card, read battery 30 % and the connected row.
  Do not pair, forget, toggle the radio or scan the owner's adapter without
  explicit consent; cover pair/forget/scan with a fake `org.bluez` on a private
  bus instead.
