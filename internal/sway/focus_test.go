package sway

import (
	"strings"
	"testing"
	"time"
)

func TestWorkspaceCommand(t *testing.T) {
	prefix := workspaceCommandPrefix
	tests := []struct {
		name    string
		wsName  string
		num     int
		unique  bool
		want    string
		wantErr bool
	}{
		{"positive numeric label", "3: dev", 3, true, prefix + "number 3", false},
		{"plain positive number", "3", 3, true, prefix + "number 3", false},
		{"numeric prefix before text", "3dev", 3, true, prefix + "number 3", false},
		{"workspace zero", "0: home", 0, true, prefix + "number 0", false},
		{"bare zero", "0", 0, true, prefix + "number 0", false},
		{"unnumbered named", "web", -1, true, prefix + `"web"`, false},
		{"duplicate numeric prefix", "3: dev", 3, false, prefix + `"3: dev"`, false},
		{"leading zero one", "01", 1, true, prefix + `"01"`, false},
		{"leading zero zero", "00", 0, true, prefix + `"00"`, false},
		{"leading zero mid label", "03: dev", 3, true, prefix + `"03: dev"`, false},
		{"named spaces", "my workspace", -1, true, prefix + `"my workspace"`, false},
		{"named apostrophe", "it's", -1, true, prefix + `"it's"`, false},
		{"embedded double quote", `a"b`, -1, true, prefix + `"a"'"'"b"`, false},
		{"leading double quote", `"x`, -1, true, prefix + `'"'"x"`, false},
		{"trailing double quote", `x"`, -1, true, prefix + `"x"'"'`, false},
		{"only double quote", `"`, -1, true, prefix + `'"'`, false},
		{"two double quotes", `a""b`, -1, true, prefix + `"a"'"''"'"b"`, false},
		{"dollar expansion", "a$b", -1, true, prefix + `"a$$b"`, false},
		{"leading dollar", "$HOME", -1, true, prefix + `"$$HOME"`, false},
		{"comma and semicolon", "a,b;c", -1, true, prefix + `"a,b;c"`, false},
		{"unicode label", "工作 1", -1, true, prefix + `"工作 1"`, false},
		{"plain backslash", `a\b`, -1, true, prefix + `"a\b"`, false},
		{"even trailing backslash", `foo\\`, -1, true, prefix + `"foo\\"`, false},
		{"empty", "", -1, true, "", true},
		{"empty numeric", "", 3, true, "", true},
		{"newline", "a\nb", -1, true, "", true},
		{"carriage return", "a\rb", -1, true, "", true},
		{"tab", "a\tb", -1, true, "", true},
		{"nul", "a\x00b", -1, true, "", true},
		{"delete", "a\x7fb", -1, true, "", true},
		{"reserved next", "next", -1, true, "", true},
		{"reserved prev", "prev", -1, true, "", true},
		{"reserved current", "current", -1, true, "", true},
		{"reserved next_on_output", "next_on_output", -1, true, "", true},
		{"reserved prev_on_output", "prev_on_output", -1, true, "", true},
		{"reserved back_and_forth", "back_and_forth", -1, true, "", true},
		{"reserved number", "number", -1, true, "", true},
		{"reserved output", "output", -1, true, "", true},
		{"reserved gaps", "gaps", -1, true, "", true},
		{"reserved no-auto flag", "--no-auto-back-and-forth", -1, true, "", true},
		{"reserved uppercase", "NEXT", -1, true, "", true},
		{"reserved mixed trimmed", " Current ", -1, true, "", true},
		{"ambiguous quote escape", `a\"b`, -1, true, "", true},
		{"ambiguous apostrophe escape", `a\'b`, -1, true, "", true},
		{"ambiguous dollar escape", `a\$b`, -1, true, "", true},
		{"ambiguous trailing backslash", `foo\`, -1, true, "", true},
		{"ambiguous odd trailing backslashes", `foo\\\`, -1, true, "", true},
		{"ambiguous double backslash quote", `a\\"b`, -1, true, "", true},
		{"ambiguous double backslash apostrophe", `a\\'b`, -1, true, "", true},
		{"ambiguous double backslash dollar", `a\\$b`, -1, true, "", true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := workspaceCommand(test.wsName, test.num, test.unique)
			if test.wantErr {
				if err == nil {
					t.Fatalf("workspaceCommand(%q, %d, %v) = %q, want error", test.wsName, test.num, test.unique, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("workspaceCommand(%q, %d, %v) error = %v", test.wsName, test.num, test.unique, err)
			}
			if got != test.want {
				t.Fatalf("workspaceCommand(%q, %d, %v) = %q, want %q", test.wsName, test.num, test.unique, got, test.want)
			}
		})
	}
}

func TestValidateRunCommandReply(t *testing.T) {
	tests := []struct {
		name    string
		payload string
		wantErr bool
		match   string
	}{
		{"one success", `[{"success":true}]`, false, ""},
		{"one success empty error", `[{"success":true,"error":""}]`, false, ""},
		{"zero results", `[]`, true, "no results"},
		{"two results", `[{"success":true},{"success":true}]`, true, "2 results"},
		{"success false with error", `[{"success":false,"error":"No such workspace"}]`, true, "No such workspace"},
		{"success false without error", `[{"success":false}]`, true, "failed"},
		{"malformed json", `not json`, true, "decode"},
		{"object instead of array", `{"success":true}`, true, "decode"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateRunCommandReply([]byte(test.payload))
			if test.wantErr {
				if err == nil {
					t.Fatalf("validateRunCommandReply(%q) = nil, want error", test.payload)
				}
				if test.match != "" && !strings.Contains(err.Error(), test.match) {
					t.Fatalf("validateRunCommandReply(%q) = %v, want %q", test.payload, err, test.match)
				}
				return
			}
			if err != nil {
				t.Fatalf("validateRunCommandReply(%q) = %v", test.payload, err)
			}
		})
	}
}

func TestFocusUsesSeparateRunCommandConnection(t *testing.T) {
	s := newTestServer(t)
	c, sub := connectClient(t, s, snapshotJSON(t, ipcWorkspace{
		ID: 7, Num: 3, Name: "3: dev", Output: "eDP-1", Visible: true, Focused: true,
	}))
	waitFor(t, "workspace snapshot", func() bool { return len(c.WorkspacesAll()) == 1 })
	id := c.WorkspacesAll()[0].ID

	errCh := make(chan error, 1)
	go func() { errCh <- c.Focus(id) }()

	action := s.accept(t)
	if action == sub {
		t.Fatal("Focus reused the persistent subscription connection")
	}
	typ, payload := readFrame(t, action, 2*time.Second)
	want := `workspace --no-auto-back-and-forth number 3`
	if typ != ipcRunCommand || payload != want {
		t.Fatalf("run_command request = type %d payload %q, want type %d payload %q", typ, payload, ipcRunCommand, want)
	}
	writeFrame(t, action, ipcRunCommand, `[{"success":true}]`)

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("Focus() = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Focus() did not return")
	}

	// The subscription socket must have received no RUN_COMMAND write.
	expectReadTimeout(t, sub, 150*time.Millisecond)
}

