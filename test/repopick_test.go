package test

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	vt "charm.land/cvt"

	"github.com/rednafi/rexdiff/internal/testgit"
)

func TestPickRepo(t *testing.T) {
	t.Parallel()
	tm := launch(t, newWorkspace(t), opts{})
	tm.waitFor("repository to review", "▶ group/svc-b", "svc-a")
	tm.mouse(vt.MouseClick{Button: vt.MouseLeft}) // outside the list, which stays open
	tm.keys("end")
	tm.waitCursor("svc-a")
	tm.typed("svc")
	tm.waitCursor("svc-a") // the best match, not the row of before
	tm.typed("-a")
	tm.waitGone("group/svc-b")
	tm.keys("enter")
	tm.waitFor("svc-a  1 Changes", "picked.txt")
}

// TestPickWorktree starts above a bare repository that has its worktrees
// beside it.
func TestPickWorktree(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	repo := newRepo(t)
	sub := addSubmodule(t, repo)
	tm := launch(t, filepath.Join(repo, "docs"), opts{})
	tm.waitFor("▶ repo", "repo/libs/lib")
	tm.keys("down", "enter")
	tm.waitFor("repo/libs/lib ▾  1 Changes", "Changes (1)", "picked.txt")

	// The comments of a submodule without changes are not forgotten.
	comment(tm, "hi")
	tm.hangUp()
	testgit.Git(t, sub, "add", ".")
	testgit.Git(t, sub, "commit", "-qm", "picked")
	tm = launch(t, repo, opts{})
	tm.waitFor("▶ repo", "repo/libs/lib")
	tm.keys("down", "enter")
	tm.waitFor("restored 1 unsent comment")
	tm.waitFor("no changes")

	// git sets GIT_DIR for an alias in a linked worktree. It would apply in
	// the submodule too.
	tm = launch(t, repo, opts{env: []string{"GIT_DIR=" + filepath.Join(repo, ".git")}})
	tm.waitFor("Changes (4)")

	// If only a submodule has changes, the repository says so.
	write(t, filepath.Join(sub, "more.txt"), "more\n")
	tm = launch(t, repo, opts{})
	tm.waitFor("▶ repo", "repo/libs/lib")
	tm.keys("enter")
	tm.waitFor("Changes (4)")
	testgit.Git(t, repo, "commit", "-qam", "all")
	tm.waitFor("no changes here, press R for the changes in libs/lib")
}

func TestSwitchSubmodule(t *testing.T) {
	t.Parallel()
	// A repository with no submodules reports that when R is pressed.
	plain := newRepo(t)
	tmPlain := launch(t, plain, opts{})
	tmPlain.waitFor("Changes (2)")
	tmPlain.keys("R")
	tmPlain.waitFor("no submodules here")
	tmPlain.hangUp()

	// A repository with a dirty submodule, a clean checked-out submodule, and
	// a deinitialized submodule.
	repo := newRepo(t)
	dirty := addSubmodule(t, repo)
	cleanSrc := newRepo(t)
	testgit.Git(t, cleanSrc, "add", ".")
	testgit.Git(t, cleanSrc, "commit", "-qm", "clean init")
	testgit.Git(t, repo, "-c", "protocol.file.allow=always", "submodule", "add", "-q", cleanSrc, "libs/clean")
	testgit.Git(t, repo, "-c", "protocol.file.allow=always", "submodule", "add", "-q", cleanSrc, "libs/never")
	testgit.Git(t, repo, "commit", "-qm", "add clean and never")
	testgit.Git(t, repo, "submodule", "deinit", "-q", "-f", "libs/never")
	testgit.Git(t, filepath.Join(repo, "libs", "clean"), "commit", "-qm", "clean work", "--allow-empty")

	tm := launch(t, repo, opts{})
	tm.waitFor("▶ repo", "repo/libs/lib")
	tm.keys("enter") // open parent repo
	tm.waitFor("Changes (")

	// R lists parent, changed submodule first, then clean checked-out submodule,
	// and omits the deinitialized submodule.
	tm.keys("R")
	tm.waitFor("submodules", "repo/libs/lib", "changed", "repo/libs/clean")
	if strings.Contains(tm.screen(), "libs/never") {
		t.Fatalf("deinitialized submodule appeared in R list:\n%s", tm.screen())
	}
	if iDirty, iClean := strings.Index(tm.screen(), "repo/libs/lib"), strings.Index(tm.screen(), "repo/libs/clean"); iDirty > iClean {
		t.Fatalf("changed submodule should appear before clean one:\n%s", tm.screen())
	}

	// Switch to dirty submodule, add a comment, then switch to clean submodule.
	tm.typed("lib")
	tm.waitCursor("repo/libs/lib")
	tm.keys("enter")
	tm.waitFor("repo/libs/lib ▾  1 Changes", "picked.txt")
	comment(tm, "keep me")

	tm.keys("R")
	tm.waitFor("submodules", "repo/libs/lib", "comments", "repo/libs/clean")
	tm.typed("clean")
	tm.waitCursor("repo/libs/clean")
	tm.keys("enter")
	tm.waitFor("repo/libs/clean ▾  1 Changes", "no changes")

	// Clean submodule can review its own commits via G.
	tm.keys("G")
	tm.waitFor("clean work")
	tm.keys("esc")
	tm.waitGone("clean work")

	// Switch back to dirty submodule and verify the unsent comment persisted.
	_ = dirty
	tm.keys("R")
	tm.waitFor("submodules", "repo/libs/lib")
	tm.typed("lib")
	tm.waitCursor("repo/libs/lib")
	tm.keys("enter")
	tm.waitFor("restored 1 unsent comment", "💬 keep me")
}

