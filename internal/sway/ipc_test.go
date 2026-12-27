package sway

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"strings"
	"testing"
)

func TestReadWriteMessageRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	payload := []byte(`["workspace"]`)
	if err := writeMessage(&buf, ipcSubscribe, payload); err != nil {
		t.Fatalf("writeMessage() = %v", err)
	}
	raw := buf.Bytes()
	if len(raw) != ipcHeaderSize+len(payload) {
		t.Fatalf("frame length = %d, want %d", len(raw), ipcHeaderSize+len(payload))
	}
	if got := string(raw[:6]); got != ipcMagic {
		t.Fatalf("magic = %q, want %q", got, ipcMagic)
	}
	if got := binary.NativeEndian.Uint32(raw[6:10]); got != uint32(len(payload)) {
		t.Fatalf("header length = %d, want %d", got, len(payload))
	}
	if got := binary.NativeEndian.Uint32(raw[10:14]); got != ipcSubscribe {
		t.Fatalf("header type = %d, want %d", got, ipcSubscribe)
	}
	if got := raw[14:]; !bytes.Equal(got, payload) {
		t.Fatalf("payload = %q, want %q", got, payload)
	}

	typ, got, err := readMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("readMessage() = %v", err)
	}
	if typ != ipcSubscribe {
		t.Fatalf("type = %d, want %d", typ, ipcSubscribe)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("payload = %q, want %q", got, payload)
	}
}

func TestReadMessageEmptyPayload(t *testing.T) {
	var buf bytes.Buffer
	if err := writeMessage(&buf, ipcGetWorkspaces, nil); err != nil {
		t.Fatalf("writeMessage() = %v", err)
	}
	typ, payload, err := readMessage(&buf)
	if err != nil {
		t.Fatalf("readMessage() = %v", err)
	}
	if typ != ipcGetWorkspaces || len(payload) != 0 {
		t.Fatalf("got type %d payload %q, want type %d empty payload", typ, payload, ipcGetWorkspaces)
	}
}

type chunkReader struct {
	data  []byte
	chunk int
}

func (r *chunkReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := r.chunk
	if n > len(p) {
		n = len(p)
	}
	if n > len(r.data) {
		n = len(r.data)
	}
	copy(p[:n], r.data[:n])
	r.data = r.data[n:]
	return n, nil
}

func TestReadMessageHandlesFragmentedReads(t *testing.T) {
	var buf bytes.Buffer
	payload := []byte(`{"fragmented":true}`)
	if err := writeMessage(&buf, ipcRunCommand, payload); err != nil {
		t.Fatalf("writeMessage() = %v", err)
	}
	for _, chunk := range []int{1, 2, 3, 5, 7, 13, 14} {
		typ, got, err := readMessage(&chunkReader{data: append([]byte(nil), buf.Bytes()...), chunk: chunk})
		if err != nil {
			t.Fatalf("chunk %d: readMessage() = %v", chunk, err)
		}
		if typ != ipcRunCommand || !bytes.Equal(got, payload) {
			t.Fatalf("chunk %d: got type %d payload %q, want type %d payload %q", chunk, typ, got, ipcRunCommand, payload)
		}
	}
}

type shortWriter struct {
	buf bytes.Buffer
	max int
}

func (w *shortWriter) Write(p []byte) (int, error) {
	if len(p) > w.max {
		p = p[:w.max]
	}
	return w.buf.Write(p)
}

func TestWriteMessageHandlesShortWrites(t *testing.T) {
	var want bytes.Buffer
	payload := []byte(`workspace --no-auto-back-and-forth "dev"`)
	if err := writeMessage(&want, ipcRunCommand, payload); err != nil {
		t.Fatalf("writeMessage() = %v", err)
	}
	for _, max := range []int{1, 2, 3, 7, 13} {
		var short shortWriter
		short.max = max
		if err := writeMessage(&short, ipcRunCommand, payload); err != nil {
			t.Fatalf("max %d: writeMessage() = %v", max, err)
		}
		if !bytes.Equal(short.buf.Bytes(), want.Bytes()) {
			t.Fatalf("max %d: bytes = %q, want %q", max, short.buf.Bytes(), want.Bytes())
		}
	}
}

type zeroWriter struct{}

func (zeroWriter) Write([]byte) (int, error) { return 0, nil }

func TestWriteMessageRejectsZeroProgress(t *testing.T) {
	err := writeMessage(zeroWriter{}, ipcGetWorkspaces, nil)
	if !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("writeMessage() = %v, want io.ErrShortWrite", err)
	}
}

func TestReadMessageRejectsBadMagic(t *testing.T) {
	var header [ipcHeaderSize]byte
	copy(header[:6], "i3-ipX")
	binary.NativeEndian.PutUint32(header[6:10], 2)
	binary.NativeEndian.PutUint32(header[10:14], ipcGetWorkspaces)
	frame := append(header[:], 'o', 'k')
	_, _, err := readMessage(bytes.NewReader(frame))
	if err == nil || !strings.Contains(err.Error(), "magic") {
		t.Fatalf("readMessage() = %v, want magic error", err)
	}
}

type countingReader struct {
	data  []byte
	read  int
	reads int
}

func (r *countingReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	r.read += n
	r.reads++
	return n, nil
}

func TestReadMessageRejectsOversizedPayloadBeforeAllocation(t *testing.T) {
	for _, length := range []uint32{maxPayload + 1, math.MaxUint32} {
		var header [ipcHeaderSize]byte
		copy(header[:6], ipcMagic)
		binary.NativeEndian.PutUint32(header[6:10], length)
		binary.NativeEndian.PutUint32(header[10:14], ipcGetWorkspaces)
		reader := &countingReader{data: append([]byte(nil), header[:]...)}
		_, _, err := readMessage(reader)
		if err == nil || !strings.Contains(err.Error(), "exceeds") {
			t.Fatalf("length %d: readMessage() = %v, want payload length error", length, err)
		}
		if reader.read != ipcHeaderSize || reader.reads != 1 {
			t.Fatalf("length %d: read %d bytes in %d reads, want only the %d-byte header in one read", length, reader.read, reader.reads, ipcHeaderSize)
		}
	}
}

func TestWriteMessageRejectsOversizedPayload(t *testing.T) {
	var buf bytes.Buffer
	err := writeMessage(&buf, ipcGetWorkspaces, make([]byte, maxPayload+1))
	if err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("writeMessage() = %v, want payload length error", err)
	}
	if buf.Len() != 0 {
		t.Fatalf("writeMessage() wrote %d bytes before rejecting payload", buf.Len())
	}
}

func TestReadMessageReportsTruncatedFrame(t *testing.T) {
	var buf bytes.Buffer
	if err := writeMessage(&buf, ipcGetWorkspaces, []byte("abcd")); err != nil {
		t.Fatalf("writeMessage() = %v", err)
	}
	frame := buf.Bytes()
	for _, cut := range []int{5, ipcHeaderSize, ipcHeaderSize + 2} {
		if _, _, err := readMessage(bytes.NewReader(frame[:cut])); err == nil {
			t.Fatalf("truncated frame at %d bytes unexpectedly succeeded", cut)
		}
	}
}
