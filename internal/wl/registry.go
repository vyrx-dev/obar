package wl

// Adapted from wlbar (MIT, Copyright (c) 2026 Daniel Vigh).
// See ../../LICENSES/wlbar-MIT.txt.

import (
	"fmt"
	"os"
	"slices"
	"sync"

	"github.com/rajveermalviya/go-wayland/wayland/client"

	"github.com/vyrx-dev/obar/internal/wl/proto/backgroundeffect"
	"github.com/vyrx-dev/obar/internal/wl/proto/layershell"
	"github.com/vyrx-dev/obar/internal/wl/proto/xdgoutput"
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
	outputCore  // committed wl_output properties
	pendingCore outputCore
	ready       bool
	emitted     OutputInfo

	xdg                     *xdgoutput.ZxdgOutputV1
	xdgVersion              uint32
	logical, pendingLogical outputSize
}

type outputCore struct {
	displayName, description string
	scale, width, height     int32
	transform                client.OutputTransform
}

type outputSize struct{ width, height int32 }

// OutputInfo reports transformed mode pixels in Width and Height. LogicalWidth
// and LogicalHeight are desktop coordinates, estimated from the integer buffer
// scale when the compositor hasn't supplied a usable xdg-output size.
type OutputInfo struct {
	DisplayName                 string
	Description                 string
	Scale                       int32
	Width, Height               int32
	LogicalWidth, LogicalHeight int32
	Transform                   client.OutputTransform
	Ready                       bool
}

func (o *Output) Snapshot() OutputInfo {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.snapshotLocked()
}

func (o *Output) snapshotLocked() OutputInfo {
	w, h := transformedModeSize(o.width, o.height, o.transform)
	logical := o.logical
	if logical.width <= 0 || logical.height <= 0 {
		scale := max(1, o.scale)
		logical = outputSize{w / scale, h / scale}
	}
	return OutputInfo{
		DisplayName: o.displayName, Description: o.description, Scale: o.scale,
		Width: w, Height: h, LogicalWidth: logical.width, LogicalHeight: logical.height,
		Transform: o.transform, Ready: o.ready,
	}
}

// transformedModeSize swaps the mode axes for quarter turns. xdg-output
// logical sizes already include this transform.
func transformedModeSize(width, height int32, transform client.OutputTransform) (int32, int32) {
	switch transform {
	case client.OutputTransform90, client.OutputTransform270,
		client.OutputTransformFlipped90, client.OutputTransformFlipped270:
		return height, width
	default:
		return width, height
	}
}

func (c *Client) bindRegistry() error {
	c.WlLock()
	defer c.WlUnlock()
	reg, err := c.display.GetRegistry()
	if err != nil {
		return fmt.Errorf("get_registry: %w", err)
	}
	c.registry = reg

	reg.SetGlobalHandler(func(e client.RegistryGlobalEvent) {
		g := global{name: e.Name, iface: e.Interface, version: e.Version}
		c.WlLock()
		defer c.WlUnlock()
		switch {
		case g.iface == "ext_workspace_manager_v1":
			c.addWorkspaceGlobalLocked(g)
			if c.workspaces != nil {
				c.workspaces.onGlobalAdvertisedLocked(g)
			}
		case !c.globalsResolved:
			c.pending = append(c.pending, g)
		case g.iface == "wl_output":
			if _, err := c.bindOutputLocked(g); err != nil {
				fmt.Fprintf(os.Stderr, "obar: bind late wl_output: %v\n", err)
			}
		case g.iface == "zxdg_output_manager_v1":
			c.bindXdgManagerLocked(g)
		}
	})
	reg.SetGlobalRemoveHandler(func(e client.RegistryGlobalRemoveEvent) {
		if c.bgEffectName != 0 && e.Name == c.bgEffectName {
			c.clearBackgroundEffectCaps()
			return
		}
		c.WlLock()
		if !c.globalsResolved {
			c.pending = slices.DeleteFunc(c.pending, func(g global) bool { return g.name == e.Name })
		}
		if c.xdgManager != nil && c.xdgManagerName == e.Name {
			var changed []*Output
			for _, out := range c.OutputsSnapshot() {
				if out.detachXdgLocked() {
					changed = append(changed, out)
				}
			}
			_ = c.xdgManager.Destroy()
			c.xdgManager, c.xdgManagerName, c.xdgVersion = nil, 0, 0
			c.WlUnlock()
			if c.live {
				for _, out := range changed {
					c.emitOutputEvent(OutputEvent{Kind: OutputChanged, Output: out})
				}
			}
			return
		}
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
			out.detachXdgLocked()
			if out.version == 0 || out.version >= 3 {
				_ = out.WL.Release()
			} else {
				c.ctx.Unregister(out.WL)
			}
		}
		c.WlUnlock()
		if out != nil && c.live {
			c.emitOutputEvent(OutputEvent{Kind: OutputRemoved, Output: out})
		}
	})
	return nil
}

