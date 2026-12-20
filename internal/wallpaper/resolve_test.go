package wallpaper

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

type fakeEnvironment struct {
	getenv func(string) string
	run    func(string, ...string) ([]byte, error)
}

func newTestEnvironment(t *testing.T, home string, values map[string]string) (environment, *fakeEnvironment) {
	t.Helper()
	fake := &fakeEnvironment{
		getenv: func(key string) string { return values[key] },
		run: func(string, ...string) ([]byte, error) {
			return nil, errors.New("not available")
		},
	}
	env := environment{
		getenv:          fake.getenv,
		home:            home,
		lookPath:        func(string) (string, error) { return "", errors.New("missing") },
		run:             fake.run,
		readFile:        os.ReadFile,
		stat:            os.Stat,
		evalSymlinks:    filepath.EvalSymlinks,
		systemFallbacks: nil,
	}
	return env, fake
}

func mkdir(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func addWallpaperFile(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("not decoded here"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestResolvePicturesDirectoryOrder(t *testing.T) {
	root := t.TempDir()
	home := mkdir(t, filepath.Join(root, "home"))
	pictures := mkdir(t, filepath.Join(root, "pictures"))
	picturesWallpapers := mkdir(t, filepath.Join(pictures, "Wallpapers"))
	addWallpaperFile(t, picturesWallpapers, "sample.png")

	env, _ := newTestEnvironment(t, home, map[string]string{"XDG_PICTURES_DIR": pictures})
	if got := resolve(env, nil); len(got) == 0 || got[0] != picturesWallpapers {
		t.Fatalf("environment did not win: %v", got)
	}

	env, fake := newTestEnvironment(t, home, map[string]string{})
	env.lookPath = func(string) (string, error) { return "/bin/true", nil }
	fake.run = func(string, ...string) ([]byte, error) { return []byte(pictures + "\n"), nil }
	env.run = fake.run
	if got := resolve(env, nil); len(got) == 0 || got[0] != picturesWallpapers {
		t.Fatalf("xdg-user-dir did not win: %v", got)
	}

	env, _ = newTestEnvironment(t, home, map[string]string{})
	config := mkdir(t, filepath.Join(home, ".config"))
	if err := os.WriteFile(filepath.Join(config, "user-dirs.dirs"), []byte("XDG_PICTURES_DIR=\"$HOME/Pictures\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	homePictures := mkdir(t, filepath.Join(home, "Pictures", "Wallpapers"))
	addWallpaperFile(t, homePictures, "sample.png")
	if got := resolve(env, nil); len(got) == 0 || got[0] != homePictures {
		t.Fatalf("user-dirs.dirs did not win: %v", got)
	}

	env, _ = newTestEnvironment(t, home, map[string]string{})
	if got := resolve(env, nil); len(got) == 0 || got[0] != homePictures {
		t.Fatalf("~/Pictures default did not win: %v", got)
	}

	if got := resolve(env, []string{pictures, pictures}); !reflect.DeepEqual(got, []string{pictures}) {
		t.Fatalf("override was not kept as-is and de-duplicated: %v", got)
	}
}

func TestResolveUnsetPictures(t *testing.T) {
	home := t.TempDir()
	env, _ := newTestEnvironment(t, home, nil)
	env.lookPath = func(string) (string, error) { return "/bin/xdg-user-dir", nil }
	env.run = func(string, ...string) ([]byte, error) { return []byte(home + "/.\n"), nil }
	for _, name := range []string{"wallpapers", "Wallpapers"} {
		dir := mkdir(t, filepath.Join(home, "Pictures", name))
		addWallpaperFile(t, dir, "sample.png")
		if got := resolve(env, nil); !reflect.DeepEqual(got, []string{dir}) {
			t.Fatalf("resolved %v, want [%s]", got, dir)
		}
	}
}

func TestResolveFallbackOrderAndDedupe(t *testing.T) {
	root := t.TempDir()
	home := mkdir(t, filepath.Join(root, "home"))
	pictures := mkdir(t, filepath.Join(root, "pictures"))
	primary := mkdir(t, filepath.Join(pictures, "Wallpapers"))
	dataHome := mkdir(t, filepath.Join(home, ".local", "share"))
	dataWallpapers := mkdir(t, filepath.Join(dataHome, "wallpapers"))
	systemWallpapers := mkdir(t, filepath.Join(root, "system-wallpapers"))
	systemBackgrounds := mkdir(t, filepath.Join(root, "system-backgrounds"))
	dataDirBackgrounds := mkdir(t, filepath.Join(root, "xdg", "backgrounds"))
	ignoredDataDir := mkdir(t, filepath.Join(root, "xdg-share"))

	env, _ := newTestEnvironment(t, home, map[string]string{
		"XDG_PICTURES_DIR": pictures,
		"XDG_DATA_DIRS":    systemWallpapers + ":" + ignoredDataDir + ":" + dataDirBackgrounds,
	})
	env.systemFallbacks = []string{systemWallpapers, systemBackgrounds}

	got := resolve(env, nil)
	want := []string{dataWallpapers, systemWallpapers, systemBackgrounds, dataDirBackgrounds}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("fallback order = %v, want %v", got, want)
	}

	// Once the primary holds a wallpaper it wins alone and the fallbacks are
	// not scanned.
	addWallpaperFile(t, primary, "primary.png")
	if got := resolve(env, nil); !reflect.DeepEqual(got, []string{primary}) {
		t.Fatalf("non-empty primary = %v, want only %s", got, primary)
	}
}

func TestResolveOverrideReplacesDefaults(t *testing.T) {
	root := t.TempDir()
	first := mkdir(t, filepath.Join(root, "first"))
	second := mkdir(t, filepath.Join(root, "second"))
	link := filepath.Join(root, "second-link")
	if err := os.Symlink(second, link); err != nil {
		t.Fatal(err)
	}
	env, _ := newTestEnvironment(t, mkdir(t, filepath.Join(root, "home")), map[string]string{})
	got := resolve(env, []string{first, second, link, filepath.Join(root, "missing")})
	if !reflect.DeepEqual(got, []string{first, second}) {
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
