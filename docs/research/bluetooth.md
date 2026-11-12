# Bluetooth research

Read for the planned Phase 10.13 Bluetooth module. Three local clones were read
(Tide Island, Noctalia, Omarchy) and the owner's machine was inspected read-only:
no scan, no pair, no connect, no adapter toggle and no service restart were run.
The live checks are `systemctl status bluetooth`, `busctl`, `bluetoothctl show`,
`bluetoothctl devices`, `bluetoothctl info`, `rfkill list bluetooth`,
`pactl list cards`, `wpctl status` and one `GetManagedObjects` call.

Versions: Tide Island `fbc165d` (2026-10-31, GPL-3.0), Noctalia `c9cc0b5ab`
(2026-11-08, v5.4.1, MIT), Omarchy `cbd0029fd` (2026-11-09, MIT). Tide is GPL,
so nothing below is copied into obar; the behaviour is reimplemented.

## 1. Live system

| Fact | Value |
|---|---|
| Service | `bluetooth.service` active (running), `bluetoothd` PID 1290, BlueZ 5.87, `/etc/bluetooth/main.conf` |
| Config | `ControllerMode=dual`, `AutoEnable=true`; no custom agent or policy |
| Hardware | ASUS Vivobook M6500QF; `hci0` `50:5A:65:C8:AE:80`; `rfkill` lists `hci0` and `asus-bluetooth`, both unblocked; the only combo-radio USB device present is `13d3:3563 IMC Networks Wireless_Device` |
| Adapter | Name/Alias `nixos-btw`, `Powered: yes`, `PowerState: on`, `Discoverable: no`, `DiscoverableTimeout: 180`, `Pairable: yes`, `Discovering: no`, Roles central + peripheral |
| Adapter UUIDs | A2DP sink/source, HFP AG + Handsfree, AVRCP target/remote, GAP/GATT, Device Information, one vendor UUID |
| Known devices | `OnePlus Buds 4` `88:92:CC:F3:C4:EA`: Paired/Bonded/Trusted/Connected yes, `Icon: audio-headset`, `Battery1 Percentage: 30`. `Xbox Bluetooth Gamepad` `D0:48:B1:FC:3E:00`: Paired no, Bonded no, Connected no, `Icon: input-gaming` — a cached discovery entry, not a paired device |
| D-Bus objects | ObjectManager at `/` (`GetManagedObjects` returned 48 objects); `/org/bluez` exports `AgentManager1` and `ProfileManager1`; `/org/bluez/hci0` has `Adapter1`, `BatteryProviderManager1`, `GattManager1`, `LEAdvertisingManager1`, `Media1` and `NetworkServer1`; the buds have `Device1`, `Battery1`, `MediaControl1`, `Bearer.BREDR1`, `Bearer.LE1` |
| Audio | PipeWire 1.6.9 / WirePlumber 0.5.18; `bluez_card.88_92_CC_F3_C4_EA` with active profile `a2dp-sink`; `OnePlus Buds 4` is the current default sink (`vol 0.65`) and a `bluez_input` source exists. WirePlumber already switches to the headset, obar does nothing |
| Owners | Noctalia is running (PID 2537). Obar is running as `./obar -position top -margin 30` |

Noctalia registers its pairing agent at startup and also calls
`RequestDefaultAgent` (`src/dbus/bluetooth/bluetooth_agent.cpp:228-232`), so on
this machine **Noctalia is BlueZ's default agent while it runs**. BlueZ's
`AgentManager1` has no method to list agents, so that is a source fact plus the
process being live, not a bus introspection. This matters for Phase 10.13: an
agent registered by obar without `RequestDefaultAgent` may not receive the
confirmation request for a pairing obar starts on this machine.

## 2. Tide Island

### Files

| File | Lines | Role |
|---|---|---|
| `backend/BluetoothPairingAgent.{h,cpp}` | 126 + 559 | own `org.bluez.Agent1` at `/com/tideisland/IslandBackend/BluetoothAgent`, capability `KeyboardDisplay`; delayed replies for PIN/passkey/confirmation; re-registers when `org.bluez` returns; unregisters on destruction |
| `qml/controlcenter/ControlCenterLayer.qml` | 2541 | control-centre connectivity card and all Bluetooth actions; device data from `Quickshell.Bluetooth` |
| `qml/connectivity/ConnectivityDetailPanel.qml` | 940 | the shared Wi-Fi / Bluetooth / power detail card (318x404) |
| `qml/connectivity/BluetoothDeviceRow.qml` | 147 | one 56 px device row |
| `qml/common/BluetoothFormatting.js` | 82 | Alias → Name → address naming, icon → type label |
| `qml/island/BluetoothExpandedLayer.qml` | 235 | 410x165 island toast when a device connects: glyph, name, battery, "Connected", volume bar |
| `qml/island/BluetoothConnectionTracker.qml` | 185 | detects a newly connected device so the toast appears |

