package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/rednafi/rexdiff/internal/update"
)

// TestRestartWaitsForInput ends an update while something of the user waits. The
// restart would lose it.
func TestRestartWaitsForInput(t *testing.T) {
	t.Parallel()
	for name, script := range map[string]string{
		"keys that wait for a scope": "key b j",
		"an editor that starts":      "key e",
		"a match that waits for a reload": `
			write a.go "// new\n\npackage a\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
			key / tab
			paste "return x"
			deliver 0
			deliver 0
			deliver 0
			write a.go "// new\n// new\n\n\n\npackage a\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
			key enter`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			simScene(t, func(t *testing.T, s *sim) {
				t.Helper()
				s.config = `{"editor": "true"}`
				playScene(t, s, "restart\nsettle\n"+script)
				s.m.updatePhase, s.m.release = updateDone, &update.Release{Tag: "v9.9.9"}
				if _, cmd := s.m.Update(tickMsg{}); cmd != nil {
					if _, quits := cmd().(tea.QuitMsg); quits {
						t.Error("rexdiff restarts at once")
					}
				}
			})
		})
	}
}
