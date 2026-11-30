package wl

// Keyboard text input for the Wi-Fi password prompt. The compositor sends an
// XKB keymap and modifier state; xkbcommon turns a keycode into the character
// the active layout and modifiers produce, so no per-key table is hardcoded.

/*
#cgo pkg-config: xkbcommon
#include <stdlib.h>
#include <xkbcommon/xkbcommon.h>

static int obar_ctrl_active(struct xkb_state *state) {
	return xkb_state_mod_name_is_active(state, XKB_MOD_NAME_CTRL, XKB_STATE_MODS_DEPRESSED);
}
*/
import "C"

import (
	"sync"
	"syscall"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/unix"
)

// KeyEvent is one key press with its layout text, if any.
type KeyEvent struct {
	Key  uint32
	Rune rune
	// Ctrl reports whether a Control key is held. Shortcuts use it so a plain
	// C or S stays inert.
	Ctrl bool
}

type xkbState struct {
	mu     sync.Mutex
	ctx    *C.struct_xkb_context
	keymap *C.struct_xkb_keymap
	state  *C.struct_xkb_state
}

func newXKBState() *xkbState {
	s := &xkbState{}
	s.ctx = C.xkb_context_new(C.XKB_CONTEXT_NO_FLAGS)
	return s
}

// setKeymap replaces the active keymap from the compositor's text keymap.
func (s *xkbState) setKeymap(text []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx == nil || len(text) == 0 {
		return
	}
	cstr := C.CString(string(text))
	defer C.free(unsafe.Pointer(cstr))
	keymap := C.xkb_keymap_new_from_string(s.ctx, cstr, C.XKB_KEYMAP_FORMAT_TEXT_V1, 0)
	if keymap == nil {
		return
	}
	state := C.xkb_state_new(keymap)
	if state == nil {
		C.xkb_keymap_unref(keymap)
		return
	}
	if s.state != nil {
		C.xkb_state_unref(s.state)
	}
	if s.keymap != nil {
		C.xkb_keymap_unref(s.keymap)
	}
	s.keymap, s.state = keymap, state
}

func (s *xkbState) updateModifiers(depressed, latched, locked uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == nil {
		return
	}
	C.xkb_state_update_mask(s.state,
		C.xkb_mod_mask_t(depressed), C.xkb_mod_mask_t(latched), C.xkb_mod_mask_t(locked),
		0, 0, 0)
}

// ctrlActive reports whether the layout's Control modifier is held. It is the
// fallback for shortcuts when the compositor's keymap is unavailable and the
// raw Control keycode tracking has not seen the press.
func (s *xkbState) ctrlActive() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == nil {
		return false
	}
	return C.obar_ctrl_active(s.state) == 1
}

// runeFor returns the UTF-8 text for one evdev keycode, or 0 for a special key.
func (s *xkbState) runeFor(key uint32) rune {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == nil {
		return 0
	}
	keycode := C.xkb_keycode_t(key + 8)
	sym := C.xkb_state_key_get_one_sym(s.state, keycode)
	if sym == 0 {
		return 0
	}
	var buffer [16]C.char
	n := C.xkb_keysym_to_utf8(sym, &buffer[0], C.size_t(len(buffer)))
	if n <= 1 {
		return 0
	}
	text := C.GoStringN(&buffer[0], n-1)
	r, _ := utf8.DecodeRuneInString(text)
	return r
}

func (s *xkbState) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != nil {
		C.xkb_state_unref(s.state)
		s.state = nil
	}
	if s.keymap != nil {
		C.xkb_keymap_unref(s.keymap)
		s.keymap = nil
	}
	if s.ctx != nil {
		C.xkb_context_unref(s.ctx)
		s.ctx = nil
	}
}

// readKeymap reads the keymap fd the compositor sent. The fd is an mmap'd
// memfd with its file offset at the end, so a sequential Read returns zero
// bytes; map it instead. The fd is always closed.
func readKeymap(fd int, size uint32) []byte {
	defer syscall.Close(fd)
	if size == 0 || size > 1<<20 {
		return nil
	}
	data, err := unix.Mmap(fd, 0, int(size), unix.PROT_READ, unix.MAP_PRIVATE)
	if err != nil {
		return nil
	}
	defer unix.Munmap(data)
	out := make([]byte, len(data))
	copy(out, data)
	return out
}
