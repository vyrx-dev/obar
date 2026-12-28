package wl

// Adapted from wlbar (MIT, Copyright (c) 2026 Daniel Vigh).
// See ../../LICENSES/wlbar-MIT.txt.

import (
	"fmt"
	"os"
	"sync"

	"github.com/rajveermalviya/go-wayland/wayland/client"

	"github.com/vyrx-dev/obar/internal/wl/proto/backgroundeffect"
	"github.com/vyrx-dev/obar/internal/wl/proto/layershell"
)

type global struct {
	name    uint32
	iface   string
	version uint32
}

// Globals is the set of bound singletons the bar uses. Outputs grow and shrink
// at runtime; they are mutated on the dispatch goroutine and read through
// OutputsSnapshot.
type Globals struct {
	Compositor        *client.Compositor
	CompositorVersion uint32
	Shm               *client.Shm
	Seat              *client.Seat
	SeatVersion       uint32
	LayerShell        *layershell.LayerShell
	// LayerShellVersion is the zwlr_layer_shell_v1 version actually bound;
	// set_layer only exists from version 2.
	LayerShellVersion uint32
	// BackgroundEffect is optional: a compositor without
	// ext_background_effect_v1 or without its blur capability bit leaves
	// SupportsBlur false so a surface's blur region becomes a no-op.
	BackgroundEffect *backgroundeffect.ExtBackgroundEffectManagerV1
	Outputs          []*Output
}

type OutputEventKind int

const (
	OutputReady OutputEventKind = iota
	OutputChanged
	OutputRemoved
)

type OutputEvent struct {
	Kind   OutputEventKind
	Output *Output
}

// Output bundles a wl_output with the properties the bar needs. The mutable
// properties are read through Snapshot so the dispatch goroutine and the main
// goroutine do not race.
type Output struct {
	WL      *client.Output
	Name    uint32
	version uint32
	removed bool

	mu          sync.Mutex
	displayName string
	description string
	scale       int32
	width       int32
	height      int32
	transform   client.OutputTransform
	ready       bool

	// Last values already announced to the main loop, so a repeated wl_output
	// done does not recreate the bar unless something visible changed.
	emittedScale     int32
	emittedName      string
	emittedWidth     int32
	emittedHeight    int32
	emittedTransform client.OutputTransform
}

// OutputInfo is a consistent copy of an output's mutable properties. Width and
// Height are the logical size after the output transform, so a rotated monitor
// reports 1080x1920 rather than its 1920x1080 mode.
type OutputInfo struct {
	DisplayName string
	Description string
	Scale       int32
	Width       int32
	Height      int32
	Transform   client.OutputTransform
	Ready       bool
}

func (o *Output) Snapshot() OutputInfo {
	o.mu.Lock()
	defer o.mu.Unlock()
	width, height := logicalOutputSize(o.width, o.height, o.transform)
	return OutputInfo{
		DisplayName: o.displayName,
		Description: o.description,
		Scale:       o.scale,
		Width:       width,
		Height:      height,
		Transform:   o.transform,
		Ready:       o.ready,
	}
}

// logicalOutputSize applies the wl_output transform to the mode size. A
// 90/270-degree rotation swaps the axes; 180 and the flipped variants keep the
// mode dimensions.
func logicalOutputSize(width, height int32, transform client.OutputTransform) (int32, int32) {
	switch transform {
	case client.OutputTransform90, client.OutputTransform270,
		client.OutputTransformFlipped90, client.OutputTransformFlipped270:
		return height, width
	default:
		return width, height
	}
}

