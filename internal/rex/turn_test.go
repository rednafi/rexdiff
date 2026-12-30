package rex_test

import (
	"testing"

	"github.com/rednafi/rexdiff/internal/rex"
)

var (
	resting = []rex.State{"idle"}
	working = []rex.State{"working"}
	held    = []rex.State{"blocked"}
)

type step struct {
	states []rex.State
	gap    bool
	want   rex.TurnEvent
}

func TestCombine(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		states       []rex.State
		starts, ends bool
	}{
		// No agents counts as a rest, so a new pane tracks the next turn.
		{"no agent", nil, false, true},
		{"idle and working", []rex.State{"idle", "working"}, true, false},
		{"blocked and working", []rex.State{"blocked", "working"}, true, false},
		{"idle and done", []rex.State{"idle", "done"}, false, true},
		{"blocked and idle", []rex.State{"blocked", "idle"}, false, false},
		// An unknown state is not a rest.
		{"unknown", []rex.State{"compacting"}, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var rest rex.TurnTracker
			rest.Observe(resting...)
			if got := rest.Observe(tt.states...); (got == rex.TurnStarted) != tt.starts {
				t.Errorf("after a rest: Observe(%q) = %v, want started=%v", tt.states, got, tt.starts)
			}
			var work rex.TurnTracker
			work.Observe(resting...)
			work.Observe(working...)
			if got := work.Observe(tt.states...); (got == rex.TurnEnded) != tt.ends {
				t.Errorf("after work: Observe(%q) = %v, want ended=%v", tt.states, got, tt.ends)
			}
		})
	}
}

func TestTurnTracker(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		steps []step
	}{
		{"empty repo starts on the first worker", []step{
			{states: nil, want: rex.TurnMissedEnd},
			{states: working, want: rex.TurnStarted},
		}},
		{"start after a rest", []step{
			{states: resting, want: rex.TurnMissedEnd},
			{states: working, want: rex.TurnStarted},
		}},
		{"held back to work continues", []step{
			{states: resting, want: rex.TurnMissedEnd},
			{states: working, want: rex.TurnStarted},
			{states: held, want: rex.TurnNone},
			{states: working, want: rex.TurnNone},
		}},
		{"end only after work", []step{
			{states: resting, want: rex.TurnMissedEnd},
			{states: working, want: rex.TurnStarted},
			{states: held, want: rex.TurnNone},
			{states: working, want: rex.TurnNone},
			{states: resting, want: rex.TurnEnded},
		}},
		{"end through held", []step{
			{states: resting, want: rex.TurnMissedEnd},
			{states: working, want: rex.TurnStarted},
			{states: held, want: rex.TurnNone},
			{states: resting, want: rex.TurnEnded},
			{states: resting, want: rex.TurnNone},
		}},
		{"lone first working reports missed start", []step{
			{states: working, want: rex.TurnMissedStart},
		}},
		{"gap", []step{
			{states: resting, want: rex.TurnMissedEnd},
			{gap: true},
			{states: working, want: rex.TurnMissedStart},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var tr rex.TurnTracker
			for i, st := range tt.steps {
				if st.gap {
					tr.MarkGap()
					continue
				}
				if got := tr.Observe(st.states...); got != st.want {
					t.Errorf("step %d (%q): Observe = %v, want %v", i, st.states, got, st.want)
				}
			}
		})
	}
}
