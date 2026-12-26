package test

import (
	"errors"
	"os/exec"
	"path/filepath"
	"testing"

	vt "charm.land/cvt"

	"github.com/rednafi/rexdiff/internal/testgit"
)

func TestPickRepo(t *testing.T) {
	tm := launch(t, newWorkspace(t), opts{})
	tm.waitFor("repository to review", "▶ group/svc-b", "svc-a")
	tm.mouse(vt.MouseClick{Button: vt.MouseLeft}) // outside the list, which stays open
	tm.typed("svc-a")
	tm.waitGone("group/svc-b")
	tm.keys("enter")
	tm.waitFor("1 Changes", "picked.txt")
}

// TestPickWorktree starts above a bare repository that has its worktrees
// beside it.
func TestPickWorktree(t *testing.T) {
	dir := t.TempDir()
	proj := filepath.Join(dir, "proj")
	testgit.Git(t, dir, "clone", "-q", "--bare", newRepo(t), filepath.Join(proj, ".bare"))
	write(t, filepath.Join(proj, ".git"), "gitdir: ./.bare\n")
	testgit.Git(t, proj, "worktree", "add", "-q", "feat")
	testgit.Git(t, proj, "worktree", "add", "-q", "main")
	write(t, filepath.Join(proj, "main", "picked.txt"), "picked\n")

	tm := launch(t, dir, opts{})
	tm.waitFor("▶ feat", "main")
	tm.keys("down", "enter")
	tm.waitFor("1 Changes", "picked.txt")
}

// TestRexOpenError checks that the user can read the error in Rex, where
// the pane closes when rexdiff stops.
func TestRexOpenError(t *testing.T) {
	dir := t.TempDir()
	tm := launch(t, dir, opts{rex: newRex(t, dir)})
	tm.waitFor("rexdiff: no git repository to review in", "esc close")
	tm.keys("esc")
	err := tm.exited()
	if ee, ok := errors.AsType[*exec.ExitError](err); !ok || ee.ExitCode() != 1 {
		t.Errorf("rexdiff ends with %v, want exit status 1", err)
	}
}
