package test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	vt "charm.land/cvt"
	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/testgit"
)

func TestChanges(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{})
	tm.waitFor("Changes (2)", "M a.go", "+2 -1", "M long.txt", "+2 -2",
		"return 1", "x := 2", "not in Rex", "a.go  +2 -1")
	tm.keys("f")
	tm.waitFor("first", "last", "⋯ 32 unmodified lines", "long.txt  +2 -2")
	tm.keys("j", "j", "j", "j", "j", "j")
	tm.waitFor("→ expand fold")
	tm.keys("right")
	tm.waitFor("line 20", "← collapse fold")
	tm.waitGone("unmodified lines")
	tm.keys("left")
	tm.waitFor("⋯ 32 unmodified lines", "→ expand fold")
	tm.waitGone("line 20")
	tm.keys("right")
	tm.waitFor("line 20")
	tm.keys("F")
	tm.waitFor("x := 2")
}

func TestCollapseSelection(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{})
	tm.keys("f", "j", "j", "j", "j", "j", "j", "right")
	tm.waitFor("line 20", "← collapse fold")
	tm.keys("j", "v", "j", "j")
	tm.waitFor("extend", "clear")
	tm.keys("left")
	tm.waitFor("⋯ 32 unmodified lines", "→ expand fold")
	tm.waitGone("extend")
}

func TestMove(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{height: 16})
	tm.keys("f", "j", "j", "j", "j", "j", "j", "right") // expand the fold to show all of long.txt
	tm.waitFor("line 10")
	tm.keys("]", "]")
	tm.waitCursor("line 40")
	tm.keys("[")
	tm.waitCursor("line 1")
	for _, keys := range [][2]string{{"pgdown", "pgup"}, {"ctrl+d", "ctrl+u"}} {
		tm.keys(keys[0], keys[0], keys[0])
		tm.waitGone(" first")
		tm.keys(keys[1], keys[1], keys[1])
		tm.waitFor(" first")
	}
	tm.keys(":", "3", "3", "enter")
	tm.waitCursor("line 33")
	tm.keys(":", "$", "enter")
	tm.waitCursor("last")
	tm.keys(":", "0", "enter")
	tm.waitCursor("first")
	tm.keys("down")
	tm.waitCursor("line 2")
	tm.keys("up")
	tm.waitCursor("first")
}

func TestScopes(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	// In the base picker, origin/main replaces main.
	testgit.Git(t, repo, "update-ref", "refs/remotes/origin/main", "main")
	tm := start(t, repo, opts{})
	tm.keys("b")
	tm.waitFor("vs main", "Changes (3)", "A b.go")
	tm.keys("u")
	tm.waitFor("Changes (2)")
	tm.waitGone("b.go")
	tm.keys("t")
	tm.waitFor("waiting for the first turn")
	tm.keys("g")
	tm.waitFor("commits · 1 over main", "add b")
	tm.keys("enter")
	tm.waitFor("Changes (1)", "A b.go", "var B = 2")
	tm.keys("G")
	tm.waitFor("commits · 1 over main")
	tm.keys("esc")
	tm.waitGone("commits · 1 over main")
	tm.keys("u", "B")
	if s := tm.waitFor("base branch for the branch scope", "origin/main"); len(lines(s, "default current")) != 1 {
		t.Errorf("the base picker has no current tag on origin/main. It shows:\n%s", s)
	}
	tm.typed("feat")
	tm.keys("enter")
	tm.waitFor("vs feat", "Changes (2)")
}

// TestSlowCommitPicker checks that the end of a canceled commit list does
// not open the picker again.
func TestSlowCommitPicker(t *testing.T) {
	t.Parallel()
	// The first list blocks until rexdiff stops it. The second list waits
	// for the release and then runs the real git.
	bin := tools(t, map[string]string{"git": `d="${0%/*}"
case "$*" in
*--first-parent*)
	if mkdir "$d/first" 2>/dev/null; then
		trap 'kill $!; echo stopped > "$d/stopped"; exit 1' TERM
		sleep 60 &
		echo ready > "$d/ready"
		wait
	fi
	` + waitHeld + ` ;;
esac
PATH=${PATH#*:} exec git "$@"
`})
	release := hold(t, bin)
	log := filepath.Join(t.TempDir(), "log")
	tm := start(t, newRepo(t), opts{path: bin, args: []string{"-log", log}})
	tm.keys("G")
	tm.waitFor("loading commits…", "esc cancel")
	waitFile(t, filepath.Join(bin, "ready"), "ready", func(s string) bool { return s == "ready\n" })
	tm.keys("esc")
	tm.waitGone("loading commits…")
	waitFile(t, filepath.Join(bin, "stopped"), "stopped", func(s string) bool { return s == "stopped\n" })
	tm.keys("G")
	tm.waitFor("loading commits…")
	tm.keys("q", "2")
	// Let the list end once rexdiff has read G, esc, G, q and 2.
	waitFile(t, log, "five keys", func(s string) bool { return strings.Count(s, "msg=key") == 5 })
	release()
	tm.waitFor("commits · 1 over main", "add b")
	tm.keys("esc")
	tm.waitGone("commits · 1 over main")
	tm.waitFor("1 Changes", "Changes (")
}

