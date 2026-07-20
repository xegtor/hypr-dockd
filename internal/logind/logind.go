// Package logind reads the laptop lid state from systemd-logind over D-Bus
// and watches for lid change and resume events.
package logind

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	busName   = "org.freedesktop.login1"
	objectPath = dbus.ObjectPath("/org/freedesktop/login1")
	iface     = "org.freedesktop.login1.Manager"

	callTimeout = 5 * time.Second
)

// Sensor reads the lid state and streams lid-related events from logind.
type Sensor struct {
	conn *dbus.Conn
	log  *slog.Logger
}

// Connect attaches to the system bus and verifies that logind is reachable.
// The caller must Close the sensor.
func Connect(log *slog.Logger) (*Sensor, error) {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return nil, fmt.Errorf("connect to system bus: %w", err)
	}
	s := &Sensor{conn: conn, log: log}

	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	if _, err := s.dbusLidClosed(ctx); err != nil {
		log.Info("logind LidClosed property unavailable, will fall back to ACPI probing",
			"err", err)
	}
	return s, nil
}

// Close releases the system bus connection.
func (s *Sensor) Close() {
	s.conn.Close()
}

// Closed reports whether the laptop lid is currently closed. The state is
// queried fresh from logind on every call; nothing is cached. If logind
// cannot provide the state (very old systemd), the ACPI interface is probed
// instead.
func (s *Sensor) Closed(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	closed, err := s.dbusLidClosed(ctx)
	if err == nil {
		return closed, nil
	}
	if closed, acpiErr := probeACPIClosed(); acpiErr == nil {
		return closed, nil
	}
	return false, fmt.Errorf("query lid state: %w", err)
}

// dbusLidClosed reads org.freedesktop.login1.Manager.LidClosed (available
// since systemd v231).
func (s *Sensor) dbusLidClosed(ctx context.Context) (bool, error) {
	obj := s.conn.Object(busName, objectPath)
	call := obj.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, iface, "LidClosed")
	if call.Err != nil {
		return false, call.Err
	}
	var v dbus.Variant
	if err := call.Store(&v); err != nil {
		return false, err
	}
	closed, ok := v.Value().(bool)
	if !ok {
		return false, fmt.Errorf("unexpected LidClosed type %T", v.Value())
	}
	return closed, nil
}

// Watch subscribes to logind signals and calls notify whenever the lid
// state may have changed: on LidClosed property changes and when the
// machine resumes from sleep (the dock situation may have changed while
// suspended). Watch blocks until ctx is cancelled or the bus connection
// drops; a dropped connection is returned as an error.
func (s *Sensor) Watch(ctx context.Context, notify func()) error {
	// Subscribe only to the two signal shapes we care about, so the process
	// does not receive unrelated D-Bus traffic from the logind object.
	for _, opts := range [][]dbus.MatchOption{
		// PropertiesChanged on the Manager interface carries LidClosed updates.
		{
			dbus.WithMatchSender(busName),
			dbus.WithMatchObjectPath(objectPath),
			dbus.WithMatchInterface("org.freedesktop.DBus.Properties"),
			dbus.WithMatchMember("PropertiesChanged"),
		},
		// PrepareForSleep fires on suspend/resume; we act on the resume edge.
		{
			dbus.WithMatchSender(busName),
			dbus.WithMatchObjectPath(objectPath),
			dbus.WithMatchInterface(iface),
			dbus.WithMatchMember("PrepareForSleep"),
		},
	} {
		if err := s.conn.AddMatchSignal(opts...); err != nil {
			return fmt.Errorf("subscribe to logind signals: %w", err)
		}
	}

	ch := make(chan *dbus.Signal, 16)
	s.conn.Signal(ch)
	defer s.conn.RemoveSignal(ch)

	s.log.Info("listening for logind lid events")
	for {
		select {
		case <-ctx.Done():
			return nil
		case sig, ok := <-ch:
			if !ok {
				return errors.New("system bus connection closed")
			}
			if s.isLidEvent(sig) {
				s.log.Debug("logind event", "signal", sig.Name)
				notify()
			}
		}
	}
}

// isLidEvent reports whether sig announces a potential lid state change.
func (s *Sensor) isLidEvent(sig *dbus.Signal) bool {
	switch sig.Name {
	case "org.freedesktop.DBus.Properties.PropertiesChanged":
		// Body: interface name, changed properties, invalidated properties.
		if len(sig.Body) < 2 {
			return false
		}
		if ifaceName, _ := sig.Body[0].(string); ifaceName != iface {
			return false
		}
		changed, _ := sig.Body[1].(map[string]dbus.Variant)
		_, ok := changed["LidClosed"]
		return ok
	case iface + ".PrepareForSleep":
		// Body: true when suspending, false when resuming. Only the resume
		// edge is interesting.
		if len(sig.Body) < 1 {
			return false
		}
		suspending, _ := sig.Body[0].(bool)
		return !suspending
	default:
		return false
	}
}
