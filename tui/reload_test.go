package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/testgit"
	"github.com/rednafi/rexdiff/internal/xctx"
	"github.com/rednafi/rexdiff/vcs"
)

// simScene runs fn on a loaded rexdiff in the clock of the simulation.
func simScene(t *testing.T, fn func(t *testing.T, s *sim)) {
	t.Helper()
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir, env := filepath.Join(tmp, "repo"), simEnv(t, tmp)
	simRepo.Copy(t, dir)
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := xctx.WithCancel(t.Context(), "test")
		defer func() {
			cancel(nil)
			time.Sleep(time.Hour) // the ticks in flight end
			synctest.Wait()
		}()
		repo, err := vcs.Open(ctx, env, dir)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = repo.Close() }()
		cfg, err := parseConfig("")
		if err != nil {
			t.Fatal(err)
		}
		m := startModel(ctx, Options{Repo: repo, Env: env, Wrap: true}, cfg)
		s := &sim{ctx: ctx, m: &m, dir: dir, env: env, queues: map[string][]tea.Msg{}, seen: map[string]int{}}
		s.spawn(m.Init())
		_ = s.update(tea.WindowSizeMsg{Width: 200, Height: 20})
		s.quiet(3)
		fn(t, s)
	})
}

func (s *sim) quiet(seconds int) {
	for range seconds {
		for s.deliverAny(0) {
		}
		time.Sleep(time.Second)
	}
}

func (s *sim) keys(keys ...string) {
	for _, k := range keys {
		_ = s.update(tea.KeyPressMsg(parseKey(k)))
		s.quiet(1)
	}
}

func (s *sim) code(row int) string {
	return strings.TrimSpace(ansi.Strip(s.m.curPane().line(row)))
}

func (s *sim) screen() string { return ansi.Strip(s.m.View().Content) }

// TestPlaceStays checks that the cursor, the selection and the top row stay on
// their code when the agent edits the file, and when the layout changes.
func TestPlaceStays(t *testing.T) {
	t.Parallel()
	const a = "package a\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
	const longer = "package a\n\n// one\n// two\n// three\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
	long := "first\n" + numberedLines(1, 299) + "last\n"
	readme := "# Title\n\n* one\n* two\n\n```go\nx := 1\n```\n\nThe end.\n"
	tests := []struct {
		name       string
		file, text string // before rexdiff shows it
		keys       []string
		newText    string // "" for no edit
		then       []string
		cur, sel   string
	}{
		{
			name: "unified", file: "a.go", text: a, keys: []string{"]", "j", "v", "j"},
			newText: longer, cur: "return x", sel: "x := 2",
		},
		{
			name: "split", file: "a.go", text: a, keys: []string{"|", "]", "v", "j"},
			newText: longer, cur: "return x", sel: "x := 2",
		},
		{
			name: "removed line", file: "a.go", text: a, keys: []string{"]"},
			newText: longer, cur: "return 1",
		},
		{
			name: "edited line", file: "a.go", text: a, keys: []string{"]", "j", "j"},
			newText: strings.Replace(longer, "return x", "return x + 1", 1), cur: "return x + 1",
		},
		{
			name: "line that a fold hides", file: "long.txt", text: strings.Replace(long, "line 90\n", "ninety\n", 1),
			keys: []string{":", "9", "2", "enter"}, newText: long, cur: "unmodified lines",
		},
		{
			name: "fold", file: "long.txt", text: long, keys: []string{"f", "f", ":", "4", "enter", "j"},
			newText: "zero\n" + long, cur: "unmodified lines",
		},
		{
			name: "markdown", file: "README.md", text: readme, keys: []string{"m", "]", "j"},
			newText: "New text.\n\n" + readme, cur: "The end.",
		},
		{
			name: "files", file: "long.txt", text: long, keys: []string{"2", "/", "l", "o", "n", "g", "enter", ":", "9", "0", "enter", "v", "j"},
			newText: "zero\n" + long, cur: "line 90", sel: "line 89",
		},
		{
			name: "split and back", file: "a.go", text: "package b\n", then: []string{"|", "|"}, cur: "@@ -1,5 +1,1 @@",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			simScene(t, func(t *testing.T, s *sim) {
				t.Helper()
				testgit.WriteFile(t, s.dir, tt.file, tt.text)
				s.quiet(8)
				for i, f := range s.m.changes.files {
					if f.Path == tt.file {
						s.m.setCurFile(i)
					}
				}
				s.keys(tt.keys...)
				p := s.m.curPane()
				before := p.cur - p.top
				if tt.newText != "" {
					testgit.WriteFile(t, s.dir, tt.file, tt.newText)
					s.quiet(8)
				}
				s.keys(tt.then...)
				if got := s.code(p.cur); !strings.Contains(got, tt.cur) {
					t.Errorf("the cursor is on %q, want %q. The screen shows:\n%s", got, tt.cur, s.screen())
				}
				if tt.sel != "" && (p.selStart < 0 || !strings.Contains(s.code(p.selStart), tt.sel)) {
					t.Errorf("the selection starts at row %d, want %q. The screen shows:\n%s", p.selStart, tt.sel, s.screen())
				}
				if tt.name == "files" && p.cur-p.top != before {
					t.Errorf("the cursor is %d rows below the top, want %d", p.cur-p.top, before)
				}
			})
		})
	}
}

