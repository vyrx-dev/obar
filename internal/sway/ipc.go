package sway

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
)

const (
	ipcMagic      = "i3-ipc"
	ipcHeaderSize = 14
	maxPayload    = 1 << 20
	ipcTimeout    = 2 * time.Second

	ipcRunCommand     uint32 = 0
	ipcGetWorkspaces  uint32 = 1
	ipcSubscribe      uint32 = 2
	ipcEventWorkspace uint32 = 0x80000000
	ipcEventBit       uint32 = 0x80000000
)

// readMessage reads one binary i3-IPC frame from r. It validates the magic and
// length cap before allocating the payload buffer.
func readMessage(r io.Reader) (uint32, []byte, error) {
	var header [ipcHeaderSize]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return 0, nil, fmt.Errorf("read sway ipc header: %w", err)
	}
	if !bytes.Equal(header[:6], []byte(ipcMagic)) {
		return 0, nil, fmt.Errorf("invalid sway ipc magic %q", header[:6])
	}
	length := binary.NativeEndian.Uint32(header[6:10])
	typ := binary.NativeEndian.Uint32(header[10:14])
	if length > maxPayload {
		return 0, nil, fmt.Errorf("sway ipc payload length %d exceeds %d bytes", length, maxPayload)
	}
	payload := make([]byte, length)
	if length > 0 {
		if _, err := io.ReadFull(r, payload); err != nil {
			return 0, nil, fmt.Errorf("read sway ipc payload: %w", err)
		}
	}
	return typ, payload, nil
}

// writeMessage writes one binary i3-IPC frame to w, retrying short writes.
func writeMessage(w io.Writer, typ uint32, payload []byte) error {
	if len(payload) > maxPayload {
		return fmt.Errorf("sway ipc payload length %d exceeds %d bytes", len(payload), maxPayload)
	}
	var header [ipcHeaderSize]byte
	copy(header[:6], ipcMagic)
	binary.NativeEndian.PutUint32(header[6:10], uint32(len(payload)))
	binary.NativeEndian.PutUint32(header[10:14], typ)
	if err := writeFull(w, header[:]); err != nil {
		return fmt.Errorf("write sway ipc header: %w", err)
	}
	if len(payload) > 0 {
		if err := writeFull(w, payload); err != nil {
			return fmt.Errorf("write sway ipc payload: %w", err)
		}
	}
	return nil
}

func writeFull(w io.Writer, b []byte) error {
	for len(b) > 0 {
		n, err := w.Write(b)
		if n < 0 || n > len(b) {
			return fmt.Errorf("invalid write count %d", n)
		}
		b = b[n:]
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
	}
	return nil
}

// errMalformedSubscribeReply is returned when Sway accepts the connection but
// rejects the workspace subscription or returns an invalid reply.
func validateSubscribeReply(payload []byte) error {
	var reply struct {
		Success bool `json:"success"`
	}
	if err := json.Unmarshal(payload, &reply); err != nil {
		return fmt.Errorf("decode sway subscribe reply: %w", err)
	}
	if !reply.Success {
		return errors.New("sway rejected workspace subscription")
	}
	return nil
}
