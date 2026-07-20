# hypr-dockd

Implement a production-quality Go daemon for Hyprland that provides automatic laptop docking behavior.

## Requirements

- Event-driven only. Do not use polling or busy waiting.
- Listen for lid events via `systemd-logind` (D-Bus).
- Listen for monitor changes via the Hyprland IPC socket.
- Query monitor state using `hyprctl monitors -j`.
- Detect the internal display automatically (`eDP-*`), with an optional configuration override.
- Recompute the desired monitor state after every event instead of relying on cached state.
- Only issue monitor commands when a state transition is actually required.

## Behaviour

- Lid closes + external monitor(s) connected → disable the internal display.
- Lid opens → enable the internal display.
- External monitor connected while lid is closed → disable the internal display.
- Last external monitor disconnected while lid is closed → re-enable the internal display.
- Never leave the user without an active display.

## Deliverable

Build a clean, production-ready, open-source project with:

- idiomatic Go
- TOML configuration
- structured logging
- graceful shutdown
- systemd user service
- README
- MIT license

Organize the project with a sensible package structure and prefer well-maintained Go libraries over implementing protocols manually.

The result should compile into a single binary that works on a standard Hyprland installation without requiring modifications to Hyprland, ML4W, or `nwg-displays`.
