package wallpaper

import "testing"

func TestChooseIndexNextPreviousWrap(t *testing.T) {
	paths := []string{"/w/a.png", "/w/b.png", "/w/c.png"}
	for _, tc := range []struct {
		name    string
		current string
		verb    string
		want    int
	}{
		{"next middle", "/w/b.png", "next", 2},
		{"next wraps", "/w/c.png", "next", 0},
		{"prev middle", "/w/b.png", "prev", 0},
		{"prev wraps", "/w/a.png", "prev", 2},
		{"next unknown starts first", "", "next", 0},
		{"next stale starts first", "/w/gone.png", "next", 0},
		{"prev unknown starts last", "", "prev", 2},
		{"prev stale starts last", "/w/gone.png", "prev", 2},
	} {
		got, ok := ChooseIndex(paths, tc.current, tc.verb, func(int) int { return 0 })
		if !ok || got != tc.want {
			t.Errorf("%s = %d, %v; want %d, true", tc.name, got, ok, tc.want)
		}
	}
}

func TestChooseIndexRandomExcludesCurrent(t *testing.T) {
	paths := []string{"/w/a.png", "/w/b.png", "/w/c.png"}
	for currentIndex := range paths {
		for draw := 0; draw < len(paths)-1; draw++ {
			got, ok := ChooseIndex(paths, paths[currentIndex], "random", func(n int) int {
				if n != len(paths)-1 {
					t.Fatalf("random drew from %d, want %d", n, len(paths)-1)
				}
				return draw
			})
			if !ok {
				t.Fatal("random reported no index")
			}
			if got == currentIndex {
				t.Fatalf("random returned current index %d", currentIndex)
			}
		}
	}
}

func TestChooseIndexRandomSingleAndUnknown(t *testing.T) {
	if got, ok := ChooseIndex([]string{"/w/a.png"}, "/w/a.png", "random", func(int) int {
		t.Fatal("random drew with one file")
		return 0
	}); !ok || got != 0 {
		t.Fatalf("single random = %d, %v; want 0, true", got, ok)
	}
	if got, ok := ChooseIndex([]string{"/w/a.png", "/w/b.png"}, "/w/gone.png", "random", func(n int) int {
		if n != 2 {
			t.Fatalf("unknown-current random drew from %d, want the whole list", n)
		}
		return 1
	}); !ok || got != 1 {
		t.Fatalf("unknown-current random = %d, %v; want 1, true", got, ok)
	}
}

func TestChooseIndexEmptyAndUnknownVerb(t *testing.T) {
	if _, ok := ChooseIndex(nil, "", "next", func(int) int { return 0 }); ok {
		t.Error("empty list selected an index")
	}
	if _, ok := ChooseIndex([]string{"/w/a.png"}, "", "set", func(int) int { return 0 }); ok {
		t.Error("ChooseIndex accepted set; set is parsed separately")
	}
}
