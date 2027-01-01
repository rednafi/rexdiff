package test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/rednafi/rexdiff/internal/testgit"
)

const review = "a.go:4 (removed)\n-\treturn 1\nhi"

func comment(tm *term, text string) {
	tm.t.Helper()
	tm.keys("]", "c")
	tm.typed(text)
	tm.keys("enter")
	tm.waitFor("💬 " + text)
}

func TestCopy(t *testing.T) {
	t.Parallel()
	bin := clipboard(t)
	clip := filepath.Join(bin, "clip")
	tm := start(t, newRepo(t), opts{path: bin, env: clipEnv})
	for _, keys := range [][]string{{"y"}, {"Y"}, {"q", "y"}, {"l", "y"}} {
		comment(tm, "hi")
		tm.waitGone("copied 1 comment")
		if err := os.WriteFile(clip, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		tm.keys(keys...)
		tm.waitFor("copied 1 comment")
		tm.waitGone("💬")
		waitFile(t, clip, "the review", func(s string) bool { return s == review })
	}
}

func TestQuit(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{})
	comment(tm, "hi")
	// Q alone asks too, and a repeated q does not quit.
	tm.keys("Q", "q", "ctrl+c")
	tm.waitFor("1 unsent comment will be lost",
		"esc cancel · Q quit · s send 1 · y copy")
	tm.keys("esc")
	tm.waitGone("unsent comment")
	tm.waitFor("💬 hi")
	tm.keys("q", "Q")
	if err := tm.exited(); err != nil {
		t.Errorf("q, Q exits with %v, want no error", err)
	}

	tm = start(t, newRepo(t), opts{})
	tm.waitFor("Changes (2)")
	tm.keys("Q") // nothing to lose, so nothing to ask
	if err := tm.exited(); err != nil {
		t.Errorf("Q exits with %v, want no error", err)
	}

	tm = start(t, newRepo(t), opts{})
	tm.keys("ctrl+c")
	if err := tm.exited(); err != nil {
		t.Errorf("ctrl+c exits with %v, want no error", err)
	}
}

// TestQuitAfterSend checks that the question of q closes when the agent got
// the comments.
func TestQuitAfterSend(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	rex := newRex(t, repo)
	tm := start(t, repo, opts{rex: rex})
	tm.waitFor("send → 1 agent")
	comment(tm, "hi")
	release := hold(t, rex.dir)
	tm.keys("s", "q")
	tm.waitFor("1 unsent comment will be lost")
	release()
	tm.waitGone("will be lost")
	tm.waitFor("sent 1 comment to agent")
}

// TestCommentMoved checks that a comment follows its code when lines are
// added above it.
func TestCommentMoved(t *testing.T) {
	t.Parallel()
	bin := clipboard(t)
	clip := filepath.Join(bin, "clip")
	repo := newRepo(t)
	tm := start(t, repo, opts{path: bin, env: clipEnv})
	tm.keys("]", "j", "c", "h", "i", "enter") // comment on x := 2, line 4
	tm.waitFor("💬 hi")
	testgit.WriteFile(t, repo, "a.go",
		"package a\n\n// A adds.\n// It is new.\nfunc A() int {\n\tx := 2\n\treturn x\n}\n")
	tm.waitFor("It is new.", "💬 hi")
	tm.keys("l")
	tm.waitFor("a.go:6  hi")
	tm.waitGone("stale")
	tm.keys("esc")
	tm.waitGone("Comments (")
	tm.keys("y")
	tm.waitFor("copied 1 comment")
	want := "a.go:6\n+\tx := 2\nhi"
	waitFile(t, clip, "the review", func(s string) bool { return s == want })
}

func TestCommentStaleGone(t *testing.T) {
	t.Parallel()
	bin := clipboard(t)
	clip := filepath.Join(bin, "clip")
	repo := newRepo(t)
	tm := start(t, repo, opts{path: bin, env: clipEnv})
	tm.keys("]", "j", "j", "c", "h", "i", "enter") // comment on return x, line 5
	tm.waitFor("💬 hi")
	testgit.WriteFile(t, repo, "a.go", "package a\n\nvar A = 2\n")
	tm.waitFor("var A = 2", "💬 stale hi")
	tm.keys(":")
	tm.typed("1")
	tm.keys("enter")
	tm.waitCursor("package a")
	tm.keys("l")
	tm.waitUntil(func(s string) bool { return sameLine(s, "a.go:3  hi", "stale") },
		"mark the comment stale in the list")
	tm.keys("enter")
	tm.waitGone("Comments (")
	tm.waitCursor("var A = 2")
	tm.keys("y")
	tm.waitFor("copied 1 comment")
	want := "a.go:3 (stale)\n+\treturn x\nhi"
	waitFile(t, clip, "the review", func(s string) bool { return s == want })
}

// TestCommentStaleWhileOpen checks that a comment keeps the code from when
// the box opened, if the file changes while the box is open.
func TestCommentStaleWhileOpen(t *testing.T) {
	t.Parallel()
	bin := clipboard(t)
	clip := filepath.Join(bin, "clip")
	repo := newRepo(t)
	log := filepath.Join(t.TempDir(), "log")
	tm := start(t, repo, opts{path: bin, env: clipEnv, args: []string{"-log", log}})
	tm.keys("]", "j", "c")
	tm.waitFor("enter save")
	testgit.WriteFile(t, repo, "a.go",
		"package a\n\nfunc A() int {\n\ty := 3\n\treturn y\n}\n")
	// Type once rexdiff has seen the change, while the box is open.
	waitFile(t, log, "a watch message with files=true after the key c", func(s string) bool {
		_, after, _ := strings.Cut(s, "key=c ")
		return sameLine(after, "msg=watch", "files=true")
	})
	tm.typed("hi")
	tm.keys("enter")
	tm.waitFor("y := 3", "💬 stale hi")
	tm.keys("y")
	tm.waitFor("copied 1 comment")
	want := "a.go:4 (stale)\n+\tx := 2\nhi"
	waitFile(t, clip, "the review", func(s string) bool { return s == want })
}

func TestCopyHangs(t *testing.T) {
	t.Parallel()
	hang := "exec sleep 60\n"
	bin := tools(t, map[string]string{"pbcopy": hang, "wl-copy": hang})
	tm := start(t, newRepo(t), opts{path: bin, env: clipEnv})
	comment(tm, "hi")
	tm.keys("y")
	tm.waitFor("copy failed")
	tm.waitFor("💬 hi")
	tm.keys("f")
	tm.waitFor("⋯ 32 unmodified lines")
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

// TestCommentRename checks that a comment goes with its file to each new name, and back.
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
	testgit.Git(t, repo, "mv", "moved.txt", "again.txt")
	tm.waitFor("▶ again.txt:41  keep me")
	testgit.Git(t, repo, "mv", "again.txt", "long.txt")
	tm.waitFor("▶ long.txt:41  keep me")
}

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
