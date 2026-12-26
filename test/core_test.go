package test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	vt "charm.land/cvt"

	"github.com/rednafi/rexdiff/internal/testgit"
)

// TestSendFails checks that a review that does not arrive stays, and that
// the user learns why.
func TestSendFails(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, want string
		pastes     bool
		breakRex   func(t *testing.T, rex *fakeRex)
	}{
		{"agent asks", "answer agent's prompt first, press y to copy", false, func(t *testing.T, rex *fakeRex) {
			t.Helper()
			rex.status(t, "block:pi", "pi", "blocked")
		}},
		{"agent gone", "no agent in this session, press y to copy", false, func(t *testing.T, rex *fakeRex) {
			t.Helper()
			rex.write(t, "status.block:pi", `{"records": []}`)
		}},
		{"no list of agents", "No such file or directory, press y to copy", false, func(t *testing.T, rex *fakeRex) {
			t.Helper()
			if err := os.Remove(filepath.Join(rex.dir, "blocks")); err != nil {
				t.Fatal(err)
			}
		}},
		{"paste refused", "paste into agent: ", true, func(t *testing.T, rex *fakeRex) {
			t.Helper()
			rex.write(t, "fail-paste", "0")
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			repo := newRepo(t)
			rex := newRex(t, repo)
			tm := start(t, repo, opts{rex: rex})
			tm.waitFor("send → 1 agent")
			comment(tm, "hi")
			c.breakRex(t, rex)
			tm.keys("s")
			tm.waitFor(c.want, "💬 hi")
			if got := strings.Contains(rex.calls(t), "block.event"); got != c.pastes {
				t.Errorf("rexdiff pastes: %v, want %v", got, c.pastes)
			}
		})
	}
}

func TestSendFailsPartly(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	rex := newRex(t, repo)
	tm := start(t, repo, opts{rex: rex})
	tm.waitFor("send → 1 agent")
	tm.keys("]", "c")
	tm.paste(strings.Repeat("<&>", 10_000))
	tm.keys("enter")
	tm.waitFor("comment added")
	rex.write(t, "fail-paste", "1")
	tm.keys("s")
	tm.waitFor("only 1 of ", " parts reached agent, clear its input: ", "💬")
}

// An agent in another repository is no choice while one works here.
func TestSendSkipsAgentElsewhere(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	rex := newRex(t, repo)
	rex.addAgent(t, "block:cc", "cc", "claude-code")
	rex.write(t, "process.block:cc", recorded(t, "process.json", "{{CWD}}", t.TempDir()))
	tm := start(t, repo, opts{rex: rex})
	tm.waitFor("send → 2 agents")
	comment(tm, "hi")
	tm.keys("s")
	tm.waitFor("sent 1 comment to agent")

	// The agent beside rexdiff is a choice wherever it works.
	tm = start(t, repo, opts{rex: rex, args: []string{"-agent", "block:cc"}})
	tm.waitFor("send → 2 agents")
	comment(tm, "hi")
	tm.keys("s")
	tm.waitFor("send to which agent?", "opened beside")
}

func TestNextFileByChange(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{})
	tm.waitFor("a.go  +2 -1")
	tm.keys("]", "]")
	tm.waitFor("] next file") // the first press only says where the next one goes
	tm.keys("]")
	tm.waitFor("long.txt  +2 -2")
	tm.waitCursor("line 1")
	tm.keys("[")
	tm.waitFor("[ prev file")
	tm.keys("[")
	tm.waitFor("a.go  +2 -1")
	tm.waitCursor("return 1")
}

// A search can open a file with no changes, which only the Files tab shows.
func TestSearchOpensUnchangedFile(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{})
	tm.waitFor("Changes (2)")
	tm.keys("/")
	tm.typed("guide")
	tm.waitFor("docs/guide.txt")
	tm.keys("enter")
	tm.waitFor("Files (6)")
	tm.waitCursor("guide")
}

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

// Enter with nothing to open keeps the query.
func TestSearchKeepsQuery(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{})
	tm.waitFor("Changes (2)")
	tm.keys("/")
	tm.typed("guidez")
	tm.waitFor("no matches")
	tm.keys("enter", "bs")
	tm.waitFor("docs/guide.txt")
	tm.keys("enter")
	tm.waitCursor("guide")
}

func TestPrevComment(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{})
	comment(tm, "one")
	tm.keys("j", "c", "t", "w", "o", "enter")
	tm.waitFor("💬 two")
	tm.keys("j", "c", "s", "i", "x", "enter")
	tm.waitFor("💬 six")
	tm.keys("N")
	tm.waitCursor("x := 2")
	tm.keys("N")
	tm.waitCursor("return 1")
	tm.keys("n")
	tm.waitCursor("x := 2")
}

