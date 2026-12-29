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

// TestListItems checks that the cursor and a comment take one item of a
// rendered list, and not the whole list.
func TestListItems(t *testing.T) {
	t.Parallel()
	simScene(t, func(t *testing.T, s *sim) {
		t.Helper()
		const text = `# Title\n\nSteps:\n1. one\n2. two\n   of two lines\n   - [ ] a task\n3. three\n\nThe end.\n`
		cursor := func(want string) {
			t.Helper()
			if got := s.code(s.m.curPane().cur); !strings.Contains(got, want) {
				t.Fatalf("the cursor is on %q, want %q. The screen shows:\n%s", got, want, s.screen())
			}
		}
		playScene(t, s, `
			write README.md "`+text+`"
			settle
			click "README.md"
			key tab : 5 enter m`)
		cursor("2. two")
		playScene(t, s, "key : 6 enter") // inside the item
		cursor("2. two")
		playScene(t, s, "key c\ntext \"why\"\nkey enter m")
		cursor("2. two")
		playScene(t, s, "key : 8 enter m k")
		cursor("[ ] a task")
		playScene(t, s, "key c\ntext \"when\"\nkey enter")
		if got := s.screen(); strings.Contains(got, itemMark) {
			t.Errorf("the screen has the mark of the items:\n%q", got)
		}
		got := playScene(t, s, "key l")
		if !strings.Contains(got, "README.md:5-6  why") || !strings.Contains(got, "README.md:7  when") {
			t.Errorf("want each comment on its item. The screen shows:\n%s", got)
		}
	})
}

// TestLettersInActionLists checks that a letter without an action does not
// look as if it filters the list.
func TestLettersInActionLists(t *testing.T) {
	t.Parallel()
	for _, open := range []string{"key ] c\ntext \"why\"\nkey enter l", "key G\nsettle"} {
		t.Run(open, func(t *testing.T) {
			t.Parallel()
			simScene(t, func(t *testing.T, s *sim) {
				t.Helper()
				if got := playScene(t, s, open+"\nkey x"); !strings.Contains(got, "no filter in this list") {
					t.Errorf("x does nothing and does not say why. The screen shows:\n%s", got)
				}
			})
		})
	}
}
