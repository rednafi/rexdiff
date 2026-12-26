package test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rednafi/rexdiff/internal/testgit"
)

func TestFilesTab(t *testing.T) {
	tm := start(t, newRepo(t), opts{})
	tm.keys("2")
	tm.waitFor("Files (6)", "docs/guide.txt", "▸ out/", "long.txt")
	tm.keys("tab", "j", "right")
	tm.waitFor("▾ out/", "build.log")
	tm.keys("left")
	tm.waitFor("▸ out/")
	tm.waitGone("build.log")
	tm.keys("j", "j")
	tm.waitFor("# Title")
	tm.keys("m")
	tm.waitGone("# Title")
	tm.waitFor("Title", "Some text.")
}

func TestFilesTabDeleted(t *testing.T) {
	repo := newRepo(t)
	if err := os.Remove(filepath.Join(repo, "docs", "guide.txt")); err != nil {
		t.Fatal(err)
	}
	tm := start(t, repo, opts{})
	tm.waitFor("D docs/guide.txt")
	tm.keys("2")
	tm.waitFor("Files (5)", "long.txt")
	tm.waitGone("guide.txt")
}

// The Files tab opens on a file, and keeps it when its directory closes.
func TestFilesTabDirectories(t *testing.T) {
	repo := newRepo(t)
	testgit.Git(t, repo, "rm", "-qrf", ".")
	if err := os.RemoveAll(filepath.Join(repo, "out")); err != nil {
		t.Fatal(err)
	}
	testgit.Git(t, repo, "commit", "-qm", "empty")
	testgit.WriteFile(t, repo, ".git/info/exclude", "bin/\n")
	testgit.WriteFile(t, repo, "bin/sub/a.o", "object a\n")
	testgit.WriteFile(t, repo, "bin/sub/b.o", "b\x00\n")
	testgit.WriteFile(t, repo, "src/a.txt", "text a\n")
	testgit.WriteFile(t, repo, "src/b.txt", "text b\n")
	testgit.InitRepo(t, filepath.Join(repo, "nested"))
	testgit.WriteFile(t, repo, "nested/inner.txt", "inner\n")
	testgit.Git(t, filepath.Join(repo, "nested"), "add", ".")
	testgit.Git(t, filepath.Join(repo, "nested"), "commit", "-qm", "inner")
	bin := tools(t, map[string]string{"code": `printf '%s\n' "$@" > "${0%/*}/code"` + "\n"})

	tm := start(t, repo, opts{path: bin, env: []string{"EDITOR=code"}})
	tm.keys("2")
	tm.waitFor("▸ bin/", "▸ nested/", "▸ src/", "text a")
	tm.click("▸ nested/", 1)
	tm.waitFor("▾ nested/", "inner.txt")
	tm.waitGone(".git/")
	tm.click("▸ bin/", 1)
	tm.click("▸ sub/", 1)
	tm.click("b.o", 1)
	tm.waitFor("binary file")
	tm.keys("e")
	waitFile(t, filepath.Join(bin, "code"), "b.o", func(s string) bool { return strings.Contains(s, "bin/sub/b.o") })
	tm.click("a.o", 1)
	tm.waitFor("object a")
	tm.click("▾ sub/", 1)
	tm.waitGone("b.o")
	testgit.WriteFile(t, repo, "bin/new.o", "new\n") // shows after the next list of the files
	tm.waitFor("new.o", "bin/sub/a.o", "object a")
}

func TestInvisibleNames(t *testing.T) {
	repo := newRepo(t)
	testgit.WriteFile(t, repo, "zero\u200bwidth.txt", "a\n")
	testgit.WriteFile(t, repo, "\ufeffbom.txt", "b\n")
	testgit.WriteFile(t, repo, "evil\u202etxt.exe", "c\n")
	tm := start(t, repo, opts{})
	tm.waitFor(`"zero\u200bwidth.txt"`, `"\ufeffbom.txt"`, `"evil\u202etxt.exe"`)
}