### Behaviour

- The bar has **no Bluetooth label**. Bluetooth lives in the control centre: a
  192 px connectivity card with a 34x20 power switch, the row `Bluetooth`,
  status text and a chevron, which opens the detail card.
- Detail card header: `Bluetooth`, and a `Scan` / `Stop` pill top-right, visible
  only when the adapter exists and is powered.
- Scan starts on demand, not on open, and **stops itself after 8 s**
  (`ControlCenterLayer.qml:1301-1310`).
- Sections `Connected` / `Paired` / `Available`, 10 px labels; rows 56 px with a
  device glyph, 12 px name, 10 px subtitle. Sort is named devices first, then
  name.
- Row subtitle: state label, then battery percent when `device.batteryAvailable`,
  then the address only when there is no friendly name. State labels include
  `Connecting`, `Disconnecting`, `Pairing`.
- Row action text: `Disconnect` (connected), `Connect` (paired), `Pair`
  (available), `Connecting` / `Disconnecting` while busy. `Forget` is a second
  text action that appears only when the device is paired **and** not connected
  and no other operation is pending.
- Pair flow: `device.pair()`, then on `paired`/`bonded` set `trusted = true`,
  then `connect()` after 350 ms; a failed pair shows `Pairing failed or was
  canceled.`; a paired-but-not-connected result shows `Paired successfully, but
  the connection failed...`; **pair-and-connect timeout 30 s**
  (`ControlCenterLayer.qml:1327-1341`), info messages auto-clear after 2.5 s.
- Pairing prompt: inline in the same card, 82/110/122 px tall depending on
  input/confirmation, title, message, code line, optional PIN/passkey
  `TextInput` (6 or 16 chars, digits only for passkeys), `Pair`/`Confirm` and
  `Cancel`; focused via a 0 ms timer.
- Icons: `device.icon` mapped to a human type (Headphones, Headset, Audio device,
  Keyboard, Mouse, Game controller, Phone, Computer, Camera, Printer, Unknown).
  No per-kind glyph; one `bluetoothGlyph` for all rows.
- Errors and info are plain lines in the card (`bluetoothError`,
  `bluetoothInfoMessage`, `bluetoothAvailabilityMessage`); no dialog, no toast
  for errors.
- No discoverable/pairable toggle, no rename, no trust toggle in the UI (trust
  is set automatically), no tethering/OBEX, no codec controls.
- Battery is only in the row/toast; the toast uses a 0-100 % bar with
  red/yellow/green thresholds, which is Tide's palette, not obar's.

## 3. Noctalia

### Files

| File | Lines | Role |
|---|---|---|
| `src/dbus/bluetooth/bluetooth_service.{h,cpp}` | 163 + 1053 | full BlueZ client: adapter state, device list, actions, battery, UPower fallback, connect pass, notifications |
| `src/dbus/bluetooth/bluetooth_agent.{h,cpp}` | 62 + 299 | `org.bluez.Agent1`, `KeyboardDisplay`, one pending request, registers and requests default |
| `src/dbus/bluetooth/bluetooth_uuid_names.cpp` | 275 | UUID → service name for the pairing prompt |
| `src/shell/bar/widgets/bluetooth_widget.cpp` | 181 | bar widget |
| `src/shell/control_center/tabs/bluetooth_tab.{h,cpp}` | 100 + 1061 | the Bluetooth tab |
| `tests/bluetooth_*_test.cpp` | | property, connect-pass and UUID tests |

### Bar widget

- Stateful glyph: `bluetooth-off` when no adapter or powered off, `bluetooth`
  when on, `bluetooth-connected` when at least one device is connected.
- Optional `show_label` with the first connected alias, `glyph_position`,
  `peek`/`peek_delay_ms`, `hide_when_adapter_off`,
  `hide_when_no_connected_device` (all default off).
