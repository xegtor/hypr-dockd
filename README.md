# hypr-dockd

`hypr-dockd` is a small event-driven daemon for Hyprland laptops. It manages only the internal display while the laptop is docked:

- lid closes + at least one external display is active → internal display disabled
- lid opens → internal display re-enabled

That is the full policy for the initial release.

## Design and non-goals

`hypr-dockd` manages display state while docked. It intentionally does **not** manage suspend behaviour or undocking.

In particular, when the lid is closed and the last external monitor is disconnected, `hypr-dockd` does not try to restore the internal display. Suspend, sleep inhibition, and undocking behaviour remain the responsibility of `systemd-logind` and the user's power management configuration.

This keeps the daemon narrow and predictable: it applies the docked-display transition, and it leaves power policy to the tools already designed for it.

## How it works

`hypr-dockd` listens for:

- lid state changes from `systemd-logind` over D-Bus, with an ACPI fallback for older systems
- monitor-added events from Hyprland's `.socket2.sock` IPC event stream

After each relevant event burst, it waits for a short debounce window and then recomputes the current state from scratch using:

```sh
hyprctl monitors all -j
```

It only changes the internal display when one of the managed docked-workflow transitions is required. On legacy Hyprland configs it uses `hyprctl keyword monitor ...`; on newer Lua-parser configs it automatically falls back to `hyprctl eval 'hl.monitor({...})'` when Hyprland reports that `keyword` is unsupported.

## Requirements

- Linux with systemd-logind
- Hyprland
- `hyprctl` in `PATH`
- Go 1.26 or newer to build from source

## Installation

Build and install the binary:

```sh
go build -ldflags "-X main.version=$(git describe --tags --always --dirty 2>/dev/null || echo dev)" -o hypr-dockd ./cmd/hypr-dockd
install -Dm755 hypr-dockd ~/.local/bin/hypr-dockd
```

Install the systemd user service:

```sh
install -Dm644 packaging/systemd/hypr-dockd.service ~/.config/systemd/user/hypr-dockd.service
systemctl --user daemon-reload
systemctl --user enable --now hypr-dockd.service
```

Check logs with:

```sh
journalctl --user -u hypr-dockd.service -f
```

## Configuration

The default config path is:

```text
$XDG_CONFIG_HOME/hypr-dockd/config.toml
```

If `XDG_CONFIG_HOME` is unset, `~/.config/hypr-dockd/config.toml` is used.

All settings are optional. Defaults are equivalent to:

```toml
internal_display = "eDP-*"
enable_rule = "{name},preferred,auto,1"
log_level = "info"
```

### `internal_display`

Exact display name or glob pattern for the laptop panel.

Examples:

```toml
internal_display = "eDP-1"
```

```toml
internal_display = "eDP-*"
```

### `enable_rule`

Full Hyprland monitor rule used when re-enabling the internal display after the lid opens. The literal placeholder `{name}` is replaced with the detected internal display name.

Example:

```toml
enable_rule = "{name},preferred,auto,1"
```

### `log_level`

One of:

- `debug`
- `info`
- `warn`
- `warning`
- `error`

## Command-line flags

```text
-config path   path to the TOML config file
-version       print version and exit
```

## Notes

- `hypr-dockd` does not poll. It reacts to logind lid events and Hyprland monitor-added events.
- The daemon retries Hyprland event socket connections with exponential backoff, so it can start before Hyprland is ready and survive compositor restarts.
- Losing the system D-Bus connection is treated as unrecoverable; the process exits non-zero so systemd can restart it.

## License

MIT — see [LICENSE](LICENSE).
