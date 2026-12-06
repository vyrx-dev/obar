package wl

// Adapted from wlbar (MIT, Copyright (c) 2026 Daniel Vigh).
// See ../../LICENSES/wlbar-MIT.txt.

// go-wayland (rajveermalviya/go-wayland @ 2023-01-30) has a wire-format bug
// in its PutString helper: it writes the padded length as the string length
// field and copies the string bytes without appending a null terminator,
// relying on the zero-initialised buffer to provide padding.
//
// libwayland-server validates the length field strictly: it must equal
// len(string)+1 (the null terminator is counted, padding is not). This file
// provides correctly-encoded helpers for the request paths we use.

import (
	"encoding/binary"

	"github.com/rajveermalviya/go-wayland/wayland/client"
)

func putString(dst []byte, s string) int {
	strLen := len(s) + 1
	paddedLen := strLen
	if paddedLen%4 != 0 {
		paddedLen += 4 - (paddedLen % 4)
	}
	binary.LittleEndian.PutUint32(dst[0:4], uint32(strLen))
	copy(dst[4:4+len(s)], s)
	dst[4+len(s)] = 0
	return 4 + paddedLen
}

func stringSpace(s string) int {
	strLen := len(s) + 1
	if strLen%4 != 0 {
		strLen += 4 - (strLen % 4)
	}
	return 4 + strLen
}

func getLayerSurface(ctx *client.Context, shell client.Proxy, id client.Proxy, surface client.Proxy, output client.Proxy, layer uint32, namespace string) error {
	const opcode uint16 = 0
	bufLen := 8 + 4 + 4 + 4 + 4 + stringSpace(namespace)
	buf := make([]byte, bufLen)
	binary.LittleEndian.PutUint32(buf[0:4], shell.ID())
	binary.LittleEndian.PutUint32(buf[4:8], uint32(bufLen<<16)|uint32(opcode))
	binary.LittleEndian.PutUint32(buf[8:12], id.ID())
	binary.LittleEndian.PutUint32(buf[12:16], surface.ID())
	if output == nil {
		binary.LittleEndian.PutUint32(buf[16:20], 0)
	} else {
		binary.LittleEndian.PutUint32(buf[16:20], output.ID())
	}
	binary.LittleEndian.PutUint32(buf[20:24], layer)
	putString(buf[24:], namespace)
	return ctx.WriteMsg(buf, nil)
}

func bind(ctx *client.Context, reg *client.Registry, name uint32, iface string, version uint32, id client.Proxy) error {
	const opcode uint16 = 0
	bufLen := 8 + 4 + stringSpace(iface) + 4 + 4
	buf := make([]byte, bufLen)
	binary.LittleEndian.PutUint32(buf[0:4], reg.ID())
	binary.LittleEndian.PutUint32(buf[4:8], uint32(bufLen<<16)|uint32(opcode))
	binary.LittleEndian.PutUint32(buf[8:12], name)
	n := putString(buf[12:], iface)
	off := 12 + n
	binary.LittleEndian.PutUint32(buf[off:off+4], version)
	binary.LittleEndian.PutUint32(buf[off+4:off+8], id.ID())
	return ctx.WriteMsg(buf, nil)
}
