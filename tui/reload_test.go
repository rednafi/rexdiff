package tui

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// The tests here are scenes in the simulation that need more than its
// properties can check. sim_test.go explains the scripts.

// simScene runs fn on a loaded rexdiff in the clock of the simulation.
func simScene(t *testing.T, fn func(t *testing.T, s *sim)) {
	t.Helper()
	if err := simRun(t, func(s *sim) error {
		if err := s.play(steps("resize 200x20\nsettle")); err != nil {
			return err
		}
		fn(s.t, s)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func (s *sim) code(row int) string {
	return strings.TrimSpace(ansi.Strip(s.m.curPane().line(row)))
}

func (s *sim) screen() string { return ansi.Strip(s.m.View().Content) }

// TestPlaceStays has the places that the property place-kept cannot check,
// because the line of the cursor changes or has no code.
func TestPlaceStays(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, script string
		cur, sel     string // on the row of the cursor, and where the selection starts
	}{
		{name: "an edited line", cur: "return x + 1", script: `
			key ] j*2
			write a.go "package a\n\n// new\n\nfunc A() int {\n\tx := 2\n\treturn x + 1\n}\n"
			settle`},
		{name: "a line that a fold hides", cur: "unmodified lines", script: `
			sh sed -i.old s/line.90/ninety/ long.txt && rm long.txt.old
			settle
			click "long.txt"
			key : 9 2 enter
			sh sed -i.old s/ninety/line\ 90/ long.txt && rm long.txt.old
			settle`},
		{name: "a fold", cur: "unmodified lines", script: `
			click "long.txt"
			key : 4 enter j
			sh (echo zero; cat long.txt) >../long && cat ../long >long.txt
			settle`},
		{name: "rendered Markdown", cur: "• two", script: `
			write README.md "# Title\n\n* one\n* two\n\nThe end.\n"
			settle
			click "README.md"
			key tab : 4 enter m
			write README.md "New text.\n\n# Title\n\n* one\n* two\n\nThe end.\n"
			settle`},
		{name: "a selection in Files", cur: "line 90", sel: "line 89", script: `
			key 2
			settle
			click "long.txt"
			key : 9 0 enter v j
			sh (echo zero; cat long.txt) >../long && cat ../long >long.txt
			settle`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			simScene(t, func(t *testing.T, s *sim) {
				t.Helper()
				script := steps(tt.script)
				last := len(script) - 2 // the change of the file, and settle
				playScene(t, s, strings.Join(script[:last], "\n"))
				below := s.m.curPane().cur - s.m.curPane().top
				playScene(t, s, strings.Join(script[last:], "\n"))
				p := s.m.curPane()
				if got := s.code(p.cur); !strings.Contains(got, tt.cur) {
					t.Errorf("the cursor is on %q, want %q. The screen shows:\n%s", got, tt.cur, s.screen())
				}
				if tt.sel != "" && (p.selStart < 0 || !strings.Contains(s.code(p.selStart), tt.sel)) {
					t.Errorf("the selection starts at row %d, want %q. The screen shows:\n%s", p.selStart, tt.sel, s.screen())
				}
				if tt.name == "a selection in Files" && p.cur-p.top != below {
					t.Errorf("the cursor is %d rows below the top, want %d", p.cur-p.top, below)
				}
			})
		})
	}
}

// TestShownFileGoes checks that the next file in the list shows when the one
// on the screen has no changes any more, and that a new name keeps it.
func TestShownFileGoes(t *testing.T) {
	t.Parallel()
	simScene(t, func(t *testing.T, s *sim) {
		t.Helper()
		shows := func(want string) {
			t.Helper()
			if f := s.m.curChangedFile(); f == nil || f.Path != want {
				t.Fatalf("the diff shows %+v, want %s. The screen shows:\n%s", f, want, s.screen())
			}
		}
		playScene(t, s, `
			sh for i in 1 2 3 4; do seq 20 >n$i.txt; echo $i >>n$i.txt; done
			sh git add n*.txt && git commit -qm n
			sh for i in 1 2 3 4; do (echo new; seq 20; echo $i) >n$i.txt; done
			settle
			click "n2.txt"
			key tab ] j`)
		shows("n2.txt")
		playScene(t, s, "sh mv n2.txt z2.txt\nsettle")
		shows("z2.txt")
		if got := s.code(s.m.curPane().cur); !strings.HasSuffix(got, " 1") {
			t.Errorf("after the new name, the cursor is on %q, want line 1", got)
		}
		playScene(t, s, "click \"n3.txt\"\nsh git commit -qm n3 n3.txt\nsettle")
		shows("n4.txt")
	})
}

// TestGitErrorStays checks that an error stays on the screen until git works
// again, and that no change of a repository above shows.
func TestGitErrorStays(t *testing.T) {
	t.Parallel()
	simScene(t, func(t *testing.T, s *sim) {
		t.Helper()
		got := playScene(t, s, `
			fault starts
			sh git init -q .. && echo x >../outer.txt && mv .git ../away
			settle 90`)
		if !strings.Contains(got, "refresh failed: ") || !strings.Contains(got, "a.go") || strings.Contains(got, "outer.txt") {
			t.Errorf("without .git, want the error and the old files. The screen shows:\n%s", got)
		}
		got = playScene(t, s, `
			write late.txt "x\n"
			sh mv ../away .git
			fault ends
			settle 90`)
		if strings.Contains(got, "refresh failed") || !strings.Contains(got, "late.txt") {
			t.Errorf("after .git is back, want late.txt and no error. The screen shows:\n%s", got)
		}
	})
}

// TestSkippedFile checks that the screen says so if git cannot read a file.
func TestSkippedFile(t *testing.T) {
	t.Parallel()
	if os.Getuid() == 0 {
		t.Skip("root can read each file")
	}
	simScene(t, func(t *testing.T, s *sim) {
		t.Helper()
		const note = `some changes do not show: open("secret.txt"): Permission denied`
		got := playScene(t, s, "write secret.txt \"x\\n\"\nsh chmod 0 secret.txt\nsettle")
		if !strings.Contains(got, note) || !strings.Contains(got, "a.go") {
			t.Errorf("want the changes and a note. The screen shows:\n%s", got)
		}
		got = playScene(t, s, "sh git add --ignore-errors .; git commit -qm all\nsettle")
		if strings.Contains(got, "no changes") || !strings.Contains(got, note) {
			t.Errorf("with only a file that git cannot read, want a note. The screen shows:\n%s", got)
		}
		got = playScene(t, s, "sh chmod 644 secret.txt\nsettle")
		if strings.Contains(got, "do not show") || !strings.Contains(got, "A secret.txt") {
			t.Errorf("want secret.txt and no note. The screen shows:\n%s", got)
		}
	})
}

// TestFilesTabFollows checks what only the Files tab shows: the mark of a
// closed directory, and a new directory that git ignores.
func TestFilesTabFollows(t *testing.T) {
	t.Parallel()
	simScene(t, func(t *testing.T, s *sim) {
		t.Helper()
		rowAfter := func(name, script string) string {
			t.Helper()
			lines := strings.Split(playScene(t, s, script), "\n")
			if i := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, name) }); i >= 0 {
				return lines[i]
			}
			t.Fatalf("no row has %q. The screen shows:\n%s", name, s.screen())
			return ""
		}
		got := rowAfter("▸ d/", `
			write d/one.txt "1\n"
			write d/two.txt "2\n"
			write .gitignore "out/\n"
			sh git add . && git commit -qm d
			key 2
			settle`)
		if strings.Contains(got, "•") {
			t.Fatalf("the row of d is %q, want no mark", got)
		}
		if got := rowAfter("▸ d/", "write d/one.txt \"changed\\n\"\nsettle"); !strings.Contains(got, "•") {
			t.Errorf("after an edit in d, its row is %q, want a mark", got)
		}
		rowAfter("▸ out/", "write out/built \"x\\n\"\nsettle")
	})
}
