package deps

import (
	"bufio"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/vyrx-dev/obar/internal/lastupdate"
	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/testutil"
)

func isolate(t *testing.T) string {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("OBAR_INTER_FONT_DIR", "")
	t.Setenv("OBAR_NERD_FONT_DIR", "")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/dev/null")
	t.Setenv("DBUS_SYSTEM_BUS_ADDRESS", "unix:path=/dev/null")
	return dir
}

func TestScopeAndFallback(t *testing.T) {
	isolate(t)
	if n := Missing(nil); n != 0 {
		t.Fatalf("shared tools triggered %d warnings", n)
	}
	layout := []settings.Module{{ID: "ai"}, {ID: "volume", Enabled: true}}
	if n := Missing(layout); n != 2 {
		t.Fatalf("missing volume tools: %d", n)
	}
	rows := Check(layout, false)
	if len(rows) != 7 || rows[0].Status != "ok (bundled fallback)" || rows[1].Status != rows[0].Status {
		t.Fatal(rows)
	}
	var buf bytes.Buffer
	if err := Check(layout, true).Print(&buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"ai-usagebar", "gh auth login", "system bus unavailable", "session bus unavailable", "missing (optional)", "xdg-open", "powerprofilesctl", "swaybg"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, " \n") {
		t.Fatal("trailing spaces")
	}
}

func TestFixes(t *testing.T) {
	for _, tc := range []struct {
		f          lastupdate.Family
		name, want string
	}{
		{lastupdate.FamilyNixOS, "ai-usagebar", "nix profile install github:akitaonrails/ai-usagebar && ai-usagebar detect"},
		{lastupdate.FamilyNixOS, "powerprofilesctl", "services.power-profiles-daemon.enable = true;"},
		{lastupdate.FamilyArch, "ai-usagebar", "yay -S ai-usagebar-bin && ai-usagebar detect"},
		{lastupdate.FamilyArch, "gh", "sudo pacman -S --needed github-cli && gh auth login"},
		{lastupdate.FamilyApt, "pactl", "sudo apt install pulseaudio-utils"},
		{lastupdate.FamilyFedora, "gh", "sudo dnf install gh && gh auth login"},
		{lastupdate.FamilyOpenSUSE, "xdg-open", "sudo zypper install xdg-utils"},
		{lastupdate.FamilyUnknown, "wpctl", setupURL},
	} {
		if got := install(tc.f, tc.name); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestAccounts(t *testing.T) {
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Fatal(err)
	}
	dir := isolate(t)
	stub := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	layout := []settings.Module{{ID: "ai", Enabled: true}, {ID: "github", Enabled: true}}
	stub("gh", "exit 1")
	stub("ai-usagebar", `echo '{"vendors":[{"configured":true,"enabled":false}]}'`)
	rows := checkModules(layout, false, lastupdate.FamilyArch, Clients{})
	if rows[0].Fix != "ai-usagebar detect" || rows[1].Fix != "gh auth login" {
		t.Fatal(rows)
	}
	stub("gh", `[ "$*" = "auth status" ]`)
	stub("ai-usagebar", `[ "$*" = "vendors --json" ] && echo '{"vendors":[{"configured":true,"enabled":true}]}'`)
	if n := Missing(layout); n != 0 {
		t.Fatalf("ready accounts: %d missing", n)
	}
	stub("ai-usagebar", "exec "+sleep+" 10")
	start := time.Now()
	if row := account(lastupdate.FamilyArch, "ai-usagebar", "ai", Clients{}); row.Status != "check failed" || time.Since(start) > 5*time.Second {
		t.Fatal(row)
	}
}

func TestBusOwnershipAndMedia(t *testing.T) {
	daemon, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("dbus-daemon unavailable")
	}
	cmd := exec.CommandContext(t.Context(), daemon, "--session", "--nofork", "--print-address=1", "--address=unix:path="+filepath.Join(testutil.ShortTempDir(t), "bus"))
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Wait() })
	address, err := bufio.NewReader(pipe).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DBUS_SYSTEM_BUS_ADDRESS", strings.TrimSpace(address))
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", strings.TrimSpace(address))
	layout := []settings.Module{{ID: "wifi", Enabled: true}, {ID: "bluetooth", Enabled: true}, {ID: "battery", Enabled: true}, {ID: "media", Enabled: true}}
	check := func(service, player string) {
		t.Helper()
		rows := checkModules(layout, false, lastupdate.FamilyArch, Clients{})
		if len(rows) != 5 || rows[0].Status != service || rows[1].Status != service || rows[2].Status != service || rows[4].Status != player {
			t.Fatal(rows)
		}
	}
	check("service inactive", "ok (no player running)")
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for _, name := range []string{"org.freedesktop.NetworkManager", "org.bluez", "org.freedesktop.UPower", "org.mpris.MediaPlayer2.test"} {
		if _, err := conn.RequestName(name, dbus.NameFlagDoNotQueue); err != nil {
			t.Fatal(err)
		}
	}
	check("ok", "ok")
}

