package hypr

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Socket discovery. Hyprland exposes a second IPC socket (.socket2.sock)
// that streams newline-delimited events such as "monitoradded>>DP-1".
// Modern Hyprland places it under $XDG_RUNTIME_DIR/hypr/<HIS>/, older
// versions used /tmp/hypr/<HIS>/.
const (
	socketName    = ".socket2.sock"
	initialBackoff = 500 * time.Millisecond
	maxBackoff     = 15 * time.Second
)

// EventSource watches Hyprland's event socket for monitor hotplug events.
type EventSource struct {
	log *slog.Logger
}

// NewEventSource returns an EventSource that logs through log.
func NewEventSource(log *slog.Logger) *EventSource {
	return &EventSource{log: log}
}

// Run connects to the Hyprland event socket and calls notify for every
// monitor added/removed event until ctx is cancelled.
//
// The socket disappearing (Hyprland restart, early daemon start) is not
// fatal: Run keeps retrying with exponential backoff. It only returns when
// ctx is cancelled, always with a nil error.
func (s *EventSource) Run(ctx context.Context, notify func()) error {
	backoff := initialBackoff
	for {
		start := time.Now()
		err := s.watch(ctx, notify)
		if ctx.Err() != nil {
			return nil
		}
		// A connection that lived a long time was healthy; don't penalize
		// the reconnect for earlier failures.
		if time.Since(start) > maxBackoff {
			backoff = initialBackoff
		}
		s.log.Warn("lost Hyprland event connection, retrying",
			"err", err, "retry_in", backoff)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, maxBackoff)
	}
}

// watch runs a single connection lifetime: dial, then read events until the
// connection drops or ctx is cancelled.
func (s *EventSource) watch(ctx context.Context, notify func()) error {
	path, err := socketPath()
	if err != nil {
		return err
	}

	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", path)
	if err != nil {
		return fmt.Errorf("connect %s: %w", path, err)
	}
	s.log.Info("listening for Hyprland monitor events", "socket", path)

	// connCtx is cancelled when this watch() call returns, which unblocks
	// the closer goroutine below and prevents goroutine accumulation across
	// reconnects.
	connCtx, connCancel := context.WithCancel(ctx)
	defer connCancel()

	// Unblock the scanner promptly on shutdown instead of waiting for the
	// next compositor event. The goroutine exits when connCtx is done,
	// which happens at most once per watch() call.
	go func() {
		<-connCtx.Done()
		conn.Close()
	}()

	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		if isMonitorEvent(sc.Text()) {
			s.log.Debug("monitor event", "event", sc.Text())
			notify()
		}
	}
	if err := sc.Err(); err != nil && ctx.Err() == nil {
		return fmt.Errorf("read events: %w", err)
	}
	return errors.New("event stream closed")
}

// isMonitorEvent reports whether line announces a monitor (un)plug. This
// covers both monitoradded/monitorremoved and their v2 variants.
func isMonitorEvent(line string) bool {
	name, _, ok := strings.Cut(line, ">>")
	if !ok {
		return false
	}
	return name == "monitoradded" || name == "monitorremoved" ||
		name == "monitoraddedv2" || name == "monitorremovedv2"
}

// socketPath locates the Hyprland event socket. It prefers the instance
// named by HYPRLAND_INSTANCE_SIGNATURE; if that variable is not set (user
// services often miss it) it falls back to scanning for a single running
// instance.
func socketPath() (string, error) {
	var roots []string
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		roots = append(roots, filepath.Join(dir, "hypr"))
	}
	roots = append(roots, filepath.Join(os.TempDir(), "hypr"))

	if his := os.Getenv("HYPRLAND_INSTANCE_SIGNATURE"); his != "" {
		for _, root := range roots {
			path := filepath.Join(root, his, socketName)
			if fileExists(path) {
				return path, nil
			}
		}
		return "", fmt.Errorf("no event socket for instance %q (looked in %s)",
			his, strings.Join(roots, ", "))
	}

	var found []string
	for _, root := range roots {
		matches, _ := filepath.Glob(filepath.Join(root, "*", socketName))
		found = append(found, matches...)
	}
	switch len(found) {
	case 0:
		return "", fmt.Errorf("no Hyprland event socket found in %s", strings.Join(roots, ", "))
	case 1:
		return found[0], nil
	default:
		return "", fmt.Errorf("multiple Hyprland instances running (%s); set HYPRLAND_INSTANCE_SIGNATURE",
			strings.Join(found, ", "))
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
