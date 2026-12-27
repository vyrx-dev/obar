package workspaces

import (
	"slices"
	"testing"
)

func strPtr(s string) *string { return &s }

func TestWorkspaceLabel(t *testing.T) {
	tests := []struct {
		name string
		ws   Workspace
		want string
	}{
		{name: "nil name falls back to idx", ws: Workspace{Idx: 3}, want: "3"},
		{name: "empty name pointer falls back to idx", ws: Workspace{Idx: 7, Name: strPtr("")}, want: "7"},
		{name: "non-empty name wins", ws: Workspace{Idx: 2, Name: strPtr("web")}, want: "web"},
		{name: "zero idx with nil name", ws: Workspace{Idx: 0}, want: "0"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.ws.Label(); got != tc.want {
				t.Fatalf("Label() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestEqual(t *testing.T) {
	base := Workspace{
		ID:        10,
		Idx:       1,
		Name:      strPtr("code"),
		Output:    "DP-1",
		IsUrgent:  false,
		IsActive:  true,
		IsFocused: true,
	}
	sameValueDiffPtr := base
	sameValueDiffPtr.Name = strPtr("code")
	if !Equal(base, sameValueDiffPtr) {
		t.Fatal("Equal() = false for independently allocated equal Name pointers")
	}

	diffName := base
	diffName.Name = strPtr("web")
	if Equal(base, diffName) {
		t.Fatal("Equal() = true for different Name values")
	}

	nilName := base
	nilName.Name = nil
	if Equal(base, nilName) {
		t.Fatal("Equal() = true for non-nil vs nil Name")
	}
	if !Equal(nilName, Workspace{
		ID:        10,
		Idx:       1,
		Output:    "DP-1",
		IsActive:  true,
		IsFocused: true,
	}) {
		t.Fatal("Equal() = false for two nil-Name equal workspaces")
	}

	emptyName := base
	emptyName.Name = strPtr("")
	if Equal(nilName, emptyName) {
		t.Fatal("Equal() = true for nil Name vs empty string pointer")
	}

	diffFlags := base
	diffFlags.IsUrgent = true
	if Equal(base, diffFlags) {
		t.Fatal("Equal() = true when IsUrgent differs")
	}
}

func TestNaturalLess(t *testing.T) {
	got := []string{
		"web10",
		"10:code",
		"02",
		"2",
		"2:web",
		"chat",
		"web2",
		"1",
		"9999999999999999999999999999999999999999",
		"10000000000000000000000000000000000000000",
	}
	slices.SortFunc(got, func(a, b string) int {
		switch {
		case NaturalLess(a, b):
			return -1
		case NaturalLess(b, a):
			return 1
		default:
			return 0
		}
	})
	want := []string{
		"1",
		"2",
		"02",
		"2:web",
		"10:code",
		"9999999999999999999999999999999999999999",
		"10000000000000000000000000000000000000000",
		"chat",
		"web2",
		"web10",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("sorted = %q, want %q", got, want)
	}

	// Verify strict weak ordering axioms (irreflexive, asymmetric, transitive)
	// across tricky leading-zero and mixed-prefix cases.
	samples := []string{"", "0", "00", "1", "01", "2", "02", "02a", "2a", "2b", "02:01", "002:1", "2:web", "10:code", "a1", "a01", "a2", "a10"}
	for _, x := range samples {
		if NaturalLess(x, x) {
			t.Fatalf("NaturalLess(%q, %q) = true", x, x)
		}
		for _, y := range samples {
			if NaturalLess(x, y) && NaturalLess(y, x) {
				t.Fatalf("asymmetry violated for %q and %q", x, y)
			}
			for _, z := range samples {
				if NaturalLess(x, y) && NaturalLess(y, z) && !NaturalLess(x, z) {
					t.Fatalf("transitivity violated for %q < %q < %q", x, y, z)
				}
			}
		}
	}
}
