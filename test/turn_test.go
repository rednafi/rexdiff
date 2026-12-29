package test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/rednafi/rexdiff/internal/testgit"
)

// lastTurn is a rexdiff that shows the last turn of the agent pi.
type lastTurn struct {
	*term
	repo, log string
	rex       *fakeRex
}

func startLastTurn(t *testing.T, repo string, rex *fakeRex, path string) *lastTurn {
	t.Helper()
	l := &lastTurn{repo: repo, log: filepath.Join(t.TempDir(), "log"), rex: rex}
	_ = os.Remove(filepath.Join(rex.dir, "events.pid")) // of a rexdiff before this one
	l.term = start(t, repo, opts{rex: rex, path: path, args: []string{"-log", l.log, "-scope", "last-turn"}})
	l.waitFor("send → 1 agent")
	l.rex.events(t)
	// Before the first check of the files, rexdiff cannot tell whether a
	// write came before the turn.
	waitFile(t, l.log, "the first check", func(s string) bool { return strings.Contains(s, "msg=watch") })
	return l
}

// begin starts a turn, and returns when rexdiff has its first snapshot. A
// write within a second before the turn would drop it, so all get an old time.
func (l *lastTurn) begin(t *testing.T) {
	t.Helper()
	agePaths(t, l.repo)
	n := l.logged("turn start")
	l.rex.setState(t, "working")
	waitFile(t, l.log, "a new turn", func(s string) bool { return strings.Count(s, `msg="turn start"`) > n })
}

func (l *lastTurn) logged(msg string) int {
	b, _ := os.ReadFile(l.log)
	return strings.Count(string(b), `msg="`+msg+`"`)
}

