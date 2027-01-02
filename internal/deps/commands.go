package deps

import "github.com/vyrx-dev/obar/internal/lastupdate"

const setupURL = "https://vyrx-dev.github.io/obar/installation.html#setup"

// Commands are display text only. The probe never executes a repair.
func install(f lastupdate.Family, name string) string {
	if name == "ai-usagebar" {
		switch f {
		case lastupdate.FamilyArch:
			return "yay -S ai-usagebar-bin && ai-usagebar detect"
		case lastupdate.FamilyNixOS:
			return "nix profile install github:akitaonrails/ai-usagebar && ai-usagebar detect"
		default:
			return "https://github.com/akitaonrails/ai-usagebar/releases  (then: ai-usagebar detect)"
		}
	}
	pkg := name
	switch name {
	case "wpctl":
		pkg = "wireplumber"
	case "pactl":
		pkg = "pulseaudio-utils"
		switch f {
		case lastupdate.FamilyArch:
			pkg = "libpulse"
		case lastupdate.FamilyNixOS:
			pkg = "pulseaudio"
		}
	case "NetworkManager":
		switch f {
		case lastupdate.FamilyArch:
			pkg = "networkmanager"
		case lastupdate.FamilyApt:
			pkg = "network-manager"
		}
	case "BlueZ":
		pkg = "bluez"
	case "UPower":
		pkg = "upower"
	case "powerprofilesctl":
		if f == lastupdate.FamilyNixOS {
			return "services.power-profiles-daemon.enable = true;"
		}
		pkg = "power-profiles-daemon"
	case "xdg-open":
		pkg = "xdg-utils"
	case "ImageMagick":
		if f != lastupdate.FamilyFedora && f != lastupdate.FamilyOpenSUSE {
			pkg = "imagemagick"
		}
	case "gh":
		if f == lastupdate.FamilyArch {
			pkg = "github-cli"
		}
	}
	var prefix string
	switch f {
	case lastupdate.FamilyArch:
		prefix = "sudo pacman -S --needed "
	case lastupdate.FamilyApt:
		prefix = "sudo apt install "
	case lastupdate.FamilyFedora:
		prefix = "sudo dnf install "
	case lastupdate.FamilyOpenSUSE:
		prefix = "sudo zypper install "
	case lastupdate.FamilyNixOS:
		prefix = "nix profile install nixpkgs#"
	default:
		if name == "gh" {
			return setupURL + "  (then: gh auth login)"
		}
		return setupURL
	}
	cmd := prefix + pkg
	if name == "gh" {
		cmd += " && gh auth login"
	}
	return cmd
}

func serviceFix(f lastupdate.Family, name string) string {
	unit, option := "NetworkManager", "networking.networkmanager"
	switch name {
	case "BlueZ":
		unit, option = "bluetooth", "hardware.bluetooth"
	case "UPower":
		unit, option = "upower", "services.upower"
	}
	if f == lastupdate.FamilyNixOS {
		return option + ".enable = true;"
	}
	cmd := install(f, name)
	if cmd == setupURL {
		return cmd
	}
	// UPower is D-Bus activated and may have a static systemd unit.
	if name == "UPower" {
		return cmd + " && sudo systemctl start " + unit
	}
	return cmd + " && sudo systemctl enable --now " + unit
}