func TestMarkdownSetting(t *testing.T) {
	repo := newRepo(t)
	testgit.WriteFile(t, repo, "README.md", "# Title\n\nGone.\n\nSome text.\n\n<!-- a -->\n")
	testgit.Git(t, repo, "commit", "-qam", "readme")
	testgit.WriteFile(t, repo, "README.md",
		"# Title\n\nSome text.\n\n<!-- b -->\n\nNew text\non\nthree lines.\n")
	bin := clipboard(t)
	tm := start(t, repo, opts{path: bin, env: clipEnv, args: []string{
		"-config", `{"markdown_view": "rendered"}`,
	}})
	tm.keys("2", "tab", "j", "j", "j")
	tm.waitFor("Some text.")
	tm.waitGone("# Title")
	tm.keys("1", "tab")
	tm.waitFor("Some text.")
	tm.waitUntil(func(s string) bool {
		return sameLine(s, "▎", "New text on three lines.") && !sameLine(s, "▎", "Some text.") &&
			sameLine(s, "▎", "− 1 line removed") &&
			sameLine(s, "▎", "⚠ 1 changed line doesn't render · m to see")
	}, "mark the changed blocks, the removed block, and the changed comment")
	tm.keys(":", "8", "enter")
	tm.waitCursor("New text on three lines.")
	tm.keys("c")
	tm.typed("hi")
	tm.keys("enter")
	tm.waitFor("💬 hi")
	tm.keys("y")
	waitFile(t, filepath.Join(bin, "clip"), "the three new lines of README.md with their location", func(s string) bool {
		return s == "README.md:7-9\n+New text\n+on\n+three lines.\nhi"
	})
	tm.drag("Some", "text.")
	waitFile(t, filepath.Join(bin, "clip"), `"Some t"`, func(s string) bool { return s == "Some t" })
	tm.keys("m", ":", "8", "enter")
	tm.waitCursor("on")
	tm.keys("c")
	tm.typed("x")
	tm.keys("enter")
	tm.waitFor("💬 x")
	tm.keys("m", ":", "0", "enter")
	tm.waitCursor("Title")
	tm.keys("n")
	tm.waitCursor("New text on three lines.")
}

// TestMarkdownHunks checks that ] and [ do not get stuck at the marker of
// a removed block.
func TestMarkdownHunks(t *testing.T) {
	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	testgit.InitRepo(t, repo)
	var old, cur strings.Builder
	for n := 1; n <= 30; n++ {
		fmt.Fprintf(&old, "## Section %d\n\nParagraph %d text.\n\n", n, n)
		if n == 25 {
			fmt.Fprintf(&cur, "## Section %d\n\n", n)
			continue
		}
		word := "text"
		if n == 5 || n == 20 || n == 27 {
			word = "CHANGED"
		}
		fmt.Fprintf(&cur, "## Section %d\n\nParagraph %d %s.\n\n", n, n, word)
	}
	testgit.WriteFile(t, repo, "doc.md", old.String())
	testgit.Git(t, repo, "add", "doc.md")
	testgit.Git(t, repo, "commit", "-qm", "doc")
	testgit.WriteFile(t, repo, "doc.md", cur.String())
	tm := start(t, repo, opts{width: 120, height: 20, args: []string{
		"-config", `{"markdown_view": "rendered"}`,
	}})
	tm.waitFor("Section 1")
	stops := []string{"Paragraph 5 CHANGED", "Paragraph 20 CHANGED", "1 line removed", "Paragraph 27 CHANGED"}
	for _, s := range stops {
		tm.keys("]")
		tm.waitCursor(s)
	}
	for _, s := range slices.Backward(stops[:3]) {
		tm.keys("[")
		tm.waitCursor(s)
	}
}

func TestSearch(t *testing.T) {
	tm := start(t, newRepo(t), opts{})
	tm.keys("/")
	tm.typed("long")
	tm.waitFor("files 1", "▶ long.txt", "preview · long.txt", "first")
	tm.wheel("line 5", 1)
	tm.waitGone("first")
	tm.keys("enter")
	tm.waitGone("preview ·")
	tm.waitFor("first", "⋯ 32 unmodified lines")

	tm.keys("/", "tab")
	tm.typed("line 7")
	tm.waitFor("code 1", "7: line 7", "▶   7  line 7")
	tm.keys("enter")
	tm.waitCursor("line 7")
}

func TestLiveReload(t *testing.T) {
	repo := newRepo(t)
	tm := start(t, repo, opts{})
	tm.waitFor("Changes (2)")
	testgit.WriteFile(t, repo, "new/c.go", "package c\n")
	tm.waitFor("Changes (3)", "c.go")
	testgit.WriteFile(t, repo, "a.go", "package a\n\nfunc A() int { return 3 }\n")
	tm.waitFor("return 3 }")
	if err := os.Remove(filepath.Join(repo, "new", "c.go")); err != nil {
		t.Fatal(err)
	}
	tm.waitFor("Changes (2)")
}

