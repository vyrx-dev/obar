package wl

import (
	"encoding/binary"
	"syscall"

	"github.com/rajveermalviya/go-wayland/wayland/client"
)

// ext_workspace_v1 wire opcodes from internal/wl/proto/extworkspace/ext-workspace-v1.xml.
const (
	extWorkspaceManagerEvWorkspaceGroup uint32 = 0
	extWorkspaceManagerEvWorkspace      uint32 = 1
	extWorkspaceManagerEvDone           uint32 = 2
	extWorkspaceManagerEvFinished       uint32 = 3

	extWorkspaceGroupEvCapabilities   uint32 = 0
	extWorkspaceGroupEvOutputEnter    uint32 = 1
	extWorkspaceGroupEvOutputLeave    uint32 = 2
	extWorkspaceGroupEvWorkspaceEnter uint32 = 3
	extWorkspaceGroupEvWorkspaceLeave uint32 = 4
	extWorkspaceGroupEvRemoved        uint32 = 5

	extWorkspaceHandleEvID           uint32 = 0
	extWorkspaceHandleEvName         uint32 = 1
	extWorkspaceHandleEvCoordinates  uint32 = 2
	extWorkspaceHandleEvState        uint32 = 3
	extWorkspaceHandleEvCapabilities uint32 = 4
	extWorkspaceHandleEvRemoved      uint32 = 5

	// Outgoing destructor opcodes for server-created child handles.
	extWorkspaceGroupReqDestroy  uint16 = 1
	extWorkspaceHandleReqDestroy uint16 = 0
)

func closeUnexpectedFD(fd int) {
	if fd >= 0 {
		_ = syscall.Close(fd)
	}
}

func decodeUint32Arg(data []byte) (uint32, bool) {
	if len(data) != 4 {
		return 0, false
	}
	return binary.NativeEndian.Uint32(data[0:4]), true
}

func decodeStringArg(data []byte) (string, bool) {
	if len(data) < 4 {
		return "", false
	}
	rawLen := binary.NativeEndian.Uint32(data[0:4])
	if rawLen == 0 {
		return "", len(data) == 4
	}
	strLen := int(rawLen)
	if strLen < 0 || strLen > len(data)-4 {
		return "", false
	}
	padded := (strLen + 3) &^ 3
	if padded < strLen || 4+padded != len(data) {
		return "", false
	}
	if data[4+strLen-1] != 0 {
		return "", false
	}
	return string(data[4 : 4+strLen-1]), true
}

func decodeUint32ArrayArg(data []byte) ([]uint32, bool) {
	if len(data) < 4 {
		return nil, false
	}
	rawLen := binary.NativeEndian.Uint32(data[0:4])
	byteLen := int(rawLen)
	if byteLen < 0 || byteLen%4 != 0 || byteLen > len(data)-4 {
		return nil, false
	}
	if 4+byteLen != len(data) {
		return nil, false
	}
	if byteLen == 0 {
		return nil, true
	}
	out := make([]uint32, byteLen/4)
	for i := range out {
		off := 4 + i*4
		out[i] = binary.NativeEndian.Uint32(data[off : off+4])
	}
	return out, true
}

// sendEmptyRequest writes an 8-byte argument-free Wayland request for a
// server-created child object without touching client.Context's client-ID map.
func sendEmptyRequest(ctx *client.Context, objectID uint32, opcode uint16) error {
	var buf [8]byte
	binary.NativeEndian.PutUint32(buf[0:4], objectID)
	binary.NativeEndian.PutUint32(buf[4:8], (8<<16)|uint32(opcode))
	return ctx.WriteMsg(buf[:], nil)
}
