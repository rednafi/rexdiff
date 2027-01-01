package test

import (
	"os"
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

// TestUnsentCommentsComeBack closes the pane with a comment, a half of one, and
// texts that the user canceled or deleted. None of them is lost, and ↑ gives the
// last one first.
func TestUnsentCommentsComeBack(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	tm := start(t, repo, opts{})
	comment(tm, "first note")
	tm.keys("j")
	for _, text := range []string{"canceled", "again"} {
		tm.keys("c")
		tm.waitFor("enter save")
		if s := tm.screen(); strings.Contains(s, "│ canceled") {
			t.Errorf("a new box shows the canceled text:\n%s", s)
		}
		tm.typed(text)
		tm.waitFor("│ " + text)
		tm.keys("esc")
		tm.waitFor("not saved: ↑ in an empty comment box brings the text back")
		tm.waitGone("│ " + text)
	}
	note(tm, "deleted")
	tm.keys("d")
	tm.waitGone("💬 deleted")
	tm.keys("c")
	tm.typed("half a tho")
	tm.waitFor("half a tho")
	tm.hangUp()

	tm = start(t, repo, opts{})
	tm.waitFor("restored 1 unsent comment. ↑ in an empty comment box brings back the text you typed")
	tm.waitFor("💬 first note")
	tm.keys("]", "j")
	for _, text := range []string{"half a tho", "deleted", "again", "canceled"} {
		tm.keys("c", "up")
		tm.waitCursorAfter("│ " + text)
		tm.keys("enter")
		tm.waitFor("💬 " + text)
	}

	// q asks, and Q drops the comments for good.
	tm.keys("q")
	tm.waitFor("5 unsent comments will be lost")
	tm.keys("Q")
	_ = tm.wait()
	if left := unsentFiles(t, repo); len(left) > 0 {
		t.Errorf("after Q, .git/rexdiff has %q, want nothing", left)
	}
	tm = start(t, repo, opts{})
	if s := tm.waitFor("Changes (2)"); strings.Contains(s, "first note") {
		t.Errorf("a comment that Q dropped comes back:\n%s", s)
	}
}

// Two panes on one repository can close at the same time. The second one
// does not take the comments of the first one while that runs.
func TestUnsentCommentsOfTwoPanes(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	a := start(t, repo, opts{})
	comment(a, "from a")
	b := start(t, repo, opts{})
	comment(b, "from b")
	if s := b.screen(); strings.Contains(s, "from a") {
		t.Errorf("the second pane has the comment of the first one:\n%s", s)
	}
	for _, tm := range []*term{a, b} {
		tm.keys("c")
		tm.typed("half")
		tm.waitFor("│ half")
	}
	a.typed(" of a")
	a.waitFor("│ half of a")
	b.typed(" of b")
	b.waitFor("│ half of b")
	a.hangUp()
	b.hangUp()
	tm := start(t, repo, opts{})
	tm.waitFor("restored 2 unsent comments")
	tm.waitFor("💬 from a", "💬 from b")
	tm.keys("]", "c", "up", "enter")
	tm.waitFor("comment added")
	tm.keys("c", "up")
	tm.waitFor("half of a", "half of b")
}

func unsentFiles(t *testing.T, repo string) []string {
	t.Helper()
	left, err := filepath.Glob(filepath.Join(repo, ".git", "rexdiff", "*"))
	if err != nil {
		t.Fatal(err)
	}
	return left
}

func (tm *term) kill() {
	tm.t.Helper()
	if err := tm.proc.Kill(); err != nil {
		tm.t.Fatal(err)
	}
	_ = tm.wait()
}

// TestUnsentAfterKill kills rexdiff, so it cannot save at its end.
func TestUnsentAfterKill(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	tm := start(t, repo, opts{})
	comment(tm, "first note")
	tm.kill()
	tm = start(t, repo, opts{})
	tm.waitFor("restored 1 unsent comment") // it can end before the changes show
	tm.waitFor("💬 first note")
	tm.keys("]", "c")
	tm.typed("half a tho")
	typed := func() bool {
		b, err := os.ReadFile(unsentFiles(t, repo)[0])
		return err == nil && strings.Contains(string(b), "half a tho")
	}
	poll(t, typed, func() string { return "the text in the box is not saved" })
	tm.kill()
	tm = start(t, repo, opts{})
	tm.waitFor("restored 1 unsent comment. ↑ in an empty comment box brings back the text you typed")
	tm.waitFor("💬 first note")
	tm.keys("]", "d")
	tm.waitGone("💬 first note")
	tm.keys("q")
	_ = tm.wait()
	if left := unsentFiles(t, repo); len(left) > 0 {
		t.Errorf("after q, .git/rexdiff has %q, want nothing", left)
	}
}

// TestUnsentSaveFails checks that the screen tells about a failed save until
// a save works.
func TestUnsentSaveFails(t *testing.T) {
	t.Parallel()
	if os.Getuid() == 0 {
		t.Skip("root can write everywhere")
	}
	repo := newRepo(t)
	dir := filepath.Join(repo, ".git", "rexdiff")
	if err := os.Mkdir(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	tm := start(t, repo, opts{})
	comment(tm, "hi")
	tm.waitFor("save of the comments failed: permission denied")
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	tm.waitGone("save of the comments failed")
	tm.kill()
	tm = start(t, repo, opts{})
	tm.waitFor("💬 hi")

	// The end of rexdiff does not make a deleted repository again.
	// A rename does it in one step, while git can write to it.
	if err := os.Rename(repo, repo+"-deleted"); err != nil {
		t.Fatal(err)
	}
	tm.waitFor("save of the comments failed: no such file or directory")
	tm.hangUp()
	if _, err := os.Stat(repo); err == nil {
		t.Error("the deleted repository is there again")
	}
}

// TestUnsentBroken checks that a file that cannot be read stops neither
// rexdiff nor the other files, and stays.
func TestUnsentBroken(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	tm := start(t, repo, opts{})
	comment(tm, "good")
	tm.hangUp()
	dir := filepath.Join(repo, ".git", "rexdiff")
	broken := filepath.Join(dir, "unsent-1.json")
	write(t, broken, `{"comments": {"items": [`)
	write(t, filepath.Join(dir, "unsent-2.json"), `{"comments": null}`)
	tm = start(t, repo, opts{})
	tm.waitFor("💬 good", "restore of the comments in", "unsent-1.json failed")
	if _, err := os.Stat(broken); err != nil {
		t.Error(err)
	}
}
