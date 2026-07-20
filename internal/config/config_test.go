package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMissingFileReturnsDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "does-not-exist.toml"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg != Default() {
		t.Errorf("got %+v, want defaults %+v", cfg, Default())
	}
}

func TestLoadParsesAndKeepsDefaultsForUnsetFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	content := []byte(`
internal_display = "eDP-2"
log_level = "debug"
`)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.InternalDisplay != "eDP-2" {
		t.Errorf("InternalDisplay = %q, want %q", cfg.InternalDisplay, "eDP-2")
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("LogLevel = %q, want %q", cfg.LogLevel, "debug")
	}
	// Unset field keeps its default.
	if cfg.EnableRule != DefaultEnableRule {
		t.Errorf("EnableRule = %q, want default %q", cfg.EnableRule, DefaultEnableRule)
	}
}

func TestLoadRejectsUnknownFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("internal_displayx = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("Load: expected error for unknown field, got nil")
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	for _, content := range []string{
		`internal_display = ""`,
		`enable_rule = ""`,
		`log_level = "chatty"`,
	} {
		path := filepath.Join(t.TempDir(), "config.toml")
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); err == nil {
			t.Errorf("Load(%s): expected validation error, got nil", content)
		}
	}
}

func TestLoadRejectsMalformedTOML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("this is not = = toml"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("Load: expected parse error, got nil")
	}
}

func TestLevel(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want slog.Level
	}{
		{"debug", slog.LevelDebug}, {"info", slog.LevelInfo},
		{"warn", slog.LevelWarn}, {"warning", slog.LevelWarn}, {"error", slog.LevelError},
		{"INFO", slog.LevelInfo}, {" Warn ", slog.LevelWarn},
	} {
		got, err := Config{LogLevel: tc.in}.Level()
		if err != nil {
			t.Errorf("Level(%q): unexpected error %v", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("Level(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
	if _, err := (Config{LogLevel: "nope"}).Level(); err == nil {
		t.Error("Level(nope): expected error, got nil")
	}
}

func TestDefaultPathHonoursXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/tmp/xdg-test")
	if got, want := DefaultPath(), "/tmp/xdg-test/hypr-dockd/config.toml"; got != want {
		t.Errorf("DefaultPath() = %q, want %q", got, want)
	}
}