func agePaths(t *testing.T, repo string) {
	t.Helper()
	var paths []string
	err := filepath.WalkDir(repo, func(path string, d os.DirEntry, err error) error {
		if d.Name() == ".git" {
			return filepath.SkipDir
		}
		paths = append(paths, path)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		if err := os.Chtimes(path, longAgo, longAgo); err != nil {
			t.Fatal(err)
		}
	}
}

var longAgo = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

const noTurn = "the last turn started before rexdiff could snapshot it"

// TestTurnHeader checks that the header says when the agent waits for the user,
// and that "ago" counts from the end of the turn.
func TestTurnHeader(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	l := startLastTurn(t, repo, newRex(t, repo), "")
	l.waitFor("waiting for the first turn")
	l.begin(t)
	l.waitFor("● pi working · ", "no changes in this turn yet")
	testgit.WriteFile(t, repo, "one.txt", "1\n")
	l.waitFor("● pi working · ", "A one.txt")
	l.rex.setState(t, "blocked")
	l.waitFor("● pi waits for you · ")
	l.rex.setState(t, "working")
	l.waitUntil(regexp.MustCompile(`● pi working · ([4-9]|\d\d)s`).MatchString, "count from the start of the turn")
	l.rex.setState(t, "idle")
	l.waitUntil(regexp.MustCompile(`pi · [0-3]s ago`).MatchString, "count from the end of the turn")
}

// TestTurnWhileClosed closes rexdiff in a turn, and then between two turns. It
// keeps the turn only if it can be the same one.
func TestTurnWhileClosed(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	rex := newRex(t, repo)
	l := startLastTurn(t, repo, rex, "")
	l.begin(t)
	testgit.WriteFile(t, repo, "one.txt", "1\n")
	l.waitFor("Changes (1)", "A one.txt")
	waitSaved(t, repo, "turn-base")
	reopen := func() {
		t.Helper()
		l.keys("q")
		if err := l.exited(); err != nil {
			t.Fatal(err)
		}
		l = startLastTurn(t, repo, rex, "")
	}
	reopen()
	l.waitFor("Changes (1)", "A one.txt")
	rex.setState(t, "idle")
	waitSaved(t, repo, "turn-end")
	reopen()
	l.waitFor("Changes (1)", "A one.txt")
	l.keys("q")
	if err := l.exited(); err != nil {
		t.Fatal(err)
	}
	rex.setState(t, "working")
	testgit.WriteFile(t, repo, "two.txt", "2\n")
	l = startLastTurn(t, repo, rex, "")
	l.waitFor(noTurn)
	l.waitGone("one.txt")
}

// waitSaved waits until rexdiff has saved "turn-base" or "turn-end".
func waitSaved(t *testing.T, repo, ref string) {
	t.Helper()
	waitFile(t, filepath.Join(repo, ".git", "refs", "worktree", "rexdiff", ref), "a saved turn",
		func(s string) bool { return s != "" })
}

// If the snapshot at the start of a turn fails, its changes must not join the
// turn before.
func TestTurnSnapshotFails(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	bin := tools(t, map[string]string{"git": `[ "$1" = add ] && [ -e "${0%/*}/fail" ] && kill -9 $$
` + realGit})
	l := startLastTurn(t, repo, newRex(t, repo), bin)
	l.begin(t)
	testgit.WriteFile(t, repo, "one.txt", "1\n")
	l.waitFor("Changes (1)", "A one.txt")
	l.rex.setState(t, "idle")
	l.waitFor("pi · ")
	l.waitGone("working")
	write(t, filepath.Join(bin, "fail"), "")
	l.rex.setState(t, "working")
	waitFile(t, l.log, "the failure", func(string) bool { return l.logged("turn snapshot failed") > 0 })
	if err := os.Remove(filepath.Join(bin, "fail")); err != nil {
		t.Fatal(err)
	}
	l.waitFor(noTurn)
}

// A turn that changes no file, such as an answer to a question, keeps the turn
// before it.
func TestTurnWithoutChanges(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	l := startLastTurn(t, repo, newRex(t, repo), "")
	l.begin(t)
	testgit.WriteFile(t, repo, "one.txt", "1\n")
	l.waitFor("Changes (1)", "A one.txt")
	l.rex.setState(t, "idle")
	l.waitFor("pi · ")
	l.waitGone("working")
	l.begin(t)
	l.rex.setState(t, "idle")
	l.waitUntil(regexp.MustCompile(`pi · [3-9]s ago`).MatchString, "count on from the end of the turn")
	l.waitFor("Changes (1)", "A one.txt")
	l.begin(t)
	testgit.WriteFile(t, repo, "two.txt", "2\n")
	l.waitFor("Changes (1)", "A two.txt")
}

// TestEventsStop stops "rex events" and starts a turn before rexdiff runs it
// again. rexdiff must not show the changes of that turn as whole, and must see
// the next turn.
func TestEventsStop(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	l := startLastTurn(t, repo, newRex(t, repo), "")
	l.waitFor("waiting for the first turn")
	pid := l.rex.events(t)
	if err := os.Remove(filepath.Join(l.rex.dir, "events.pid")); err != nil {
		t.Fatal(err)
	}
	l.rex.status(t, "block:pi", "pi", "working") // no event says so
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	l.waitFor(noTurn)
	l.rex.events(t)
	l.rex.setState(t, "idle")
	l.begin(t)
	testgit.WriteFile(t, repo, "one.txt", "1\n")
	l.waitFor("● pi working · ", "A one.txt")
}

// An agent can stop and start again in another directory of the same block.
func TestAgentMoves(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	rex := newRex(t, repo)
	l := startLastTurn(t, repo, rex, "")
	l.waitFor("waiting for the first turn")
	rex.write(t, "process.block:pi", recorded(t, "process.json", "{{CWD}}", t.TempDir()))
	rex.setState(t, "idle")
	l.waitFor("no agent works here")
	rex.write(t, "process.block:pi", recorded(t, "process.json", "{{CWD}}", repo))
	rex.setState(t, "idle")
	l.waitFor("waiting for the first turn")
}

// rexdiff can restart after an update while a turn runs that has no changes
// yet. The saved turn is then the one before.
func TestTurnAfterUpdate(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	rex := newRex(t, repo)
	rex.status(t, "block:pi", "pi", "working")
	tree := strings.TrimSpace(testgit.Git(t, repo, "rev-parse", "HEAD^{tree}"))
	for _, tt := range []struct{ running, want string }{
		{"false", noTurn},
		{"true", "● pi working · "},
	} {
		state := filepath.Join(t.TempDir(), "state.json")
		write(t, state, `{"scope": "last-turn", "turn": {"app": "pi", "tree": "`+tree+`",
			"running": `+tt.running+`, "at": "2020-01-01T00:00:00Z"}}`)
		tm := start(t, repo, opts{rex: rex, env: []string{"REXDIFF_RESUME=" + state}})
		tm.waitFor("send → 1 agent", tt.want)
	}
}
