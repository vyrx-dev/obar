package lastupdate

import (
	"os"
	"strings"
)

// Family names the package-manager backend a distribution uses. Several
// distributions share one family even though they show their own logo and
// display name.
type Family int

const (
	FamilyUnknown Family = iota
	FamilyNixOS
	FamilyArch
	FamilyApt
	FamilyFedora
	FamilyVoid
	FamilyOpenSUSE
)

// DistroKind is an alias for callers that name the backend kind.
type DistroKind = Family

// DistroKind-prefixed aliases mirror the Family values.
const (
	DistroUnknown  = FamilyUnknown
	DistroNixOS    = FamilyNixOS
	DistroArch     = FamilyArch
	DistroUbuntu   = FamilyApt
	DistroDebian   = FamilyApt
	DistroFedora   = FamilyFedora
	DistroVoid     = FamilyVoid
	DistroOpenSUSE = FamilyOpenSUSE
)

// The verified Nerd Font glyphs. Every codepoint was checked against
// CaskaydiaCove Nerd Font 3.5.0.
const (
	tuxGlyph  rune = '\uf31a'
	syncGlyph rune = '\uf021'
)

// Distro is the detected distribution. ID is the exact os-release ID, Family
// selects the package-manager backend, and DisplayName is the short, clean
// name the card draws.
type Distro struct {
	ID          string
	Family      Family
	DisplayName string
	// Base carries the derivative's family hint (for example "debian" for an
	// unknown apt derivative) so the glyph fallback matches its real ancestry.
	Base string
}

// Icons returns the prioritised glyph fallback chain for the distribution:
// exact distro logo, family logo, Tux, then the generic sync mark. Callers pick
// the first glyph the icon font can actually draw.
func (d Distro) Icons() []rune {
	specific := distroIcons[strings.ToLower(d.ID)]
	var chain []rune
	if len(specific) > 0 {
		// A known distro's own chain already names its family fallback, so a
		// Kali logo never falls through to the Ubuntu mark, for example.
		chain = append(chain, specific...)
	} else {
		chain = append(chain, d.familyGlyphs()...)
	}
	chain = append(chain, tuxGlyph, syncGlyph)
	return uniqueRunes(chain)
}

// familyGlyphs prefers the derivative's real ancestry over the apt family's
// default Ubuntu mark.
func (d Distro) familyGlyphs() []rune {
	if d.Family == FamilyApt && strings.EqualFold(d.Base, "debian") {
		return []rune{'\uf306', '\uf31b'}
	}
	return familyIcons[d.Family]
}