// TestSlowLists checks that keys typed before the rows of a list arrive go
// to the list, and act on its rows when they are there.
func TestSlowLists(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		command string // the git command that waits
		keys    []string
		loading string
		want    []string
	}{
		{"base", "for-each-ref*", []string{"B", "f", "e"}, "loading branches…", []string{"vs feat"}},
		{"commits", "*--first-parent*", []string{"g"}, "loading commits…", []string{"Changes (1)", "b.go"}},
		{"files", `*"ls-files -z -d"*`, []string{"/", "g", "u", "i"}, "loading files…", []string{"Files (6)", "▶ 1  guide"}},
		{"code", "grep*", []string{"/", "tab", "g", "u", "i"}, "searching…", []string{"Files (6)", "▶ 1  guide"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			bin := tools(t, map[string]string{"git": `case "$*" in
` + c.command + `) ` + waitHeld + ` ;;
esac
PATH=${PATH#*:} exec git "$@"
`})
			release := hold(t, bin)
			tm := start(t, newRepo(t), opts{path: bin})
			tm.waitFor("Changes (2)")
			tm.keys(c.keys...)
			tm.waitFor(c.loading)
			tm.keys("enter")
			release()
			tm.waitFor(c.want...)
		})
	}
}

func TestFlags(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	long := "var long = \"" + strings.Repeat("ab", 100) + "end\"\n"
	testgit.WriteFile(t, repo, "b.go", "package a\n\n"+long)
	log := filepath.Join(t.TempDir(), "log")
	tm := start(t, repo, opts{width: 220, args: []string{
		"-scope", "branch", "-base", "main", "-layout", "split", "-wrap", "off", "-log", log,
	}})
	if s := tm.waitFor("vs main", "Changes (3)"); !sameLine(s, "return 1", "x := 2") {
		t.Errorf("-layout split does not show return 1 beside x := 2. The screen shows:\n%s", s)
	}
	tm.keys("f")
	if s := tm.waitFor("var long"); strings.Contains(s, "end\"") {
		t.Errorf("-wrap off wraps the long line. The screen shows:\n%s", s)
	}
	tm.keys("q")
	if err := tm.exited(); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(log); err != nil || len(b) == 0 {
		t.Errorf("the log has %d bytes (%v), want a log", len(b), err)
	}
}

func TestSplit(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{width: 220})
	tm.keys("|")
	tm.waitUntil(func(s string) bool { return sameLine(s, "return 1", "x := 2") },
		"show return 1 beside x := 2")
	// The box stays below its line when the pane gets too narrow for split.
	tm.click(" 4 ", 1)
	tm.waitFor("✎ a.go:4 (removed)")
	tm.resize(120, 40)
	tm.waitCursor("return 1")

	narrow := start(t, newRepo(t), opts{width: 120})
	narrow.keys("|")
	narrow.waitFor("too narrow for split")
}

func TestWrap(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	long := "var long = \"" + strings.Repeat("ab", 60) + "end\"\n"
	testgit.WriteFile(t, repo, "b.go", "package a\n\n"+long)
	tm := start(t, repo, opts{width: 120})
	tm.keys("f")
	tm.waitFor("end\"")
	tm.keys("w")
	tm.waitGone("end\"")
	// Each right arrow scrolls 8 columns, so 12 presses reach the end of
	// the line.
	tm.keys(slices.Repeat([]string{"right"}, 12)...)
	tm.waitFor("end\"")
	tm.wheelWith("end\"", 12, vt.MouseWheel{Button: vt.MouseWheelLeft})
	tm.waitGone("end\"")
	// Shift turns the wheel sideways.
	tm.wheelWith("var long", 12, vt.MouseWheel{Button: vt.MouseWheelDown, Mod: vt.ModShift})
	tm.waitFor("end\"")
	// The scroll stops at the end of the longest line.
	tm.keys(slices.Repeat([]string{"right"}, 12)...)
	tm.waitFor("end\"", "no more code to scroll to")
	tm.keys("left")
	tm.waitGone("end\"")
}

