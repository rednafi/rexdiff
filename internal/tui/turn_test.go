package tui

import (
	"strings"
	"testing"
)

// TestWriteDuringTurnCheck checks that a file shows if the agent writes it while
// rexdiff looks for the first change of the turn.
func TestWriteDuringTurnCheck(t *testing.T) {
	t.Parallel()
	simScene(t, func(t *testing.T, s *sim) {
		t.Helper()
		// The slow git makes the result of the check come after the write.
		got := playScene(t, s, `
			key t
			settle
			agent working
			git slow
			deliver 0
			deliver 0
			deliver 0
			git ok
			write one.txt "1\n"
			settle 40`)
		if !strings.Contains(got, "A one.txt") {
			t.Errorf("want one.txt. The screen shows:\n%s", got)
		}
	})
}