func numberedLines(first, last int) string {
	var b strings.Builder
	for i := first; i <= last; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	return b.String()
}

// TestShownFileGoes checks that the next file in the list shows when the one
// on the screen has no changes any more, and that a new name keeps it.
func TestShownFileGoes(t *testing.T) {
	t.Parallel()
	simScene(t, func(t *testing.T, s *sim) {
		t.Helper()
		for _, name := range []string{"n1.txt", "n2.txt", "n3.txt", "n4.txt"} {
			testgit.WriteFile(t, s.dir, name, numberedLines(1, 20)+name+"\n")
		}
		simGit(t, s.dir, "add", ".")
		simGit(t, s.dir, "commit", "-qm", "n")
		for _, name := range []string{"n1.txt", "n2.txt", "n3.txt", "n4.txt"} {
			testgit.WriteFile(t, s.dir, name, "new\n"+numberedLines(1, 20)+name+"\n")
		}
		s.quiet(8)
		shows := func(want string) {
			t.Helper()
			if f := s.m.curChangedFile(); f == nil || f.Path != want {
				t.Fatalf("the diff shows %+v, want %s. The screen shows:\n%s", f, want, s.screen())
			}
		}
		s.keys("f")
		shows("n2.txt")
		s.keys("]", "j")
		if err := os.Rename(filepath.Join(s.dir, "n2.txt"), filepath.Join(s.dir, "z2.txt")); err != nil {
			t.Fatal(err)
		}
		s.quiet(8)
		shows("z2.txt")
		if got := s.code(s.m.curPane().cur); !strings.HasSuffix(got, "line 1") {
			t.Errorf("after the rename, the cursor is on %q, want line 1", got)
		}
		s.keys("F", "F")
		shows("n3.txt")
		simGit(t, s.dir, "commit", "-qm", "n3", "n3.txt")
		s.quiet(8)
		shows("n4.txt")
	})
}

// TestGitErrorStays checks that an error stays on the screen until git works
// again, and that no change of a repository above shows.
func TestGitErrorStays(t *testing.T) {
	t.Parallel()
	simScene(t, func(t *testing.T, s *sim) {
		t.Helper()
		outer := filepath.Dir(s.dir)
		simGit(t, outer, "init", "-q")
		testgit.WriteFile(t, outer, "outer.txt", "x\n")
		git, away := filepath.Join(s.dir, ".git"), filepath.Join(outer, "away")
		if err := os.Rename(git, away); err != nil {
			t.Fatal(err)
		}
		s.quiet(90)
		if got := s.screen(); !strings.Contains(got, "refresh failed: ") || !strings.Contains(got, "a.go") ||
			strings.Contains(got, "outer.txt") {
			t.Errorf("without .git, want the error and the old files. The screen shows:\n%s", got)
		}
		testgit.WriteFile(t, s.dir, "late.txt", "x\n")
		if err := os.Rename(away, git); err != nil {
			t.Fatal(err)
		}
		s.quiet(90)
		if got := s.screen(); strings.Contains(got, "refresh failed") || !strings.Contains(got, "late.txt") {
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
		secret := filepath.Join(s.dir, "secret.txt")
		testgit.WriteFile(t, s.dir, "secret.txt", "x\n")
		if err := os.Chmod(secret, 0); err != nil {
			t.Fatal(err)
		}
		const note = `some changes do not show: open("secret.txt"): Permission denied`
		s.quiet(8)
		if got := s.screen(); !strings.Contains(got, note) || !strings.Contains(got, "a.go") {
			t.Errorf("want the changes and a note. The screen shows:\n%s", got)
		}
		simGit(t, s.dir, "add", "--ignore-errors", "a.go", "bin.dat", "long.txt")
		simGit(t, s.dir, "commit", "-qm", "all but one")
		s.quiet(8)
		if got := s.screen(); strings.Contains(got, "no changes") || !strings.Contains(got, note) {
			t.Errorf("with only a file that git cannot read, want a note. The screen shows:\n%s", got)
		}
		if err := os.Chmod(secret, 0o644); err != nil {
			t.Fatal(err)
		}
		s.quiet(8)
		if got := s.screen(); strings.Contains(got, "do not show") || !strings.Contains(got, "A secret.txt") {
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
		testgit.WriteFile(t, s.dir, "d/one.txt", "1\n")
		testgit.WriteFile(t, s.dir, "d/two.txt", "2\n")
		testgit.WriteFile(t, s.dir, ".gitignore", "out/\n")
		simGit(t, s.dir, "add", ".")
		simGit(t, s.dir, "commit", "-qm", "d")
		s.keys("2")
		s.quiet(8)
		row := func(name string) string {
			lines := strings.Split(s.screen(), "\n")
			if i := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, name) }); i >= 0 {
				return lines[i]
			}
			return ""
		}
		if got := row("▸ d/"); got == "" || strings.Contains(got, "•") {
			t.Fatalf("the row of d is %q, want no mark", got)
		}
		testgit.WriteFile(t, s.dir, "d/one.txt", "changed\n")
		s.quiet(8)
		if got := row("▸ d/"); !strings.Contains(got, "•") {
			t.Errorf("after an edit in d, its row is %q, want a mark", got)
		}
		testgit.WriteFile(t, s.dir, "out/built", "x\n")
		s.quiet(8)
		if row("▸ out/") == "" {
			t.Errorf("the new directory out does not show. The screen shows:\n%s", s.screen())
		}
	})
}