func uniqueRunes(values []rune) []rune {
	seen := make(map[rune]bool, len(values))
	out := make([]rune, 0, len(values))
	for _, value := range values {
		if value == 0 || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

// distroIcons holds the exact, verified logo for each known os-release ID.
var distroIcons = map[string][]rune{
	"nixos":               {'\uf2dc', '\uf313'},
	"arch":                {'\uf303'},
	"cachyos":             {'\uf385', '\uf303'},
	"endeavouros":         {'\uf322', '\uf303'},
	"manjaro":             {'\uf312', '\uf303'},
	"garuda":              {'\uf337', '\uf303'},
	"artix":               {'\uf31f', '\uf303'},
	"archcraft":           {'\uf345', '\uf303'},
	"ubuntu":              {'\uf31b'},
	"debian":              {'\uf306'},
	"pop":                 {'\uf32a', '\uf31b'},
	"linuxmint":           {'\uf30e', '\uf31b'},
	"kubuntu":             {'\uf333', '\uf31b'},
	"neon":                {'\uf331', '\uf31b'},
	"elementary":          {'\uf309', '\uf31b'},
	"zorin":               {'\uf32f', '\uf31b'},
	"kali":                {'\uf327', '\uf306'},
	"mx":                  {'\uf33f', '\uf306'},
	"fedora":              {'\uf30a'},
	"nobara":              {'\uf380', '\uf30a'},
	"almalinux":           {'\uf31d', '\uf30a'},
	"rocky":               {'\uf32b', '\uf30a'},
	"void":                {'\uf32e'},
	"opensuse-tumbleweed": {'\uf37d', '\uf314'},
	"opensuse-leap":       {'\uf37e', '\uf314'},
	"opensuse":            {'\uf314'},
}

var familyIcons = map[Family][]rune{
	FamilyNixOS:    {'\uf2dc', '\uf313'},
	FamilyArch:     {'\uf303'},
	FamilyApt:      {'\uf31b', '\uf306'},
	FamilyFedora:   {'\uf30a'},
	FamilyVoid:     {'\uf32e'},
	FamilyOpenSUSE: {'\uf314'},
}

// distroNames is the canonical short name per os-release ID. Anything unknown
// falls back to NAME, PRETTY_NAME and finally the id itself.
var distroNames = map[string]string{
	"nixos":               "NixOS",
	"arch":                "Arch Linux",
	"cachyos":             "CachyOS",
	"endeavouros":         "EndeavourOS",
	"manjaro":             "Manjaro",
	"garuda":              "Garuda Linux",
	"artix":               "Artix Linux",
	"archcraft":           "Archcraft",
	"ubuntu":              "Ubuntu",
	"debian":              "Debian",
	"pop":                 "Pop!_OS",
	"linuxmint":           "Linux Mint",
	"kubuntu":             "Kubuntu",
	"neon":                "KDE neon",
	"elementary":          "elementary OS",
	"zorin":               "Zorin OS",
	"kali":                "Kali Linux",
	"mx":                  "MX Linux",
	"fedora":              "Fedora",
	"nobara":              "Nobara",
	"almalinux":           "AlmaLinux",
	"rocky":               "Rocky Linux",
	"void":                "Void Linux",
	"opensuse-tumbleweed": "openSUSE Tumbleweed",
	"opensuse-leap":       "openSUSE Leap",
	"opensuse":            "openSUSE",
}

// archIDs are the distributions whose package manager is pacman.
var archIDs = map[string]bool{
	"arch": true, "cachyos": true, "endeavouros": true, "manjaro": true,
	"garuda": true, "artix": true, "archcraft": true,
}

// aptIDs are the distributions whose package manager is apt.
var aptIDs = map[string]bool{
	"ubuntu": true, "debian": true, "pop": true, "linuxmint": true,
	"kubuntu": true, "neon": true, "elementary": true, "zorin": true,
	"kali": true, "mx": true,
}

// fedoraIDs are the distributions whose package manager is dnf.
var fedoraIDs = map[string]bool{
	"fedora": true, "nobara": true, "almalinux": true, "rocky": true,
}

// paths is every host location the package reads. Tests point these at a
// temporary tree.
type paths struct {
	osRelease   string
	nixVersion  string
	flakeLock   string
	nixProfiles string

	pacmanLog  string
	aptLog     string
	dnfRpmLog  string
	dnf5Log    string
	dnf5DB     string
	zyppLog    string
	xbpsLogDir string
}

func defaultPaths() paths {
	return paths{
		osRelease:   "/etc/os-release",
		nixVersion:  "/run/current-system/nixos-version",
		flakeLock:   "/etc/nixos/flake.lock",
		nixProfiles: "/nix/var/nix/profiles",
		pacmanLog:   "/var/log/pacman.log",
		aptLog:      "/var/log/apt/history.log",
		dnfRpmLog:   "/var/log/dnf.rpm.log",
		dnf5Log:     "/var/log/dnf5.log",
		dnf5DB:      "/usr/lib/sysimage/libdnf5/transaction_history.sqlite",
		zyppLog:     "/var/log/zypp/history",
		xbpsLogDir:  "/var/log/socklog/xbps",
	}
}

// releaseInfo is the subset of /etc/os-release detection needs.
type releaseInfo struct {
	ID         string
	IDLike     string
	PrettyName string
	Name       string
}

func readOSRelease(path string) releaseInfo {
	data, err := os.ReadFile(path)
	if err != nil {
		return releaseInfo{}
	}
	return parseOSRelease(string(data))
}

func parseOSRelease(data string) releaseInfo {
	var info releaseInfo
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = unquoteOSRelease(value)
		switch key {
		case "ID":
			info.ID = value
		case "ID_LIKE":
			info.IDLike = value
		case "PRETTY_NAME":
			info.PrettyName = value
		case "NAME":
			info.Name = value
		}
	}
	return info
}

// unquoteOSRelease applies the os-release quoting rules. Only four escapes are
// defined by the spec; an unknown escape keeps its backslash rather than
// silently swallowing the character.
func unquoteOSRelease(value string) string {
	value = strings.TrimSpace(value)
	if len(value) < 2 {
		return value
	}
	quote := value[0]
	if (quote != '"' && quote != '\'') || value[len(value)-1] != quote {
		return value
	}
	inner := value[1 : len(value)-1]
	if quote == '\'' {
		return inner
	}
	var builder strings.Builder
	builder.Grow(len(inner))
	for index := 0; index < len(inner); index++ {
		char := inner[index]
		if char != '\\' || index+1 >= len(inner) {
			builder.WriteByte(char)
			continue
		}
		next := inner[index+1]
		switch next {
		case '"', '\\', '$', '`':
			builder.WriteByte(next)
			index++
		default:
			builder.WriteByte(char)
		}
	}
	return builder.String()
}

func fileExists(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// Detect classifies the running host without starting a watcher.
func Detect() Distro {
	return detectDistro(defaultPaths())
}

// detectDistro classifies one host. Base distributions are trusted from
// os-release alone; an unknown derivative needs its family's log file to
// exist, so a machine without that package manager never starts a useless
// watcher.
func detectDistro(p paths) Distro {
	info := readOSRelease(p.osRelease)
	id := strings.ToLower(strings.TrimSpace(info.ID))
	like := strings.Fields(strings.ToLower(info.IDLike))

	if id == "" {
		// A NixOS host can be identified even without os-release.
		if fileExists(p.nixVersion) {
			id = "nixos"
		}
	}
	if id == "nixos" || containsWord(like, "nixos") || fileExists(p.nixVersion) {
		return classify(idOr(id, "nixos"), FamilyNixOS, "", info)
	}
	if archIDs[id] {
		return classify(id, FamilyArch, "", info)
	}
	if aptIDs[id] {
		return classify(id, FamilyApt, "", info)
	}
	if fedoraIDs[id] {
		return classify(id, FamilyFedora, "", info)
	}
	if id == "void" || containsWord(like, "void") {
		return classify(idOr(id, "void"), FamilyVoid, "", info)
	}
	if isOpenSUSEID(id) {
		return classify(id, FamilyOpenSUSE, "", info)
	}

	switch {
	case containsWord(like, "arch"):
		if fileExists(p.pacmanLog) {
			return classify(idOr(id, "arch"), FamilyArch, "arch", info)
		}
	case containsWord(like, "ubuntu"), containsWord(like, "debian"):
		if fileExists(p.aptLog) {
			base := "debian"
			if containsWord(like, "ubuntu") {
				base = "ubuntu"
			}
			return classify(idOr(id, base), FamilyApt, base, info)
		}
	case containsWord(like, "fedora"), containsWord(like, "rhel"), containsWord(like, "centos"):
		return classify(idOr(id, "fedora"), FamilyFedora, "", info)
	case containsWord(like, "suse"), containsWord(like, "opensuse"):
		if fileExists(p.zyppLog) {
			return classify(idOr(id, "opensuse"), FamilyOpenSUSE, "", info)
		}
	}

	return Distro{ID: info.ID, Family: FamilyUnknown, DisplayName: fallbackName(info)}
}

func classify(id string, family Family, base string, info releaseInfo) Distro {
	return Distro{ID: id, Family: family, DisplayName: displayName(id, info), Base: base}
}

func idOr(id, fallback string) string {
	if id == "" {
		return fallback
	}
	return id
}

func displayName(id string, info releaseInfo) string {
	if name, ok := distroNames[strings.ToLower(id)]; ok {
		return name
	}
	if info.Name != "" {
		return info.Name
	}
	if info.PrettyName != "" {
		return info.PrettyName
	}
	if id != "" {
		return id
	}
	return "Linux"
}

func fallbackName(info releaseInfo) string {
	if info.Name != "" {
		return info.Name
	}
	if info.PrettyName != "" {
		return info.PrettyName
	}
	if info.ID != "" {
		return info.ID
	}
	return "Linux"
}

func containsWord(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func isOpenSUSEID(id string) bool {
	return id == "opensuse" || id == "opensuse-tumbleweed" || id == "opensuse-leap" ||
		id == "suse" || id == "sles" || id == "sled"
}