func TestUPowerActivatableCountsAsOK(t *testing.T) {
	daemon, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("dbus-daemon unavailable")
	}
	dir := testutil.ShortTempDir(t)
	serviceDir := filepath.Join(dir, "services")
	if err := os.MkdirAll(serviceDir, 0755); err != nil {
		t.Fatal(err)
	}
	serviceFile := "[D-BUS Service]\nName=org.freedesktop.UPower\nExec=/bin/true\n"
	if err := os.WriteFile(filepath.Join(serviceDir, "org.freedesktop.UPower.service"), []byte(serviceFile), 0644); err != nil {
		t.Fatal(err)
	}
	sockPath := filepath.Join(dir, "bus")
	conf := "<!DOCTYPE busconfig PUBLIC \"-//freedesktop//DTD D-Bus Bus Configuration 1.0//EN\" \"http://www.freedesktop.org/standards/dbus/1.0/busconfig.dtd\">\n" +
		"<busconfig>\n" +
		"  <type>session</type>\n" +
		"  <listen>unix:path=" + sockPath + "</listen>\n" +
		"  <servicedir>" + serviceDir + "</servicedir>\n" +
		"  <policy context=\"default\">\n" +
		"    <allow send_destination=\"*\" eavesdrop=\"true\"/>\n" +
		"    <allow eavesdrop=\"true\"/>\n" +
		"    <allow own=\"*\"/>\n" +
		"  </policy>\n" +
		"</busconfig>\n"
	confPath := filepath.Join(dir, "bus.conf")
	if err := os.WriteFile(confPath, []byte(conf), 0644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), daemon, "--config-file="+confPath, "--nofork", "--print-address=1")
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Wait() })
	address, err := bufio.NewReader(pipe).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("DBUS_SYSTEM_BUS_ADDRESS", strings.TrimSpace(address))
	layout := []settings.Module{{ID: "battery", Enabled: true}}
	rows := checkModules(layout, false, lastupdate.FamilyArch, Clients{})
	if len(rows) < 2 || rows[0].Name != "UPower" || rows[0].Status != "ok" {
		t.Fatalf("activatable UPower should report ok, got %+v", rows)
	}
	if rows[1].Name != "powerprofilesctl" || rows[1].Status != "missing (optional)" {
		t.Fatalf("missing powerprofilesctl should report optional, got %+v", rows[1])
	}
	if n := Missing(layout); n != 0 {
		t.Fatalf("optional powerprofilesctl should not count as missing, got %d", n)
	}
}

func TestCorruptFontOverrideReportsBundledFallback(t *testing.T) {
	dir := isolate(t)
	t.Setenv("OBAR_INTER_FONT_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "Inter-Regular.ttf"), []byte("not a font"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Inter-SemiBold.ttf"), []byte("not a font"), 0600); err != nil {
		t.Fatal(err)
	}
	rows := Check(nil, false)
	if len(rows) < 1 || rows[0].Name != "Inter" || rows[0].Status != "ok (bundled fallback)" {
		t.Fatalf("corrupt font override should report bundled fallback, got %+v", rows)
	}
}
