package audio

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
)

// DeviceKind separates the two independent default nodes.
type DeviceKind int

const (
	SinkDevice DeviceKind = iota
	SourceDevice
)

// Device is one sink or source from pactl's JSON. Name is PipeWire's stable
// node name and is the only identity used for selection; Label is what the card
// draws.
type Device struct {
	Name     string
	Label    string
	Detail   string
	IconName string
	Bus      string
	Kind     DeviceKind
	Default  bool
}

// Devices is the last device list, replaced as a whole so a removed node cannot
// linger. Attempted is false before the first read, so the card can say
// "loading…" instead of "audio unavailable"; OK is true only after a successful
// read.
type Devices struct {
	Outputs       []Device
	Inputs        []Device
	DefaultSink   string
	DefaultSource string
	OK            bool
	Attempted     bool
}

// DeviceChange reports one default sink or source switch: Kind says which
// default moved and Device is the resolved human-readable node it moved to.
type DeviceChange struct {
	Kind   DeviceKind
	Device Device
}

type pactlNode struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	ActivePort  *string        `json:"active_port"`
	Properties  map[string]any `json:"properties"`
	Ports       []struct {
		Name         string `json:"name"`
		Description  string `json:"description"`
		Availability string `json:"availability"`
	} `json:"ports"`
}

// parseDevices turns the two JSON lists and the two default names into the card
// model. Monitor sources are dropped, nodes are deduplicated by name, and the
// default marker is applied only from pactl's own default answer, never guessed
// from list order.
func parseDevices(sinksJSON, sourcesJSON []byte, defaultSink, defaultSource string) (Devices, error) {
	var sinks, sources []pactlNode
	if err := json.Unmarshal(sinksJSON, &sinks); err != nil {
		return Devices{}, fmt.Errorf("pactl list sinks: %w", err)
	}
	if err := json.Unmarshal(sourcesJSON, &sources); err != nil {
		return Devices{}, fmt.Errorf("pactl list sources: %w", err)
	}

	devices := Devices{DefaultSink: defaultSink, DefaultSource: defaultSource, OK: true, Attempted: true}
	seen := make(map[string]bool)
	for _, node := range sinks {
		device, ok := deviceFromNode(node, SinkDevice)
		if !ok || seen[device.Name] {
			continue
		}
		seen[device.Name] = true
		device.Default = device.Name == defaultSink
		devices.Outputs = append(devices.Outputs, device)
	}
	for _, node := range sources {
		if propertyString(node.Properties, "device.class") == "monitor" {
			continue
		}
		device, ok := deviceFromNode(node, SourceDevice)
		if !ok || seen[device.Name] {
			continue
		}
		seen[device.Name] = true
		device.Default = device.Name == defaultSource
		devices.Inputs = append(devices.Inputs, device)
	}
	return devices, nil
}

func deviceFromNode(node pactlNode, kind DeviceKind) (Device, bool) {
	name := strings.TrimSpace(node.Name)
	if name == "" {
		return Device{}, false
	}
	// Sources use their full description because a sink and its monitor often
	// share the same node.nick ("Audiocular Spark" vs "Audiocular Spark Mono").
	label := propertyString(node.Properties, "node.nick")
	if kind == SourceDevice {
		if description := strings.TrimSpace(node.Description); description != "" {
			label = description
		}
	}
	if label == "" {
		label = strings.TrimSpace(node.Description)
	}
	if label == "" {
		label = name
	}
	bus := propertyString(node.Properties, "device.bus")
	return Device{
		Name:     name,
		Label:    label,
		Detail:   deviceDetail(node, bus),
		IconName: propertyString(node.Properties, "device.icon_name"),
		Bus:      bus,
		Kind:     kind,
	}, true
}

// deviceDetail prefers the active port's own name. The generic analog/digital
// entries are replaced by the bus, so a USB DAC reads USB and an internal card
// reads Analog instead of repeating "Analog Output" twice. Unavailable ports
// are never shown.
func deviceDetail(node pactlNode, bus string) string {
	if node.ActivePort != nil {
		for _, port := range node.Ports {
			if port.Name != *node.ActivePort {
				continue
			}
			availability := strings.ToLower(strings.TrimSpace(port.Availability))
			if availability == "not available" || availability == "unavailable" {
				break
			}
			switch strings.ToLower(strings.TrimSpace(port.Description)) {
			case "", "analog output", "analog input", "digital output", "digital input":
			default:
				return port.Description
			}
			break
		}
	}
	switch strings.ToLower(bus) {
	case "usb":
		return "USB"
	case "bluetooth":
		return "Bluetooth"
	case "pci":
		return "Analog"
	}
	return ""
}

