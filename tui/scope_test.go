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

// TestFilesTabError checks that the Files tab shows the error of git, and not
// "no files", until git works again.
func TestFilesTabError(t *testing.T) {
	t.Parallel()
	simScene(t, func(t *testing.T, s *sim) {
		t.Helper()
		if err := s.play(steps("sh cp .git/index ../good; echo junk > .git/index\nrestart\nkey 2\nsettle 30")); err != nil {
			t.Fatal(err)
		}
		if got := s.screen(); !strings.Contains(got, "file list failed: ") || strings.Contains(got, "no files") {
			t.Errorf("want the error of git. The screen shows:\n%s", got)
		}
		if err := s.play(steps("sh cp ../good .git/index\nsettle 90")); err != nil {
			t.Fatal(err)
		}
		if got := s.screen(); strings.Contains(got, "failed") || !strings.Contains(got, "README.md") {
			t.Errorf("want the files. The screen shows:\n%s", got)
		}
	})
}

// TestFindInNote checks that find says so if the file has no text, in both tabs.
func TestFindInNote(t *testing.T) {
	t.Parallel()
	for _, tab := range []string{"1", "2"} {
		t.Run(tab, func(t *testing.T) {
			t.Parallel()
			simScene(t, func(t *testing.T, s *sim) {
				t.Helper()
				got := playScene(t, s, "key "+tab+"\nsettle\nclick \"bin.dat\"\nkey ctrl+f\ntext \"b\"")
				if !strings.Contains(got, "nothing to find here") {
					t.Errorf("want a message. The screen shows:\n%s", got)
				}
			})
		})
	}
}

// TestSearchError checks that the search shows the error of git, and gets the
// files when git works again.
func TestSearchError(t *testing.T) {
	t.Parallel()
	simScene(t, func(t *testing.T, s *sim) {
		t.Helper()
		got := playScene(t, s, "git dies\nrestart\nkey /\nsettle 10")
		if !strings.Contains(got, "file list failed: ") {
			t.Errorf("want the error of git. The screen shows:\n%s", got)
		}
		got = playScene(t, s, "git ok\nsettle 60")
		if strings.Contains(got, "file list failed") || !strings.Contains(got, "README.md") {
			t.Errorf("want the files. The screen shows:\n%s", got)
		}
	})
}
