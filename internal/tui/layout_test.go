package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/vcs"
)

// TestSideListIsReadableOrGone makes the pane narrower. A file list beside the code either
// shows names that differ, or leaves its columns to the code.
func TestSideListIsReadableOrGone(t *testing.T) {
	t.Parallel()
	const text = "a line of code that goes on and on, up to the end of the widest pane that this test has, and then a bit more\n"
	files := []changedFile{changed("main.go", "", text), changed("model.go", "", text)}
	for w := 24; w <= 120; w++ {
		u := newUI(t, w, 20, files...)
		var names []string
		for _, row := range u.rows()[2:5] {
			if code, name, ok := strings.Cut(row, "│"); ok {
				names = append(names, name)
				if got := ansi.StringWidth(code); got < minMainWidth {
					t.Errorf("in %d columns, the list leaves %d to the code", w, got)
				}
			}
		}
		switch {
		case len(names) > 0 && names[0] == names[1]:
			t.Errorf("in %d columns, the rows of the list look the same: %q", w, names[0])
		case len(names) == 0 && w >= minNavigatorWidth+sepWidth+minMainWidth:
			t.Errorf("in %d columns, there is room for a list, but none shows:\n%s", w, u.screen())
		}
	}
}

// TestListPlaceHasRoom moves the file list with p. It skips the places without room.
func TestListPlaceHasRoom(t *testing.T) {
	t.Parallel()
	for _, size := range [][2]int{{30, 20}, {120, 6}} { // too narrow for the sides, too short for the rest
		u := newUI(t, size[0], size[1], twoFiles()...)
		for range 4 {
			if u.keys("p"); !u.shows("Changes (2)") {
				t.Errorf("in %v, p puts the file list where it does not show:\n%s", size, u.screen())
			}
		}
	}
}

// TestSizeKeyAtLimitKeepsSize presses < in a small terminal, where the list cannot grow,
// and makes the terminal large again.
func TestSizeKeyAtLimitKeepsSize(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		place string // the keys that put the list there
		small [2]int
	}{{"", [2]int{50, 30}}, {"p", [2]int{160, 8}}} {
		u := newUI(t, 160, 40, twoFiles()...)
		u.keys(tt.place + " < < <")
		before := u.screen()
		u.resize(tt.small[0], tt.small[1])
		if u.keys("<"); !strings.Contains(u.bottom(), "cannot get larger") {
			t.Fatalf("in %v, the list is not at its limit: %q", tt.small, u.bottom())
		}
		u.m.setFlash("")
		if u.resize(160, 40); u.screen() != before {
			t.Errorf("< in %v changes the list of the large terminal to\n%s\nwant\n%s", tt.small, u.screen(), before)
		}
	}
}

// TestLongTitleStaysInItsPane has counts that are wider than the code.
func TestLongTitleStaysInItsPane(t *testing.T) {
	t.Parallel()
	f := changed("a.txt", "", "x\n")
	f.added, f.deleted = 1_234_567_890_123, 9_876_543_210_987
	u := newUI(t, 44, 20, f)
	title, _, _ := strings.Cut(u.rows()[1], "│")
	code, _, _ := strings.Cut(u.rows()[3], "│")
	if ansi.StringWidth(title) != ansi.StringWidth(code) {
		t.Errorf("the divider is not straight:\n%s", u.screen())
	}
}

// TestLongNoticeLeavesFind has an error with many rows in a short pane.
func TestLongNoticeLeavesFind(t *testing.T) {
	t.Parallel()
	u := newUI(t, 38, 6, twoFiles()...)
	u.m.notice = strings.Repeat("restore of the comments failed in a directory with a long name ", 5)
	u.keys("ctrl+f n e w")
	cursor := u.m.View().Cursor
	if !strings.Contains(u.bottom(), "find new") || cursor == nil || cursor.Y != 5 || !u.shows("restore of") {
		t.Errorf("want the start of the error, and find with its caret at %+v:\n%s", cursor, u.screen())
	}
}

// TestHiddenListHasWayBack hides the file list. The title line must keep the way back.
func TestHiddenListHasWayBack(t *testing.T) {
	t.Parallel()
	for name, files := range map[string][]changedFile{
		"a long path": {changed("internal/very/deeply/nested/directory/structure/with_a_long_filename.go", "", "x\n")},
		"no changes":  nil,
	} {
		u := newUI(t, 72, 24, files...)
		u.keys("z")
		if u.click(u.at("files ▸")); !u.shows("Changes (") {
			t.Errorf("with %s, a click on files ▸ does not show the list:\n%s", name, u.screen())
		}
	}
}

// TestNoChangesInShortPane has room for one line, which must be the note.
func TestNoChangesInShortPane(t *testing.T) {
	t.Parallel()
	u := newUI(t, 100, 3)
	u.m.Update(changesMsg{gen: u.m.reloads.gen, note: "no changes"})
	if !u.shows("no changes") {
		t.Errorf("a pane of 3 lines does not show the note:\n%s", u.screen())
	}
}

// TestListWithoutRowsHasNoFocus takes the last file out of a list with the focus, and
// gives a list without room the focus.
func TestListWithoutRowsHasNoFocus(t *testing.T) {
	t.Parallel()
	u := newUI(t, 120, 24, twoFiles()...)
	u.keys("tab")
	if u.reload(); strings.Contains(u.bottom(), "go to the code") {
		t.Errorf("an empty list has the focus, and the bottom line is %q", u.bottom())
	}
	u = newUI(t, 25, 24, twoFiles()...)
	u.keys("z tab")
	if u.resize(120, 24); strings.Contains(u.bottom(), "go to the code") {
		t.Errorf("a wider terminal moves the focus to the file list, and the bottom line is %q", u.bottom())
	}
}

// TestCommentKeyInList presses c while the file list has the focus. No line takes the
// comment, so the screen says what to do.
func TestCommentKeyInList(t *testing.T) {
	t.Parallel()
	u := newUI(t, 120, 24, twoFiles()...)
	if u.keys("tab c"); !u.shows("press tab to go to the code") || u.shows("enter save") {
		t.Errorf("c in the file list shows:\n%s", u.screen())
	}
}

// TestNoteForSkippedFile has a small file that does not show, because the files before it
// took all the room. The note must not call this file too large.
func TestNoteForSkippedFile(t *testing.T) {
	t.Parallel()
	u := newUI(t, 120, 24, changedFile{Path: "a.txt", Status: vcs.StatusModified, Err: vcs.ErrDiffTooBig})
	if !u.shows("too many changes to show this file too") || !u.shows("not shown") || u.shows("too large") {
		t.Errorf("the screen does not say why the file does not show:\n%s", u.screen())
	}
}
