package dock

// action is a state transition for the internal display.
type action int

const (
	// actionNone means the internal display is already in its desired
	// state; no monitor command is issued.
	actionNone action = iota
	// actionEnable means the internal display must be (re-)enabled.
	actionEnable
	// actionDisable means the internal display must be disabled.
	actionDisable
)

// decide is the pure heart of hypr-dockd. Given freshly gathered state it
// returns the transition required for the internal display — or actionNone
// when the current state is already correct.
//
// The initial-release policy is intentionally narrow:
//
//	lid open                              → internal display enabled
//	lid closed + active external display  → internal display disabled
//	lid closed + no active external       → leave display state unchanged
//
// hypr-dockd does not manage undocking or suspend behaviour; that remains the
// responsibility of systemd-logind and the user's power management setup.
func decide(lidClosed, internalDisabled, externalActive bool) action {
	switch {
	case !lidClosed && internalDisabled:
		return actionEnable
	case lidClosed && externalActive && !internalDisabled:
		return actionDisable
	default:
		return actionNone
	}
}
