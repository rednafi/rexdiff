package test

import (
	"path/filepath"
	"testing"

	vt "charm.land/cvt"
)

func TestWheelBack(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{height: 16})
	tm.waitFor("Changes (2)")
	tm.keys("f", "j", "j", "j", "j", "j", "j", "right")
	tm.waitFor("line 10")
	tm.wheel("line 10", 5)
	tm.waitGone(" first")
	tm.wheelWith("line 20", 9, vt.MouseWheel{Button: vt.MouseWheelUp})
	tm.waitFor(" first")
}

// TestWordClick copies the word under a double click.
func TestWordClick(t *testing.T) {
	t.Parallel()
	repo, clip := newRepo(t), clipboard(t)
	write(t, filepath.Join(repo, "w.go"), "package w\n\nvar foo_bar2, x = 1, 2\n")
	tm := start(t, repo, opts{path: clip, env: clipEnv})
	tm.click("w.go", 1)
	tm.click("bar2", 2)
	waitFile(t, filepath.Join(clip, "clip"), "foo_bar2", func(s string) bool { return s == "foo_bar2" })
}

// A drag of the line numbers past the top scrolls up.
func TestDragPastTop(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{height: 12})
	tm.waitFor("Changes (2)")
	tm.keys("f", ":", "2", "0", "enter")
	tm.waitCursor("line 20")
	x, y := tm.at("20  20")
	tm.mouse(vt.MouseClick{X: x, Y: y, Button: vt.MouseLeft})
	for range 9 {
		tm.mouse(vt.MouseMotion{X: x, Y: 0, Button: vt.MouseLeft})
	}
	tm.waitFor("line 7")
	tm.mouse(vt.MouseRelease{X: x, Y: 0, Button: vt.MouseLeft})
	tm.waitUntil(func(s string) bool { return sameLine(s, "✎ long.txt:", "-20") }, "comment on the lines up to 20")
}

func TestRightClick(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{})
	tm.waitFor("Changes (2)")
	for _, text := range []string{" 5 ", "return x", "M long.txt", "2 Files"} {
		x, y := tm.at(text)
		tm.mouse(vt.MouseClick{X: x, Y: y, Button: vt.MouseRight})
		tm.mouse(vt.MouseRelease{X: x, Y: y, Button: vt.MouseRight})
	}
	tm.keys("j")
	tm.waitCursor("package a")
}

// TestQoLMouseAndHelp verifies floating help (filter + click), clickable
// footer & composer hints, Row-1 view/list controls, search chips, and
// clickable repo ▾ submodule switcher.
func TestQoLMouseAndHelp(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{width: 140, height: 30})
	tm.waitFor("Changes (2)", "? all keys")

	// Click "? all keys" in footer -> floating help opens -> filter & run.
	tm.click("? all keys", 1)
	tm.waitFor("Keys & actions", "Navigate", "Compare", "Review")
	tm.typed("search")
	tm.waitFor("search files and code")
	tm.keys("enter")
	tm.waitFor("Search files and code")
	// Click "code" chip in search overlay -> switches to code mode and shows real match.
	tm.typed("package")
	tm.waitFor("code ")
	tm.click("code ", 1)
	tm.waitFor("1: package a")
	tm.keys("esc")
	tm.waitGone("Search files and code")

	// Click "c comment" in footer -> type -> click "enter save" in footer.
	tm.keys("]")
	tm.click("c comment", 1)
	tm.waitFor("enter save", "esc cancel")
	tm.typed("clicked comment")
	tm.click("enter save", 1)
	tm.waitFor("💬 clicked comment", "● 1 unsent comment")

	// Click "● 1 unsent comment" badge -> click "d delete" in comment overlay hint bar.
	tm.click("● 1 unsent comment", 1)
	tm.waitFor("Comments (1)", "d delete")
	tm.click("d delete", 1)
	tm.waitGone("Comments (1)")
	tm.waitGone("💬 clicked comment")

	// Click "×" on navigator header -> list hides & "files ▸" appears -> click "files ▸" -> list returns.
	tm.click("×", 1)
	tm.waitFor("files ▸")
	tm.waitGone("Changes (2)")
	tm.click("files ▸", 1)
	tm.waitFor("Changes (2)")

	// In a repo with submodules, clicking "repo ▾" in the header opens the submodule switcher.
	repo := newRepo(t)
	addSubmodule(t, repo)
	tmSub := launch(t, repo, opts{width: 140, height: 30})
	tmSub.waitFor("▶ repo", "repo/libs/lib")
	tmSub.keys("enter")
	tmSub.waitFor("repo ▾  1 Changes")
	tmSub.click("repo ▾", 1)
	tmSub.waitFor("submodules (2)", "repo/libs/lib", "changed")
}
