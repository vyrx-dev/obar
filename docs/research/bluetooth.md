# Bluetooth research

Read for the planned Phase 10.13 Bluetooth module. Reference implementations
were read for behaviour only and the machine was inspected read-only: no scan,
no pair, no connect, no adapter toggle and no service restart were run. The live
checks are `systemctl status bluetooth`, `busctl`, `bluetoothctl show`,
`bluetoothctl devices`, `bluetoothctl info`, `rfkill list bluetooth`,
`pactl list cards`, `wpctl status` and one `GetManagedObjects` call.

## 1. Live system

| Fact | Value |
|---|---|
| Service | `bluetooth.service` active (running), `bluetoothd`, BlueZ 5.87, `/etc/bluetooth/main.conf` |
| Config | `ControllerMode=dual`, `AutoEnable=true`; no custom agent or policy |
| Hardware | `hci0`; `rfkill` lists the controller and its platform entry, both unblocked |
| Adapter | `Powered: yes`, `PowerState: on`, `Discoverable: no`, `DiscoverableTimeout: 180`, `Pairable: yes`, `Discovering: no`, Roles central + peripheral |
| Adapter UUIDs | A2DP sink/source, HFP AG + Handsfree, AVRCP target/remote, GAP/GATT, Device Information, one vendor UUID |
| Known devices | One paired/bonded/trusted/connected audio headset with `Icon: audio-headset`, `Battery1 Percentage: 30`. One cached unpaired input device (`Icon: input-gaming`) with Paired/Bonded/Connected no — a cached discovery entry, not a paired device |
| D-Bus objects | ObjectManager at `/` (`GetManagedObjects` returned 48 objects); `/org/bluez` exports `AgentManager1` and `ProfileManager1`; `/org/bluez/hci0` has `Adapter1`, `BatteryProviderManager1`, `GattManager1`, `LEAdvertisingManager1`, `Media1` and `NetworkServer1`; the audio device has `Device1`, `Battery1`, `MediaControl1`, `Bearer.BREDR1`, `Bearer.LE1` |
| Audio | PipeWire 1.6.9 / WirePlumber 0.5.18; a `bluez_card.*` with active profile `a2dp-sink`; the headset is the current default sink (`vol 0.65`) and a `bluez_input` source exists. WirePlumber already switches to the headset, obar does nothing |
| Owners | Another desktop shell is running alongside obar |

A desktop shell on the system registers its pairing agent at startup and also
calls `RequestDefaultAgent`, so on this machine **that shell is BlueZ's default
agent while it runs**. BlueZ's `AgentManager1` has no method to list agents, so
that is a source fact plus the process being live, not a bus introspection.
This matters for Phase 10.13: an agent registered by obar without
`RequestDefaultAgent` may not receive the confirmation request for a pairing
obar starts on this machine.

## 2. Reference implementation patterns

### Pairing agents

- One implementation owns an `org.bluez.Agent1` with capability
  `KeyboardDisplay`, delayed replies for PIN/passkey/confirmation and
  re-registers when `org.bluez` returns; unregisters on destruction. Another
  keeps one pending request, registers its agent and requests default.
- Inline pairing prompts carry a title, message, 6-digit code, PIN/passkey input
  (6 or 16 chars, digits only for passkeys), `Accept`/`Pair`/`Confirm` and
  `Cancel`/`Reject`. An `AuthorizeService` prompt maps UUIDs to human service
  names ("Audio Sink") instead of showing a raw UUID and offers `Trust and
  allow`, which also sets trusted.
- Pair flow: `device.pair()`, then on `paired`/`bonded` set `Trusted = true`,
  then connect after 350 ms. A failed pair shows `Pairing failed or was
  canceled.`; a paired-but-not-connected result shows `Paired successfully, but
  the connection failed...`; pair-and-connect timeout is 30 s. A
  `bluetoothctl`-based helper uses 10-20 s timeouts, powers on, trusts on
  pair/connect, and disconnects before forget.

### Bar and card UI

- A stateful glyph shows off (no adapter or powered off), on, and connected (at
  least one device connected); optional alias label, glyph position, peek delay
  and hide-when settings. Left click opens the card/panel; right click toggles
  adapter power. Tooltip lists connected devices with battery percent or
  `Connected`.