- Tooltip: one row per connected device, battery percent or `Connected`.
- Left click opens the control-centre Bluetooth tab; **right click toggles
  adapter power**.

### Control-centre tab

- Adapter card: `Bluetooth` row with power toggle; `Visible` row with a
  discoverable toggle; a refresh button and spinner. A `rfkill` soft block is
  reported as a distinct message instead of "off".
- Discovery is a lease: `None` / `Pending` / `Active`, 10 s timeout, renewed by
  repeated clicks; it stops only the discovery this tab started, on close and
  when the tab is no longer active. It also *adopts* an existing session so a
  handoff between monitors does not leave a scan running.
- Pairing card at the top: title, detail, 6-digit code, PIN/passkey input,
  `Accept`, `Reject`, and for `AuthorizeService` a `Trust and allow` button that
  also sets trusted. Service prompts name the service ("Audio Sink") rather than
  showing a raw UUID.
- Sections `Connected` / `Paired` / `Available` as separate section cards.
- Row: kind glyph (headset/headphones/earbuds/speaker/microphone/mouse/keyboard/
  phone/computer/gamepad/watch/TV, from `Icon` then Class of Device), alias,
  battery pill (BlueZ `Battery1`, UPower fallback when BlueZ has none), signal
  pill for available devices only (`-100..-40 dBm` → `0..100 %`), primary button
  (`plug-off` destructive for connected, `plug` for paired, `bluetooth` for
  available), a spinner while connecting, a trash button for paired devices, and
  an expandable body with an `Auto-reconnect` (trusted) toggle and the address.
- Pair and trust: devices paired from the tab are trusted; `Auto-reconnect` is
  the trusted flag. `connect_when_enabled` and `connection_notifications` are
  opt-in service settings. A connect pass is serial, one device at a time, and
  user-started actions are tracked so they do not produce a notification.
- Available devices are rebuilt at most every 2 s and ordered by first-seen, so a
  scan does not reshuffle rows under the pointer.
- Pairing state is retained across list rebuilds; the adapter card is kept
  instead of rebuilt so the spinner does not restart.

## 4. Omarchy

### Files

| File | Lines | Role |
|---|---|---|
| `bin/omarchy-bluetooth-power` | shell | on/off/toggle/is-on using `rfkill block` / `rfkill unblock bluetooth`, fallback `bluetoothctl power on`, 2 s wait, any controller |
| `bin/omarchy-bluetooth-device` | shell | `pair`, `connect`, `disconnect`, `forget <address>` via `bluetoothctl`, 10-20 s timeouts, powers on, trusts on pair/connect, forget disconnects then removes |
| `shell/plugins/panels/bluetooth/Panel.qml` | 1049 | bar icon + panel |
| `shell/plugins/panels/bluetooth/Model.js` | 177 | device projection, sorting, sections, PipeWire sink matching |
| `config/wireplumber/.../bluetooth-a2dp-autoconnect.conf` | config | `bluez5.auto-connect = [ a2dp_sink a2dp_source ]` |

### Behaviour

- Bar glyph: `U+F00B2` off, `U+F00AF` on, `U+F00B1` connected. Left click opens
  the panel; **right click toggles power** by calling
  `omarchy-bluetooth-power on|off`.
- Power is the **rfkill soft block**, not `Adapter1.Powered`, because BlueZ does
  not persist `Powered` while systemd-rfkill restores the block at boot. The
  helper asks for a direction (`on`/`off`) rather than a toggle so a double click
  during the BlueZ transition cannot undo itself.
- Panel hero: glyph, a rotating status phrase while enabled, and a power switch.
- Sections `Connected` / `Paired` (known) / `Available` (only while discovering).
  Connected rows sit above the scroll list; known + discovered are one list with
  section titles.
- Scan runs **while the panel is open** and stops when it closes; it adopts a
  session that is already running, retries when the adapter is enabled but not
  discovering, and tracks ownership so it never stops another client's scan.
  There is no scan button and no auto-stop timer beyond the panel lifetime.
- Row: kind-independent glyph (`U+F00B1` connected, `U+F00AF` otherwise), name,
  status line (`connecting`/`disconnecting`/`forgetting`, battery `%` when
  connected, otherwise empty). Left click connect/pair or disconnect; right click
  on a connected row disconnects and on a known row forgets.
