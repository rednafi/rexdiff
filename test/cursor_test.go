package test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// TestInputCursor checks that the terminal's own cursor is right after the
// text typed in each input, as an input method shows the text being
// composed where the terminal's cursor is.
func TestInputCursor(t *testing.T) {
	for _, tc := range []struct {
		name string
		open []string
		text string
	}{
		{"comment", []string{"]", "c"}, "imecheck"},
		{"comment wide", []string{"]", "c"}, "日本語の入力"},
		{"find", []string{"ctrl+f"}, "imecheck"},
		{"search", []string{"/"}, "imecheck"},
		{"go to line", []string{":"}, "12"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm := start(t, newRepo(t), opts{})
			tm.keys(tc.open...)
			tm.typed(tc.text)
			tm.waitCursorAfter(tc.text)
			// An overlay is drawn over the screen, not in its place.
			tm.waitFor("1 Changes")
			if tc.name == "comment" {
				tm.keys("enter")
				tm.waitFor("💬 " + tc.text)
				tm.waitUntil(func(string) bool { return tm.cursorHidden() }, "hide the cursor")
			}
		})
	}
}

func (tm *term) cursorHidden() bool {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	return tm.emu.CursorHidden()
}

// waitCursorAfter waits until the terminal's cursor is shown right after
// text, counted in cells, so that a wide character counts as two.
func (tm *term) waitCursorAfter(text string) {
	tm.t.Helper()
	tm.waitUntil(func(s string) bool {
		tm.mu.Lock()
		hidden, pos := tm.emu.CursorHidden(), tm.emu.CursorPosition()
		tm.mu.Unlock()
		if hidden {
			return false
		}
		for y, l := range strings.Split(s, "\n") {
			if before, _, ok := strings.Cut(l, text); ok {
				return y == pos.Y && ansi.StringWidth(before+text) == pos.X
			}
		}
		return false
	}, fmt.Sprintf("put the terminal's cursor after %q", text))
}
