package lastupdate

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func testPaths(t *testing.T) paths {
	t.Helper()
	dir := t.TempDir()
	return paths{
		osRelease:   filepath.Join(dir, "os-release"),
		nixVersion:  filepath.Join(dir, "nixos-version"),
		flakeLock:   filepath.Join(dir, "flake.lock"),
		nixProfiles: filepath.Join(dir, "profiles"),
		pacmanLog:   filepath.Join(dir, "pacman.log"),
		aptLog:      filepath.Join(dir, "apt", "history.log"),
		dnfRpmLog:   filepath.Join(dir, "dnf.rpm.log"),
		dnf5Log:     filepath.Join(dir, "dnf5.log"),
		dnf5DB:      filepath.Join(dir, "libdnf5", "transaction_history.sqlite"),
		zyppLog:     filepath.Join(dir, "zypp", "history"),
		xbpsLogDir:  filepath.Join(dir, "socklog", "xbps"),
	}
}

func writeFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestDetectDistro(t *testing.T) {
	cases := []struct {
		name      string
		release   string
		files     []string
		family    Family
		id        string
		display   string
		firstIcon rune
	}{
		{
			name:    "nixos",
			release: "ID=nixos\nNAME=\"NixOS\"\nPRETTY_NAME=\"NixOS 26.11\"\n",
			family:  FamilyNixOS, id: "nixos", display: "NixOS", firstIcon: '\uf2dc',
		},
		{
			name:    "arch",
			release: "ID=arch\nNAME=\"Arch Linux\"\n",
			family:  FamilyArch, id: "arch", display: "Arch Linux", firstIcon: '\uf303',
		},
		{
			name:    "cachyos",
			release: "ID=cachyos\nID_LIKE=arch\nNAME=\"CachyOS\"\n",
			family:  FamilyArch, id: "cachyos", display: "CachyOS", firstIcon: '\uf385',
		},
		{
			name:    "endeavouros",
			release: "ID=endeavouros\nID_LIKE=arch\nNAME=\"EndeavourOS\"\n",
			family:  FamilyArch, id: "endeavouros", display: "EndeavourOS", firstIcon: '\uf322',
		},
		{
			name:    "manjaro",
			release: "ID=manjaro\nID_LIKE=arch\nNAME=\"Manjaro Linux\"\n",
			family:  FamilyArch, id: "manjaro", display: "Manjaro", firstIcon: '\uf312',
		},
		{
			name:    "ubuntu",
			release: "ID=ubuntu\nID_LIKE=debian\nNAME=\"Ubuntu\"\n",
			family:  FamilyApt, id: "ubuntu", display: "Ubuntu", firstIcon: '\uf31b',
		},
		{
			name:    "debian",
			release: "ID=debian\nNAME=\"Debian GNU/Linux\"\n",
			family:  FamilyApt, id: "debian", display: "Debian", firstIcon: '\uf306',
		},
		{
			name:    "pop os",
			release: "ID=pop\nID_LIKE=\"ubuntu debian\"\nNAME=\"Pop!_OS\"\n",
			family:  FamilyApt, id: "pop", display: "Pop!_OS", firstIcon: '\uf32a',
		},
		{
			name:    "linux mint",
			release: "ID=linuxmint\nID_LIKE=ubuntu\nNAME=\"Linux Mint\"\n",
			family:  FamilyApt, id: "linuxmint", display: "Linux Mint", firstIcon: '\uf30e',
		},
		{
			name:    "fedora",
			release: "ID=fedora\nNAME=\"Fedora Linux\"\n",
			family:  FamilyFedora, id: "fedora", display: "Fedora", firstIcon: '\uf30a',
		},
		{
			name:    "nobara",
			release: "ID=nobara\nID_LIKE=fedora\nNAME=\"Nobara Linux\"\n",
			family:  FamilyFedora, id: "nobara", display: "Nobara", firstIcon: '\uf380',
		},
		{
			name:    "void",
			release: "ID=void\nNAME=\"Void Linux\"\n",
			family:  FamilyVoid, id: "void", display: "Void Linux", firstIcon: '\uf32e',
		},
		{
			name:    "tumbleweed",
			release: "ID=opensuse-tumbleweed\nID_LIKE=\"opensuse suse\"\nNAME=\"openSUSE Tumbleweed\"\n",
			family:  FamilyOpenSUSE, id: "opensuse-tumbleweed", display: "openSUSE Tumbleweed", firstIcon: '\uf37d',
		},
		{
			name:    "leap",
			release: "ID=opensuse-leap\nID_LIKE=\"opensuse suse\"\nNAME=\"openSUSE Leap\"\n",
			family:  FamilyOpenSUSE, id: "opensuse-leap", display: "openSUSE Leap", firstIcon: '\uf37e',
		},
		{
			name:    "opensuse",
			release: "ID=opensuse\nNAME=\"openSUSE\"\n",
			family:  FamilyOpenSUSE, id: "opensuse", display: "openSUSE", firstIcon: '\uf314',
		},
		{
			name:    "unknown",
			release: "ID=mystery\nNAME=\"Mystery Linux\"\n",
			family:  FamilyUnknown, id: "mystery", display: "Mystery Linux", firstIcon: '\uf31a',
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := testPaths(t)
			writeFile(t, p.osRelease, tc.release)
			for _, file := range tc.files {
				writeFile(t, file, "")
			}
			distro := detectDistro(p)
			if distro.Family != tc.family || distro.ID != tc.id || distro.DisplayName != tc.display {
				t.Fatalf("distro = %+v, want family %v id %q display %q", distro, tc.family, tc.id, tc.display)
			}
			if first := firstIcon(distro); first != tc.firstIcon {
				t.Fatalf("first icon = %U, want %U", first, tc.firstIcon)
			}
		})
	}
}

