package test

import (
	"path/filepath"
	"testing"

	"github.com/rednafi/rexdiff/internal/testgit"
)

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
