package dock

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/xegtor/hypr-dockd/internal/hypr"
)

// fakeHypr records issued commands and serves canned monitor state.
type fakeHypr struct {
	monitors   []hypr.Monitor
	monitorErr error
	disabled   []string
	enabled    []string
}

func (f *fakeHypr) Monitors(context.Context) ([]hypr.Monitor, error) {
	return f.monitors, f.monitorErr
}

func (f *fakeHypr) DisableMonitor(_ context.Context, name string) error {
	f.disabled = append(f.disabled, name)
	return nil
}

func (f *fakeHypr) EnableMonitor(_ context.Context, rule string) error {
	f.enabled = append(f.enabled, rule)
	return nil
}

// fakeLid serves a canned lid state.
type fakeLid struct {
	closed bool
	err    error
}

func (f fakeLid) Closed(context.Context) (bool, error) { return f.closed, f.err }

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestReconcile(t *testing.T) {
	internalOn := hypr.Monitor{Name: "eDP-1", Disabled: false}
	internalOff := hypr.Monitor{Name: "eDP-1", Disabled: true}
	externalOn := hypr.Monitor{Name: "DP-1", Disabled: false}
	externalOff := hypr.Monitor{Name: "DP-1", Disabled: true}

	tests := []struct {
		name         string
		lid          fakeLid
		monitors     []hypr.Monitor
		monitorErr   error
		pattern      string
		wantDisabled []string
		wantEnabled  []string
	}{
		{
			name:         "lid closes docked: disable internal",
			lid:          fakeLid{closed: true},
			monitors:     []hypr.Monitor{internalOn, externalOn},
			wantDisabled: []string{"eDP-1"},
		},
		{
			name:     "lid opens docked: enable internal",
			lid:      fakeLid{closed: false},
			monitors: []hypr.Monitor{internalOff, externalOn},
			// default rule template with {name} substituted
			wantEnabled: []string{"eDP-1,preferred,auto,1"},
		},
		{
			name:        "external unplugged with lid closed: re-enable internal",
			lid:         fakeLid{closed: true},
			monitors:    []hypr.Monitor{internalOff},
			wantEnabled: []string{"eDP-1,preferred,auto,1"},
		},
		{
			name:     "lid closed, all externals disabled: keep internal on",
			lid:      fakeLid{closed: true},
			monitors: []hypr.Monitor{internalOn, externalOff},
		},
		{
			name:     "already docked: no command issued",
			lid:      fakeLid{closed: true},
			monitors: []hypr.Monitor{internalOff, externalOn},
		},
		{
			name:     "already correct with lid open: no command issued",
			lid:      fakeLid{closed: false},
			monitors: []hypr.Monitor{internalOn, externalOn},
		},
		{
			name:     "desktop without internal display: nothing to do",
			lid:      fakeLid{closed: true},
			monitors: []hypr.Monitor{externalOn},
		},
		{
			name:     "glob pattern matches internal display",
			lid:      fakeLid{closed: true},
			monitors: []hypr.Monitor{internalOn, externalOn},
			// default pattern eDP-* behaves like the exact name
			wantDisabled: []string{"eDP-1"},
		},
		{
			name:       "monitor query failure: no commands, no panic",
			lid:        fakeLid{closed: true},
			monitorErr: errors.New("hyprctl failed"),
		},
		{
			name:         "unknown lid state is treated as open",
			lid:          fakeLid{closed: true, err: errors.New("no lid")},
			monitors:     []hypr.Monitor{internalOff, externalOn},
			wantEnabled:  []string{"eDP-1,preferred,auto,1"},
			wantDisabled: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pattern := tt.pattern
			if pattern == "" {
				pattern = "eDP-*"
			}
			fh := &fakeHypr{monitors: tt.monitors, monitorErr: tt.monitorErr}
			ctl := New(fh, tt.lid, pattern, "{name},preferred,auto,1", testLogger())

			ctl.reconcile(context.Background())

			if !equalStrings(fh.disabled, tt.wantDisabled) {
				t.Errorf("disabled = %v, want %v", fh.disabled, tt.wantDisabled)
			}
			if !equalStrings(fh.enabled, tt.wantEnabled) {
				t.Errorf("enabled = %v, want %v", fh.enabled, tt.wantEnabled)
			}
		})
	}
}

func TestIsInternal(t *testing.T) {
	ctl := New(nil, nil, "eDP-*", "", testLogger())
	for _, tc := range []struct {
		name    string
		pattern string
		display string
		want    bool
	}{
		{"glob match", "eDP-*", "eDP-1", true},
		{"glob no match", "eDP-*", "DP-1", false},
		{"glob no match on hdmi", "eDP-*", "HDMI-A-1", false},
		{"exact match", "eDP-2", "eDP-2", true},
		{"exact no match", "eDP-2", "eDP-1", false},
		{"question mark glob", "eDP-?", "eDP-1", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctl.pattern = tc.pattern
			if got := ctl.isInternal(tc.display); got != tc.want {
				t.Errorf("isInternal(%q) with pattern %q = %v, want %v",
					tc.display, tc.pattern, got, tc.want)
			}
		})
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
