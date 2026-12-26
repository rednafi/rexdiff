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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
	repo := newRepo(t)
	testgit.WriteFile(t, repo, "zero\u200bwidth.txt", "a\n")
	testgit.WriteFile(t, repo, "\ufeffbom.txt", "b\n")
	testgit.WriteFile(t, repo, "evil\u202etxt.exe", "c\n")
	tm := start(t, repo, opts{})
	tm.waitFor(`"zero\u200bwidth.txt"`, `"\ufeffbom.txt"`, `"evil\u202etxt.exe"`)
}

func TestMarkdownSetting(t *testing.T) {
	t.Parallel()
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
	tm.drag("⚠", "1 changed")
	waitFile(t, filepath.Join(bin, "clip"), `"⚠ 1"`, func(s string) bool { return s == "⚠ 1" })
	tm.keys("[", "[")
	tm.waitCursor("1 line removed")
	tm.keys("c")
	tm.waitFor("✎ README.md:3 (removed)")
	tm.typed("why")
	tm.keys("enter")
	tm.waitFor("💬 why")
	tm.keys("y")
	waitFile(t, filepath.Join(bin, "clip"), "the removed line with its location", func(s string) bool {
		return s == "README.md:3 (removed)\n-Gone.\nwhy"
	})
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
	t.Parallel()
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

// TestMarkdownPlace checks that m keeps the line in a part that the diff
// folds, and in removed lines.
func TestMarkdownPlace(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	const gone = "gone 1\ngone 2\ngone 3\n\n"
	text := "# Title\n\n" + gone + "Kept.\n" + numbered("\nPara", 1, 60)
	testgit.WriteFile(t, repo, "README.md", text)
	testgit.Git(t, repo, "commit", "-qam", "readme")
	tm := start(t, repo, opts{height: 20, args: rendered})
	testgit.WriteFile(t, repo, "README.md", strings.Replace(text, gone, "", 1))
	tm.waitFor("Para 1")
	tm.keys(":", "8", "3", "enter")
	tm.waitCursor("Para 40")
	tm.keys("m")
	tm.waitUntil(func(s string) bool { return sameLine(s, "▶", "83", "Para 40") }, "show the source of the line")
	tm.keys("m")
	tm.waitUntil(func(s string) bool { return sameLine(s, "▶", "Para 40") && !strings.Contains(s, "83") },
		"go back to the line")
	tm.keys("[")
	tm.waitCursor("3 lines removed")
	tm.keys("m")
	tm.waitCursor("gone 1")
	tm.keys("j")
	tm.waitCursor("gone 2")
	tm.keys("m")
	tm.waitCursor("3 lines removed")
}

// TestMarkdownBlocks checks blocks whose start or end is easy to get wrong.
func TestMarkdownBlocks(t *testing.T) {
	t.Parallel()
	bin := clipboard(t)
	text := "---\ntitle: x\n\ntags: y\n---\n\n" +
		"````md\n```go\nx := 1\n\n*code*\n```\n````\n\n" +
		"Text[^1] here.\n\n[^1]: The note.\n\n- one\n- two\n\n⚠️ Warning: 👩‍👧 read.\n"
	tm := start(t, markdownRepo(t, text), opts{path: bin, env: clipEnv, args: rendered})
	s := tm.waitFor("title: x", "tags: y", "*code*", "Text[^1] here.", "read.")
	if hasAny(s, "---\n", "## title", "----") {
		t.Errorf("the front matter shows as a rule and a heading. The screen shows:\n%s", s)
	}
	if n := strings.Count(s, "The note."); n != 1 {
		t.Errorf("the footnote shows %d times, want 1. The screen shows:\n%s", n, s)
	}
	clip := filepath.Join(bin, "clip")
	tm.drag("• one", "two")
	waitFile(t, clip, "the list without the change bar", func(s string) bool { return s == "• one\n  • t" })
	tm.click("arning", 2)
	waitFile(t, clip, `"Warning"`, func(s string) bool { return s == "Warning" })
	tm.drag("Warning", "👩‍👧")
	waitFile(t, clip, "the text with the whole emoji", func(s string) bool { return s == "Warning: 👩‍👧" })
}

// TestMarkdownNothing checks that m still shows the source of a file that
// renders to nothing.
func TestMarkdownNothing(t *testing.T) {
	t.Parallel()
	tm := start(t, markdownRepo(t, "<!-- a -->\n"), opts{args: rendered})
	tm.waitFor("doesn't render · m to see")
	tm.keys("m")
	tm.waitFor("<!-- a -->")
	tm.keys("m")
	tm.waitFor("nothing here renders")
}

func TestMarkdownRename(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	testgit.Git(t, repo, "checkout", "--", ".")
	testgit.Git(t, repo, "mv", "README.md", "GUIDE.md")
	tm := start(t, repo, opts{})
	tm.waitFor("renamed from README.md, no change to the content")
	tm.keys("m")
	tm.waitFor("no Markdown to render here")
}

// TestMarkdownNarrow checks a click below a note that is wider than the
// pane.
func TestMarkdownNarrow(t *testing.T) {
	t.Parallel()
	text := "<!-- a -->\n\n[docs](https://e.co/d)\n"
	bin := tools(t, map[string]string{"opener": `printf '%s' "$1" > "${0%/*}/opened"` + "\n"})
	tm := start(t, markdownRepo(t, text), opts{path: bin, width: 40, args: []string{
		"-config", `{"markdown_view": "rendered", "url_opener": "opener"}`,
	}})
	tm.waitFor("⚠ 1 changed line")
	tm.click("docs", 1)
	waitFile(t, filepath.Join(bin, "opened"), "the docs URL", func(s string) bool { return s == "https://e.co/d" })
}

func TestSearch(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	tm := start(t, repo, opts{})
	tm.keys("/")
	tm.typed("long")
	tm.waitFor("files 1", "▶ long.txt", "preview · long.txt", "first")
	tm.wheel("line 5", 1)
	tm.waitGone("first")
	tm.keys("enter")
	tm.waitGone("preview ·")
	tm.waitFor("first", "⋯ 32 unmodified lines")

	tm.keys("/", "tab")
	tm.typed("7")
	tm.keys("home")
	tm.paste("  line\n")
	tm.typed(" ")
	tm.waitFor("› line 7", "code 1", "7: line 7", "▶   7  line 7")
	tm.keys("enter")
	tm.waitCursor("line 7")

	write(t, filepath.Join(repo, "later.txt"), "x\n")
	tm.keys("/")
	tm.typed("later")
	tm.waitFor("▶ later.txt")
}

func TestSearchMore(t *testing.T) {
	t.Parallel()
	tm := start(t, newManyFiles(t), opts{})
	tm.keys("/")
	tm.waitFor("files 60")
	tm.keys("end")
	tm.waitCursor("f49.txt")
	tm.waitFor("… more")
}

// TestLongRows checks that a row of a list that is too long keeps what tells
// it apart from the others.
func TestLongRows(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	deep := strings.Repeat("directory/", 8) + "handler.go"
	testgit.WriteFile(t, repo, deep, "x\n"+strings.Repeat("w", 200)+"\tneedle here\n")
	testgit.Git(t, repo, "add", deep)
	testgit.Git(t, repo, "commit", "-qm", strings.Repeat("a long subject ", 8))
	tm := start(t, repo, opts{width: 70})
	tm.keys("/")
	tm.typed("handler")
	tm.waitCursor("directory/handler.go")
	tm.keys("ctrl+u", "tab")
	tm.typed("needle")
	tm.waitUntil(func(s string) bool {
		shown := lines(s, "needle here")
		return len(shown) == 2 && sameLine(s, "▶     2: …www", "w    needle here")
	}, "show the match in the list and in the preview")
	tm.keys("enter")
	tm.waitFor("handler.go")
	tm.keys("c")
	tm.typed("say why")
	tm.keys("enter", "l")
	tm.waitCursor("directory/handler.go:2  say why")
	tm.keys("esc")
	tm.waitGone("Comments (")
	tm.keys("G")
	tm.waitCursor("a long subject")
	tm.keys("v")
	tm.waitUntil(func(s string) bool { return sameLine(s, "a long subject", "range start") }, "mark the start of the range")
}

func TestLiveReload(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	tm.click("▸ The logs", 1)
	tm.waitFor("▾ The logs", "A hidden line.", "▸ Inner")
	tm.click("▸ Inner", 1)
	tm.waitFor("Deep.", "A hidden line.")
	tm.click("▾ The logs", 1)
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
	testgit.Script(t, bin, "gh", "echo offline >&2; exit 1\n")
	tm.keys("r")
	tm.waitFor("refresh failed: gh pr: offline", "Add b again #7")
}

// TestPRScroll checks that the keys move the text at once, and that no key
// leaves an empty page.
func TestPRScroll(t *testing.T) {
	t.Parallel()
	details := "<details><summary>Logs</summary>\n\n" + numbered("- log", 1, 60) + "\n</details>\n\n"
	repo, bin := prRepo(t, "<details open><summary>Plan</summary>\n\nplan text\n\n</details>\n\n"+details+"The end.")
	tm := start(t, repo, opts{path: bin, height: 20})
	tm.keys("3")
	tm.waitFor("Hostile PR #7", "▾ Plan", "plan text", "▸ Logs")
	tm.keys("right")
	tm.waitFor("▾ Logs", "log 1")
	tm.keys("j", "j")
	tm.waitGone("Hostile PR")
	tm.keys("k", "k")
	tm.waitFor("Hostile PR")
	tm.keys("end")
	tm.waitFor("log 60", "The end.")
	tm.keys("left")
	tm.waitFor("▸ Plan", "▸ Logs", "The end.")
}

// TestPRNarrow checks a click and End below lines that are too wide.
func TestPRNarrow(t *testing.T) {
	t.Parallel()
	repo, bin := prRepo(t, "[docs](https://example.com/docs)\n\n"+
		strings.Repeat("https://example.com/"+strings.Repeat("a", 90)+"\n\n", 5)+"The end.")
	testgit.Script(t, bin, "opener", `printf '%s\n' "$1" >> "${0%/*}/opened"`+"\n")
	tm := start(t, repo, opts{path: bin, width: 40, height: 14, args: []string{"-config", `{"url_opener": "opener"}`}})
	tm.keys("3")
	tm.waitFor("Hostile PR #7", "docs")
	tm.click("docs", 1)
	const docs = "https://example.com/docs\n"
	waitFile(t, filepath.Join(bin, "opened"), "the docs URL", func(s string) bool { return s == docs })
	tm.click("pull/7", 1)
	waitFile(t, filepath.Join(bin, "opened"), "the URL of the PR", func(s string) bool {
		return s == docs+"https://github.com/o/r/pull/7\n"
	})
	tm.keys("end")
	tm.waitFor("The end.")
}

func TestNoPR(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	tm := start(t, newRepo(t), opts{})
	before := tm.waitFor("Changes (2)", "long.txt", "q quit")
	tm.keys("3")
	tm.waitUntil(func(s string) bool { return !strings.Contains(s, "Changes (2)") }, "hide the list")
	tm.keys("tab", "p", "<", "<", "1")
	// The last line still says why the last key did nothing.
	body := func(s string) string { return s[:strings.LastIndexByte(strings.TrimRight(s, "\n"), '\n')] }
	tm.waitUntil(func(s string) bool { return body(s) == body(before) }, "show the Changes tab as before")
}

// TestKeysAnswer presses each key where it could have nothing to do. The
// screen must change, because a silent key looks broken. The start and the
// end of a list are the exceptions, and so are 1, 2 and 3 on their own tab.
func TestKeysAnswer(t *testing.T) {
	t.Parallel()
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
		// Find has no text there.
		{"pr", []string{"3"}, "no git remote", []string{"ctrl+f"}},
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
	t.Parallel()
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
			t.Parallel()
			tm := start(t, newRepo(t), opts{})
			tm.waitFor("Changes (2)")
			tm.keys(c.keys...)
			tm.waitFor(c.want)
		})
	}
}

// Going to a line moves the focus to it, so that c comments there.
func TestGotoLineFromList(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{})
	tm.waitFor("Changes (2)")
	tm.keys("tab", ":")
	tm.paste("a.go:3:6\n")
	tm.waitFor("› 3 ")
	tm.keys("enter")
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
	tm := start(t, newRepo(t), opts{})
	tm.waitFor("Changes (2)")
	tm.keys("tab", "c")
	tm.waitFor("press tab to go to the code")
	tm.keys("3")
	tm.waitFor("no git remote")
	tm.keys("c")
	tm.waitFor("no line to comment on here")
}
