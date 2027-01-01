package test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	vt "charm.land/cvt"

	"github.com/rednafi/rexdiff/internal/testgit"
)

// TestCommitRange picks two commits as one range, with the keys and with the mouse,
// and opens the picker again on that range.
func TestCommitRange(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	write(t, filepath.Join(repo, "c.go"), "package a\n")
	testgit.Git(t, repo, "add", "c.go")
	testgit.Git(t, repo, "commit", "-qm", "add c")
	tm := start(t, repo, opts{})
	tm.keys("G")
	tm.waitFor("commits · 2 over main", "add b", "add c", "enter open", "esc cancel")
	x, y := tm.at("add b")
	tm.mouse(vt.MouseClick{X: x, Y: y, Button: vt.MouseLeft, Mod: vt.ModShift})
	tm.waitFor("range start", "enter open 2")
	tm.keys("esc")
	tm.waitGone("range start")
	tm.keys("home", "v", "j")
	tm.waitFor("range start", "enter open 2", "esc clear")
	tm.keys("enter")
	tm.waitFor("Changes (2)", "A b.go", "A c.go")
	tm.keys("G")
	s := tm.waitFor("range start", "enter open 2")
	if !sameLine(s, "add b", "range start") || !sameLine(s, "▶", "add c") {
		t.Errorf("the picker does not open on the range. It shows:\n%s", s)
	}
	tm.keys("esc")
	tm.waitGone("range start")
	tm.keys("enter")
	tm.waitFor("Changes (1)", "A c.go")
}

// TestBasePick checks which base Enter picks: the row on the screen, and
// only a base that git can compare.
func TestBasePick(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	testgit.Git(t, repo, "update-ref", "refs/remotes/origin/main", "main~0")
	testgit.Git(t, repo, "checkout", "-q", "--orphan", "pages")
	testgit.Git(t, repo, "commit", "-qm", "another root")
	testgit.Git(t, repo, "checkout", "-q", "feat")
	for i := range 20 {
		testgit.Git(t, repo, "branch", fmt.Sprintf("topic-%02d", i))
	}
	testgit.Git(t, repo, "tag", "topic")
	testgit.Git(t, repo, "remote", "add", "origin", "https://github.com/o/r.git")
	bin := tools(t, map[string]string{"gh": `echo '{"number": 7, "title": "A draft", "state": "OPEN", "isDraft": true, "baseRefName": "topic-07"}'` + "\n"})
	tm := start(t, repo, opts{path: bin, args: []string{"-scope", "branch"}})
	tm.waitFor("vs main")
	tm.keys("3")
	tm.waitFor("● draft")
	tm.keys("1", "B")
	tm.waitFor("topic-07  pr base")
	tm.typed("pages")
	tm.waitCursor("pages")
	tm.keys("enter")
	tm.waitFor("no merge base with pages: no commit in common", "vs main")
	tm.keys("B")
	tm.typed("main")
	tm.waitCursor("origin/main")
	tm.keys("enter")
	tm.waitFor("vs origin/main")
	tm.keys("B")
	tm.typed("HEAD~1")
	tm.keys("enter")
	tm.waitFor("vs HEAD~1")
	tm.keys("B")
	tm.waitCursor("HEAD~1  current")
	tm.typed("topic")
	tm.waitCursor("topic-")
	// A wheel that moves nothing picks no row, so the typed name counts.
	tm.wheelWith("topic-", 1, vt.MouseWheel{Button: vt.MouseWheelUp})
	tm.keys("enter")
	tm.waitFor("vs topic ▾")
}

// If git fails at the start, the branch scope reads the base again.
func TestBaseAfterGitError(t *testing.T) {
	t.Parallel()
	bin := tools(t, map[string]string{"git": `case "$*" in
*origin/HEAD* | *"--quiet main") [ -e "${0%/*}/fail" ] && kill -9 $$ ;;
esac
` + realGit})
	write(t, filepath.Join(bin, "fail"), "")
	tm := start(t, newRepo(t), opts{path: bin})
	tm.waitFor("Changes (2)")
	if err := os.Remove(filepath.Join(bin, "fail")); err != nil {
		t.Fatal(err)
	}
	tm.keys("b")
	tm.waitFor("vs main", "Changes (3)")
}
