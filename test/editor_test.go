package test

import (
	"os"
	"strings"
	"testing"

	"github.com/rednafi/rexdiff/internal/testgit"
)

// If Rex cannot open a pane, a terminal editor opens over rexdiff.
func TestEditorWithoutPane(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	rex := newRex(t, repo)
	testgit.Script(t, rex.dir, "rex", `case "$1" in split) echo "no room" >&2; exit 1 ;; esac`)
	bin := tools(t, map[string]string{"nvim": `echo "$@" > "${0%/*}/ran"` + "\n", "broken": "exit 3\n", "count": `echo run >> "${0%/*}/runs"` + "\n"})
	tm := start(t, repo, opts{rex: rex, path: bin, env: []string{"EDITOR=nvim"}})
	tm.waitFor("Changes (2)")
	tm.keys("]", "j", "e")
	tm.waitFor("edited a.go")
	waitFile(t, bin+"/ran", "the line and a.go", func(s string) bool {
		return strings.HasPrefix(s, "+4 ") && strings.HasSuffix(s, "a.go\n")
	})
	tm = start(t, newRepo(t), opts{path: bin, env: []string{"EDITOR=broken"}})
	tm.waitFor("Changes (2)")
	tm.keys("e")
	tm.waitFor("editor stopped: exit status 3")

	// A second e while the editor starts does not open it again.
	tm = start(t, newRepo(t), opts{path: bin, env: []string{"EDITOR=count"}})
	tm.waitFor("Changes (2)")
	for want := range 3 {
		tm.keys("e", "e")
		tm.waitFor("edited a.go")
		runs, err := os.ReadFile(bin + "/runs")
		if err != nil || strings.Count(string(runs), "\n") != want+1 {
			t.Fatalf("ee opens the editor again. Its runs: %q, %v", runs, err)
		}
		tm.keys("w")
		tm.waitGone("edited a.go")
	}
}
