package render

import (
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unsafe"

	"github.com/vyrx-dev/obar/internal/theme"
)

func noSystemFonts(t *testing.T) {
	t.Setenv("OBAR_INTER_FONT_DIR", "")
	t.Setenv("OBAR_NERD_FONT_DIR", "")
	t.Setenv("PATH", "")
}

func TestFontFallback(t *testing.T) {
	noSystemFonts(t)
	for _, mode := range []string{"absent", "substituted", "matched"} {
		t.Run(mode, func(t *testing.T) {
			if mode != "absent" {
				dir := t.TempDir()
				family := "DejaVu Sans"
				if mode == "matched" {
					family = "Alias,Inter,CaskaydiaCove Nerd Font"
				}
				script := "#!/bin/sh\nprintf 'fonts/ObarSans-Regular.ttf\\t0\\t" + family + "'\n"
				if err := os.WriteFile(filepath.Join(dir, "fc-match"), []byte(script), 0755); err != nil {
					t.Fatal(err)
				}
				t.Setenv("PATH", dir)
			}
			for pattern, data := range map[string]string{theme.WorkspaceFontPattern: regularFont, theme.ModuleFontPattern: semiboldFont, theme.NerdFontPattern: iconFont} {
				f, err := LoadFace(pattern, 13)
				if err != nil {
					t.Fatal(err)
				}
				if mode == "matched" {
					if f.mem != nil {
						t.Errorf("ignored matching family %s", pattern)
					}
				} else if f.mem == nil || string(unsafe.Slice((*byte)(f.mem), f.memLen)) != data {
					t.Errorf("wrong fallback for %s", pattern)
				}
				runtime.KeepAlive(f)
			}
		})
	}
}

func TestExplicitAndOverrideFonts(t *testing.T) {
	noSystemFonts(t)
	dir := t.TempDir()
	t.Setenv("OBAR_INTER_FONT_DIR", dir)
	path := filepath.Join(dir, "Inter-Regular.ttf")
	if err := os.WriteFile(path, []byte(regularFont), 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{path, theme.WorkspaceFontPattern} {
		if f, err := LoadFace(name, 12); err != nil || f.mem != nil || f.Advance('A') == 0 {
			t.Fatalf("load %s: %v", name, err)
		}
	}
}

// Scan Go tokens independently of the Python generator, including literal
// UTF-8, escaped runes, and integer constants in icon tables.
func TestEverySourceIconRenders(t *testing.T) {
	noSystemFonts(t)
	f, err := LoadFace(theme.NerdFontPattern, 13)
	if err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	seen := make(map[rune]bool)
	for _, root := range []string{"../../cmd", "../../internal"} {
		err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			var scan scanner.Scanner
			file := token.NewFileSet().AddFile(path, -1, len(data))
			scan.Init(file, data, nil, 0)
			for {
				pos, tok, lit := scan.Scan()
				var value string
				switch tok {
				case token.EOF:
					return nil
				case token.INT:
					n, err := strconv.ParseUint(lit, 0, 32)
					if err == nil && n <= unicode.MaxRune {
						value = string(rune(n))
					}
				case token.STRING, token.CHAR:
					value, _ = strconv.Unquote(lit)
				}
				for _, r := range value {
					if !seen[r] && unicode.Is(unicode.Co, r) {
						seen[r] = true
						if g := f.lookup(r); !g.ok || g.mask == nil {
							t.Errorf("%s: missing %U", file.Position(pos), r)
						}
					}
				}
			}
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(seen) == 0 {
		t.Fatal("no source icons found")
	}
	t.Logf("%d unique icons", len(seen))
}

func TestBundledTextAndSymbols(t *testing.T) {
	noSystemFonts(t)
	for pattern, sample := range map[string]string{
		theme.WorkspaceFontPattern: "ABCxyz0123éß×÷→…",
		theme.ModuleFontPattern:    "100%–42°C±€",
		theme.NerdFontPattern:      "┌─┐│└┘",
	} {
		f, err := LoadFace(pattern, 12)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range sample {
			if g := f.lookup(r); !g.ok || g.mask == nil {
				t.Errorf("%q missing %U", pattern, r)
			}
		}
	}
}