func TestHeaderClicks(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{})
	tm.waitFor("Changes (2)")
	tm.click("branch", 1)
	tm.waitFor("vs main", "Changes (3)")
	tm.click("vs main", 1)
	tm.waitFor("base branch for the branch scope")
	tm.keys("esc")
	tm.waitGone("base branch for the branch scope")
	tm.click("commits", 1)
	tm.waitFor("commits · 1 over main")
	tm.keys("esc")
	tm.waitGone("commits · 1 over main")
	tm.click("2 Files", 1)
	tm.waitFor("Files (6)")

	// A narrow header drops the other scopes before the base.
	tm = start(t, newRepo(t), opts{width: 70, args: []string{"-scope", "branch"}})
	tm.waitFor("Changes (3)")
	tm.click("vs main", 1)
	tm.waitFor("base branch for the branch scope")
}

func TestClickFold(t *testing.T) {
	t.Parallel()
	bin := clipboard(t)
	clip := filepath.Join(bin, "clip")
	tm := start(t, newRepo(t), opts{path: bin, env: clipEnv})
	tm.waitFor("Changes (2)")
	tm.keys("f")
	// A drag over a fold copies the lines that it hides.
	tm.drag("line 4", "line 37")
	waitFile(t, clip, "lines 4 to 37", func(s string) bool { return s == numbered("line", 4, 36)+"l" })
	tm.drag("line 4", "⋯ 32 unmodified lines")
	waitFile(t, clip, "lines 4 to 36", func(s string) bool { return s+"\n" == numbered("line", 4, 36) })
	write(t, clip, "mine")
	// The second click is on another row, so it copies no word.
	tm.click("⋯ 32 unmodified lines", 2)
	tm.waitFor("line 20")
	tm.keys(":", "2", "0", "enter")
	tm.waitCursor("line 20")
	if b, err := os.ReadFile(clip); err != nil || string(b) != "mine" {
		t.Errorf("after a double click on a fold, the clipboard holds %q (%v), want mine", b, err)
	}
	tm.keys("c", "x", "enter")
	tm.waitFor("💬 x")
	tm.keys("left")
	tm.waitFor("a comment keeps the fold open")
}

func TestClickLinkInCode(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	testgit.WriteFile(t, repo, "a.go", "package a\n\n// See (https://example.com/a_(b)?q=1), or not.\n")
	bin := tools(t, map[string]string{"opener": `printf '%s\n' "$@" > "${0%/*}/opened"` + "\n"})
	tm := start(t, repo, opts{path: bin, args: []string{"-config", `{"url_opener": "opener"}`}})
	tm.click("example.com", 1)
	tm.waitFor("opened link in browser")
	waitFile(t, filepath.Join(bin, "opened"), "the URL without the text around it", func(s string) bool {
		return s == "https://example.com/a_(b)?q=1\n"
	})
}

// A commit made outside rexdiff changes what the scope compares, even if no
// file changes.
func TestReloadOnCommit(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	tm := start(t, repo, opts{})
	tm.waitFor("Changes (2)")
	testgit.Git(t, repo, "commit", "-qam", "all")
	tm.waitFor("no changes")
}

// If Rex cannot open a pane, a terminal editor opens over rexdiff.
func TestEditorWithoutPane(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	rex := newRex(t, repo)
	testgit.Script(t, rex.dir, "rex", `case "$1" in split) echo "no room" >&2; exit 1 ;; esac`)
	bin := tools(t, map[string]string{"nvim": `echo "$@" > "${0%/*}/ran"` + "\n", "broken": "exit 3\n", "count": `echo run >> "${0%/*}/runs"` + "\n"})
	tm := start(t, repo, opts{rex: rex, path: bin, env: []string{"EDITOR=nvim"}})
	tm.waitFor("Changes (2)")
	tm.keys("]", "j", "e")
	tm.waitFor("edited a.go")
	waitFile(t, bin+"/ran", "the line and a.go", func(s string) bool {
		return strings.HasPrefix(s, "+4 ") && strings.HasSuffix(s, "a.go\n")
	})
	tm = start(t, newRepo(t), opts{path: bin, env: []string{"EDITOR=broken"}})
	tm.waitFor("Changes (2)")
	tm.keys("e")
	tm.waitFor("editor stopped: exit status 3")

	// A second e while the editor starts does not open it again.
	tm = start(t, newRepo(t), opts{path: bin, env: []string{"EDITOR=count"}})
	tm.waitFor("Changes (2)")
	for want := range 3 {
		tm.keys("e", "e")
		tm.waitFor("edited a.go")
		runs, err := os.ReadFile(bin + "/runs")
		if err != nil || strings.Count(string(runs), "\n") != want+1 {
			t.Fatalf("ee opens the editor again. Its runs: %q, %v", runs, err)
		}
		tm.keys("w")
		tm.waitGone("edited a.go")
	}
}

// The base that the user picks belongs to the worktree, not to one run.
func TestBaseIsRemembered(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	tm := start(t, repo, opts{})
	tm.waitFor("Changes (2)")
	tm.keys("B")
	tm.waitFor("base branch for the branch scope")
	tm.typed("feat")
	tm.keys("enter")
	tm.waitFor("vs feat")
	tm.keys("q")
	if err := tm.exited(); err != nil {
		t.Fatal(err)
	}
	tm = start(t, repo, opts{})
	tm.waitFor("Changes (2)")
	tm.keys("b")
	tm.waitFor("vs feat")
	tm.keys("B")
	tm.waitCursor("feat  current")
}

