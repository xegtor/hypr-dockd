// Package config loads and validates hypr-dockd's TOML configuration.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// DefaultEnableRule is the monitor rule used to re-enable the internal
// display. "{name}" is replaced with the detected display name.
const DefaultEnableRule = "{name},preferred,auto,1"

// Config holds all user-configurable settings.
type Config struct {
	// InternalDisplay identifies the laptop's built-in panel. It is either
	// an exact connector name (e.g. "eDP-1") or a glob pattern (e.g.
	// "eDP-*", the default).
	InternalDisplay string `toml:"internal_display"`

	// EnableRule is the `hyprctl keyword monitor` rule applied when the
	// internal display is (re-)enabled. The placeholder "{name}" is
	// replaced with the actual display name.
	EnableRule string `toml:"enable_rule"`

	// LogLevel is one of "debug", "info", "warn" or "error".
	LogLevel string `toml:"log_level"`
}

// Default returns the configuration used when no config file exists.
func Default() Config {
	return Config{
		InternalDisplay: "eDP-*",
		EnableRule:      DefaultEnableRule,
		LogLevel:        "info",
	}
}

// DefaultPath returns the primary configuration file location, honouring
// XDG_CONFIG_HOME.
func DefaultPath() string {
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "hypr-dockd", "config.toml")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".config", "hypr-dockd", "config.toml")
	}
	return filepath.Join(home, ".config", "hypr-dockd", "config.toml")
}

// Load reads the configuration from path. Missing files are not an error:
// the defaults are returned instead. A file that exists but cannot be
// parsed is a hard error so that typos never result in silently wrong
// behaviour.
func Load(path string) (Config, error) {
	cfg := Default()

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("read config %s: %w", path, err)
	}

	dec := toml.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return cfg, fmt.Errorf("parse config %s: %w", path, err)
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("invalid config %s: %w", path, err)
	}
	return cfg, nil
}

// Validate reports whether the configuration is usable.
func (c Config) Validate() error {
	if strings.TrimSpace(c.InternalDisplay) == "" {
		return errors.New("internal_display must not be empty")
	}
	if strings.TrimSpace(c.EnableRule) == "" {
		return errors.New("enable_rule must not be empty")
	}
	if _, err := c.Level(); err != nil {
		return err
	}
	return nil
}

// Level converts LogLevel into a slog level integer. It is kept
// dependency-free (no log/slog import) so the config package stays a pure
// data holder; the mapping uses the same numeric values as slog.
func (c Config) Level() (int, error) {
	switch strings.ToLower(strings.TrimSpace(c.LogLevel)) {
	case "debug":
		return -4, nil
	case "info":
		return 0, nil
	case "warn", "warning":
		return 4, nil
	case "error":
		return 8, nil
	default:
		return 0, fmt.Errorf("log_level %q is not one of debug, info, warn, error", c.LogLevel)
	}
}
