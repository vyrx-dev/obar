package screenshot

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCopyToClipboardWithoutWlCopy(t *testing.T) {
	called := false
	err := CopyToClipboard(func(name string) (string, error) {
		if name != "wl-copy" {
			t.Fatalf("looked up %q, want wl-copy", name)
		}
		called = true
		return "", errors.New("not found")
	}, []byte("png"))
	if !errors.Is(err, ErrClipboardUnavailable) {
		t.Fatalf("err = %v, want ErrClipboardUnavailable", err)
	}
	if !called {
		t.Error("the PATH lookup was not attempted")
	}
}

func TestCopyToClipboardFeedsWlCopyOnStdin(t *testing.T) {
	directory := t.TempDir()
	argsPath := filepath.Join(directory, "args")
	dataPath := filepath.Join(directory, "data")
	script := filepath.Join(directory, "wl-copy")
	contents := "#!/bin/sh\nprintf '%s' \"$*\" > " + argsPath + "\ncat > " + dataPath + "\n"
	if err := os.WriteFile(script, []byte(contents), 0o755); err != nil {
		t.Fatal(err)
	}

	png := []byte("\x89PNG payload")
	err := CopyToClipboard(func(string) (string, error) { return script, nil }, png)
	if err != nil {
		t.Fatal(err)
	}
	args, err := os.ReadFile(argsPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(args) != "--type image/png" {
		t.Errorf("argv = %q", args)
	}
	data, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), "\x89PNG") {
		t.Errorf("stdin = %q", data)
	}
}
