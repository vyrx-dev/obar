package island

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/vyrx-dev/obar/internal/theme"
)

// SurfaceOpacity values match OBAR's config vocabulary.
const (
	SurfaceOpacityOpaque = "opaque"
	SurfaceOpacityDimmed = "dim"
)

const (
	configRelativePath = "opill/config.toml"
	maxConfigFileBytes = 1 << 20
)

// DefaultConfigTOML is written on first run when no opill config exists yet so
// users can inspect and edit every supported option with inline comments.
const DefaultConfigTOML = `# opill configuration
# Edit values below and restart opill to apply changes.

[island]
# Surface transparency: "opaque" or "dim" (compositor blur where supported)
surface_opacity = "opaque"
# Reserve top screen space via Wayland layer-shell exclusive zone so windows
# never extend underneath the floating pill (true or false)
exclusive_zone = true
# Target output connector name, e.g. "eDP-1" (empty = focused/primary output)
output = ""
# Show the recording indicator while a screen recorder is running (true or false)
recording_indicator = true

[media]
# Preferred MPRIS player key or bus name (empty = automatic)
player = ""

[wallpaper]
# Directory scanned by the wallpaper picker (empty = XDG Pictures/Wallpapers)
dir = ""
`

// Config holds opill's declarative configuration loaded from
// ${XDG_CONFIG_HOME:-$HOME/.config}/opill/config.toml.
type Config struct {
	SurfaceOpacity     string
	ExclusiveZone      bool
	RecordingIndicator bool
	Output             string
	MediaPlayer        string
	WallpaperDir       string
}

// DefaultConfig returns opill's shipped defaults when no config file exists.
func DefaultConfig() Config {
	return Config{
		SurfaceOpacity:     SurfaceOpacityOpaque,
		ExclusiveZone:      true,
		RecordingIndicator: true,
	}
}

// ThemeOpacity converts Config.SurfaceOpacity into a theme opacity constant.
func (c Config) ThemeOpacity() uint8 {
	if strings.EqualFold(strings.TrimSpace(c.SurfaceOpacity), SurfaceOpacityDimmed) {
		return theme.SurfaceOpacityDimmed
	}
	return theme.SurfaceOpacityOpaque
}

// DefaultConfigPath returns ${XDG_CONFIG_HOME:-$HOME/.config}/opill/config.toml.
func DefaultConfigPath() (string, error) {
	base := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME"))
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, configRelativePath), nil
}

// EnsureDefaultConfig seeds a commented default config.toml at path (or
// DefaultConfigPath when path is empty) if the file does not already exist. It
// never overwrites an existing config file.
func EnsureDefaultConfig(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		resolved, err := DefaultConfigPath()
		if err != nil {
			return "", err
		}
		path = resolved
	}
	if _, err := os.Stat(path); err == nil {
		return path, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return path, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return path, err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return path, nil
		}
		return path, err
	}
	_, writeErr := file.WriteString(DefaultConfigTOML)
	closeErr := file.Close()
	if writeErr != nil {
		return path, writeErr
	}
	return path, closeErr
}

type rawConfig struct {
	Island struct {
		SurfaceOpacity     string `toml:"surface_opacity"`
		ExclusiveZone      *bool  `toml:"exclusive_zone"`
		RecordingIndicator *bool  `toml:"recording_indicator"`
		Output             string `toml:"output"`
	} `toml:"island"`
	Media struct {
		Player string `toml:"player"`
	} `toml:"media"`
	Wallpaper struct {
		Dir string `toml:"dir"`
	} `toml:"wallpaper"`
}

// LoadConfig reads path (or DefaultConfigPath when path is empty) and returns
// normalized Config values. A missing default file is not an error and yields
// DefaultConfig().
func LoadConfig(path string) (Config, error) {
	cfg := DefaultConfig()
	explicit := strings.TrimSpace(path) != ""
	if !explicit {
		resolved, err := DefaultConfigPath()
		if err != nil {
			return cfg, nil
		}
		path = resolved
	}
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && !explicit {
			return cfg, nil
		}
		return cfg, err
	}
	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(io.LimitReader(file, maxConfigFileBytes+1))
	if err != nil {
		return cfg, err
	}
	if len(data) > maxConfigFileBytes {
		return cfg, fmt.Errorf("config file exceeds %d bytes", maxConfigFileBytes)
	}
	return ParseConfig(data)
}

// ParseConfig decodes TOML bytes into a validated Config.
func ParseConfig(data []byte) (Config, error) {
	cfg := DefaultConfig()
	var raw rawConfig
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return cfg, err
	}
	if op := strings.ToLower(strings.TrimSpace(raw.Island.SurfaceOpacity)); op != "" {
		switch op {
		case SurfaceOpacityOpaque, SurfaceOpacityDimmed:
			cfg.SurfaceOpacity = op
		default:
			return cfg, fmt.Errorf("invalid island.surface_opacity %q (want %q or %q)", raw.Island.SurfaceOpacity, SurfaceOpacityOpaque, SurfaceOpacityDimmed)
		}
	}
	if raw.Island.ExclusiveZone != nil {
		cfg.ExclusiveZone = *raw.Island.ExclusiveZone
	}
	if raw.Island.RecordingIndicator != nil {
		cfg.RecordingIndicator = *raw.Island.RecordingIndicator
	}
	cfg.Output = strings.TrimSpace(raw.Island.Output)
	cfg.MediaPlayer = strings.TrimSpace(raw.Media.Player)
	cfg.WallpaperDir = strings.TrimSpace(raw.Wallpaper.Dir)
	return cfg, nil
}
