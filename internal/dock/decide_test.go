package dock

import "testing"

func TestDecide(t *testing.T) {
	tests := []struct {
		name             string
		lidClosed        bool
		internalDisabled bool
		externalActive   bool
		want             action
	}{
		// Lid open: internal display must always be enabled.
		{"lid open, internal on, no external", false, false, false, actionNone},
		{"lid open, internal on, external", false, false, true, actionNone},
		{"lid open, internal off, no external", false, true, false, actionEnable},
		{"lid open, internal off, external", false, true, true, actionEnable},

		// Lid closed with an active external display: docked, internal off.
		{"lid closed, internal on, external", true, false, true, actionDisable},
		{"lid closed, internal off, external", true, true, true, actionNone},

		// Lid closed without an active external display: hypr-dockd does not
		// manage undocking or suspend behaviour, so it leaves the display state
		// alone and lets logind/user power policy handle the situation.
		{"lid closed, internal on, no external", true, false, false, actionNone},
		{"lid closed, internal off, no external", true, true, false, actionNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := decide(tt.lidClosed, tt.internalDisabled, tt.externalActive); got != tt.want {
				t.Errorf("decide(%v, %v, %v) = %v, want %v",
					tt.lidClosed, tt.internalDisabled, tt.externalActive, got, tt.want)
			}
		})
	}
}