func firstIcon(distro Distro) rune {
	icons := distro.Icons()
	if len(icons) == 0 {
		return 0
	}
	return icons[0]
}

func TestDetectDistroRequiresLogsForUnknownDerivatives(t *testing.T) {
	p := testPaths(t)
	writeFile(t, p.osRelease, "ID=mystery\nID_LIKE=arch\nNAME=\"Mystery Arch\"\n")
	if distro := detectDistro(p); distro.Family != FamilyUnknown {
		t.Fatalf("unknown derivative without pacman.log = %+v, want unknown", distro)
	}

	writeFile(t, p.pacmanLog, "")
	distro := detectDistro(p)
	if distro.Family != FamilyArch || distro.DisplayName != "Mystery Arch" {
		t.Fatalf("derivative with pacman.log = %+v, want an Arch family using NAME", distro)
	}
}

func TestDetectUnknownDebianDerivativeKeepsNameAndDebianGlyph(t *testing.T) {
	p := testPaths(t)
	writeFile(t, p.osRelease, "ID=mystery\nID_LIKE=debian\nNAME=\"Mystery Debian\"\n")
	writeFile(t, p.aptLog, "")

	distro := detectDistro(p)
	if distro.Family != FamilyApt || distro.ID != "mystery" || distro.DisplayName != "Mystery Debian" {
		t.Fatalf("Debian derivative = %+v, want the real NAME and apt family", distro)
	}
	if first := firstIcon(distro); first != '\uf306' {
		t.Fatalf("Debian derivative icon = %U, want the Debian glyph", first)
	}
}

func TestDetectUnknownVoidDerivativeKeepsName(t *testing.T) {
	p := testPaths(t)
	writeFile(t, p.osRelease, "ID=mystery\nID_LIKE=void\nNAME=\"Mystery Void\"\n")

	distro := detectDistro(p)
	if distro.Family != FamilyVoid || distro.DisplayName != "Mystery Void" {
		t.Fatalf("Void derivative = %+v, want the real NAME", distro)
	}
}

func TestParseOSReleaseUnquotesEscapes(t *testing.T) {
	info := parseOSRelease("ID=\"mystery\"\nNAME=\"A \\\"quoted\\\" \\$HOME \\\\ \\`tick\\`\"\n")
	if info.ID != "mystery" {
		t.Fatalf("ID = %q", info.ID)
	}
	want := "A \"quoted\" $HOME \\ `tick`"
	if info.Name != want {
		t.Fatalf("NAME = %q, want %q", info.Name, want)
	}
}

func TestDistroIconsFallbackChain(t *testing.T) {
	cases := []struct {
		name   string
		distro Distro
		want   []rune
	}{
		{"cachyos", Distro{ID: "cachyos", Family: FamilyArch}, []rune{'\uf385', '\uf303', '\uf31a', '\uf021'}},
		{"pop", Distro{ID: "pop", Family: FamilyApt}, []rune{'\uf32a', '\uf31b', '\uf31a', '\uf021'}},
		{"kali", Distro{ID: "kali", Family: FamilyApt}, []rune{'\uf327', '\uf306', '\uf31a', '\uf021'}},
		{"nixos", Distro{ID: "nixos", Family: FamilyNixOS}, []rune{'\uf2dc', '\uf313', '\uf31a', '\uf021'}},
		{"unknown", Distro{ID: "mystery", Family: FamilyUnknown}, []rune{'\uf31a', '\uf021'}},
	}
	for _, tc := range cases {
		if got := tc.distro.Icons(); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s icons = %U, want %U", tc.name, got, tc.want)
		}
	}
}

func TestParseOSRelease(t *testing.T) {
	info := parseOSRelease("# comment\nID=\"pop\"\nID_LIKE='ubuntu debian'\nNAME=Pop!_OS\nPRETTY_NAME=\"Pop!_OS 24.04\"\n")
	if info.ID != "pop" || info.IDLike != "ubuntu debian" || info.Name != "Pop!_OS" || info.PrettyName != "Pop!_OS 24.04" {
		t.Fatalf("release = %+v", info)
	}
}
