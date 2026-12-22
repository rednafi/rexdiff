package test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rednafi/rexdiff/internal/testgit"
)

// sides is an editor that saves its arguments, and then both files.
const sides = `d="${0%/*}"
{ printf '%s\n' "$@"; echo "== old"; cat "$2"; echo "== new"; cat "$3"; } > "$d/part"
mv "$d/part" "$d/got"
`

func TestEditDiff(t *testing.T) {
	oldA, newA := "\treturn 1\n", "\tx := 2\n\treturn x\n"
	has := func(parts ...string) func(string) bool {
		return func(s string) bool {
			for _, p := range parts {
				if !strings.Contains(s, p) {
					return false
				}
			}
			return true
		}
	}
	t.Run("working tree", func(t *testing.T) {
		repo, bin := newRepo(t), tools(t, map[string]string{"code": sides})
		tm := start(t, repo, opts{path: bin, env: []string{"VISUAL=code", "EDITOR=nope"}})
		tm.waitFor("a.go  +2 -1")
		tm.keys("E")
		tm.waitFor("opened a.go")
		// The new side is the file itself, so an edit there counts.
		waitFile(t, filepath.Join(bin, "got"), "both sides", has("--diff\n",
			"/old/a.go\n"+filepath.Join(repo, "a.go")+"\n", "== old\npackage a\n", oldA, "== new\n", newA))
	})
	t.Run("deleted file", func(t *testing.T) {
		repo, bin := newRepo(t), tools(t, map[string]string{"code": sides})
		testgit.WriteFile(t, repo, "a.go", "")
		if err := os.Remove(filepath.Join(repo, "a.go")); err != nil {
			t.Fatal(err)
		}
		tm := start(t, repo, opts{path: bin, env: []string{"EDITOR=code"}})
		tm.waitFor("a.go  +0 -5")
		tm.keys("E")
		waitFile(t, filepath.Join(bin, "got"), "an empty new side", func(s string) bool {
			return has("/new/a.go\n", oldA)(s) && strings.HasSuffix(s, "== new\n")
		})
	})
	t.Run("commits", func(t *testing.T) {
		repo, bin := newRepo(t), tools(t, map[string]string{"code": sides})
		testgit.WriteFile(t, repo, "b.go", "package a\n\nvar B = 3 // not in the commit\n")
		tm := start(t, repo, opts{path: bin, env: []string{"EDITOR=code"}})
		tm.waitFor("Changes (3)")
		tm.keys("g")
		tm.waitFor("add b")
		tm.keys("enter")
		tm.waitFor("b.go  +3 -0")
		tm.keys("E")
		waitFile(t, filepath.Join(bin, "got"), "the text of the commit", func(s string) bool {
			return has("/new/b.go\n", "var B = 2\n")(s) && !strings.Contains(s, "not in the commit")
		})
	})
	t.Run("no diff mode", func(t *testing.T) {
		tmp := t.TempDir()
		bin := tools(t, map[string]string{"micro": "", "mydiff": sides})
		env := []string{"EDITOR=micro", "TMPDIR=" + tmp}
		tm := start(t, newRepo(t), opts{path: bin, env: env})
		tm.waitFor("a.go  +2 -1")
		tm.keys("E")
		tm.waitFor(`cannot open a diff in micro: set "diff_editor" in rexdiff.lua`)
		if left, _ := filepath.Glob(filepath.Join(tmp, "rexdiff-diff-*")); len(left) > 0 {
			t.Errorf("the failed E leaves %q", left)
		}
		tm = start(t, newRepo(t), opts{path: bin, env: env, args: []string{
			"-config", `{"diff_editor": "mydiff -x {old} {new} --wait"}`,
		}})
		tm.waitFor("a.go  +2 -1")
		tm.keys("E")
		waitFile(t, filepath.Join(bin, "got"), "both sides", has("-x\n", "--wait\n", oldA, newA))
	})
	t.Run("pane in Rex", func(t *testing.T) {
		repo := newRepo(t)
		rex := newRex(t, repo)
		tm := start(t, repo, opts{rex: rex, path: tools(t, map[string]string{"nvim": ""}), env: []string{"EDITOR=nvim"}})
		tm.waitFor("a.go  +2 -1")
		tm.keys("]", "j", "E")
		tm.waitFor("opened a.go")
		rex.expectCalls(t, "/old/a.go' '"+filepath.Join(repo, "a.go")+"' -c 'wincmd w | 4'")
	})
}

// The settings of a user can bind E from before E opened the diff.
func TestEditDiffKeyYields(t *testing.T) {
	tm := start(t, newRepo(t), opts{args: []string{"-config", `{"keybindings": {"comment": ["E"]}}`}})
	tm.waitFor("a.go  +2 -1")
	tm.keys("?")
	if s := tm.waitFor("all keys", "edit comment/open editor"); strings.Contains(s, "open diff in editor") {
		t.Errorf("the help shows a key for the diff, but E comments:\n%s", s)
	}
	tm.keys("]", "E")
	tm.typed("from E")
	tm.waitCursorAfter("from E")
}
