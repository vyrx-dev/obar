package wl

// Adapted from wlbar (MIT, Copyright (c) 2026 Daniel Vigh).
// See LICENSE.wlbar.

import (
	"fmt"
	"syscall"

	"github.com/rajveermalviya/go-wayland/wayland/client"
	"golang.org/x/sys/unix"
)

// ShmBuffer pairs a wl_buffer with its mmap'd pixel memory.
type ShmBuffer struct {
	Buffer *client.Buffer
	Data   []byte
	Width  int32
	Height int32
	Stride int32

	busy            bool
	destroyWhenFree bool
	fd              int
	pool            *client.ShmPool
	onRelease       func(*ShmBuffer)
}

// NewShmBuffer allocates one ARGB8888 shm buffer. The bytes are laid out as
// BGRA on little-endian machines, matching 0xAARRGGBB words.
func NewShmBuffer(c *Client, width, height int32) (*ShmBuffer, error) {
	return NewShmBufferFormat(c, width, height, width*4, uint32(client.ShmFormatArgb8888))
}

// NewShmBufferFormat allocates a shm buffer with the exact stride and wl_shm
// format the compositor asked for, which is what wlr-screencopy requires.
func NewShmBufferFormat(c *Client, width, height, stride int32, format uint32) (*ShmBuffer, error) {
	size := stride * height

	fd, err := unix.MemfdCreate("obar-shm", unix.MFD_CLOEXEC)
	if err != nil {
		return nil, fmt.Errorf("memfd_create: %w", err)
	}
	if err := unix.Ftruncate(fd, int64(size)); err != nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("ftruncate: %w", err)
	}
	data, err := unix.Mmap(fd, 0, int(size), unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("mmap: %w", err)
	}

	pool, err := c.Globals.Shm.CreatePool(fd, size)
	if err != nil {
		_ = unix.Munmap(data)
		_ = unix.Close(fd)
		return nil, fmt.Errorf("create_pool: %w", err)
	}
	buf, err := pool.CreateBuffer(0, width, height, stride, format)
	if err != nil {
		_ = pool.Destroy()
		_ = unix.Munmap(data)
		_ = unix.Close(fd)
		return nil, fmt.Errorf("create_buffer: %w", err)
	}

	b := &ShmBuffer{
		Buffer: buf,
		Data:   data,
		Width:  width,
		Height: height,
		Stride: stride,
		fd:     fd,
		pool:   pool,
	}
	buf.SetReleaseHandler(func(client.BufferReleaseEvent) {
		c.WlLock()
		b.busy = false
		if b.onRelease != nil {
			b.onRelease(b)
		}
		c.WlUnlock()
	})
	return b, nil
}

func (b *ShmBuffer) Available() bool { return !b.busy }

func (b *ShmBuffer) MarkBusy() { b.busy = true }

func (b *ShmBuffer) Destroy() {
	if b.Buffer != nil {
		_ = b.Buffer.Destroy()
		b.Buffer = nil
	}
	if b.pool != nil {
		_ = b.pool.Destroy()
		b.pool = nil
	}
	if b.Data != nil {
		_ = unix.Munmap(b.Data)
		b.Data = nil
	}
	if b.fd != 0 {
		_ = syscall.Close(b.fd)
		b.fd = 0
	}
}