func propertyString(properties map[string]any, key string) string {
	value, ok := properties[key]
	if !ok {
		return ""
	}
	if text, ok := value.(string); ok {
		return strings.TrimSpace(text)
	}
	return ""
}

// listDevices replaces the cached list. It runs on the audio worker only, so a
// hotplug burst cannot start overlapping pactl calls.
func (c *Client) listDevices() {
	sinks, err := c.pactlOutput("-f", "json", "list", "sinks")
	if err == nil {
		var sources []byte
		sources, err = c.pactlOutput("-f", "json", "list", "sources")
		if err == nil {
			var defaultSink, defaultSource string
			defaultSink, err = c.pactlLine("get-default-sink")
			if err == nil {
				defaultSource, err = c.pactlLine("get-default-source")
				if err == nil {
					c.storeDevices(sinks, sources, defaultSink, defaultSource)
					return
				}
			}
		}
	}
	if c.closed() {
		return
	}
	c.logDevices(err)
	c.mu.Lock()
	changed := c.devices.OK || !c.devices.Attempted
	c.devices.OK = false
	c.devices.Attempted = true
	c.mu.Unlock()
	if changed {
		c.signal()
	}
}

func (c *Client) storeDevices(sinks, sources []byte, defaultSink, defaultSource string) {
	devices, err := parseDevices(sinks, sources, defaultSink, defaultSource)
	if err != nil {
		c.logDevices(err)
		c.mu.Lock()
		changed := c.devices.OK || !c.devices.Attempted
		c.devices.OK = false
		c.devices.Attempted = true
		c.mu.Unlock()
		if changed {
			c.signal()
		}
		return
	}
	c.clearDevicesLog()
	c.compareDefaults(devices)
	c.mu.Lock()
	changed := !sameDevices(c.devices, devices)
	c.devices = devices
	c.mu.Unlock()
	if changed {
		c.signal()
	}
}

// compareDefaults keeps the worker's default baseline and emits one change per
// switch. The first successful read only records the baseline, so starting the
// bar stays silent. A read without a default name is ignored instead of
// clearing the baseline, and a switch to a node missing from the list updates
// the baseline without inventing a label to show.
func (c *Client) compareDefaults(devices Devices) {
	if !c.defaultInit {
		c.lastSinkName, c.lastSourceName = devices.DefaultSink, devices.DefaultSource
		c.defaultInit = true
		return
	}
	if devices.DefaultSink != "" && devices.DefaultSink != c.lastSinkName {
		c.lastSinkName = devices.DefaultSink
		if device, ok := findDevice(devices.Outputs, devices.DefaultSink); ok && device.Label != "" {
			c.emitDeviceChange(DeviceChange{Kind: SinkDevice, Device: device})
		}
	}
	if devices.DefaultSource != "" && devices.DefaultSource != c.lastSourceName {
		c.lastSourceName = devices.DefaultSource
		if device, ok := findDevice(devices.Inputs, devices.DefaultSource); ok && device.Label != "" {
			c.emitDeviceChange(DeviceChange{Kind: SourceDevice, Device: device})
		}
	}
}

func findDevice(devices []Device, name string) (Device, bool) {
	for _, device := range devices {
		if device.Name == name {
			return device, true
		}
	}
	return Device{}, false
}

// emitDeviceChange never blocks: a burst of switches may drop an old toast, but
// the newest default must never stall the worker.
func (c *Client) emitDeviceChange(change DeviceChange) {
	select {
	case c.deviceChanges <- change:
	default:
	}
}

func (c *Client) pactlOutput(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(c.ctx, commandTimeout)
	defer cancel()
	return exec.CommandContext(ctx, "pactl", args...).Output()
}

func (c *Client) pactlLine(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(c.ctx, commandTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "pactl", args...).Output()
	if err != nil {
		return "", fmt.Errorf("pactl %s: %w", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out)), nil
}

func sameDevices(a, b Devices) bool {
	if a.OK != b.OK || a.Attempted != b.Attempted || a.DefaultSink != b.DefaultSink || a.DefaultSource != b.DefaultSource ||
		len(a.Outputs) != len(b.Outputs) || len(a.Inputs) != len(b.Inputs) {
		return false
	}
	for index := range a.Outputs {
		if a.Outputs[index] != b.Outputs[index] {
			return false
		}
	}
	for index := range a.Inputs {
		if a.Inputs[index] != b.Inputs[index] {
			return false
		}
	}
	return true
}
