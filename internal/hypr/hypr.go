// Package hypr talks to Hyprland: it queries monitor state through the
// hyprctl binary and listens for monitor hotplug events on the compositor's
// IPC socket.
package hypr

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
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
	arg := name + ",disable"
	if err := c.keywordMonitor(ctx, arg); err != nil {
		if !needsEval(err) {
			return err
		}
		return c.evalMonitor(ctx, luaMonitorDisabled(name, true), err)
	}
	return nil
}

// EnableMonitor applies rule, a full monitor rule such as
// "eDP-1,preferred,auto,1".
func (c *Client) EnableMonitor(ctx context.Context, rule string) error {
	if err := c.keywordMonitor(ctx, rule); err != nil {
		if !needsEval(err) {
			return err
		}
		lua, parseErr := luaMonitorRule(rule)
		if parseErr != nil {
			return fmt.Errorf("hyprctl keyword monitor %q failed and rule cannot be translated to eval: %v: %w", rule, parseErr, err)
		}
		return c.evalMonitor(ctx, lua, err)
	}
	return nil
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

func (c *Client) evalMonitor(ctx context.Context, lua string, keywordErr error) error {
	out, err := c.run(ctx, "eval", lua)
	if err != nil {
		return fmt.Errorf("hyprctl keyword monitor failed (%v); eval fallback failed: %w", keywordErr, err)
	}
	if reply := strings.TrimSpace(string(out)); reply != "ok" {
		return fmt.Errorf("hyprctl keyword monitor failed (%v); eval fallback %q: %s", keywordErr, lua, reply)
	}
	return nil
}

func needsEval(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "keyword can't work with non-legacy parsers") &&
		strings.Contains(msg, "Use eval")
}

func luaMonitorDisabled(output string, disabled bool) string {
	return fmt.Sprintf("hl.monitor({ output = %s, disabled = %t })", strconv.Quote(output), disabled)
}

func luaMonitorRule(rule string) (string, error) {
	parts := strings.Split(rule, ",")
	if len(parts) != 4 {
		return "", fmt.Errorf("expected monitor rule with 4 comma-separated fields, got %d", len(parts))
	}
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
		if parts[i] == "" {
			return "", fmt.Errorf("field %d is empty", i+1)
		}
	}

	scale := strconv.Quote(parts[3])
	if _, err := strconv.ParseFloat(parts[3], 64); err == nil {
		scale = parts[3]
	}

	return fmt.Sprintf("hl.monitor({ output = %s, mode = %s, position = %s, scale = %s, disabled = false })",
		strconv.Quote(parts[0]), strconv.Quote(parts[1]), strconv.Quote(parts[2]), scale), nil
}

func (c *Client) run(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, execTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, c.path, args...).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("hyprctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return out, nil
}