- Pair/connect/forget run the shell helper; disconnect goes through the BlueZ
  device object and the helper. Pending actions survive rows moving sections.
- Battery comes from Quickshell's device object (`batteryAvailable`,
  `battery` 0..1) and is shown as `NN%` in the status line.
- After a successful connect, the panel finds the matching PipeWire sink
  (`api.bluez5.address` or name match) and makes it the default, retrying up to
  8 times. This is a deliberate audio-routing feature, not a Bluetooth one.
- Keyboard-first: `j`/`k`, `Enter`, `x` delete, `b` toggle Bluetooth, `Escape`.
- No discoverable toggle, no own pairing agent, no trust UI, no rename, no
  battery fallback, no per-kind device icons.

## 5. Comparison

| Feature | Tide | Noctalia | Omarchy |
|---|---|---|---|
| Bar presence | none (control centre only) | stateful glyph + optional alias | stateful glyph |
| Power toggle | control-centre switch | bar right-click + tab toggle | bar right-click + panel switch |
| Open UI | side detail card 318x404 | control-centre tab | in-bar panel 380 px |
| Discoverable toggle | no | yes (`Visible`) | no |
| Scan | on demand, 8 s auto-stop | on demand, 10 s lease, stops on close | while open, stops on close |
| Pair confirmation | own agent, inline prompt | own agent, inline prompt | none in the panel (helper only) |
| Trust | automatic on pair/connect | automatic + `Auto-reconnect` toggle | automatic on pair/connect |
| Forget | paired + disconnected only | trash on any paired row | right-click / `x`, disconnects first |
| Battery | row + toast | battery pill | status line |
| Signal | no | RSSI pill for available | no |
| Device kind icons | text label only | per-kind glyphs | one glyph |
| Rename | no | no | no |
| Auto-reconnect pass | no | opt-in setting | no |
| Audio sink switch | no | no | yes |
| Persistence | none (BlueZ state) | config + default agent | rfkill block |

All three keep Bluetooth out of the bar text and put the work in a card/panel;
two of three make the bar icon itself stateful. All three trust a device when it
is paired from the UI, and none expose codecs, OBEX, tethering or per-device
profiles.

## 6. What users expect, and what to omit

Minimum useful set for a premium developer bar:

1. A stateful icon: off, on, connected (and hidden when there is no adapter).
2. Adapter on/off from the card.
3. Known/paired devices listed with connect and disconnect.
4. Scan for nearby devices and pair one, with an explicit confirmation.
5. Remove/forget a pairing, behind a confirmation.
6. Battery where the device exposes it.
7. Connection state (and signal where BlueZ exposes RSSI), so "is it connected"
   is answerable at a glance.
8. Clear, non-modal errors and a way to retry.

Omit in v1:

- OBEX/file transfer, tethering/NetworkServer, PAN.
- A2DP codec selection, profile switching, "high fidelity" toggles.
- Pairing-agent UI beyond the confirmation BlueZ needs: a PIN/passkey or a
  service-authorisation confirm (with a small name map) is enough; no UUID table
  or per-service policy.
- Device rename, per-device auto-connect policy, connection notifications.
- Discoverable/pairable toggles (an inbound-pairing switch is a security surface
  the owner did not ask for; `Pairable` is already yes on this adapter).
- Bluetooth audio routing: WirePlumber already moved the default sink to the
  buds on this machine. Omarchy's explicit switch is an extra, not a baseline.
- Battery history, signal graphs, proximity, "find my device".

## 7. BlueZ facts the module needs

- Adapter: `org.bluez.Adapter1` at `/org/bluez/hciN`; writable `Powered`,
  `Discoverable`, `Pairable`; read-only `Discovering`, `Address`, `Name`,
  `Alias`, `DiscoverableTimeout`; methods `StartDiscovery`, `StopDiscovery`,
  `RemoveDevice`, `SetDiscoveryFilter`.
- Device: `org.bluez.Device1` at `/org/bluez/hciN/dev_XX_...`; read `Address`,
  `AddressType`, `Alias`, `Name`, `Icon`, `Class`, `Paired`, `Bonded`, `Trusted`,
  `Connected`, `UUIDs`, `RSSI`; writable `Alias`, `Trusted`, `Blocked`,
  `WakeAllowed`; methods `Pair`, `CancelPairing`, `Connect`, `Disconnect`.
