package test

import (
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// hangUp sends the signal of a closed pane, such as after the toggle key.
func (tm *term) hangUp() {
	tm.t.Helper()
	if err := tm.proc.Signal(syscall.SIGHUP); err != nil {
		tm.t.Fatal(err)
	}
	_ = tm.wait()
}

func TestUnsentCommentsComeBack(t *testing.T) {
	repo := newRepo(t)
	tm := start(t, repo, opts{})
	comment(tm, "first note")
	tm.keys("j", "c")
	tm.typed("half a tho")
	tm.waitFor("half a tho")
	tm.hangUp()

	tm = start(t, repo, opts{})
	tm.waitFor("💬 first note", "restored 1 unsent comment. ↑ in an empty comment box brings back the text you typed")
	tm.keys("]", "j", "c")
	tm.waitFor("enter save")
	tm.keys("up")
	tm.waitFor("half a tho")
	tm.keys("esc")
	tm.waitFor("not saved")

	// q asks, and Q drops the comments for good.
	tm.keys("q")
	tm.waitFor("1 unsent comment will be lost")
	tm.keys("Q")
	_ = tm.wait()
	if left, _ := filepath.Glob(filepath.Join(repo, ".git", "rexdiff", "*")); len(left) > 0 {
		t.Errorf("after Q, .git/rexdiff has %q, want nothing", left)
	}
	tm = start(t, repo, opts{})
	if s := tm.waitFor("Changes (2)"); strings.Contains(s, "first note") {
		t.Errorf("a comment that Q dropped comes back:\n%s", s)
	}
}

// Two panes on one repository can close at the same time.
func TestUnsentCommentsOfTwoPanes(t *testing.T) {
	repo := newRepo(t)
	a, b := start(t, repo, opts{}), start(t, repo, opts{})
	comment(a, "from a")
	comment(b, "from b")
	a.hangUp()
	b.hangUp()
	tm := start(t, repo, opts{})
	tm.waitFor("💬 from a", "💬 from b", "restored 2 unsent comments")
}

func TestDeletedCommentTextComesBack(t *testing.T) {
	tm := start(t, newRepo(t), opts{})
	comment(tm, "oops")
	tm.keys("d")
	tm.waitGone("💬 oops")
	tm.keys("c", "up")
	tm.waitCursorAfter("oops")
}
