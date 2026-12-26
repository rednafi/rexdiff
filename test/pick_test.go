package test

import (
	"path/filepath"
	"testing"

	"github.com/rednafi/rexdiff/internal/testgit"
)

// TestCommitRange picks two commits as one range, and then opens the picker
// again on that range.
func TestCommitRange(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	write(t, filepath.Join(repo, "c.go"), "package a\n")
	testgit.Git(t, repo, "add", "c.go")
	testgit.Git(t, repo, "commit", "-qm", "add c")
	tm := start(t, repo, opts{})
	tm.keys("G")
	tm.waitFor("commits · 2 over main", "add b", "add c", "enter open", "esc cancel")
	tm.keys("v", "j")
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

// A list that git cannot make closes, and the screen says why.
func TestPickFails(t *testing.T) {
	t.Parallel()
	bin := tools(t, map[string]string{"git": `case "$*" in
log* | for-each-ref*) echo "disk is on fire" >&2; exit 128 ;;
esac
PATH=${PATH#*:} exec git "$@"
`})
	tm := start(t, newRepo(t), opts{path: bin})
	tm.waitFor("Changes (2)")
	tm.keys("G")
	tm.waitFor("commit list failed: ", "disk is on fire")
	tm.keys("B")
	tm.waitFor("branch list failed: ", "disk is on fire")
	tm.keys("j")
	tm.waitCursor("package a")
}

func TestBaseFlagWins(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{args: []string{"-base", "main", "-scope", "branch"}})
	tm.waitFor("vs main", "Changes (3)")
	tm.keys("B")
	tm.waitFor("the -base flag sets the base")
}