func column(s, text string) int {
	if x, _, ok := position(s, text); ok {
		return x
	}
	return -1
}

func TestFileList(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{})
	right := column(tm.waitFor("Changes (2)"), "Changes (2)")
	tm.keys("<")
	tm.waitUntil(func(s string) bool { return column(s, "Changes (2)") < right }, "widen the list")
	tm.keys(">", ">")
	tm.waitUntil(func(s string) bool { return column(s, "Changes (2)") > right }, "narrow the list")
	tm.keys("p")
	tm.waitUntil(func(s string) bool {
		_, y, ok := position(s, "Changes (2)")
		return ok && y > 10
	}, "show the list at the bottom")
	tm.keys("z")
	tm.waitGone("Changes (2)")
	tm.keys("tab") // moving the focus to a hidden list shows it
	tm.waitFor("Changes (2)")
}

func TestFileListDrag(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{})
	drag := func(line string, dx int) {
		x, y := tm.at(line)
		tm.dragCells(x, y, x+dx, y)
		tm.waitUntil(func(s string) bool { return column(s, line) == x+dx }, "move the line")
	}
	drag("│ Changes (2)", -10)
	drag("│ Changes (2)", 5)
	tm.keys("p", "p") // the list on the left
	drag("│ a.go  +2 -1", 10)

	tm = start(t, newRepo(t), opts{args: []string{"-config", `{"file_list": "bottom"}`}})
	for _, dy := range []int{-6, 3} {
		x, y := tm.at("───")
		tm.dragCells(x+5, y, x+5, y+dy)
		tm.waitUntil(func(s string) bool { return rowY(s, "───") == y+dy && rowY(s, "Changes (2)") == y+dy+1 },
			"move the line above the list")
	}
	tm.keys("p", "p") // the list at the top
	tm.waitUntil(func(s string) bool { return rowY(s, "Changes (2)") == 1 }, "show the list at the top")
	x, y := tm.at("───")
	tm.dragCells(x+5, y, x+5, y+2)
	tm.waitUntil(func(s string) bool { return rowY(s, "───") == y+2 }, "move the line below the list")
}

// A wide list leaves the code its room, and a list without room takes no
// focus.
func TestFileListRoom(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{width: 60, args: []string{"-config", `{"file_list_width": 40}`}})
	tm.waitUntil(func(s string) bool { return sameLine(s, "M a.go", "+2 -1") }, "show the counts of a.go")

	tm = start(t, newRepo(t), opts{height: 6, args: []string{"-config", `{"file_list": "bottom"}`}})
	tm.waitFor("a.go  +2 -1")
	tm.keys("tab")
	tm.waitFor("no room for the file list")
	tm.keys("j")
	tm.waitCursor("package a")
}

func TestKeys(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{})
	tm.keys("?")
	tm.waitFor("search files and code", "pick commits", "move list")
	tm.keys("esc")
	tm.waitGone("pick commits")

	// A narrow pane shows all the keys too, and ? stays on the last line.
	tm = start(t, newRepo(t), opts{width: 80})
	tm.waitFor("? all keys", "c comment")
	tm.keys("?")
	tm.waitFor("page up/down", "switch pane", "pick commits", "delete comment", "move list", "refresh", "quit")
	// Close floating help, then open the comment box which has its own keys.
	tm.keys("?", "]", "c")
	tm.waitFor("✎ a.go:4", "enter save", "esc cancel")
	tm.waitGone("pick commits")
}

// The last line names only the keys that work.
func TestBottomLine(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	tm := start(t, repo, opts{})
	bottom := func(has, lacks string) {
		t.Helper()
		tm.waitUntil(func(s string) bool {
			s = strings.TrimRight(s, "\n ")
			s = s[strings.LastIndexByte(s, '\n')+1:]
			return hasAll(s, "? all keys", has) && !strings.Contains(s, lacks)
		}, "name "+has+" and not "+lacks+" on the last line")
	}
	bottom("c comment", "side by side") // too narrow for it
	bottom("]/[ next/prev change", "send to agent")
	tm.keys("tab")
	bottom("tab go to the code", "c comment")
	tm.keys("tab", "2")
	bottom("c comment", "next/prev change")
	tm.keys("1")
	comment(tm, "hi")
	bottom("s send to agent", "go to the code")
	tm.keys("y")
	testgit.Git(t, repo, "stash", "-q")
	bottom("q quit", "comment")
}

