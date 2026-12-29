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
	t.Parallel()
	comment := []string{"]", "c"}
	for _, tc := range []struct {
		name string
		args []string
		open []string
		// ready is on the screen once the input is open, if it opens later.
		ready string
		text  string
		send  bool // send the comment, then check that the cursor hides
	}{
		{name: "comment", open: comment, text: "imecheck", send: true},
		{name: "comment wide", open: comment, text: "日本語の入力"},
		// The file list moves the code pane, and the comment box with it.
		{name: "comment list left", args: []string{"-config", `{"file_list": "left"}`}, open: comment, text: "imecheck"},
		{name: "comment list top", args: []string{"-config", `{"file_list": "top"}`}, open: comment, text: "imecheck"},
		{name: "find", open: []string{"ctrl+f"}, text: "imecheck"},
		{name: "find wide", open: []string{"ctrl+f"}, text: "日本語"},
		{name: "search", open: []string{"/"}, text: "imecheck"},
		{name: "search wide", open: []string{"/"}, text: "日本語"},
		{name: "go to line", open: []string{":"}, text: "12"},
		{name: "base branch", open: []string{"B"}, ready: "base branch for", text: "imecheck"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tm := start(t, newRepo(t), opts{args: tc.args})
			tm.keys(tc.open...)
			if tc.ready != "" {
				tm.waitFor(tc.ready)
			}
			tm.typed(tc.text)
			tm.waitCursorAfter(tc.text)
			// An overlay is drawn over the screen, not in its place.
			tm.waitFor("1 Changes")
			if tc.send {
				tm.keys("enter")
				tm.waitFor("💬 " + tc.text)
				tm.waitUntil(func(string) bool { return tm.cursorHidden() }, "hide the cursor")
			}
		})
	}
}

// TestEditCommentCursor edits a long comment before any key press, so that
// the comment box was never drawn before, as after a restart.
func TestEditCommentCursor(t *testing.T) {
	t.Parallel()
	path := headState(t, 0, false, false, "kept\nb\nc\nd\nlast")
	tm := start(t, newRepo(t), opts{width: 160, env: []string{"REXDIFF_RESUME=" + path}})
	tm.waitFor("💬 kept")
	tm.keys(":", "2", "0", "enter")
	tm.waitCursor("line 20")
	tm.keys("e")
	tm.waitCursorAfter("last")
}

func (tm *term) cursorHidden() bool {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	return tm.emu.CursorHidden()
}

// waitCursorAfter waits until the terminal's cursor is shown right after
// text on its own line, counted in cells, so that a wide character counts
// as two.
func (tm *term) waitCursorAfter(text string) {
	tm.t.Helper()
	tm.waitUntil(func(s string) bool {
		tm.mu.Lock()
		hidden, pos := tm.emu.CursorHidden(), tm.emu.CursorPosition()
		tm.mu.Unlock()
		lines := strings.Split(s, "\n")
		if hidden || pos.Y < 0 || pos.Y >= len(lines) {
			return false
		}
		return strings.HasSuffix(ansi.Truncate(lines[pos.Y], pos.X, ""), text)
	}, fmt.Sprintf("put the terminal's cursor after %q", text))
}