func (c *Client) bindRegistry() error {
	reg, err := c.display.GetRegistry()
	if err != nil {
		return fmt.Errorf("get_registry: %w", err)
	}
	c.registry = reg

	reg.SetGlobalHandler(func(e client.RegistryGlobalEvent) {
		if e.Interface == "ext_workspace_manager_v1" {
			g := global{name: e.Name, iface: e.Interface, version: e.Version}
			c.WlLock()
			c.addWorkspaceGlobalLocked(g)
			if c.workspaces != nil {
				c.workspaces.onGlobalAdvertisedLocked(g)
			}
			c.WlUnlock()
			return
		}
		if !c.live {
			c.pending = append(c.pending, global{name: e.Name, iface: e.Interface, version: e.Version})
			return
		}
		switch e.Interface {
		case "wl_output":
			c.WlLock()
			_, err := c.bindOutputLocked(global{name: e.Name, iface: e.Interface, version: e.Version})
			c.WlUnlock()
			if err != nil {
				fmt.Fprintf(os.Stderr, "obar: bind late wl_output: %v\n", err)
			}
		}
	})
	reg.SetGlobalRemoveHandler(func(e client.RegistryGlobalRemoveEvent) {
		if c.bgEffectName != 0 && e.Name == c.bgEffectName {
			c.clearBackgroundEffectCaps()
			return
		}
		c.WlLock()
		c.removeWorkspaceGlobalLocked(e.Name)
		if c.workspaces != nil && c.workspaces.onGlobalRemoveLocked(e.Name) {
			if len(c.workspaceGlobals) > 0 {
				c.workspaces.onGlobalAdvertisedLocked(c.workspaceGlobals[0])
			}
			c.WlUnlock()
			return
		}
		out := c.findOutputByName(e.Name)
		if out != nil {
			out.removed = true
			c.removeOutputLocked(out)
			if c.workspaces != nil {
				c.workspaces.onOutputRemovedLocked(out)
			}
			if out.version == 0 || out.version >= 3 {
				_ = out.WL.Release()
			}
		}
		c.WlUnlock()
		if out != nil {
			c.emitOutputEvent(OutputEvent{Kind: OutputRemoved, Output: out})
		}
	})
	return nil
}

func (c *Client) resolveGlobals() error {
	for _, g := range c.pending {
		switch g.iface {
		case "wl_compositor":
			p := client.NewCompositor(c.ctx)
			version := min(g.version, 4)
			if err := bind(c.ctx, c.registry, g.name, g.iface, version, p); err != nil {
				return fmt.Errorf("bind wl_compositor: %w", err)
			}
			c.Globals.Compositor = p
			c.Globals.CompositorVersion = version
		case "wl_shm":
			p := client.NewShm(c.ctx)
			if err := bind(c.ctx, c.registry, g.name, g.iface, min(g.version, 2), p); err != nil {
				return fmt.Errorf("bind wl_shm: %w", err)
			}
			c.Globals.Shm = p
		case "wl_seat":
			p := client.NewSeat(c.ctx)
			version := min(g.version, 7)
			if err := bind(c.ctx, c.registry, g.name, g.iface, version, p); err != nil {
				return fmt.Errorf("bind wl_seat: %w", err)
			}
			p.SetCapabilitiesHandler(func(e client.SeatCapabilitiesEvent) {
				c.seatCaps.Store(e.Capabilities)
			})
			c.Globals.Seat = p
			c.Globals.SeatVersion = version
		case "wl_output":
			if _, err := c.bindOutputLocked(g); err != nil {
				return err
			}
		case "zwlr_layer_shell_v1":
			p := layershell.NewLayerShell(c.ctx)
			version := min(g.version, 4)
			if err := bind(c.ctx, c.registry, g.name, g.iface, version, p); err != nil {
				return fmt.Errorf("bind layer_shell: %w", err)
			}
			c.Globals.LayerShell = p
			c.Globals.LayerShellVersion = version
		case "ext_background_effect_manager_v1":
			if c.Globals.BackgroundEffect != nil {
				continue
			}
			p := backgroundeffect.NewExtBackgroundEffectManagerV1(c.ctx)
			if err := bind(c.ctx, c.registry, g.name, g.iface, min(g.version, 1), p); err != nil {
				// The protocol is an enhancement, not a requirement: keep the
				// bar running with the layer-rule fallback.
				fmt.Fprintf(os.Stderr, "obar: bind ext_background_effect_manager_v1: %v\n", err)
				continue
			}
			p.SetCapabilitiesHandler(func(e backgroundeffect.ExtBackgroundEffectManagerV1CapabilitiesEvent) {
				c.setBackgroundEffectCaps(e.Flags)
			})
			c.Globals.BackgroundEffect = p
			c.bgEffectName = g.name
		case "ext_workspace_manager_v1":
			c.addWorkspaceGlobalLocked(g)
		}
	}
	c.pending = nil

	if c.Globals.Compositor == nil {
		return fmt.Errorf("compositor did not advertise wl_compositor")
	}
	if c.Globals.Shm == nil {
		return fmt.Errorf("compositor did not advertise wl_shm")
	}
	if c.Globals.LayerShell == nil {
		return fmt.Errorf("compositor did not advertise zwlr_layer_shell_v1 (required for the bar surface)")
	}
	return nil
}