// TestFind also checks that a pasted \r\n becomes a single space, and that
// the space around a paste is dropped.
func TestFind(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{})
	tm.keys("f", "ctrl+f")
	tm.typed("line 3")
	// "line 3" matches line 3 and lines 30 to 39.
	tm.waitUntil(func(s string) bool { return sameLine(s, "find line 3", " 11") },
		"count 11 lines")
	tm.keys("enter")
	tm.waitCursor("line 3")
	tm.keys("esc")
	tm.waitGone("find line 3")
	tm.keys("ctrl+f")
	tm.paste("\tline\r\n3\r\n")
	tm.waitUntil(func(s string) bool { return sameLine(s, "find line 3", "1/11") },
		"count 11 lines for the pasted query")
}

func TestFindInFiles(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{})
	tm.keys("2")
	tm.waitFor("Files (6)")
	tm.click("long.txt", 1)
	tm.waitFor("line 37")
	tm.keys("ctrl+f")
	tm.typed("line 3")
	tm.keys("enter")
	tm.waitCursor("line 3")
	tm.keys("esc")
	tm.waitGone("find line 3")
	tm.click("README.md", 1)
	tm.keys("m")
	tm.waitGone("# Title")
	tm.keys("ctrl+f")
	tm.typed("text")
	tm.keys("enter")
	tm.waitCursor("Some text.")
}

// TestFindMatches checks that find goes to each match on a cut line, reads a
// tab as the space that the find bar shows, and finds words that the wrap of
// rendered Markdown splits.
func TestFindMatches(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	testgit.WriteFile(t, repo, "a.go", "x\nkey\tone"+strings.Repeat("w", 300)+"key\ttwo\n")
	testgit.WriteFile(t, repo, "README.md", "# Title\n\n"+strings.ReplaceAll(numbered("word", 10, 60), "\n", " ")+"\n")
	tm := start(t, repo, opts{args: []string{"-wrap", "off"}})
	tm.waitFor("Changes (3)", "README.md  +1 -1")
	tm.keys("m")
	tm.waitGone("# Title")
	tm.keys("ctrl+f")
	tm.paste(numbered("word", 20, 39)) // more than one row
	tm.keys("enter")
	tm.waitUntil(func(s string) bool { return sameLine(s, "find", "1/1") }, "count the words across the wrap")
	tm.keys("esc")
	tm.waitGone("find ")

	tm.keys("f", "tab", "ctrl+f")
	tm.paste("key\to") // the bar drops only the space around a paste
	tm.waitUntil(func(s string) bool { return sameLine(s, "find key o", " 1") }, "count one match")
	tm.keys("bs")
	tm.keys("enter")
	tm.waitUntil(func(s string) bool { return sameLine(s, "find key", "1/2") }, "count two matches")
	tm.waitCursor("key    one")
	tm.keys("enter")
	tm.waitFor("2/2", "key    two")
	tm.keys("enter")
	tm.waitFor("1/2", "key    one")
	tm.keys("esc")
	tm.waitGone("find key")
	tm.keys("k")
	tm.waitCursor("x")

	// Esc without a step goes back to the file list.
	tm.keys("tab", "ctrl+f")
	tm.waitFor("Find in file…")
	tm.keys("esc")
	tm.waitGone("Find in file…")
	tm.keys("j")
	tm.waitFor("long.txt  +2 -2")
}

// TestFindNothing checks that ctrl+f opens the find bar on a binary file.
// Otherwise the typed text runs commands such as t.
func TestFindNothing(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	testgit.WriteFile(t, repo, "bin.dat", "a\x00b\n")
	tm := start(t, repo, opts{})
	tm.keys("f")
	tm.waitFor("bin.dat  binary")
	tm.keys("ctrl+f")
	tm.typed("test")
	tm.waitUntil(func(s string) bool { return sameLine(s, "find test", "nothing to find here") },
		"the query in the find bar with a note")
}