func (c *Client) resolveGlobals() error {
	c.WlLock()
	defer c.WlUnlock()
	for _, g := range c.pending {
		if g.iface == "zxdg_output_manager_v1" {
			c.bindXdgManagerLocked(g)
		}
	}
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
	c.globalsResolved = true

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

func (c *Client) xdgError(err error) {
	c.xdgErrorOnce.Do(func() {
		fmt.Fprintf(os.Stderr, "obar: xdg-output unavailable, estimating logical size: %v\n", err)
	})
}

func (c *Client) bindXdgManagerLocked(g global) {
	if c.xdgManager != nil || g.version == 0 {
		return
	}
	mgr := xdgoutput.NewZxdgOutputManagerV1(c.ctx)
	version := min(g.version, 3)
	if err := bind(c.ctx, c.registry, g.name, g.iface, version, mgr); err != nil {
		c.ctx.Unregister(mgr)
		c.xdgError(err)
		return
	}
	c.xdgManager, c.xdgManagerName, c.xdgVersion = mgr, g.name, version
	for _, out := range c.OutputsSnapshot() {
		c.attachXdgLocked(out)
	}
}

func (c *Client) attachXdgLocked(out *Output) {
	if c.xdgManager == nil || out.version < 2 || out.xdg != nil {
		return
	}
	child, err := c.xdgManager.GetXdgOutput(out.WL)
	if err != nil {
		c.ctx.Unregister(child)
		c.xdgError(err)
		return
	}
	out.mu.Lock()
	out.xdg, out.xdgVersion = child, c.xdgVersion
	out.mu.Unlock()
	child.SetLogicalSizeHandler(func(e xdgoutput.ZxdgOutputV1LogicalSizeEvent) {
		out.mu.Lock()
		if out.xdg == child {
			out.pendingLogical = outputSize{e.Width, e.Height}
		}
		out.mu.Unlock()
	})
	// From v3 onward only wl_output.done completes the joint batch.
	if c.xdgVersion < 3 {
		child.SetDoneHandler(func(xdgoutput.ZxdgOutputV1DoneEvent) {
			out.mu.Lock()
			if out.xdg != child {
				out.mu.Unlock()
				return
			}
			out.logical = out.pendingLogical
			changed := out.recordChangeLocked()
			out.mu.Unlock()
			if changed && c.live {
				c.emitOutputEvent(OutputEvent{Kind: OutputChanged, Output: out})
			}
		})
	}
}

// detachXdgLocked drops both generations of size before destroying the child.
// The caller sends any fallback notification after releasing WlLock.
func (o *Output) detachXdgLocked() bool {
	o.mu.Lock()
	child := o.xdg
	o.xdg, o.xdgVersion = nil, 0
	o.logical, o.pendingLogical = outputSize{}, outputSize{}
	changed := o.recordChangeLocked()
	o.mu.Unlock()
	if child != nil {
		_ = child.Destroy()
	}
	return changed
}

func (c *Client) bindOutputLocked(g global) (*Output, error) {
	if out := c.findOutputByName(g.name); out != nil {
		return out, nil
	}
	p := client.NewOutput(c.ctx)
	version := min(g.version, 4)
	if err := bind(c.ctx, c.registry, g.name, g.iface, version, p); err != nil {
		c.ctx.Unregister(p)
		return nil, fmt.Errorf("bind wl_output: %w", err)
	}
	core := outputCore{scale: 1}
	out := &Output{WL: p, Name: g.name, version: version, outputCore: core, pendingCore: core}
	c.outputsMu.Lock()
	c.Globals.Outputs = append(c.Globals.Outputs, out)
	c.outputsMu.Unlock()

	p.SetNameHandler(func(e client.OutputNameEvent) {
		out.mu.Lock()
		out.pendingCore.displayName = e.Name
		out.mu.Unlock()
	})
	p.SetDescriptionHandler(func(e client.OutputDescriptionEvent) {
		out.mu.Lock()
		out.pendingCore.description = e.Description
		out.mu.Unlock()
	})
	p.SetScaleHandler(func(e client.OutputScaleEvent) {
		out.mu.Lock()
		// wl_surface.set_buffer_scale is unavailable before version 3.
		if c.Globals.CompositorVersion == 0 || c.Globals.CompositorVersion >= 3 {
			out.pendingCore.scale = e.Factor
		}
		out.mu.Unlock()
	})
	p.SetGeometryHandler(func(e client.OutputGeometryEvent) {
		out.mu.Lock()
		out.pendingCore.transform = client.OutputTransform(e.Transform)
		if version == 1 {
			out.transform = out.pendingCore.transform
		}
		notify := version == 1 && out.ready
		out.mu.Unlock()
		if notify {
			c.outputDone(out)
		}
	})
	p.SetModeHandler(func(e client.OutputModeEvent) {
		if e.Flags&uint32(client.OutputModeCurrent) == 0 {
			return
		}
		out.mu.Lock()
		out.pendingCore.width, out.pendingCore.height = e.Width, e.Height
		out.mu.Unlock()
		// Legacy outputs have no done event. The current mode makes one usable.
		if version == 1 {
			c.outputDone(out)
		}
	})
	p.SetDoneHandler(func(client.OutputDoneEvent) { c.outputDone(out) })
	c.attachXdgLocked(out)
	return out, nil
}

// outputDone commits the core batch and, at v3, the xdg batch. Staging
// retains the last values when a subsequent batch updates only some fields.
func (c *Client) outputDone(out *Output) {
	out.mu.Lock()
	wasReady := out.ready
	prevName := out.emitted.DisplayName
	out.outputCore = out.pendingCore
	if out.xdgVersion >= 3 {
		out.logical = out.pendingLogical
	}
	out.ready = true
	visibleChange := out.recordChangeLocked()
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

func (o *Output) recordChangeLocked() bool {
	if !o.ready {
		return false
	}
	info := o.snapshotLocked()
	changed := !o.matchesEmittedLocked(info)
	o.emitted = info
	return changed
}

func (o *Output) matchesEmittedLocked(info OutputInfo) bool {
	prev := o.emitted
	return info.Scale == prev.Scale && info.DisplayName == prev.DisplayName &&
		info.Width == prev.Width && info.Height == prev.Height &&
		info.LogicalWidth == prev.LogicalWidth && info.LogicalHeight == prev.LogicalHeight &&
		info.Transform == prev.Transform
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
