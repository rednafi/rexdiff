package tui

import (
	"strings"
	"testing"

	"github.com/rednafi/rexdiff/internal/testgit"
	"github.com/rednafi/rexdiff/internal/vcs"
)

// TestWriteDuringTurnCheck checks that a file shows if the agent writes it while
// rexdiff looks for the first change of the turn.
func TestWriteDuringTurnCheck(t *testing.T) {
	t.Parallel()
	simScene(t, func(t *testing.T, s *sim) {
		t.Helper()
		// The slow git makes the result of the check come after the write.
		got := playScene(t, s, `
			key t
			settle
			agent working
			git slow
			deliver 0
			deliver 0
			deliver 0
			git ok
			write one.txt "1\n"
			settle 40`)
		if !strings.Contains(got, "A one.txt") {
			t.Errorf("want one.txt. The screen shows:\n%s", got)
		}
	})
}

// TestTurnSavesInAnyOrder ends a turn while git still saves its start. The start
// must not come back, or the next rexdiff waits for an agent that is done.
func TestTurnSavesInAnyOrder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	testgit.InitRepo(t, dir)
	repo, err := vcs.Open(t.Context(), testgit.ToolEnv(t), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	tree, _, err := repo.Snapshot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	m := newUI(t, 120, 26).m
	m.repo = repo
	start := m.promoteTurn(&turnState{number: 1, tree: tree, running: true})
	end := m.endTurn()
	end()
	start()
	if got, ended := repo.SavedTurn(t.Context()); got != tree || !ended {
		t.Errorf("the saved turn is %q, ended = %t, want %q and true", got, ended, tree)
	}
}
