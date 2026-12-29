package test

import (
	"strconv"
	"strings"
	"testing"

	vt "charm.land/cvt"

	"github.com/rednafi/rexdiff/internal/testgit"
)

// note comments on the line of the cursor.
func note(tm *term, text string) {
	tm.t.Helper()
	tm.keys("c")
	tm.waitFor("enter save")
	tm.typed(text)
	tm.keys("enter")
	tm.waitGone("enter save")
}

// goTo puts the cursor on a line of the new side.
func goTo(tm *term, line int, text string) {
	tm.t.Helper()
	tm.keys(":")
	tm.typed(strconv.Itoa(line))
	tm.keys("enter")
	tm.waitCursor(text)
}

// TestCommentInEachView checks that a comment on a removed line and one on an
// added line show in each view that has their lines.
func TestCommentInEachView(t *testing.T) {
	t.Parallel()
	repo := markdownRepo(t, "# Title\n\nSome new text.\n")
	tm := start(t, repo, opts{width: 220})
	tm.keys("]")
	tm.waitCursor("Some text.")
	note(tm, "why removed")
	tm.keys("j")
	tm.waitCursor("Some new text.")
	note(tm, "why added")
	tm.waitFor("💬 why removed", "💬 why added")
	tm.keys("|")
	tm.waitUntil(func(s string) bool { return sameLine(s, "Some text.", "Some new text.") }, "show both sides")
	tm.waitFor("💬 why removed", "💬 why added")
	tm.keys("m")
	tm.waitGone("# Title")
	tm.waitFor("💬 why removed", "💬 why added")
	tm.keys("2")
	tm.waitFor("Files (6)", "●1")
	tm.click("README.md", 1)
	tm.waitFor("Some new text.", "💬 why added")
	tm.keys("1")
	tm.waitFor("💬 why removed", "💬 why added")
	tm.keys("tab", "d")
	tm.waitGone("💬 why added")
	tm.keys("e") // the other comment is under the cursor too
	tm.waitFor("│ why removed", "enter save")
}

// TestCommentSelection checks that a selection takes a comment in both
// directions, and also if it ends on a fold.
func TestCommentSelection(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{})
	goTo(tm, 4, "x := 2")
	tm.keys("v", "k", "c")
	tm.waitFor("enter save")
	tm.typed("up")
	tm.keys("enter")
	tm.waitFor("💬 up")
	tm.keys("l")
	tm.waitFor("▶ a.go:4  up")
	tm.keys("esc")
	tm.waitGone("Comments (")

	tm.keys("f")
	goTo(tm, 4, "line 4")
	tm.keys("v", "j", "c")
	tm.waitFor("enter save")
	tm.typed("to the fold")
	tm.keys("enter")
	tm.waitFor("💬 to the fold")
	tm.keys("home", "c")
	tm.waitFor("no line to comment on here")
}

// TestCommentWhole checks that a long comment wraps, and that the box shows
// at a line with a comment that is taller than the pane.
func TestCommentWhole(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{width: 80, height: 20})
	tm.keys("]", "c")
	tm.waitFor("enter save")
	tm.paste(numbered("row", 1, 100) + strings.Repeat("word ", 20) + "end")
	tm.waitFor("│ end")
	tm.keys("ctrl+j")
	tm.typed("after 100 lines")
	tm.waitFor("after 100 lines")
	tm.keys("enter")
	tm.waitFor("💬 row 1")
	tm.keys("c")
	tm.typed("second")
	tm.waitFor("│ second")
	tm.keys("esc")
	tm.waitGone("enter save")
	tm.keys("d", "j")
	note(tm, "start "+strings.Repeat("word ", 20)+"finish")
	tm.waitFor("💬 start word", "finish")
}

// TestCommentStep checks that n shows the text of a comment, and not only its
// line.
func TestCommentStep(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	testgit.WriteFile(t, repo, "long.txt", numbered("new", 1, 40))
	tm := start(t, repo, opts{height: 20})
	tm.keys("f")
	goTo(tm, 30, "new 30")
	note(tm, "far down")
	goTo(tm, 1, "new 1")
	tm.waitGone("far down")
	tm.keys("n")
	tm.waitCursor("new 30")
	tm.waitFor("💬 far down")
	// A paste shows the box again after a scroll.
	tm.keys("j", "c", "a")
	tm.waitFor("│ a")
	tm.wheelWith("new 30", 20, vt.MouseWheel{Button: vt.MouseWheelUp})
	tm.waitGone("│ a")
	tm.paste("nd b")
	tm.waitFor("│ and b")
}

// TestCommentAfterCommit checks that a comment is not stale and can change
// after the agent commits its line, and that the open list marks it when the
// line changes.
func TestCommentAfterCommit(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	tm := start(t, repo, opts{})
	goTo(tm, 4, "x := 2")
	note(tm, "fix")
	testgit.Git(t, repo, "commit", "-qam", "done")
	tm.keys("r")
	tm.waitFor("no changes")
	tm.keys("l", "e")
	tm.waitFor("Files (6)", "│ fix")
	tm.waitCursor("x := 2")
	tm.typed(" it")
	tm.keys("enter")
	tm.waitFor("▶ a.go:4  fix it", "💬 fix it")
	tm.waitGone("stale")
	testgit.WriteFile(t, repo, "a.go", "package a\n")
	tm.waitUntil(func(s string) bool { return sameLine(s, "▶ a.go:1  fix it", "stale") }, "mark the comment stale")
	tm.keys("e")
	tm.waitFor("│ fix it")
	tm.keys("bs", "bs", "bs", "bs", "bs", "bs", "enter")
	tm.waitFor("comment kept: press d to delete it", "a.go:1  fix it")
}

// TestCommentRangeCut checks that a comment shows on the lines of its range
// that are left.
func TestCommentRangeCut(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	tm := start(t, repo, opts{})
	goTo(tm, 4, "x := 2")
	tm.keys("v", "j", "j")
	note(tm, "range")
	tm.waitFor("💬 range")
	testgit.WriteFile(t, repo, "a.go", "package a\n\nfunc A() int {\n}\n")
	tm.waitGone("x := 2")
	tm.waitFor("💬 stale range")
}

func TestCommentRename(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	testgit.WriteFile(t, repo, "long.txt", numbered("line", 1, 40)+"last\n")
	tm := start(t, repo, opts{})
	tm.keys("f")
	goTo(tm, 41, "last")
	note(tm, "keep me")
	testgit.Git(t, repo, "mv", "long.txt", "moved.txt")
	tm.waitFor("long.txt → moved.txt")
	tm.keys("f")
	tm.waitFor("💬 keep me")
	tm.keys("l")
	tm.waitFor("▶ moved.txt:41  keep me")
	tm.waitGone("stale")
	testgit.Git(t, repo, "mv", "moved.txt", "long.txt")
	tm.waitFor("▶ long.txt:41  keep me")
}

// TestCommentOnCommit checks that a jump to a comment on a commit names the
// commit while another diff shows.
func TestCommentOnCommit(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	tm := start(t, repo, opts{})
	tm.keys("g")
	tm.waitFor("add b")
	tm.keys("enter")
	tm.waitFor("b.go  +3 -0")
	goTo(tm, 3, "var B = 2")
	note(tm, "why")
	tm.keys("u")
	tm.waitFor("Changes (2)")
	tm.keys("l", "enter")
	head := strings.TrimSpace(testgit.Git(t, repo, "rev-parse", "HEAD"))
	tm.waitFor("the comment is on " + head[:7] + ": press G to pick it")
}
