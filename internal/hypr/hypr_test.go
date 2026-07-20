package hypr

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Sample output of `hyprctl monitors all -j` on a docked laptop with the
// internal panel disabled (trimmed to representative fields).
const monitorsJSON = `[
    {
        "id": 0,
        "name": "DP-1",
        "description": "Dell Inc. DELL U2720Q F9WX623",
        "width": 3840,
        "height": 2160,
        "x": 0,
        "y": 0,
        "focused": true,
        "dpmsStatus": true,
        "disabled": false
    },
    {
        "id": 1,
        "name": "eDP-1",
        "description": "BOE 0x0A9F",
        "width": 1920,
        "height": 1080,
        "x": 0,
        "y": 0,
        "focused": false,
        "dpmsStatus": false,
        "disabled": true
    }
]`

func TestMonitorParsing(t *testing.T) {
	var monitors []Monitor
	if err := json.Unmarshal([]byte(monitorsJSON), &monitors); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(monitors) != 2 {
		t.Fatalf("got %d monitors, want 2", len(monitors))
	}
	if monitors[0].Name != "DP-1" || monitors[0].Disabled {
		t.Errorf("monitor 0 = %+v, want {Name:DP-1 Disabled:false}", monitors[0])
	}
	if monitors[1].Name != "eDP-1" || !monitors[1].Disabled {
		t.Errorf("monitor 1 = %+v, want {Name:eDP-1 Disabled:true}", monitors[1])
	}
}

func TestIsMonitorEvent(t *testing.T) {
	for _, tc := range []struct {
		line string
		want bool
	}{
		{"monitoradded>>DP-1", true},
		{"monitorremoved>>DP-1", false},
		{"monitoraddedv2>>1,DP-1,Dell Inc. DELL U2720Q", true},
		{"monitorremovedv2>>1,DP-1,Dell Inc. DELL U2720Q", false},
		{"activewindow>>firefox,Title", false},
		{"focusedmon>>DP-1,1", false},
		{"workspace>>2", false},
		{"", false},
		{"monitoradded", false}, // malformed, no payload separator
	} {
		if got := isMonitorEvent(tc.line); got != tc.want {
			t.Errorf("isMonitorEvent(%q) = %v, want %v", tc.line, got, tc.want)
		}
	}
}

func TestMonitorCommandFallsBackToEvalForLuaParser(t *testing.T) {
	bin, logPath := fakeHyprctl(t, `#!/bin/sh
printf '%s\n' "$*" >> "$HYPRCTL_LOG"
if [ "$1" = "keyword" ]; then
  echo "keyword can't work with non-legacy parsers. Use eval."
  exit 0
fi
if [ "$1" = "eval" ]; then
  echo ok
  exit 0
fi
echo unexpected command
exit 1
`)

	client := NewClient(bin)
	if err := client.DisableMonitor(context.Background(), "eDP-1"); err != nil {
		t.Fatalf("DisableMonitor: %v", err)
	}
	if err := client.EnableMonitor(context.Background(), "eDP-1,preferred,auto,1"); err != nil {
		t.Fatalf("EnableMonitor: %v", err)
	}

	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	for _, want := range []string{
		"keyword monitor eDP-1,disable",
		`eval hl.monitor({ output = "eDP-1", disabled = true })`,
		"keyword monitor eDP-1,preferred,auto,1",
		`eval hl.monitor({ output = "eDP-1", mode = "preferred", position = "auto", scale = 1, disabled = false })`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("command log missing %q in:\n%s", want, got)
		}
	}
}

func TestMonitorCommandDoesNotFallbackForOtherErrors(t *testing.T) {
	bin, logPath := fakeHyprctl(t, `#!/bin/sh
printf '%s\n' "$*" >> "$HYPRCTL_LOG"
echo "some other monitor error"
exit 0
`)

	err := NewClient(bin).DisableMonitor(context.Background(), "eDP-1")
	if err == nil {
		t.Fatal("DisableMonitor: expected error, got nil")
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	if strings.Contains(got, "eval") {
		t.Fatalf("unexpected eval fallback for unrelated error:\n%s", got)
	}
}

func TestLuaMonitorRule(t *testing.T) {
	got, err := luaMonitorRule("eDP-1,preferred,auto,1")
	if err != nil {
		t.Fatalf("luaMonitorRule: %v", err)
	}
	want := `hl.monitor({ output = "eDP-1", mode = "preferred", position = "auto", scale = 1, disabled = false })`
	if got != want {
		t.Fatalf("luaMonitorRule = %q, want %q", got, want)
	}

	got, err = luaMonitorRule("eDP-1, preferred, auto, auto")
	if err != nil {
		t.Fatalf("luaMonitorRule auto scale: %v", err)
	}
	want = `hl.monitor({ output = "eDP-1", mode = "preferred", position = "auto", scale = "auto", disabled = false })`
	if got != want {
		t.Fatalf("luaMonitorRule auto scale = %q, want %q", got, want)
	}
}

func fakeHyprctl(t *testing.T, script string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "hyprctl")
	logPath := filepath.Join(dir, "commands.log")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HYPRCTL_LOG", logPath)
	return bin, logPath
}
