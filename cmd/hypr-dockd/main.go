// Command hypr-dockd is an event-driven daemon that gives Hyprland laptops
// automatic docking behaviour: it disables the internal display when the
// lid is closed with external monitors attached, and re-enables it when
// that is no longer the case.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/xegtor/hypr-dockd/internal/config"
	"github.com/xegtor/hypr-dockd/internal/dock"
	"github.com/xegtor/hypr-dockd/internal/hypr"
	"github.com/xegtor/hypr-dockd/internal/logind"
)

// version is stamped at build time via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	configPath := flag.String("config", config.DefaultPath(), "path to the TOML config file")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("hypr-dockd %s\n", version)
		os.Exit(0)
	}

	if err := run(*configPath); err != nil {
		fmt.Fprintf(os.Stderr, "hypr-dockd: %v\n", err)
		os.Exit(1)
	}
}

func run(configPath string) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}

	level, _ := cfg.Level()
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.Level(level),
	}))
	log.Info("starting hypr-dockd", "version", version, "config", configPath)

	hyprctl, err := exec.LookPath("hyprctl")
	if err != nil {
		return fmt.Errorf("hyprctl not found in PATH: %w", err)
	}

	sensor, err := logind.Connect(log)
	if err != nil {
		return err
	}
	defer sensor.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	ctl := dock.New(hypr.NewClient(hyprctl), sensor, cfg.InternalDisplay, cfg.EnableRule, log)
	events := hypr.NewEventSource(log)

	errCh := make(chan error, 1)
	go func() { errCh <- sensor.Watch(ctx, ctl.Trigger) }()
	go events.Run(ctx, ctl.Trigger) // retries internally; returns only on ctx cancellation
	go ctl.Run(ctx)

	select {
	case <-ctx.Done():
		log.Info("shutting down")
		return nil
	case err := <-errCh:
		// Losing the system bus is unrecoverable; exit non-zero and let
		// systemd restart us.
		return err
	}
}
