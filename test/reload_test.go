package test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rednafi/rexdiff/internal/testgit"
)

// realGit is the last line of a fake git. The PATH has the fake first.
const realGit = `PATH=${PATH#*:} exec git "$@"` + "\n"

// The first commit can come after rexdiff opens, so the branch scope looks for
// the default branch again.
func TestBaseAfterFirstCommit(t *testing.T) {
	t.Parallel()
	repo := filepath.Join(t.TempDir(), "repo")
	testgit.InitRepo(t, repo)
	testgit.WriteFile(t, repo, "a.txt", "a\n")
	tm := start(t, repo, opts{})
	tm.waitFor("Changes (1)", "A a.txt")
	testgit.Git(t, repo, "add", ".")
	testgit.Git(t, repo, "commit", "-qm", "root")
	testgit.Git(t, repo, "checkout", "-qb", "feat")
	testgit.WriteFile(t, repo, "b.txt", "b\n")
	testgit.Git(t, repo, "add", ".")
	testgit.Git(t, repo, "commit", "-qm", "add b")
	tm.keys("b")
	tm.waitFor("vs main", "Changes (1)", "A b.txt")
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

// A key after a scope key acts on the new diff, even if git is slow. After
// some seconds, the screen says that git is slow.
func TestSlowScope(t *testing.T) {
	t.Parallel()
	bin := tools(t, map[string]string{"git": `case "$*" in merge-base*) ` + waitHeld + ` ;; esac
` + realGit})
	log := filepath.Join(t.TempDir(), "log")
	tm := start(t, newRepo(t), opts{path: bin, args: []string{"-log", log}})
	tm.waitFor("Changes (2)")
	release := hold(t, bin)
	tm.keys("b", "f", "]")
	tm.waitFor("git is slow, the changes can be old")
	release()
	tm.waitFor("Changes (3)", "b.go  +3 -0")
	tm.waitGone("git is slow")
	tm.waitCursor("package a")
}

// After an amend, the picked commit is not on the branch, so g opens the list.
func TestPickedCommitReplaced(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	tm := start(t, repo, opts{})
	tm.keys("g")
	tm.waitFor("commits · 1 over main", "add b")
	tm.keys("enter")
	tm.waitFor("Changes (1)", "A b.go")
	tm.keys("u")
	tm.waitFor("Changes (2)")
	tm.keys("g")
	tm.waitFor("Changes (1)", "A b.go")
	tm.keys("u")
	tm.waitFor("Changes (2)")
	testgit.Git(t, repo, "commit", "-q", "--amend", "-m", "add b again")
	tm.keys("g")
	tm.waitFor("commits · 1 over main", "add b again")
}

func TestLostVersion(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	id := strings.TrimSpace(testgit.Git(t, repo, "rev-parse", "HEAD:a.go"))
	if err := os.Remove(filepath.Join(repo, ".git", "objects", id[:2], id[2:])); err != nil {
		t.Fatal(err)
	}
	tm := start(t, repo, opts{})
	tm.waitFor("a.go  lost", "git lost a version of the file")
}
