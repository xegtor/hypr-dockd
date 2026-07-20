package hypr

import (
	"encoding/json"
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
		{"monitorremoved>>DP-1", true},
		{"monitoraddedv2>>1,DP-1,Dell Inc. DELL U2720Q", true},
		{"monitorremovedv2>>1,DP-1,Dell Inc. DELL U2720Q", true},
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
