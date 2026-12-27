// Package workspaces defines the compositor-neutral workspace model and source
// contract shared by bar rendering, input handling, and workspace backends.
package workspaces

import "strconv"

// Workspace is one workspace row rendered by the bar.
//
// Field names and JSON tags preserve the niri IPC workspace representation so
// the native niri backend can alias this type without conversion overhead.
type Workspace struct {
	ID        uint64  `json:"id"`
	Idx       int     `json:"idx"`
	Name      *string `json:"name"`
	Output    string  `json:"output"`
	IsUrgent  bool    `json:"is_urgent"`
	IsActive  bool    `json:"is_active"`
	IsFocused bool    `json:"is_focused"`
}

// Label is the workspace name when set and non-empty, otherwise its numeric
// index.
func (w Workspace) Label() string {
	if w.Name != nil && *w.Name != "" {
		return *w.Name
	}
	return strconv.Itoa(w.Idx)
}

// Equal reports whether a and b represent identical workspace state, comparing
// optional Name pointers by value.
func Equal(a, b Workspace) bool {
	if a.ID != b.ID ||
		a.Idx != b.Idx ||
		a.Output != b.Output ||
		a.IsUrgent != b.IsUrgent ||
		a.IsActive != b.IsActive ||
		a.IsFocused != b.IsFocused {
		return false
	}
	if a.Name == nil || b.Name == nil {
		return a.Name == b.Name
	}
	return *a.Name == *b.Name
}

// NaturalLess compares strings with ASCII digit runs ordered numerically
// without integer overflow, and remaining bytes ordered lexicographically.
// Strings that are equal after numeric normalization (such as "2" and "02")
// break ties deterministically by shorter length first, then bytewise order.
func NaturalLess(a, b string) bool {
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		if isASCIIByteDigit(a[i]) && isASCIIByteDigit(b[j]) {
			ai := i
			for ai < len(a) && isASCIIByteDigit(a[ai]) {
				ai++
			}
			bj := j
			for bj < len(b) && isASCIIByteDigit(b[bj]) {
				bj++
			}
			if cmp := compareDigitRuns(a[i:ai], b[j:bj]); cmp != 0 {
				return cmp < 0
			}
			i, j = ai, bj
			continue
		}
		if a[i] != b[j] {
			return a[i] < b[j]
		}
		i++
		j++
	}
	if i != len(a) || j != len(b) {
		return i == len(a)
	}
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}

func isASCIIByteDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func compareDigitRuns(a, b string) int {
	aSig := trimLeadingZeros(a)
	bSig := trimLeadingZeros(b)
	if len(aSig) != len(bSig) {
		if len(aSig) < len(bSig) {
			return -1
		}
		return 1
	}
	if aSig < bSig {
		return -1
	}
	if aSig > bSig {
		return 1
	}
	return 0
}

func trimLeadingZeros(s string) string {
	i := 0
	for i < len(s) && s[i] == '0' {
		i++
	}
	return s[i:]
}

// Source supplies live workspace snapshots and best-effort activation for one
// compositor backend.
//
// Implementations must keep Updates coalesced (capacity 1, non-blocking) and
// never close it on shutdown, return caller-owned slices with immutable
// values from snapshot getters, and make Close idempotent and safe against
// concurrent readers and Focus calls.
type Source interface {
	Updates() <-chan struct{}
	WorkspacesFor(output string) []Workspace
	WorkspacesAll() []Workspace
	FocusedOutput() (string, bool)
	Focus(id uint64) error
	Close() error
}