// TestBasePick checks which base Enter picks: the row on the screen, and
// only a base that git can compare.
func TestBasePick(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	testgit.Git(t, repo, "update-ref", "refs/remotes/origin/main", "main~0")
	testgit.Git(t, repo, "checkout", "-q", "--orphan", "pages")
	testgit.Git(t, repo, "commit", "-qm", "another root")
	testgit.Git(t, repo, "checkout", "-q", "feat")
	for i := range 20 {
		testgit.Git(t, repo, "branch", fmt.Sprintf("topic-%02d", i))
	}
	testgit.Git(t, repo, "remote", "add", "origin", "https://github.com/o/r.git")
	bin := tools(t, map[string]string{"gh": `echo '{"number": 7, "title": "A draft", "state": "OPEN", "isDraft": true, "baseRefName": "topic-07"}'` + "\n"})
	tm := start(t, repo, opts{path: bin, args: []string{"-scope", "branch"}})
	tm.waitFor("vs main")
	tm.keys("3")
	tm.waitFor("● draft")
	tm.keys("1", "B")
	tm.waitFor("topic-07  pr base")
	tm.keys("pgdown")
	tm.waitCursor("topic-")
	tm.typed("pages")
	tm.waitCursor("pages")
	tm.keys("enter")
	tm.waitFor("no merge base with pages", "vs main")
	tm.keys("B")
	tm.typed("main")
	tm.waitCursor("origin/main")
	tm.keys("enter")
	tm.waitFor("vs origin/main")
	tm.keys("B")
	tm.typed("HEAD~1")
	tm.keys("enter")
	tm.waitFor("vs HEAD~1")
	tm.keys("B")
	tm.waitCursor("HEAD~1  current")
}

// A drag of the line numbers past the bottom scrolls, so that a comment can
// cover more than one screen.
func TestDragPastEdge(t *testing.T) {
	t.Parallel()
	const height = 12
	tm := start(t, newRepo(t), opts{height: height})
	tm.waitFor("Changes (2)")
	tm.keys("f", ":", "2", "0", "enter")
	tm.waitCursor("line 20")
	x, y := tm.at("20  20")
	tm.mouse(vt.MouseClick{X: x, Y: y, Button: vt.MouseLeft})
	for range 15 {
		tm.mouse(vt.MouseMotion{X: x, Y: height - 1, Button: vt.MouseLeft})
	}
	tm.waitFor("line 33")
	tm.mouse(vt.MouseRelease{X: x, Y: height - 1, Button: vt.MouseLeft})
	tm.waitFor("✎ long.txt:20-3")
	tm.keys("esc")
	tm.waitGone("✎")

	// It stops at the end of the file.
	tm.keys(":", "3", "8", "enter")
	x, y = tm.at("38  38")
	tm.mouse(vt.MouseClick{X: x, Y: y, Button: vt.MouseLeft})
	for range 15 {
		tm.mouse(vt.MouseMotion{X: x, Y: height - 1, Button: vt.MouseLeft})
	}
	tm.waitCursor("last")
	tm.waitFor("line 37")
	tm.mouse(vt.MouseRelease{X: x, Y: height - 1, Button: vt.MouseLeft})
}

// The agent can close, or Rex can fail, while the picker is open.
func TestSendAfterPick(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, want string
		breakRex   func(t *testing.T, rex *fakeRex)
	}{
		{"agent closes", "cc closed, press y to copy", func(t *testing.T, rex *fakeRex) {
			t.Helper()
			rex.write(t, "status.block:cc", `{"records": []}`)
		}},
		{"no status", "check cc: ", func(t *testing.T, rex *fakeRex) {
			t.Helper()
			if err := os.Remove(filepath.Join(rex.dir, "status.block:cc")); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			repo := newRepo(t)
			rex := newRex(t, repo)
			rex.addAgent(t, "block:cc", "cc", "claude-code")
			tm := start(t, repo, opts{rex: rex})
			tm.waitFor("send → 2 agents")
			comment(tm, "hi")
			tm.keys("s")
			tm.waitFor("send to which agent?")
			c.breakRex(t, rex)
			tm.keys("2", "enter")
			tm.waitFor(c.want, "💬 hi")
			if strings.Contains(rex.calls(t), "block.event") {
				t.Error("rexdiff pastes the review")
			}
		})
	}
}

// A commit in another worktree can move the base while no file changes.
func TestReloadOnBaseMove(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	log := filepath.Join(t.TempDir(), "log")
	tm := start(t, repo, opts{args: []string{"-scope", "branch", "-log", log}})
	tm.waitFor("vs main", "Changes (3)")
	// The first check reports all as changed, so wait for one that does not.
	waitFile(t, log, "a check with no change", func(s string) bool {
		return strings.Contains(s, "files=false refs=false")
	})
	testgit.Git(t, repo, "update-ref", "refs/heads/main", "feat")
	tm.waitFor("Changes (2)")
}