// TestRemoveAfterRefresh checks that the Changes tab drops a file that r
// showed and that went before the next watcher check.
func TestRemoveAfterRefresh(t *testing.T) {
	repo := newRepo(t)
	log := filepath.Join(t.TempDir(), "log")
	tm := start(t, repo, opts{args: []string{"-log", log}})
	tm.waitFor("Changes (2)")
	// After the first check, a check reports only what changed since the
	// last one.
	waitFile(t, log, "a watcher check", func(s string) bool { return strings.Contains(s, "msg=watch") })
	testgit.WriteFile(t, repo, "fresh.txt", "fresh\n")
	tm.keys("r")
	tm.waitFor("Changes (3)", "fresh.txt")
	if err := os.Remove(filepath.Join(repo, "fresh.txt")); err != nil {
		t.Fatal(err)
	}
	tm.waitFor("Changes (2)")
}

func TestReloadStorm(t *testing.T) {
	repo := newRepo(t)
	tm := start(t, repo, opts{})
	tm.waitFor("Changes (2)")
	for i := 1; i <= 200; i++ {
		testgit.WriteFile(t, repo, "a.go", fmt.Sprintf("package a\n\nfunc A() int { return %d }\n", i))
		testgit.WriteFile(t, repo, fmt.Sprintf("storm/%d.go", i%10), fmt.Sprintf("package storm // %d\n", i))
	}
	tm.waitFor("return 200 }", "Changes (12)")
}

func TestLastTurn(t *testing.T) {
	repo := newRepo(t)
	rex := newRex(t, repo)
	log := filepath.Join(t.TempDir(), "log")
	tm := start(t, repo, opts{rex: rex, args: []string{"-log", log}})
	tm.keys("t")
	// rexdiff follows agent states only after it has listed the agents once.
	tm.waitFor("waiting for the first turn", "send → 1 agent")
	rex.setState(t, "working")
	waitFile(t, log, "a turn start message", func(s string) bool { return strings.Contains(s, "msg=\"turn start\"") })
	testgit.WriteFile(t, repo, "turn.go", "package a\n")
	rex.setState(t, "idle")
	tm.waitFor("Changes (1)", "turn.go", "pi")
}

// TestTurnRaced checks a write just before a turn starts. The snapshot
// can include that write, so the last-turn scope reports it.
func TestTurnRaced(t *testing.T) {
	repo := newRepo(t)
	rex := newRex(t, repo)
	tm := start(t, repo, opts{rex: rex})
	tm.keys("t")
	tm.waitFor("waiting for the first turn", "send → 1 agent")
	testgit.WriteFile(t, repo, "turn.go", "package a\n")
	rex.setState(t, "working")
	tm.waitFor("the last turn started before rexdiff could snapshot it")
}

