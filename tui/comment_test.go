package tui

import (
	"strings"
	"testing"
)

// playScene plays a script, and returns the screen after it.
func playScene(t *testing.T, s *sim, script string) string {
	t.Helper()
	if err := s.play(steps(script)); err != nil {
		t.Fatal(err)
	}
	return s.screen()
}

// TestCommentsOnOneLine checks which comment of a line shows first. A tall one
// can hide the others, and d and e must take the one that the user sees.
func TestCommentsOnOneLine(t *testing.T) {
	t.Parallel()
	simScene(t, func(t *testing.T, s *sim) {
		t.Helper()
		shows := func(what, got, want, not string) {
			t.Helper()
			if !strings.Contains(got, want) || strings.Contains(got, not) {
				t.Fatalf("%s: want %q and not %q. The screen shows:\n%s", what, want, not, got)
			}
		}
		got := playScene(t, s, `
			settle
			key ] c
			paste "`+strings.Repeat(`tall\n`, 40)+`"
			key enter c
			text "low"
			key enter`)
		shows("after the second comment", got, "💬 low", "nothing")
		got = playScene(t, s, "key l home enter")
		shows("after a jump to the first comment", got, "💬 tall", "💬 low")
		got = playScene(t, s, "key l end enter")
		shows("after a jump to the second comment", got, "💬 low", "nothing")
		got = playScene(t, s, "key e")
		shows("e on the line", got, "│ low", "│ tall")
		got = playScene(t, s, "key esc d")
		shows("d on the line", got, "💬 tall", "💬 low")
	})
}
