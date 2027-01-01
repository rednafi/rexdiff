package test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

// TestHostileText has names and a text that would change the terminal, or hide what they
// are.
func TestHostileText(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	testgit.WriteFile(t, repo, "zero\u200bwidth.txt", "a\n")
	testgit.WriteFile(t, repo, "evil\u202etxt.exe", "a\x1b[2Jb\x1b]0;title\x07c\n")
	tm := start(t, repo, opts{})
	tm.waitFor(`"zero\u200bwidth.txt"`, `"evil\u202etxt.exe"`)
	tm.keys("f")
	tm.waitFor("a␛[2Jb␛]0;title␇c")
}

// If git fails during a check for changes, the next check sees all of them.
func TestWatchFails(t *testing.T) {
	t.Parallel()
	bin := tools(t, map[string]string{"git": `case "$*" in
"ls-files -z"*) [ -e "${0%/*}/fail" ] && exit 128 ;;
esac
` + realGit})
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