- Sections are `Connected` / `Paired` / `Available` (available only while
  discovering in one UI). Known devices sort named-first then by name;
  available devices are rebuilt at most every 2 s in first-seen order so a scan
  does not reshuffle rows under the pointer. Pairing state survives list
  rebuilds, and the adapter card is kept instead of rebuilt so its spinner does
  not restart.
- Rows use a kind glyph from `Icon` then Class of Device
  (headset/headphones/earbuds/speaker/microphone/mouse/keyboard/phone/computer/
  gamepad/watch/TV) or a text type label (Headphones, Headset, Audio device,
  Keyboard, Mouse, Game controller, Phone, Computer, Camera, Printer, Unknown).
  Naming is alias → Name → address; the address shows only when there is no
  friendly name. Subtitle carries a state label (`Connecting`,
  `Disconnecting`, `Pairing`), battery percent when battery is available, then
  no address when named.
- Battery comes from BlueZ `Battery1`, with a UPower fallback when BlueZ has
  none; not every device exposes it. Signal is an RSSI pill for available
  devices only, mapping `-100..-40 dBm` to `0..100 %`.
- Actions are `Connect` (paired), `Disconnect` (connected), `Pair` (available),
  and `Forget` on paired devices (in one UI only when paired **and** not
  connected and no other operation is pending). Pending actions survive rows
  moving sections; a connect pass is serial, one device at a time.
- Trust is automatic on pair/connect from the UI. One UI exposes an
  `Auto-reconnect` toggle backed by the trusted flag, with opt-in
  `connect_when_enabled` and `connection_notifications` service settings;
  user-started actions are tracked so they do not produce a notification.
