package wl

// Keyboard text input for the Wi-Fi password prompt. The compositor sends an
// XKB keymap and modifier state; xkbcommon turns a keycode into the character
// the active layout and modifiers produce, so no per-key table is hardcoded.

/*
#cgo pkg-config: xkbcommon
#include <stdlib.h>
#include <xkbcommon/xkbcommon.h>
*/
import "C"

import (
	"sync"
	"syscall"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/unix"
)

type xkbState struct {
	mu     sync.Mutex
	ctx    *C.struct_xkb_context
	keymap *C.struct_xkb_keymap
	state  *C.struct_xkb_state
	// Modifier indices are resolved once when the keymap is installed.
	ctrl []C.xkb_mod_index_t
	alt  []C.xkb_mod_index_t
	logo []C.xkb_mod_index_t
}

func (s *xkbState) modIndicesLocked(keymap *C.struct_xkb_keymap, names ...string) []C.xkb_mod_index_t {
	indices := make([]C.xkb_mod_index_t, 0, len(names))
	for _, name := range names {
		cname := C.CString(name)
		index := C.xkb_keymap_mod_get_index(keymap, cname)
		C.free(unsafe.Pointer(cname))
		if index != C.xkb_mod_index_t(^uint32(0)) {
			indices = append(indices, index)
		}
	}
	return indices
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
	s.ctrl = s.modIndicesLocked(keymap, "Control", "Ctrl")
	s.alt = s.modIndicesLocked(keymap, "Mod1", "Alt")
	s.logo = s.modIndicesLocked(keymap, "Mod4", "Super", "Logo")
}

func (s *xkbState) updateModifiers(depressed, latched, locked, group uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == nil {
		return
	}
	C.xkb_state_update_mask(s.state,
		C.xkb_mod_mask_t(depressed), C.xkb_mod_mask_t(latched), C.xkb_mod_mask_t(locked),
		0, 0, C.xkb_layout_index_t(group))
}

func (s *xkbState) modActiveLocked(indices []C.xkb_mod_index_t) bool {
	for _, index := range indices {
		if C.xkb_state_mod_index_is_active(s.state, index, C.XKB_STATE_MODS_EFFECTIVE) > 0 {
			return true
		}
	}
	return false
}

// resolveKey returns the layout text and effective modifiers for one evdev
// keycode in one XKB lock acquisition.
func (s *xkbState) resolveKey(key uint32) (ch rune, ctrl, alt, logo bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == nil {
		return 0, false, false, false
	}
	keycode := C.xkb_keycode_t(key + 8)
	sym := C.xkb_state_key_get_one_sym(s.state, keycode)
	if sym != 0 {
		var buffer [16]C.char
		n := C.xkb_keysym_to_utf8(sym, &buffer[0], C.size_t(len(buffer)))
		if n > 1 {
			text := C.GoStringN(&buffer[0], n-1)
			ch, _ = utf8.DecodeRuneInString(text)
		}
	}
	ctrl = s.modActiveLocked(s.ctrl)
	alt = s.modActiveLocked(s.alt)
	logo = s.modActiveLocked(s.logo)
	return ch, ctrl, alt, logo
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
	s.ctrl, s.alt, s.logo = nil, nil, nil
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
