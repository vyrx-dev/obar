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

// Style selects the visual silhouette of the island.
type Style string

const (
	// StyleFloating renders a standalone rounded pill inset from the top edge.
	StyleFloating Style = "floating"
	// StyleNotch renders an island attached flush to the top screen edge (y=0)
	// with smooth C1-continuous concave outer corners.
	StyleNotch Style = "notch"
)

// ParseStyle normalizes a style string ("floating" or "notch").
func ParseStyle(raw string) (Style, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", string(StyleFloating), "pill":
		return StyleFloating, nil
	case string(StyleNotch), "attached":
		return StyleNotch, nil
	default:
		return "", fmt.Errorf("invalid island style %q (want %q or %q)", raw, StyleFloating, StyleNotch)
	}
}

// SurfaceOpacity values match OBAR's config vocabulary.
const (
	SurfaceOpacityOpaque = "opaque"
	SurfaceOpacityDimmed = "dim"
)

const (
	configRelativePath = "opill/config.toml"
	maxConfigFileBytes = 1 << 20
)

// Config holds opill's declarative configuration loaded from
// ${XDG_CONFIG_HOME:-$HOME/.config}/opill/config.toml.
type Config struct {
	Style          Style
	SurfaceOpacity string
	Output         string
	MediaPlayer    string
}

// DefaultConfig returns opill's shipped defaults when no config file exists.
func DefaultConfig() Config {
	return Config{
		Style:          StyleFloating,
		SurfaceOpacity: SurfaceOpacityOpaque,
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

type rawConfig struct {
	Island struct {
		Style          string `toml:"style"`
		SurfaceOpacity string `toml:"surface_opacity"`
		Output         string `toml:"output"`
	} `toml:"island"`
	Media struct {
		Player string `toml:"player"`
	} `toml:"media"`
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
	if strings.TrimSpace(raw.Island.Style) != "" {
		style, err := ParseStyle(raw.Island.Style)
		if err != nil {
			return cfg, err
		}
		cfg.Style = style
	}
	if op := strings.ToLower(strings.TrimSpace(raw.Island.SurfaceOpacity)); op != "" {
		switch op {
		case SurfaceOpacityOpaque, SurfaceOpacityDimmed:
			cfg.SurfaceOpacity = op
		default:
			return cfg, fmt.Errorf("invalid island.surface_opacity %q (want %q or %q)", raw.Island.SurfaceOpacity, SurfaceOpacityOpaque, SurfaceOpacityDimmed)
		}
	}
	cfg.Output = strings.TrimSpace(raw.Island.Output)
	cfg.MediaPlayer = strings.TrimSpace(raw.Media.Player)
	return cfg, nil
}