func (c *Client) bindOutputLocked(g global) (*Output, error) {
	p := client.NewOutput(c.ctx)
	version := min(g.version, 4)
	if err := bind(c.ctx, c.registry, g.name, g.iface, version, p); err != nil {
		return nil, fmt.Errorf("bind wl_output: %w", err)
	}
	out := &Output{WL: p, Name: g.name, version: version, scale: 1}
	c.outputsMu.Lock()
	c.Globals.Outputs = append(c.Globals.Outputs, out)
	c.outputsMu.Unlock()

	p.SetNameHandler(func(e client.OutputNameEvent) {
		out.mu.Lock()
		out.displayName = e.Name
		out.mu.Unlock()
	})
	p.SetDescriptionHandler(func(e client.OutputDescriptionEvent) {
		out.mu.Lock()
		out.description = e.Description
		out.mu.Unlock()
	})
	p.SetScaleHandler(func(e client.OutputScaleEvent) {
		out.mu.Lock()
		// wl_surface.set_buffer_scale is unavailable before version 3.
		if c.Globals.CompositorVersion == 0 || c.Globals.CompositorVersion >= 3 {
			out.scale = e.Factor
		}
		out.mu.Unlock()
	})
	p.SetGeometryHandler(func(e client.OutputGeometryEvent) {
		out.mu.Lock()
		out.transform = client.OutputTransform(e.Transform)
		out.mu.Unlock()
	})
	p.SetModeHandler(func(e client.OutputModeEvent) {
		if e.Flags&uint32(client.OutputModeCurrent) == 0 {
			return
		}
		out.mu.Lock()
		out.width = e.Width
		out.height = e.Height
		out.mu.Unlock()
	})
	p.SetDoneHandler(func(client.OutputDoneEvent) {
		c.outputDone(out)
	})
	return out, nil
}

// outputDone stores a completed wl_output update and tells the main loop when
// anything the bar lays out against changed, including a live rotation.
func (c *Client) outputDone(out *Output) {
	out.mu.Lock()
	wasReady := out.ready
	prevName := out.emittedName
	out.ready = true
	visibleChange := wasReady && !out.matchesEmittedLocked()
	out.emittedScale = out.scale
	out.emittedName = out.displayName
	out.emittedWidth = out.width
	out.emittedHeight = out.height
	out.emittedTransform = out.transform
	newName := out.displayName
	out.mu.Unlock()
	if !wasReady || newName != prevName {
		c.WlLock()
		if c.workspaces != nil {
			c.workspaces.onOutputUpdatedLocked()
		}
		c.WlUnlock()
	}
	if !c.live {
		return
	}
	if !wasReady {
		c.emitOutputEvent(OutputEvent{Kind: OutputReady, Output: out})
	} else if visibleChange {
		c.emitOutputEvent(OutputEvent{Kind: OutputChanged, Output: out})
	}
}

func (o *Output) matchesEmittedLocked() bool {
	return o.scale == o.emittedScale &&
		o.displayName == o.emittedName &&
		o.width == o.emittedWidth &&
		o.height == o.emittedHeight &&
		o.transform == o.emittedTransform
}

func (c *Client) findOutputByName(name uint32) *Output {
	c.outputsMu.Lock()
	defer c.outputsMu.Unlock()
	for _, o := range c.Globals.Outputs {
		if o.Name == name {
			return o
		}
	}
	return nil
}

func (c *Client) findOutputByProxyID(proxyID uint32) *Output {
	c.outputsMu.Lock()
	defer c.outputsMu.Unlock()
	for _, o := range c.Globals.Outputs {
		if o.WL != nil && o.WL.ID() == proxyID {
			return o
		}
	}
	return nil
}

func (c *Client) removeOutputLocked(out *Output) {
	c.outputsMu.Lock()
	defer c.outputsMu.Unlock()
	for i, o := range c.Globals.Outputs {
		if o != out {
			continue
		}
		c.Globals.Outputs = append(c.Globals.Outputs[:i], c.Globals.Outputs[i+1:]...)
		return
	}
}

func (c *Client) OutputsSnapshot() []*Output {
	c.outputsMu.Lock()
	defer c.outputsMu.Unlock()
	out := make([]*Output, len(c.Globals.Outputs))
	copy(out, c.Globals.Outputs)
	return out
}

func (c *Client) OutputEvents() <-chan OutputEvent {
	return c.outputEvents
}

func (c *Client) emitOutputEvent(ev OutputEvent) {
	select {
	case c.outputEvents <- ev:
	default:
		fmt.Fprintf(os.Stderr, "obar: output event channel full, dropping event for %q\n", ev.Output.Snapshot().DisplayName)
	}
}
