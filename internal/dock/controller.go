// Package dock contains the reconcile loop that turns lid and monitor
// events into Hyprland monitor commands.
package dock

import (
	"context"
	"log/slog"
	"path"
	"strings"
	"time"

	"github.com/xegtor/hypr-dockd/internal/hypr"
)

// debounce collapses event bursts (docks often re-train links, producing
// several add/remove events in quick succession) into one reconcile pass.
const debounce = 300 * time.Millisecond

// MonitorClient is the subset of hypr.Client the controller needs.
type MonitorClient interface {
	Monitors(ctx context.Context) ([]hypr.Monitor, error)
	DisableMonitor(ctx context.Context, name string) error
	EnableMonitor(ctx context.Context, rule string) error
}

// LidSensor reports the current lid state.
type LidSensor interface {
	Closed(ctx context.Context) (bool, error)
}

// Controller recomputes the desired monitor state after every event and
// applies only the transitions that are actually required.
type Controller struct {
	hypr     MonitorClient
	lid      LidSensor
	log      *slog.Logger
	pattern  string // internal display name or glob
	rule     string // enable rule template with optional "{name}"
	triggers chan struct{}
}

// New returns a Controller. pattern is a glob or exact name matching the
// internal display; rule is the monitor rule used to enable it ("{name}"
// is replaced with the display's name).
func New(hyprClient MonitorClient, lid LidSensor, pattern, rule string, log *slog.Logger) *Controller {
	return &Controller{
		hypr:     hyprClient,
		lid:      lid,
		log:      log,
		pattern:  pattern,
		rule:     rule,
		triggers: make(chan struct{}, 1),
	}
}

// Trigger asks the controller to recompute state. It never blocks and
// coalesces with pending triggers, so event sources can call it freely.
func (c *Controller) Trigger() {
	select {
	case c.triggers <- struct{}{}:
	default:
	}
}

// Run reconciles once at startup and then after every trigger until ctx is
// cancelled. It never returns an error; failures are logged and retried on
// the next event.
func (c *Controller) Run(ctx context.Context) {
	c.Trigger() // settle into the correct state at startup
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.triggers:
		}
		if !c.waitQuiet(ctx) {
			return
		}
		c.reconcile(ctx)
	}
}

// waitQuiet waits out the debounce window, restarting it whenever new
// triggers arrive, and reports whether the loop should proceed.
func (c *Controller) waitQuiet(ctx context.Context) bool {
	timer := time.NewTimer(debounce)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-c.triggers:
			// Stop and drain before Reset so we never read a stale tick on
			// the next iteration (required for correct behaviour on Go <1.23
			// and harmless on ≥1.23).
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(debounce)
		case <-timer.C:
			return true
		}
	}
}

// reconcile gathers fresh state and applies the required transition, if
// any. State is always re-queried here; nothing is cached between events.
func (c *Controller) reconcile(ctx context.Context) {
	lidClosed, err := c.lid.Closed(ctx)
	if err != nil {
		// The safe assumption is "open": it can never strand the user
		// without a display.
		c.log.Warn("lid state unknown, assuming open", "err", err)
		lidClosed = false
	}

	monitors, err := c.hypr.Monitors(ctx)
	if err != nil {
		c.log.Error("could not query monitors, will retry on next event", "err", err)
		return
	}

	var internals []hypr.Monitor
	externalActive := false
	for _, m := range monitors {
		if c.isInternal(m.Name) {
			internals = append(internals, m)
		} else if !m.Disabled {
			externalActive = true
		}
	}
	if len(internals) == 0 {
		c.log.Debug("no internal display found, nothing to do",
			"pattern", c.pattern, "lid_closed", lidClosed)
		return
	}

	c.log.Debug("reconciling",
		"lid_closed", lidClosed,
		"internal", lazyNames(internals),
		"external_active", externalActive)

	for _, internal := range internals {
		c.apply(ctx, internal, decide(lidClosed, internal.Disabled, externalActive))
	}
}

// apply executes a single decided transition.
func (c *Controller) apply(ctx context.Context, internal hypr.Monitor, a action) {
	switch a {
	case actionDisable:
		// Safe: an active external display exists, so the user keeps a
		// usable screen.
		c.log.Info("lid closed with external display connected, disabling internal display",
			"display", internal.Name)
		if err := c.hypr.DisableMonitor(ctx, internal.Name); err != nil {
			c.log.Error("failed to disable internal display",
				"display", internal.Name, "err", err)
		}
	case actionEnable:
		c.log.Info("enabling internal display", "display", internal.Name)
		rule := strings.ReplaceAll(c.rule, "{name}", internal.Name)
		if err := c.hypr.EnableMonitor(ctx, rule); err != nil {
			c.log.Error("failed to enable internal display",
				"display", internal.Name, "rule", rule, "err", err)
		}
	case actionNone:
		c.log.Debug("already in desired state", "display", internal.Name)
	}
}

// isInternal reports whether name matches the configured internal display
// pattern (exact name or glob such as "eDP-*").
func (c *Controller) isInternal(name string) bool {
	if name == c.pattern {
		return true
	}
	ok, err := path.Match(c.pattern, name)
	return err == nil && ok
}

// lazyNames is a slog.LogValuer that defers building the name slice until
// the log record is actually emitted (i.e. when debug level is enabled).
type lazyNames []hypr.Monitor

func (l lazyNames) LogValue() slog.Value {
	names := make([]string, len(l))
	for i, m := range l {
		names[i] = m.Name
	}
	return slog.AnyValue(names)
}