- Battery: `org.bluez.Battery1` on the device object, property `Percentage`
  (`byte`, live value 30 for the buds). Not every device has it; the gamepad has
  no battery.
- Media control: `org.bluez.MediaControl1` on a connected audio device. Not
  needed by the card.
- ObjectManager: at `/`; `GetManagedObjects` (48 objects live), signals
  `InterfacesAdded(path, interfaces)` and `InterfacesRemoved(path, interfaces)`.
  This is the discovery signal for adapters and devices.
- Agent: `org.bluez.AgentManager1` at `/org/bluez`, methods `RegisterAgent(path,
  capability)`, `UnregisterAgent(path)`, `RequestDefaultAgent(path)`. There is no
  agent list. `org.bluez.Agent1` methods: `Release`, `RequestPinCode`,
  `DisplayPinCode`, `RequestPasskey`, `DisplayPasskey`, `RequestConfirmation`,
  `RequestAuthorization`, `AuthorizeService`, `Cancel`.
- `GetManagedObjects` has no filter; a client that only needs devices can match
  `InterfacesAdded`/`Removed` on `/org/bluez` and ignore GATT/service noise, or
  read only `/org/bluez/hciN` children whose interfaces include `Device1`.
- RSSI is present for discovered devices while discovering and usually absent
  for connected classic devices. It is not a stable signal strength history.
- `Discovering` is adapter-global: another client's scan sets it too. A client
  that stops discovery on close can stop someone else's scan unless it tracks
  ownership.
- `Adapter1.Powered` is not persisted by BlueZ; Omarchy persists the rfkill soft
  block instead. Noctalia simply sets `Powered` and accepts the boot default
  (`AutoEnable=true` here).
- Pairing from a client: `Device1.Pair()` returns when pairing finishes; the
  confirmation UI can arrive on the agent while the call is pending. Setting
  `Trusted=true` before or after pairing controls auto-reconnect; all three
  references trust devices paired from their UI.

## 8. Risks and open questions

1. **Default agent conflict.** Noctalia requests the default agent at startup.
   BlueZ routes a pairing confirmation to the default agent, so on this machine
   obar's own agent may never see the request. Options (choose in 10.13, verify
   live): register a non-default agent and accept that Noctalia may show the
   confirmation; or request default only while the card is open and release it
   on close (which can leave BlueZ with no default until Noctalia re-registers);
   or skip the agent and rely on the system agent. Never call
   `RequestDefaultAgent` while another panel owns pairing unless the owner
   approves the interaction.
2. **Scan ownership.** Stopping discovery on close must not stop Noctalia's scan.
   Track whether obar started it; adopt an already-running scan without taking
   ownership. This is what Noctalia's lease and Omarchy's `owesDiscoveryStop`
   both do.
3. **Pairing without a timer.** Tide uses a 30 s pairing timeout; Noctalia's tab
   uses a 10 s discovery lease; Omarchy relies on 10-20 s `bluetoothctl`
   timeouts. If obar refuses timers, the `Pair()`/`Connect()` D-Bus reply (with a
   context deadline) and `PropertiesChanged` must settle the row; a device that
   never answers leaves the row in `pairing…` until the deadline. Decide whether
   a one-shot timeout while the card is open is allowed.
4. **rfkill.** `Powered=false` returns at boot on this host because
   `AutoEnable=true`. If the owner expects "off stays off", the rfkill soft block
   (Omarchy's approach) is the only persistent path. Phase 10.13 does not add it;
   if it is ever wanted, the card can surface a soft-blocked state and call
   `rfkill unblock bluetooth`, which NixOS's default udev rules normally allow a
   local login to use without root. Verify before relying on it.
5. **Gamepad battery.** The Xbox pad exposes no `Battery1`; the card must omit
   the percentage rather than show `--` on every row.
6. **Cached, unpaired devices.** `bluetoothctl devices` shows the unpaired Xbox
   pad, so the "paired" section must key off `Paired || Bonded`, not presence in
   the object tree, or the pad would look known.
7. **No second pairing test on this machine.** Pairing a real device would
   disturb the owner's Buds connection; any live pair test needs the owner's
   explicit consent and a spare device.
8. **Adapter power-up race:** BlueZ rejects `StartDiscovery` while the adapter is
   still powering up, which is why Omarchy retries discovery while its panel is
   open. The card should show the error and allow a retry rather than loop.