- Errors and info are plain lines in the card (`bluetoothError`,
  `bluetoothInfoMessage`, `bluetoothAvailabilityMessage`); info messages
  auto-clear after 2.5 s. One UI also shows a device-connect island toast
  (410x165: glyph, name, battery, "Connected", volume bar with 0-100% bar and
  red/yellow/green thresholds — a palette-specific addition, not obar's).
- None of the references expose discoverable/pairable toggles (one has a
  `Visible` discoverable toggle), rename, codec controls, OBEX, tethering or
  per-device profiles. One UI is keyboard-first: `j`/`k`, `Enter`, `x` delete,
  `b` toggle Bluetooth, `Escape`.

### Discovery and ownership

- On-demand scan starts from a `Scan`/`Stop` pill and stops itself after 8 s.
- Another uses a discovery lease: `None` / `Pending` / `Active`, 10 s timeout,
  renewed by repeated clicks; it stops only the discovery this UI started, on
  close and when the tab is no longer active. It also *adopts* an existing
  session so a handoff between monitors does not leave a scan running.
- A panel-based UI runs scan while the panel is open and stops on close; it
  adopts an already-running session, retries when the adapter is enabled but
  not discovering, and tracks ownership (`owesDiscoveryStop`) so it never stops
  another client's scan. There is no scan button and no auto-stop timer beyond
  the panel lifetime.
- Available devices are rebuilt at most every 2 s. Pairing state is retained
  across list rebuilds.

### Power, rfkill and audio routing

- A helper handles `on`/`off`/`toggle`/`is-on` using `rfkill block` /
  `rfkill unblock bluetooth`, falling back to `bluetoothctl power on`; 2 s wait,
  any controller. It asks for a direction (`on`/`off`) rather than a toggle so a
  double click during the BlueZ transition cannot undo itself.
- Power is the **rfkill soft block**, not `Adapter1.Powered`, because BlueZ does
  not persist `Powered` while `systemd-rfkill` restores the block at boot.
  Another implementation simply sets `Powered` and accepts the boot default
  (`AutoEnable=true` here).
- After a successful connect, one panel finds the matching PipeWire sink
  (`api.bluez5.address` or name match) and makes it the default, retrying up to
  8 times. A WirePlumber config sets
  `bluez5.auto-connect = [ a2dp_sink a2dp_source ]`. This is a deliberate
  audio-routing feature, not a Bluetooth one; WirePlumber already moves the
  default sink on this machine.

Reference implementations keep Bluetooth out of the bar text and put the work
in a card/panel; some make the bar icon stateful. All trust a device when it is
paired from the UI, and none expose codecs, OBEX, tethering or per-device
profiles.

## 3. What users expect, and what to omit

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
- Bluetooth audio routing: WirePlumber already moves the default sink to the
  headset on this machine; an explicit switch is an extra, not a baseline.
- Battery history, signal graphs, proximity, "find my device".

## 4. BlueZ facts the module needs

- Adapter: `org.bluez.Adapter1` at `/org/bluez/hciN`; writable `Powered`,
  `Discoverable`, `Pairable`; read-only `Discovering`, `Address`, `Name`,
  `Alias`, `DiscoverableTimeout`; methods `StartDiscovery`, `StopDiscovery`,
  `RemoveDevice`, `SetDiscoveryFilter`.
- Device: `org.bluez.Device1` at `/org/bluez/hciN/dev_XX_...`; read `Address`,
  `AddressType`, `Alias`, `Name`, `Icon`, `Class`, `Paired`, `Bonded`, `Trusted`,
  `Connected`, `UUIDs`, `RSSI`; writable `Alias`, `Trusted`, `Blocked`,
  `WakeAllowed`; methods `Pair`, `CancelPairing`, `Connect`, `Disconnect`.
- Battery: `org.bluez.Battery1` on the device object, property `Percentage`
  (`byte`, live value 30 for the headset). Not every device has it; the cached
  input device has no battery.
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
- `Adapter1.Powered` is not persisted by BlueZ; the rfkill soft block is the
  persistent path. Simply setting `Powered` accepts the boot default
  (`AutoEnable=true` here).
- Pairing from a client: `Device1.Pair()` returns when pairing finishes; the
  confirmation UI can arrive on the agent while the call is pending. Setting
  `Trusted=true` before or after pairing controls auto-reconnect; references
  trust devices paired from their UI.

## 5. Risks and open questions

1. **Default agent conflict.** Another shell requests the default agent at
   startup. BlueZ routes a pairing confirmation to the default agent, so on this
   machine obar's own agent may never see the request. Options (choose in 10.13,
   verify live): register a non-default agent and accept that the other shell
   may show the confirmation; or request default only while the card is open and
   release it on close (which can leave BlueZ with no default until the other
   shell re-registers); or skip the agent and rely on the system agent. Never
   call `RequestDefaultAgent` while another panel owns pairing unless the owner
   approves the interaction.
2. **Scan ownership.** Stopping discovery on close must not stop another
   shell's scan. Track whether obar started it; adopt an already-running scan
   without taking ownership. A lease or `owesDiscoveryStop` flag both handle
   this.
3. **Pairing without a timer.** Reference implementations use a 30 s pairing
   timeout, a 10 s discovery lease, or 10-20 s `bluetoothctl` timeouts. If obar
   refuses timers, the `Pair()`/`Connect()` D-Bus reply (with a context deadline)
   and `PropertiesChanged` must settle the row; a device that never answers
   leaves the row in `pairing…` until the deadline. Decide whether a one-shot
   timeout while the card is open is allowed.
4. **rfkill.** `Powered=false` returns at boot on this host because
   `AutoEnable=true`. If the owner expects "off stays off", the rfkill soft block
   is the only persistent path. Phase 10.13 does not add it; if it is ever
   wanted, the card can surface a soft-blocked state and call
   `rfkill unblock bluetooth`, which NixOS's default udev rules normally allow a
   local login to use without root. Verify before relying on it.
5. **Device battery.** Not every device exposes `Battery1`; the card must omit
   the percentage rather than show `--` on every row.
6. **Cached, unpaired devices.** `bluetoothctl devices` shows unpaired cached
   devices, so the "paired" section must key off `Paired || Bonded`, not
   presence in the object tree, or an unpaired device would look known.
7. **No second pairing test on this machine.** Pairing a real device would
   disturb the existing headset connection; any live pair test needs the owner's
   explicit consent and a spare device.
8. **Adapter power-up race:** BlueZ rejects `StartDiscovery` while the adapter is
   still powering up, so a client should show the error and allow a retry rather
   than loop.
