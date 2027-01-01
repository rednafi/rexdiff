package test

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestSlowCommitPicker closes the commit list while it loads. Its end must not open
// the picker again.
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
` + realGit})
	release := hold(t, bin)
	log := filepath.Join(t.TempDir(), "log")
	tm := start(t, newRepo(t), opts{path: bin, args: []string{
		"-log", log, "-config", `{"keybindings": {"commit-pick": ["alt+G"]}}`,
	}})
	const altG = "\x1bG"
	tm.keys(altG)
	tm.waitFor("loading commits…", "esc cancel")
	waitFile(t, filepath.Join(bin, "ready"), "ready", func(s string) bool { return s == "ready\n" })
	tm.keys("down", altG)
	tm.waitGone("loading commits…")
	waitFile(t, filepath.Join(bin, "stopped"), "stopped", func(s string) bool { return s == "stopped\n" })
	tm.keys(altG)
	tm.waitFor("loading commits…")
	tm.keys("q", "2")
	// Let the list end once rexdiff has read the keys. It drops down with its list.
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
		{"files", `*"ls-files -z -t"*`, []string{"/", "g", "u", "i"}, "loading files…", []string{"Files (6)", "▶ 1  guide"}},
		{"code", "grep*", []string{"/", "tab", "g", "u", "i"}, "searching…", []string{"Files (6)", "▶ 1  guide"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			bin := tools(t, map[string]string{"git": `case "$*" in
` + c.command + `) ` + waitHeld + ` ;;
esac
` + realGit})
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

// A key after a scope key acts on the new diff, even if git is slow. After
// some seconds, the screen says that git is slow.
func TestSlowScope(t *testing.T) {
	t.Parallel()
	bin := tools(t, map[string]string{"git": `case "$*" in merge-base*) ` + waitHeld + ` ;; esac
` + realGit})
	tm := start(t, newRepo(t), opts{path: bin})
	tm.waitFor("Changes (2)")
	release := hold(t, bin)
	tm.keys("b", "f", "]")
	tm.waitFor("git is slow, the changes can be old")
	release()
	tm.waitFor("Changes (3)", "b.go  +3 -0")
	tm.waitGone("git is slow")
	tm.waitCursor("package a")
}

// TestLeaveSlowScope does not wait for a scope that loads. What the user typed for its
// diff must not act on something else later.
func TestLeaveSlowScope(t *testing.T) {
	t.Parallel()
	bin := tools(t, map[string]string{"git": `case "$*" in merge-base*) ` + waitHeld + ` ;; esac
` + realGit})
	tm := start(t, newRepo(t), opts{path: bin})
	comment(tm, "hi")
	release := hold(t, bin)
	tm.keys("b")
	tm.waitFor("loading changes…")
	tm.keys("?", "ctrl+c")
	tm.waitFor("1 unsent comment will be lost")
	tm.keys("esc")
	tm.waitGone("will be lost")
	tm.keys("?")
	tm.click("3 PR", 1)
	tm.waitFor("no git remote")
	release()
	tm.keys("1", "j")
	tm.waitFor("Changes (3)")
	tm.waitCursor("x := 2")
	if s := tm.screen(); strings.Contains(s, "Keys & actions") {
		t.Errorf("a key from before acts after the load. The screen shows:\n%s", s)
	}
}

// While git runs, the screen says what opens, and the keys wait.
func TestSlowStart(t *testing.T) {
	t.Parallel()
	bin := slowGit(t)
	release := hold(t, bin)
	tm := launch(t, newWorkspace(t), opts{path: bin})
	tm.waitFor("opening the repository…")
	tm.typed("svc-a")
	release()
	tm.waitFor("› svc-a", "▶ svc-a")
	release = hold(t, bin)
	tm.keys("enter", "?")
	tm.waitFor("opening svc-a…")
	release()
	tm.waitFor("svc-a", "search files and code")
	tm.keys("esc")
	tm.waitFor("picked.txt")

	hold(t, bin)
	tm = launch(t, newWorkspace(t), opts{path: bin})
	tm.waitFor("opening the repository…")
	tm.keys("esc")
	if err := tm.exited(); err != nil {
		t.Errorf("esc ends rexdiff with %v, want no error", err)
	}
}

// slowGit is a git that waits while a test holds its directory.
func slowGit(t *testing.T) string {
	t.Helper()
	return tools(t, map[string]string{"git": waitHeld + "\n" + realGit})
}

// A list that git cannot make closes, and the screen says why. The keys for its rows
// do nothing behind it.
func TestPickFails(t *testing.T) {
	t.Parallel()
	bin := tools(t, map[string]string{"git": `case "$*" in
log* | for-each-ref*) ` + waitHeld + `; echo "disk is on fire" >&2; exit 128 ;;
esac
` + realGit})
	tm := start(t, newRepo(t), opts{path: bin})
	tm.waitFor("Changes (2)")
	tm.keys("G")
	tm.waitFor("commit list failed: ", "disk is on fire")
	release := hold(t, bin)
	tm.keys("B")
	tm.waitFor("loading branches…")
	tm.keys("down", "z", "enter")
	release()
	tm.waitFor("branch list failed: ", "disk is on fire", "Changes (2)")
	tm.keys("j")
	tm.waitCursor("package a")
	tm.waitFor("Changes (2)") // z hides it
}