func TestPR(t *testing.T) {
	repo := newRepo(t)
	testgit.Git(t, repo, "remote", "add", "origin", "https://github.com/o/r.git")
	created := time.Now().Add(-3 * time.Hour).UTC().Format(time.RFC3339)
	bin := tools(t, map[string]string{
		"gh": `cat <<EOF
{"number": 7, "title": "Add b$(cat "${0%/*}/suffix" 2>/dev/null)", "state": "OPEN", "isDraft": false,
 "url": "${PR_URL:-https://github.com/o/r/pull/7}", "body": "The body of the PR. See [the docs](https://example.com/docs).",
 "author": {"login": "ann"}, "headRefName": "feat", "baseRefName": "main",
 "comments": [{"author": {"login": "bob"}, "body": "Looks good.\n\n<details><summary>The  logs</summary>\n\nA hidden line.\n\n<details><summary>Inner</summary>\n\nDeep.\n\n</details>\n\nAfter inner.\n\n</details>",
   "createdAt": "` + created + `"}],
 "statusCheckRollup": [{"name": "test", "conclusion": "SUCCESS"},
   {"name": "lint", "conclusion": "FAILURE"}]}
EOF
`,
		"opener": `printf '%s\n' "$@" > "${0%/*}/opened"` + "\n",
	})
	config := []string{"-config", `{"url_opener": "opener"}`}
	tm := start(t, repo, opts{path: bin, args: config})
	tm.keys("3")
	s := tm.waitFor("Add b #7", "● open", "feat → main", "by ann",
		"checks: ✓ 1  ✗ 1", "✗ lint", "The body of the PR.", "bob  3h",
		"Looks good.", "▸ The logs")
	if strings.Contains(s, "A hidden line.") || strings.Contains(s, "After inner.") {
		t.Errorf("a closed details block shows its body. The screen shows:\n%s", s)
	}
	tm.keys("right")
	tm.waitFor("▾ The logs", "A hidden line.", "▾ Inner", "Deep.", "After inner.")
	tm.keys("left")
	tm.waitFor("▸ The logs")
	tm.waitGone("A hidden line.")
	tm.keys("u", "b", "t", "g", "B", "o")
	if s := tm.waitFor("opened PR in browser"); !strings.Contains(s, "Add b #7") {
		t.Errorf("a key of a scope leaves the PR tab. The screen shows:\n%s", s)
	}
	waitFile(t, filepath.Join(bin, "opened"), "the pull request URL", func(s string) bool {
		return s == "https://github.com/o/r/pull/7\n"
	})
	tm.click("the docs", 1)
	tm.waitFor("opened link in browser")
	waitFile(t, filepath.Join(bin, "opened"), "the docs URL", func(s string) bool {
		return s == "https://example.com/docs\n"
	})

	repo = newRepo(t)
	testgit.Git(t, repo, "remote", "add", "origin", "https://github.com/o/r.git")
	tm = start(t, repo, opts{path: bin, args: config, env: []string{"PR_URL=file:///etc/passwd"}})
	tm.keys("3")
	tm.waitFor("Add b #7")
	tm.keys("o")
	tm.waitFor("open failed: unsupported link scheme")
	if err := os.WriteFile(filepath.Join(bin, "suffix"), []byte(" again"), 0o600); err != nil {
		t.Fatal(err)
	}
	tm.keys("r")
	tm.waitFor("Add b again #7")
}

func TestNoPR(t *testing.T) {
	tm := start(t, newRepo(t), opts{})
	tm.keys("3")
	tm.waitFor("no git remote")

	repo := newRepo(t)
	testgit.Git(t, repo, "remote", "add", "origin", "https://github.com/o/r.git")
	// The PATH holds only git, because /usr/bin can contain gh.
	bin := t.TempDir()
	testgit.LinkGit(t, bin)
	tm = start(t, repo, opts{env: []string{"PATH=" + bin}})
	tm.keys("3")
	tm.waitFor("gh is not installed")
}

// The PR tab has no file list, so the keys of the list must not change it
// for the other tabs, where the user sees that only later.
func TestPRTabKeepsList(t *testing.T) {
	tm := start(t, newRepo(t), opts{})
	tm.waitFor("long.txt")
	before := tm.waitFor("Changes (2)")
	tm.keys("3")
	tm.waitUntil(func(s string) bool { return !strings.Contains(s, "Changes (2)") }, "hide the list")
	tm.keys("tab", "p", "<", "<", "1")
	// The last line still says why the last key did nothing.
	body := func(s string) string { return s[:strings.LastIndexByte(strings.TrimRight(s, "\n"), '\n')] }
	if after := tm.waitFor("Changes (2)"); body(after) != body(before) {
		t.Errorf("after tab, p and < on the PR tab, the Changes tab shows:\n%s\nwant:\n%s", after, before)
	}
}

// TestKeysAnswer presses each key where it could have nothing to do. The
// screen must change, because a silent key looks broken. The start and the
// end of a list are the exceptions, and so are 1, 2 and 3 on their own tab.
func TestKeysAnswer(t *testing.T) {
	all := []string{
		"tab", "u", "b", "t", "g", "B", "G", "w", "m", "|", "p", "z", "<", ">", "v", "c", "e", "E",
		"d", "n", "N", "l", "/", "ctrl+f", ":", "?", "s", "S", "y", "Y", "o", "r", "]", "[", "f",
		"left", "right", "U", "q", "Q",
	}
	for _, state := range []struct {
		name  string
		keys  []string
		shows string
		skip  []string
	}{
		{"changes", []string{"]"}, "▶ 4", []string{"u", "["}},
		{"list", []string{"]", "tab"}, "▎M a.go", []string{"u", "["}},
		{"selection", []string{"]", "v"}, "esc clear", nil},
		{"files", []string{"2"}, "Files (6)", nil},
		// Find has no text there, and no block is folded.
		{"pr", []string{"3"}, "no git remote", []string{"ctrl+f", "left", "right"}},
	} {
		for _, k := range all {
			if slices.Contains(state.skip, k) {
				continue
			}
			t.Run(state.name+" "+k, func(t *testing.T) {
				t.Parallel()
				tm := start(t, newRepo(t), opts{})
				tm.waitFor("Changes (2)")
				tm.keys(state.keys...)
				before := tm.waitFor(state.shows)
				tm.keys(k)
				if k == "q" || k == "Q" {
					if err := tm.exited(); err != nil {
						t.Errorf("%s exits with %v, want no error", k, err)
					}
					return
				}
				tm.waitUntil(func(s string) bool { return s != before }, "answer "+k)
			})
		}
	}
}

