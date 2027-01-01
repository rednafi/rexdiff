package test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/rednafi/rexdiff/internal/testgit"
)

// TestSearchOpensMatch checks that Enter goes to the code of the match, also
// if the changes on the screen have other code on that line.
func TestSearchOpensMatch(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	tm := start(t, repo, opts{args: []string{"-wrap", "off"}})
	tm.waitFor("Changes (2)")
	open := func(query string) {
		tm.keys("/", "tab")
		tm.typed(query)
		tm.waitFor(": " + query)
		tm.keys("enter", "j") // the next line, not the next file
	}
	tm.keys("2", "tab")
	tm.waitFor("Files (6)")
	write(t, filepath.Join(repo, "long.txt"), numbered("top", 1, 3)+numbered("line", 11, 40))
	open("line 20")
	tm.waitCursor("line 21")

	testgit.Git(t, repo, "commit", "-qam", "edit")
	write(t, filepath.Join(repo, "long.txt"), numbered("new", 1, 5)+numbered("line", 1, 40)+
		strings.Repeat("w", 300)+"needle\n")
	tm.keys("g")
	tm.waitCursor("edit")
	tm.keys("enter")
	tm.waitFor("Changes (2)", "top 1")
	open("line 10")
	tm.waitCursor("line 11")

	tm.keys("u")
	tm.waitFor("new 5")
	tm.waitGone("wneedle")
	tm.keys("/", "tab")
	tm.typed("needle")
	tm.waitFor("code 1")
	tm.keys("enter")
	tm.waitGone("code 1")
	tm.waitFor("wneedle")
}

// TestSearch opens a file, which looks as after a click in the list, and then a line.
func TestSearch(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	write(t, filepath.Join(repo, "long.txt"), numbered("line", 1, 39)+"last\n")
	tm := start(t, repo, opts{})
	tm.keys("/")
	tm.typed("long")
	tm.waitFor("files 1", "▶ long.txt", "preview · long.txt", "line 2 ")
	tm.wheel("line 5", 1)
	tm.waitGone("line 2 ")
	tm.keys("enter")
	tm.waitGone("preview ·")
	tm.waitFor("⋯ 36 unmodified lines")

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

func TestFindInLongLine(t *testing.T) {
	t.Parallel()
	for _, wrap := range []string{"off", "on"} {
		t.Run("wrap="+wrap, func(t *testing.T) {
			t.Parallel()
			repo := newRepo(t)
			testgit.Git(t, repo, "checkout", "--", "long.txt")
			testgit.WriteFile(t, repo, "a.go",
				"package a\n\n// start "+strings.Repeat("word ", 2000)+"NEEDLE end\nvar x = 1\n")
			tm := start(t, repo, opts{height: 20, args: []string{"-wrap", wrap}})
			tm.waitFor("// start")
			tm.waitGone("NEEDLE")
			tm.keys("ctrl+f")
			tm.typed("needle")
			tm.keys("enter")
			tm.waitFor("NEEDLE end")
		})
	}
}
