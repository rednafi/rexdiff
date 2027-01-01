package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// TestScopeKeepsPlace checks that the cursor stays on its code in another
// scope, and that it comes back after a scope without the file.
func TestScopeKeepsPlace(t *testing.T) {
	t.Parallel()
	const settle = "settle"
	tests := []struct{ name, script string }{
		{"a scope with the file", "key b\n" + settle},
		{"a scope with the file, and back", "key b\n" + settle + "\nkey u\n" + settle},
		{"a scope without the file, and back", `
			agent working
			settle
			write one.txt "1\n"
			settle
			agent idle
			settle
			key t
			settle
			key u
			settle`},
		{"a scope without files, and back", "key t\n" + settle + "\nkey u\n" + settle},
		{"no changes for a moment", "sh git stash -q\n" + settle + "\nsh git stash pop -q\n" + settle},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			simScene(t, func(t *testing.T, s *sim) {
				t.Helper()
				if err := s.play(steps("sh rm bin.dat long.txt; git checkout -q long.txt\nsettle\nkey ] j j")); err != nil {
					t.Fatal(err)
				}
				if err := s.play(steps(tt.script)); err != nil {
					t.Fatal(err)
				}
				p := s.m.curPane()
				if p.path != "a.go" || !strings.HasSuffix(s.code(p.cur), "return x") {
					t.Errorf("want the cursor on \"return x\" of a.go. The screen shows:\n%s", s.screen())
				}
			})
		})
	}
}

// TestScopeLoads checks that the old diff never shows under the name of the new
// scope.
func TestScopeLoads(t *testing.T) {
	t.Parallel()
	simScene(t, func(t *testing.T, s *sim) {
		t.Helper()
		s.update(tea.KeyPressMsg(parseKey("b"))) // the changes do not come before settle
		got := s.screen()
		if !strings.Contains(got, "vs main") || !strings.Contains(got, "loading changes…") || strings.Contains(got, "a.go") {
			t.Errorf("want only the new scope and a note. The screen shows:\n%s", got)
		}
		if got := playScene(t, s, "settle"); strings.Contains(got, "loading") || !strings.Contains(got, "b.go") {
			t.Errorf("want the branch. The screen shows:\n%s", got)
		}
	})
}

// TestScopeKeepsOpenedFold reads a line in a fold that the user opened, looks at a
// commit that hides the line, and comes back.
func TestScopeKeepsOpenedFold(t *testing.T) {
	t.Parallel()
	simScene(t, func(t *testing.T, s *sim) {
		t.Helper()
		playScene(t, s, `
			sh git checkout -q . && seq 200 > long.txt && git commit -qam numbers
			sh sed -i.bak -e 's/^6$/six/' long.txt && rm long.txt.bak && git commit -qam six
			sh sed -i.bak -e 's/^150$/changed/' long.txt && rm long.txt.bak
			settle
			click "long.txt"
			key : 9 0 enter G
			settle
			key enter
			settle`)
		if got := s.screen(); !strings.Contains(got, "six") || strings.Contains(got, " 90 ") {
			t.Fatalf("want the commit with closed folds. The screen shows:\n%s", got)
		}
		got := playScene(t, s, "key u\nsettle")
		if !strings.HasSuffix(s.code(s.m.curPane().cur), " 90") {
			t.Errorf("after the commit, the cursor is not on line 90. The screen shows:\n%s", got)
		}
	})
}
