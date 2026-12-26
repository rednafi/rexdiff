package test

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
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

func TestPickSubmodule(t *testing.T) {
	repo := newRepo(t)
	sub := addSubmodule(t, repo)
	tm := launch(t, filepath.Join(repo, "docs"), opts{})
	tm.waitFor("▶ repo", "repo/libs/lib")
	tm.keys("down", "enter")
	tm.waitFor("Changes (1)", "picked.txt")

	// The comments of a submodule without changes are not forgotten.
	comment(tm, "hi")
	tm.hangUp()
	testgit.Git(t, sub, "add", ".")
	testgit.Git(t, sub, "commit", "-qm", "picked")
	tm = launch(t, repo, opts{})
	tm.waitFor("▶ repo", "repo/libs/lib")
	tm.keys("down", "enter")
	tm.waitFor("no changes", "restored 1 unsent comment")

	// git sets GIT_DIR for an alias in a linked worktree. It would apply in
	// the submodule too.
	tm = launch(t, repo, opts{env: []string{"GIT_DIR=" + filepath.Join(repo, ".git")}})
	tm.waitFor("Changes (4)")
}

// TestSubmoduleAgent checks that the agent beside rexdiff counts in the
// picked submodule, although it works in the parent. The review names the
// files from the directory of that agent.
func TestSubmoduleAgent(t *testing.T) {
	repo := newRepo(t)
	sub := addSubmodule(t, repo)
	rex := newRex(t, repo)
	rex.addAgent(t, "block:cc", "cc", "claude-code")
	rex.write(t, "process.block:cc", recorded(t, "process.json", "{{CWD}}", t.TempDir()))
	log := filepath.Join(t.TempDir(), "log")
	bin := clipboard(t)
	tm := launch(t, repo, opts{
		rex: rex, args: []string{"-agent", "block:pi", "-log", log}, path: bin, env: clipEnv,
	})
	tm.waitFor("repo/libs/lib")
	tm.keys("down", "enter")
	tm.waitFor("picked.txt")
	tm.keys("t")
	tm.waitFor("waiting for the first turn", "send → 2 agents")
	rex.setState(t, "working")
	waitFile(t, log, "a turn start message", func(s string) bool { return strings.Contains(s, "msg=\"turn start\"") })
	write(t, filepath.Join(sub, "turn.go"), "package a\n")
	rex.setState(t, "idle")
	tm.waitFor("Changes (1)", "turn.go")
	comment(tm, "hi")
	tm.keys("s")
	tm.waitFor("send to which agent?", "▶ 1  agent", "opened beside")
	tm.keys("enter")
	tm.waitFor("sent 1 comment to agent")
	rex.expectCalls(t, `"payload":{"text":"libs/lib/turn.go:1\n`)
	tm.waitGone("💬")
	comment(tm, "hi")
	tm.keys("y")
	waitFile(t, filepath.Join(bin, "clip"), "the path from the agent", func(s string) bool {
		return strings.HasPrefix(s, "libs/lib/turn.go:1\n")
	})
}

// TestBusyAgentAbove checks that a busy agent beside rexdiff, which works
// above the repository, does not hide the turns of the agent in it.
func TestBusyAgentAbove(t *testing.T) {
	repo := newRepo(t)
	rex := newRex(t, addSubmodule(t, repo))
	rex.addAgent(t, "block:cc", "cc", "claude-code")
	rex.write(t, "process.block:cc", recorded(t, "process.json", "{{CWD}}", repo))
	rex.status(t, "block:cc", "claude-code", "working")
	log := filepath.Join(t.TempDir(), "log")
	tm := launch(t, filepath.Join(repo, "libs", "lib"), opts{
		rex: rex, args: []string{"-agent", "block:cc", "-log", log},
	})
	tm.waitFor("send → 2 agents")
	rex.setState(t, "working")
	waitFile(t, log, "a turn start message", func(s string) bool { return strings.Contains(s, "msg=\"turn start\"") })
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
