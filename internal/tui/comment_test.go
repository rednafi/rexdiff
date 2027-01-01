package tui

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/render"
	"github.com/rednafi/rexdiff/internal/review"
)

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
		if got := s.screen(); strings.Contains(got, "\u2060") {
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

// TestCaretStaysOnText makes the terminal smaller while the user types. The caret must
// stay at the end of the text.
func TestCaretStaysOnText(t *testing.T) {
	t.Parallel()
	const long = "Please refactor this function to avoid a new slice on every single turn, then finish"
	for _, tt := range []struct {
		name string
		open string
		text string
		w, h int
	}{
		{"a comment in a narrow pane", "] c", long, 35, 24},
		{"a comment in a short pane", "] c", "one\ntwo\nthree\nfinish", 80, 6},
		{"a comment below the file list", "p*3 ] c", "one\ntwo\nfinish", 80, 8},
		{"find", "ctrl+f", long, 36, 24},
		{"the help", "?", long, 36, 24},
		{"the search", "/", long, 36, 24},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			u := newUI(t, 120, 24, twoFiles()...)
			u.keys(tt.open)
			u.paste(tt.text)
			u.screen() // an input that was never drawn has no old width
			u.resize(tt.w, tt.h)
			cursor := u.m.View().Cursor
			if cursor == nil || !strings.HasSuffix(ansi.Cut(u.rows()[cursor.Y], 0, cursor.X), "finish") {
				t.Errorf("the caret at %+v is not after the text:\n%s", cursor, u.screen())
			}
		})
	}
}

// TestNewLineClicks clicks the hint for a new line more often than the box has lines.
func TestNewLineClicks(t *testing.T) {
	t.Parallel()
	u := newUI(t, 120, 30, twoFiles()...)
	u.keys("] c")
	for range 4 {
		u.click(u.at("new line"))
	}
	u.typed("below")
	if cursor := u.m.View().Cursor; cursor == nil || !strings.Contains(u.rows()[cursor.Y], "│ below") {
		t.Errorf("the caret is at %+v, want it after the text:\n%s", cursor, u.screen())
	}
}

// TestReleaseAfterKey holds the button on a line number, opens a box with a key, and lets
// go after some typing. The release must not open an empty comment box in its place.
func TestReleaseAfterKey(t *testing.T) {
	t.Parallel()
	for key, want := range map[string]string{"c": "│ hello", "?": "› hello"} {
		u := newUI(t, 120, 30, twoFiles()...)
		number := right(u.at("line 3"), -4)
		u.press(number)
		u.keys(key)
		u.typed("hel")
		u.release(number)
		if u.typed("lo"); !u.shows(want) {
			t.Errorf("after %s and the release, the typed text is not %q:\n%s", key, want, u.screen())
		}
	}
}

// TestControlVKeepsText presses ctrl+v, which no input can answer, because the text comes
// from the terminal as a paste. The command of the input would read the clipboard.
func TestControlVKeepsText(t *testing.T) {
	t.Parallel()
	for _, open := range []string{"] c", "ctrl+f", "/"} {
		u := newUI(t, 120, 30, twoFiles()...)
		u.keys(open)
		u.typed("keep me")
		u.keys("ctrl+g") // selects all the text of a comment
		if _, cmd := u.m.Update(tea.KeyPressMsg(parseKey("ctrl+v"))); cmd != nil || !u.shows("keep me") {
			t.Errorf("after %s, ctrl+v runs a command: %v, and the screen shows\n%s", open, cmd != nil, u.screen())
		}
	}
}

// TestCommentTextIsSafe shows a comment from a file that rexdiff did not write, and a
// paste with characters that turn the text around, break the line or do not show.
func TestCommentTextIsSafe(t *testing.T) {
	t.Parallel()
	u := newUI(t, 100, 26, twoFiles()...)
	u.m.comments.Add(review.Comment{
		Path: "a_rather_long_name_of_a_file.go", Side: review.SideNew, Start: 3, End: 3, Anchor: review.Anchor{InDiff: true},
		Text: "bad\x1b]52;c;aGk=\a \u202etext\tend",
	})
	u.keys("] c")
	u.paste("check \u202ethis\r\nsoft\u00adhyphen")
	frame := u.m.View().Content
	if !u.shows("💬 bad]52;c;aGk= text    end") || !u.shows("│ check this") || !u.shows("│ softhyphen") || strings.ContainsAny(frame, "\a\t\u202e") || strings.Contains(frame, "\x1b]52") {
		t.Errorf("the screen has characters that change the terminal: %q", frame)
	}
}

// TestFollowMovedLinesParity verifies that review.Comment.Follow and
// render.MovedLines stay in lockstep on indent-heuristic ties, randomized
// edits, and files crossing the 10,000-line fast-diff cutoff.
func TestFollowMovedLinesParity(t *testing.T) {
	t.Parallel()
	check := func(t *testing.T, oldText, newText string, lines []int) {
		t.Helper()
		moved := render.MovedLines(oldText, newText)
		if moved == nil {
			return
		}
		for _, ln := range lines {
			c := review.NewComment("f.go", review.SideNew, ln, ln, oldText)
			c.Follow(newText)
			if c.Start != moved[ln] || c.End != moved[ln] {
				t.Fatalf("line %d: Comment.Follow = %d-%d, render.MovedLines = %d",
					ln, c.Start, c.End, moved[ln])
			}
		}
	}

	t.Run("indent heuristic ties", func(t *testing.T) {
		t.Parallel()
		oldText := "func a() {\n\tx()\n}\n\nfunc b() {\n\ty()\n}\n"
		newText := "func a() {\n\tx()\n}\n\nfunc mid() {\n\tz()\n}\n\nfunc b() {\n\ty()\n}\n"
		// Line 3 ("}") and line 4 ("") occur twice, so Follow relies purely on movedLines.
		check(t, oldText, newText, []int{3, 4, 7})
	})

	t.Run("randomized edits", func(t *testing.T) {
		t.Parallel()
		rng := rand.New(rand.NewPCG(42, 7)) //nolint:gosec // deterministic PRNG for parity test
		vocab := []string{"\tif ok {", "\t}", "}", "", "\treturn nil", "func f() {"}
		gen := func(n int) string {
			var b strings.Builder
			for range n {
				b.WriteString(vocab[rng.IntN(len(vocab))])
				b.WriteByte('\n')
			}
			return b.String()
		}
		for range 20 {
			oldText := gen(30)
			newText := gen(30)
			// Duplicate every line so onlyPlace never overrides movedLines.
			oldText += oldText
			newText += newText
			check(t, oldText, newText, []int{1, 10, 25, 40, 60})
		}
	})

	t.Run("across the 10,000-line fast-diff cutoff", func(t *testing.T) {
		t.Parallel()
		// Many edits between lines that repeat, so that the fast diff finds other pairs of
		// lines than the exact one.
		rng := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // deterministic PRNG for parity test
		var oldB, newB strings.Builder
		for range 5500 {
			line := fmt.Sprintf("line %d\n", rng.IntN(50))
			oldB.WriteString(line)
			if rng.IntN(4) > 0 {
				newB.WriteString(line)
			}
			if rng.IntN(4) == 0 {
				fmt.Fprintf(&newB, "line %d\n", rng.IntN(50))
			}
		}
		check(t, oldB.String(), newB.String(), []int{1, 100, 1000, 2501, 3000, 4000, 5000, 5500})
	})
}