func TestFocusReportsRunCommandFailure(t *testing.T) {
	s := newTestServer(t)
	c, _ := connectClient(t, s, snapshotJSON(t, ipcWorkspace{
		ID: 9, Num: -1, Name: "web", Output: "eDP-1", Visible: true,
	}))
	waitFor(t, "workspace snapshot", func() bool { return len(c.WorkspacesAll()) == 1 })
	id := c.WorkspacesAll()[0].ID

	errCh := make(chan error, 1)
	go func() { errCh <- c.Focus(id) }()
	action := s.accept(t)
	typ, payload := readFrame(t, action, 2*time.Second)
	want := `workspace --no-auto-back-and-forth "web"`
	if typ != ipcRunCommand || payload != want {
		t.Fatalf("run_command request = type %d payload %q, want %q", typ, payload, want)
	}
	writeFrame(t, action, ipcRunCommand, `[{"success":false,"error":"No such workspace"}]`)

	select {
	case err := <-errCh:
		if err == nil || !strings.Contains(err.Error(), "No such workspace") {
			t.Fatalf("Focus() = %v, want No such workspace error", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Focus() did not return")
	}
}

func TestFocusRejectsRemovedIDWithoutDialing(t *testing.T) {
	s := newTestServer(t)
	c, conn := connectClient(t, s, snapshotJSON(t, ipcWorkspace{
		ID: 7, Num: 3, Name: "3: dev", Output: "eDP-1", Visible: true,
	}))
	waitFor(t, "workspace snapshot", func() bool { return len(c.WorkspacesAll()) == 1 })
	id := c.WorkspacesAll()[0].ID

	writeFrame(t, conn, ipcEventWorkspace, `{"change":"close"}`)
	typ, payload := readFrame(t, conn, 2*time.Second)
	if typ != ipcGetWorkspaces || payload != "" {
		t.Fatalf("refresh request = type %d payload %q", typ, payload)
	}
	writeFrame(t, conn, ipcGetWorkspaces, `[]`)
	waitFor(t, "empty snapshot", func() bool { return len(c.WorkspacesAll()) == 0 })

	start := time.Now()
	err := c.Focus(id)
	if err == nil {
		t.Fatal("Focus on removed workspace ID succeeded")
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("Focus on removed ID took %v; want fast rejection without dialing", elapsed)
	}
}
