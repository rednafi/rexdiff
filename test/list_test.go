package test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rednafi/rexdiff/internal/testgit"
)

// TestRenameRow checks that the list shows both names of a renamed file.
func TestRenameRow(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	testgit.Git(t, repo, "mv", "docs/guide.txt", "docs/g.txt")
	tm := start(t, repo, opts{width: 240})
	tm.waitFor("R docs/guide.txt → docs/g.txt", "renamed from docs/guide.txt")
}

// Enter on a comment goes from another tab to the line in the diff.
func TestCommentListJump(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{})
	comment(tm, "hi")
	tm.keys("2")
	tm.waitFor("Files (6)")
	tm.keys("l")
	tm.waitFor("Comments (1)")
	tm.keys("enter")
	tm.waitFor("Changes (2)", "💬 hi")
	tm.waitCursor("return 1")
}

// If git fails during a check for changes, the next check sees all of them.
func TestWatchFails(t *testing.T) {
	t.Parallel()
	bin := tools(t, map[string]string{"git": `case "$*" in
"ls-files -z"*) [ -e "${0%/*}/fail" ] && exit 128 ;;
esac
PATH=${PATH#*:} exec git "$@"
`})
	write(t, filepath.Join(bin, "fail"), "")
	repo, log := newRepo(t), filepath.Join(t.TempDir(), "log")
	tm := start(t, repo, opts{path: bin, args: []string{"-log", log}})
	waitFile(t, log, "the failure", func(s string) bool { return strings.Contains(s, `msg="watch failed"`) })
	testgit.WriteFile(t, repo, "late.txt", "late\n")
	if err := os.Remove(filepath.Join(bin, "fail")); err != nil {
		t.Fatal(err)
	}
	tm.waitFor("Changes (3)", "A late.txt")
}
