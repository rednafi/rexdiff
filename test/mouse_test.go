package test

import (
	"path/filepath"
	"testing"
)

// TestClickHints works with the mouse only, through the hints and the buttons.
func TestClickHints(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	addSubmodule(t, repo)
	tm := launch(t, repo, opts{width: 140, height: 30})
	tm.waitFor("▶ repo", "repo/libs/lib")
	tm.click("▶ repo", 1)
	tm.waitFor("repo ▾  1 Changes", "M a.go")
	tm.click("M a.go", 1)
	tm.waitFor("a.go  +2 -1")
	tm.click("? all keys", 1)
	tm.click("search files and code", 1)
	tm.waitFor("Search files and code")
	tm.typed("package")
	tm.click("code ", 1)
	tm.waitFor("1: package a")
	tm.keys("esc")
	tm.waitGone("Search files and code")

	tm.click("func A", 1)
	tm.click("c comment", 1)
	tm.waitFor("esc cancel")
	tm.typed("clicked")
	tm.click("enter save", 1)
	tm.waitFor("💬 clicked")
	tm.click("● 1 unsent comment", 1)
	tm.waitFor("Comments (1)")
	tm.click("d delete", 1)
	tm.waitGone("Comments (1)", "💬 clicked")

	tm.click("×", 1)
	tm.waitGone("M a.go")
	tm.click("files ▸", 1)
	tm.waitFor("M a.go")
	tm.click("repo ▾", 1)
	tm.waitFor("submodules (2)", "repo/libs/lib", "changed")
}

// TestMouse copies with clicks and drags. The fake pbcopy takes longer than the gap
// between the clicks of a triple click, which must still copy the line.
func TestMouse(t *testing.T) {
	t.Parallel()
	slow := `sleep 0.5; cat > "${0%/*}/clip"` + "\n"
	bin := tools(t, map[string]string{"pbcopy": slow, "wl-copy": slow})
	clip := filepath.Join(bin, "clip")
	tm := start(t, newRepo(t), opts{path: bin, env: clipEnv, height: 12})
	tm.click("func A() int {", 3)
	tm.waitFor("copied 14 chars")
	waitFile(t, clip, `"func A() int {"`, func(s string) bool { return s == "func A() int {" })
	tm.drag("package a", "func A()")
	waitFile(t, clip, `"package a\n\nf"`, func(s string) bool { return s == "package a\n\nf" })
	tm.drag("A() int", "func A")
	waitFile(t, clip, `"func A"`, func(s string) bool { return s == "func A" })
}
