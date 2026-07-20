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
// The policy, directly from the project requirements:
//
//	lid open                              → internal display enabled
//	lid closed + active external display  → internal display disabled
//	lid closed + no active external       → internal display enabled
//	                                        (never strand the user
//	                                        without a display)
func decide(lidClosed, internalDisabled, externalActive bool) action {
	wantDisabled := lidClosed && externalActive
	switch {
	case wantDisabled && !internalDisabled:
		return actionDisable
	case !wantDisabled && internalDisabled:
		return actionEnable
	default:
		return actionNone
	}
}