// TestBranchNoCommits also checks that a long error keeps its indent on
// every line when it wraps.
func TestBranchNoCommits(t *testing.T) {
	t.Parallel()
	repo := filepath.Join(t.TempDir(), "repo")
	testgit.InitRepo(t, repo)
	testgit.WriteFile(t, repo, "a.txt", "a\n")
	tm := start(t, repo, opts{args: []string{"-scope", "branch"}})
	tm.waitFor("no commits yet")
	tm.waitGone("merge-base")

	tm = start(t, newRepo(t), opts{width: 50, args: []string{"-scope", "branch", "-base", "nosuchbranch"}})
	s := tm.waitFor("no merge base with")
	_, y, _ := position(s, "no merge base with")
	ls := strings.Split(s, "\n")
	if len(ls) <= y+1 || !strings.HasPrefix(ls[y+1], "  ") || strings.TrimSpace(ls[y+1]) == "" {
		t.Errorf("the error does not wrap with its indent. The screen shows:\n%s", s)
	}
}

func TestSettings(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{width: 220, args: []string{
		"-config",
		`{"layout": "split", "diff_signs": true, "file_list": "left",` +
			` "file_list_width": 50, "default_scope": "branch",` +
			` "keybindings": {"next-file": ["x"]}}`,
	}})
	s := tm.waitFor("vs main", "4 -     return 1", "4 +     x := 2", "x/F next/prev file")
	if !sameLine(s, "return 1", "x := 2") {
		t.Errorf("the screen does not show the old and the new line side by side. It shows:\n%s", s)
	}
	if c := column(s, "Changes (3)"); c < 0 || c > 5 {
		t.Errorf("the list starts at column %d, want it at the left", c)
	}
	if ls := lines(s, "M a.go"); len(ls) == 0 || column(ls[0], "│") < 48 || column(ls[0], "│") > 52 {
		t.Errorf("the list rows %q, want a width of 50", ls)
	}
	tm.keys("x")
	tm.waitFor("var B = 2")
}

func TestReviewPrefix(t *testing.T) {
	t.Parallel()
	bin := clipboard(t)
	tm := start(t, newRepo(t), opts{path: bin, env: clipEnv, args: []string{
		"-config",
		`{"review_prefix": "Please fix:"}`,
	}})
	comment(tm, "hi")
	tm.keys("y")
	waitFile(t, filepath.Join(bin, "clip"), "the review after \"Please fix:\"", func(s string) bool {
		return s == "Please fix:\n\n"+review
	})
}

func TestTinyScreen(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{width: 40, height: 8})
	tm.keys("f", "j", "2", "/")
	tm.waitFor("›")
	tm.keys("esc")
	tm.waitGone("›")
	tm.keys("?")
	tm.waitFor("Keys & actions")
	tm.keys("esc")
	tm.waitGone("Keys & actions")
	tm.keys("1")
	tm.waitFor("1 Changes")
}

func TestHostileText(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	testgit.WriteFile(t, repo, "evil.txt", "a\x1b[2Jb\x1b]0;title\x07c\n")
	tm := start(t, repo, opts{})
	tm.keys("f")
	tm.waitFor("a␛[2Jb␛]0;title␇c")
}

func TestTinyStackedNavigator(t *testing.T) {
	t.Parallel()
	for _, pos := range []string{"top", "bottom"} {
		t.Run(pos, func(t *testing.T) {
			t.Parallel()
			const width = 60
			tm := start(t, newRepo(t), opts{width: width, height: 6, args: []string{
				"-config", `{"file_list": "` + pos + `"}`,
			}})
			s := tm.waitFor("a.go", "package a")
			if strings.Contains(s, "Changes (2)") {
				t.Errorf("the list shows with no rows for it:\n%s", s)
			}
			for i, l := range strings.Split(s, "\n") {
				if w := ansi.StringWidth(l); w > width {
					t.Errorf("line %d is %d columns wide, want %d or less: %q", i, w, width, l)
				}
			}
		})
	}
}

func TestSkippedCounts(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	testgit.WriteFile(t, repo, "bin.dat", "a\x00b\n")
	testgit.WriteFile(t, repo, "huge.txt", strings.Repeat("x\n", 60_000))
	tm := start(t, repo, opts{})
	tm.waitUntil(func(s string) bool {
		return sameLine(s, "bin.dat", "binary") && sameLine(s, "huge.txt", "too large")
	}, "show binary and too large in the list")
}

func TestEmptyFile(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	testgit.WriteFile(t, repo, "empty.txt", "")
	tm := start(t, repo, opts{})
	tm.waitUntil(func(s string) bool { return sameLine(s, "A empty.txt", "+0 -0") }, "list empty.txt with +0 -0")
	tm.keys("f")
	tm.waitFor("empty.txt  +0 -0", "no change to the content")

	if err := os.Chmod(filepath.Join(repo, "README.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	tm.click("M README.md", 1)
	tm.waitFor("mode changed from 100644 to 100755, no change to the content")
}
