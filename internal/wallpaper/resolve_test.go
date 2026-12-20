package wallpaper

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func mkdir(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDefaultWallpaperDirectory(t *testing.T) {
	root := t.TempDir()
	home := mkdir(t, filepath.Join(root, "home"))
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_PICTURES_DIR", "")

	check := func(dir, config string) {
		t.Helper()
		if got := DefaultDir(); got != dir {
			t.Errorf("DefaultDir() = %q, want %q", got, dir)
		}
		if got := DefaultConfigDir(); got != config {
			t.Errorf("DefaultConfigDir() = %q, want %q", got, config)
		}
	}
	writePictures := func(config, value string) {
		t.Helper()
		path := filepath.Join(mkdir(t, config), "user-dirs.dirs")
		if err := os.WriteFile(path, []byte(`XDG_PICTURES_DIR="`+value+`"`), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	check(filepath.Join(home, "Pictures/Wallpapers"), "~/Pictures/Wallpapers")
	writePictures(filepath.Join(home, ".config"), "$HOME/Bilder")
	check(filepath.Join(home, "Bilder/Wallpapers"), "~/Bilder/Wallpapers")

	config := filepath.Join(root, "config")
	t.Setenv("XDG_CONFIG_HOME", config)
	writePictures(config, "$HOME/Images")
	check(filepath.Join(home, "Images/Wallpapers"), "~/Images/Wallpapers")
	outside := filepath.Join(root, "home-other")
	t.Setenv("XDG_PICTURES_DIR", "  "+outside+"  ")
	check(outside+"/Wallpapers", outside+"/Wallpapers")

	t.Setenv("XDG_PICTURES_DIR", home+"/.")
	check(filepath.Join(home, "Images/Wallpapers"), "~/Images/Wallpapers")
	writePictures(config, "$HOME/")
	check(filepath.Join(home, "Pictures/Wallpapers"), "~/Pictures/Wallpapers")
}

func TestResolveNeverFallsBack(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_PICTURES_DIR", "")
	t.Setenv("XDG_DATA_DIRS", filepath.Join(home, "share/backgrounds"))
	for _, name := range []string{"Pictures/wallpapers", ".local/share/wallpapers", "share/backgrounds"} {
		dir := mkdir(t, filepath.Join(home, name))
		if err := os.WriteFile(filepath.Join(dir, "fallback.png"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := Resolve(nil); len(got) != 0 {
		t.Fatalf("missing default resolved to %v", got)
	}
	primary := mkdir(t, filepath.Join(home, "Pictures/Wallpapers"))
	if got := Resolve(nil); !slices.Equal(got, []string{primary}) {
		t.Fatalf("empty default resolved to %v", got)
	}
	if err := os.WriteFile(filepath.Join(primary, "sample.png"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, override := range []string{"~/custom", "  "} {
		if got := Resolve([]string{override}); len(got) != 0 {
			t.Fatalf("override %q resolved to %v", override, got)
		}
	}
	custom := mkdir(t, filepath.Join(home, "custom"))
	if got := Resolve([]string{"~/custom"}); !slices.Equal(got, []string{custom}) {
		t.Fatalf("empty override directory resolved to %v", got)
	}
}

func TestResolveOverrideReplacesDefaults(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	first := mkdir(t, filepath.Join(home, "first"))
	second := mkdir(t, filepath.Join(home, "second"))
	link := filepath.Join(home, "second-link")
	if err := os.Symlink(second, link); err != nil {
		t.Fatal(err)
	}
	got := Resolve([]string{"  ~/first ", "", second, link, "~/missing", first, "~"})
	if !slices.Equal(got, []string{first, second, home}) {
		t.Fatalf("override = %v", got)
	}
}

func TestParseUserDir(t *testing.T) {
	home := "/home/tester"
	cases := map[string]string{
		"XDG_PICTURES_DIR=\"$HOME/Pictures\"\n":  "/home/tester/Pictures",
		"XDG_PICTURES_DIR='/home/tester/Pics'\n": "/home/tester/Pics",
		"XDG_PICTURES_DIR=~/Pic\n":               "/home/tester/Pic",
		"# XDG_PICTURES_DIR=/nope\n":             "",
		"XDG_DOWNLOAD_DIR=\"$HOME/Downloads\"\n": "",
	}
	for input, want := range cases {
		if got := parseUserDir([]byte(input), "XDG_PICTURES_DIR", home); got != want {
			t.Errorf("parseUserDir(%q) = %q, want %q", input, got, want)
		}
	}
}