// TestSubmoduleAgent checks that the agent beside rexdiff counts in the
// picked submodule, although it works in the parent. The review names the
// files from the directory of that agent.
func TestSubmoduleAgent(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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

// TestStartErrors checks that the user can read an error of the start in
// Rex, where the pane closes when rexdiff stops.
func TestStartErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, c := range []struct {
		name, dir, want string
		args            []string
	}{
		{"no repository", dir, "rexdiff: no git repository to review in", nil},
		{"log", newRepo(t), "rexdiff: open log", []string{"-log", filepath.Join(dir, "gone", "log")}},
		{"setting", newRepo(t), `rexdiff: config: unknown key "layuot"`, []string{"-config", `{"layuot": "split"}`}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			tm := launch(t, c.dir, opts{rex: newRex(t, c.dir), args: c.args})
			tm.waitFor(c.want, "esc close")
			tm.keys("esc")
			tm.expectExit(1)

			tm = launch(t, c.dir, opts{args: c.args})
			tm.expectExit(1) // outside Rex, the error stays in the terminal
			tm.waitFor(c.want)
		})
	}
}

func (tm *term) expectExit(code int) {
	tm.t.Helper()
	err := tm.exited()
	if ee, ok := errors.AsType[*exec.ExitError](err); !ok || ee.ExitCode() != code {
		tm.t.Errorf("rexdiff ends with %v, want exit status %d", err, code)
	}
}

// slowGit is a git that waits while a test holds its directory.
func slowGit(t *testing.T) string {
	t.Helper()
	return tools(t, map[string]string{"git": waitHeld + "\nPATH=${PATH#*:} exec git \"$@\"\n"})
}

// While git runs, the screen says what opens, and the keys wait.
func TestSlowStart(t *testing.T) {
	t.Parallel()
	bin := slowGit(t)
	release := hold(t, bin)
	tm := launch(t, newWorkspace(t), opts{path: bin})
	tm.waitFor("opening the repository…")
	tm.typed("svc-a")
	release()
	tm.waitFor("› svc-a", "▶ svc-a")
	release = hold(t, bin)
	tm.keys("enter", "?")
	tm.waitFor("opening svc-a…")
	release()
	tm.waitFor("svc-a", "search files and code")
	tm.keys("esc")
	tm.waitFor("picked.txt")

	hold(t, bin)
	tm = launch(t, newWorkspace(t), opts{path: bin})
	tm.waitFor("opening the repository…")
	tm.keys("esc")
	if err := tm.exited(); err != nil {
		t.Errorf("esc ends rexdiff with %v, want no error", err)
	}
}

// If git cannot say which submodules changed, the screen must not only show
// that the repository has no changes.
func TestSubmoduleCheckFails(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	addSubmodule(t, repo)
	bin := tools(t, map[string]string{"git": `case " $* " in *" status "*) echo "fatal: no status today" >&2; exit 128 ;; esac
PATH=${PATH#*:} exec git "$@"
`})
	tm := launch(t, repo, opts{path: bin})
	tm.waitFor("Changes (4)", "check of the submodules failed: ", "no status today")
}

// Bubble Tea and main must not both take the signal.
func TestSignalExitCode(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	for range 5 {
		tm := start(t, repo, opts{})
		if err := tm.proc.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		tm.expectExit(1)
	}
}
