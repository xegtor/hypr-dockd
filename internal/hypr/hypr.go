// Package hypr talks to Hyprland: it queries monitor state through the
// hyprctl binary and listens for monitor hotplug events on the compositor's
// IPC socket.
package hypr

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// execTimeout bounds every hyprctl invocation so a hung compositor can
// never wedge the daemon.
const execTimeout = 10 * time.Second

// Monitor is the subset of `hyprctl monitors all -j` output that
// hypr-dockd needs.
type Monitor struct {
	Name     string `json:"name"`
	Disabled bool   `json:"disabled"`
}

// Client issues commands to Hyprland via the hyprctl binary. Using the
// binary (instead of hand-rolling the IPC protocol) keeps behaviour
// identical to the tooling users already know.
type Client struct {
	path string // path to the hyprctl binary
}

// NewClient returns a Client using the given hyprctl binary path.
func NewClient(path string) *Client {
	return &Client{path: path}
}

// Monitors returns every connected monitor, including disabled ones.
//
// Note: plain `hyprctl monitors -j` omits disabled monitors entirely, which
// would make it impossible to distinguish "disabled" from "gone". The `all`
// keyword includes them and sets the "disabled" flag.
func (c *Client) Monitors(ctx context.Context) ([]Monitor, error) {
	out, err := c.run(ctx, "monitors", "all", "-j")
	if err != nil {
		return nil, fmt.Errorf("query monitors: %w", err)
	}
	var monitors []Monitor
	if err := json.Unmarshal(out, &monitors); err != nil {
		return nil, fmt.Errorf("parse monitors output: %w", err)
	}
	return monitors, nil
}

// DisableMonitor disables the named monitor.
func (c *Client) DisableMonitor(ctx context.Context, name string) error {
	return c.keywordMonitor(ctx, name+",disable")
}

// EnableMonitor applies rule, a full `hyprctl keyword monitor` rule such as
// "eDP-1,preferred,auto,1".
func (c *Client) EnableMonitor(ctx context.Context, rule string) error {
	return c.keywordMonitor(ctx, rule)
}

func (c *Client) keywordMonitor(ctx context.Context, arg string) error {
	out, err := c.run(ctx, "keyword", "monitor", arg)
	if err != nil {
		return err
	}
	// hyprctl exits 0 even for some failures and reports them in stdout.
	if reply := strings.TrimSpace(string(out)); reply != "ok" {
		return fmt.Errorf("hyprctl keyword monitor %q: %s", arg, reply)
	}
	return nil
}

func (c *Client) run(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, execTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, c.path, args...).Output()
	if err != nil {
		return nil, fmt.Errorf("hyprctl %s: %w", strings.Join(args, " "), err)
	}
	return out, nil
}
