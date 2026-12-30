package rex

import "slices"

type groupState int

const (
	// groupResting also means that there are no agents.
	groupResting groupState = iota
	groupWorking
	// groupHeld means that no agent works but one waits, for example at a
	// prompt. An open turn stays open.
	groupHeld
)

func isResting(s State) bool { return s == StateIdle || s == StateDone }

func combine(states ...State) groupState {
	if slices.Contains(states, StateWorking) {
		return groupWorking
	}
	if slices.ContainsFunc(states, func(s State) bool { return !isResting(s) }) {
		return groupHeld
	}
	return groupResting
}

// TurnEvent describes a turn transition detected by [TurnTracker.Observe].
type TurnEvent int

// TurnEvent values returned by [TurnTracker.Observe].
const (
	TurnNone TurnEvent = iota
	TurnStarted
	TurnEnded
	// TurnMissedStart means agents were already working or held on the first
	// observation or after a gap.
	TurnMissedStart
	// TurnMissedEnd means agents were already resting on the first observation
	// or after a gap.
	TurnMissedEnd
)

// TurnTracker detects the start and end of each agent turn in a repository.
// A turn starts when the agents go from resting to working and ends when they
// rest again. The zero TurnTracker is ready to use.
//
// TurnTracker is a single-goroutine state machine and is not safe for
// concurrent use.
type TurnTracker struct {
	// prevResting starts false, so the first state never starts a turn.
	prevResting bool
	// worked stays set while held, because a turn can end after a held state.
	worked bool
	// observed is false before the first state and after a gap.
	observed bool
}

// Observe records the states of all agents at one moment and returns any turn
// transition.
func (t *TurnTracker) Observe(states ...State) TurnEvent {
	s := combine(states...)
	wasObserved := t.observed
	t.observed = true
	started := s == groupWorking && t.prevResting
	ended := t.worked && s == groupResting
	t.prevResting = s == groupResting
	switch s {
	case groupWorking:
		t.worked = true
	case groupResting:
		t.worked = false
	}
	switch {
	case !wasObserved && s != groupResting:
		return TurnMissedStart
	case !wasObserved:
		return TurnMissedEnd
	case started:
		return TurnStarted
	case ended:
		return TurnEnded
	}
	return TurnNone
}

// MarkGap records a time with no observations. The next state then cannot
// start a turn.
func (t *TurnTracker) MarkGap() { t.prevResting, t.observed = false, false }