func TestKeyHints(t *testing.T) {
	for _, c := range []struct {
		name string
		keys []string
		want string
	}{
		{"sideways with wrap", []string{"]", "right"}, "press w to turn off wrap and scroll sideways"},
		{"next change in Files", []string{"2", "]"}, "press 1 for the changes"},
		{"next change with a selection", []string{"]", "v", "]"}, "esc clears the selection first"},
		{"next file on the PR tab", []string{"3", "f"}, "no file list here"},
		{"select from the list", []string{"tab", "v"}, "press tab to go to the code"},
		{"update with none", []string{"U"}, "no new version to install"},
		{"next file at the last one", []string{"f", "f"}, "no more files"},
		{"change before the first one", []string{"["}, "no more changes"},
		{"scope that shows", []string{"u"}, "already showing uncommitted"},
		{"only comment", []string{"]", "c", "x", "enter", "n"}, "no more comments here"},
	} {
		t.Run(c.name, func(t *testing.T) {
			tm := start(t, newRepo(t), opts{})
			tm.waitFor("Changes (2)")
			tm.keys(c.keys...)
			tm.waitFor(c.want)
		})
	}
}

// Going to a line moves the focus to it, so that c comments there.
func TestGotoLineFromList(t *testing.T) {
	tm := start(t, newRepo(t), opts{})
	tm.waitFor("Changes (2)")
	tm.keys("tab", ":", "3", "enter")
	tm.waitCursor("func A")
	tm.keys("c")
	tm.waitFor("✎ a.go:3")
	tm.keys("esc")
	tm.waitGone("✎")
	tm.keys(":")
	tm.waitFor("go to line")
	tm.paste("a.go:5:12: missing return\n")
	tm.waitFor("› 5 ")
}

func TestHomeEnd(t *testing.T) {
	tm := start(t, newRepo(t), opts{})
	tm.waitFor("Changes (2)")
	tm.keys("f", "end")
	tm.waitUntil(func(s string) bool { return cursorOn(s, "last") }, "go to the last line")
	tm.keys("home")
	tm.waitUntil(func(s string) bool { return cursorOn(s, "@@") }, "go to the first line")
	tm.keys("tab", "home")
	tm.waitFor("a.go  +2 -1")
	tm.keys("end")
	tm.waitFor("long.txt  +2 -2")
}

func cursorOn(s, text string) bool {
	for l := range strings.SplitSeq(s, "\n") {
		if strings.HasPrefix(l, "▶") {
			return strings.Contains(l, text)
		}
	}
	return false
}

// A stray Esc must not lose the text of a comment, and c must still open an
// empty box.
func TestCanceledCommentComesBack(t *testing.T) {
	tm := start(t, newRepo(t), opts{})
	tm.keys("]", "c")
	tm.typed("careful")
	tm.waitFor("careful")
	tm.keys("esc")
	tm.waitFor("not saved: ↑ in an empty comment box brings the text back")
	tm.keys("c")
	tm.waitFor("enter save")
	if s := tm.screen(); strings.Contains(s, "careful") {
		t.Errorf("a new box shows the canceled text:\n%s", s)
	}
	tm.keys("up")
	tm.waitCursorAfter("careful")
	tm.typed(" note")
	tm.keys("enter")
	tm.waitFor("💬 careful note")
}

// The list keeps the focus when the PR tab opens, but tab does nothing there.
func TestCommentKeyWithListFocus(t *testing.T) {
	tm := start(t, newRepo(t), opts{})
	tm.waitFor("Changes (2)")
	tm.keys("tab", "c")
	tm.waitFor("press tab to go to the code")
	tm.keys("3")
	tm.waitFor("no git remote")
	tm.keys("c")
	tm.waitFor("no line to comment on here")
}
