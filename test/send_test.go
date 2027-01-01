package test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rednafi/rexdiff/internal/testgit"
)

// A review over 256 KB is too large for the agent, but not for the clipboard.
func TestSendTooLarge(t *testing.T) {
	t.Parallel()
	repo, clip := newRepo(t), clipboard(t)
	rex := newRex(t, repo)
	// A paste of that size takes too long under the race detector, so the
	// comment comes from a rexdiff before this one.
	long := strings.Repeat("0123456789abcde ", 17<<10)
	testgit.WriteFile(t, repo, ".git/rexdiff/unsent-1.json", `{"comments": {"last": 1, "items": [{"id": 1,
		"path": "long.txt", "side": 1, "start": 20, "end": 20, "text": "`+long+`end",
		"in_diff": true, "rev": "", "code": ["line 20"], "snippet": null}]}}`)
	tm := start(t, repo, opts{rex: rex, path: clip, env: clipEnv})
	tm.waitFor("send → 1 agent", "● 1 unsent comment")
	tm.keys("s")
	tm.waitFor("review too large to send, press y to copy")
	tm.keys("y")
	tm.waitFor("copied 1 comment")
	waitFile(t, filepath.Join(clip, "clip"), "the whole review", func(s string) bool {
		return strings.HasSuffix(s, long+"end")
	})
	if strings.Contains(rex.calls(t), "block.event") {
		t.Error("rexdiff pastes a review that is too large")
	}
}

// A second s during a send must not paste the review again.
func TestSendTwice(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	rex := newRex(t, repo)
	tm := start(t, repo, opts{rex: rex})
	tm.waitFor("send → 1 agent")
	comment(tm, "hi")
	release := hold(t, rex.dir)
	tm.keys("s")
	rex.expectCalls(t, "block.event")
	tm.keys("s")
	tm.waitFor("a send runs")
	release()
	tm.waitGone("💬")
	if n := strings.Count(rex.calls(t), "block.event"); n != 1 {
		t.Errorf("rexdiff pastes the review %d times, want 1", n)
	}
}

// TestSendMeanwhile goes on to work while Rex lists the agents for a send.
func TestSendMeanwhile(t *testing.T) {
	t.Parallel()
	repo, clip := newRepo(t), clipboard(t)
	rex := newRex(t, repo)
	rex.addAgent(t, "block:cc", "cc", "claude-code")
	rex.status(t, "block:cc", "claude-code", "blocked")
	slow := tools(t, map[string]string{"rex": `case "$*" in *list_blocks*) ` + waitHeld + ` ;; esac
exec "` + filepath.Join(rex.dir, "rex") + `" "$@"
`})
	tm := start(t, repo, opts{rex: rex, path: clip, env: append(clipEnv, "REX_BIN_DIR="+slow)})
	tm.waitFor("send → 2 agents")

	// The list of agents must not hide an open comment box.
	comment(tm, "hi")
	release := hold(t, slow)
	tm.keys("s", "c")
	tm.waitFor("enter save")
	tm.typed("more")
	release()
	tm.waitFor("several agents: close the box, then press s to pick one", "│ more")
	tm.keys("enter")
	tm.waitFor("💬 more")
	tm.keys("s")
	tm.waitFor("send to which agent?", "1  agent", "claude-code · at a prompt")
	tm.keys("esc")
	tm.waitGone("send to which agent?")

	// A copy takes the comments, so no agent gets an empty review.
	release = hold(t, slow)
	tm.keys("s", "y")
	tm.waitFor("copied 2 comments")
	release()
	tm.waitFor("no comments yet")
	if strings.Contains(rex.calls(t), "block.event") {
		t.Error("an agent gets a review without comments")
	}
}

// TestSendWithoutAnswer waits for a Rex that hangs in the paste. The agent can have
// the review then, so the user must look before a second send.
func TestSendWithoutAnswer(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	rex := newRex(t, repo)
	tm := start(t, repo, opts{rex: rex})
	tm.waitFor("send → 1 agent")
	comment(tm, "hi")
	hold(t, rex.dir)
	tm.keys("s")
	tm.waitFor("no answer from Rex, look at the input of agent before you send again", "💬 hi")
}

// TestSendAsksAboutAgentElsewhere has one agent, in another repository. It gets
// the review only after the user picks it.
func TestSendAsksAboutAgentElsewhere(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	rex := newRex(t, repo)
	rex.write(t, "process.block:pi", recorded(t, "process.json", "{{CWD}}", t.TempDir()))
	tm := start(t, repo, opts{rex: rex})
	tm.waitFor("send → 1 agent")
	comment(tm, "hi")
	tm.keys("s")
	tm.waitFor("send to which agent?", "1  agent")
	if strings.Contains(rex.calls(t), "block.event") {
		t.Error("the agent got the review before the user picked it")
	}
	tm.keys("enter")
	tm.waitFor("sent 1 comment to agent")
}

// TestSendStatusFails has two agents, and Rex fails for one of them. The other
// one must not get the review as if it were the only one, but the user can pick it.
func TestSendStatusFails(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	rex := newRex(t, repo)
	rex.addAgent(t, "block:cc", "cc", "claude-code")
	tm := start(t, repo, opts{rex: rex})
	tm.waitFor("send → 2 agents")
	comment(tm, "hi")
	rex.write(t, "fail-status", "block:pi")
	tm.keys("s")
	tm.waitFor("connection reset", "▶ 1  cc")
	if strings.Contains(rex.calls(t), "block.event") {
		t.Error("cc got the review without a question")
	}
	tm.keys("enter")
	tm.waitFor("sent 1 comment to cc")
}

// TestSentBeforeFocus closes the pane while rex moves the focus to the agent. The
// agent has the review then, so it must not come back to send again.
func TestSentBeforeFocus(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	rex := newRex(t, repo)
	tm := start(t, repo, opts{rex: rex})
	tm.waitFor("send → 1 agent")
	comment(tm, "hi")
	rex.write(t, "hold-focus", "")
	tm.keys("s")
	rex.expectCalls(t, "session.focus_block")
	tm.hangUp()
	if left := unsentFiles(t, repo); len(left) > 0 {
		t.Errorf("the agent has the review, but .git/rexdiff has %q", left)
	}
}

// TestSendFails checks that a review that does not arrive stays, and that
// the user learns why.
func TestSendFails(t *testing.T) {
	t.Parallel()
	// Rex escapes <, & and >, so this text goes in several parts.
	long := strings.Repeat("<&>", 10_000)
	for _, c := range []struct {
		name, comment, want string
		pastes              bool
		breakRex            func(t *testing.T, rex *fakeRex)
	}{
		{"agent asks", "hi", "answer agent's prompt first, press y to copy", false, func(t *testing.T, rex *fakeRex) {
			t.Helper()
			rex.status(t, "block:pi", "pi", "blocked")
		}},
		{"agent gone", "hi", "no agent in this session, press y to copy", false, func(t *testing.T, rex *fakeRex) {
			t.Helper()
			rex.write(t, "status.block:pi", `{"records": []}`)
		}},
		{"no list of agents", "hi", "No such file or directory, press y to copy", false, func(t *testing.T, rex *fakeRex) {
			t.Helper()
			if err := os.Remove(filepath.Join(rex.dir, "blocks")); err != nil {
				t.Fatal(err)
			}
		}},
		{"paste refused", "hi", "paste into agent: ", true, func(t *testing.T, rex *fakeRex) {
			t.Helper()
			rex.write(t, "fail-paste", "0")
		}},
		{"second part refused", long, " parts reached agent, clear its input: ", true, func(t *testing.T, rex *fakeRex) {
			t.Helper()
			rex.write(t, "fail-paste", "1")
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			repo := newRepo(t)
			rex := newRex(t, repo)
			tm := start(t, repo, opts{rex: rex})
			tm.waitFor("send → 1 agent")
			tm.keys("]", "c")
			tm.paste(c.comment)
			tm.keys("enter")
			tm.waitFor("comment added")
			c.breakRex(t, rex)
			tm.keys("s")
			tm.waitFor(c.want, "💬 "+c.comment[:2])
			if got := strings.Contains(rex.calls(t), "block.event"); got != c.pastes {
				t.Errorf("rexdiff pastes: %v, want %v", got, c.pastes)
			}
		})
	}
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
			rex.write(t, "fail-status", "block:cc")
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

// TestSend sends from each place that can send. Then the user edits the comment
// during a send. Only a text that the agent did not get stays.
func TestSend(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	rex := newRex(t, repo)
	tm := start(t, repo, opts{rex: rex})
	tm.waitFor("send → 1 agent")
	for _, keys := range [][]string{{"s"}, {"S"}, {"q", "s"}, {"l", "s"}} {
		text := "hi " + strings.Join(keys, "")
		comment(tm, text)
		tm.waitGone("sent 1 comment")
		tm.keys(keys...)
		tm.waitFor("sent 1 comment to agent")
		tm.waitGone("💬")
		rex.expectCalls(t, `"payload":{"text":"a.go:4 (removed)\n-\treturn 1\n`+text+`\n"}`)
	}
	rex.expectCalls(t,
		`block.event {"block_id":"block:pi","event":{"type":"paste",`+
			`"payload":{"text":"a.go:4 (removed)\n-\treturn 1\nhi s\n"}}}`,
		`session.focus_block {"block_id":"block:pi"}`)

	comment(tm, "hi")
	release := hold(t, rex.dir)
	tm.click("send → 1 agent", 1)
	rex.expectCalls(t, `"payload":{"text":"a.go:4 (removed)\n-\treturn 1\nhi\n"}`)
	tm.keys("l", "e", " ")
	tm.typed("edit")
	tm.keys("enter")
	tm.waitFor("a.go:4 (removed)  hi edit")
	release()
	tm.keys("esc")
	tm.waitFor("sent 1 comment to agent", "💬 hi edit")

	release = hold(t, rex.dir)
	tm.keys("s")
	rex.expectCalls(t, `\nhi edit\n"}`)
	tm.click("💬 hi edit", 1)
	tm.waitFor("│ hi edit")
	release()
	tm.waitGone("●1")
	tm.keys("enter") // the agent has this text already
	tm.waitGone("hi edit")
}

func TestSendWithoutAgent(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{})
	comment(tm, "hi")
	tm.keys("s")
	tm.waitFor("not in Rex")
	tm.waitFor("💬 hi")
}

// TestAgentPicker picks an agent with the keys, and then with the mouse.
func TestAgentPicker(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	rex := newRex(t, repo)
	rex.addAgent(t, "block:fix", "fix bug 3", "codex")
	rex.addAgent(t, "block:cc", "cc", "claude-code")
	tm := start(t, repo, opts{rex: rex})
	tm.waitFor("send → 3 agents")
	comment(tm, "hi")
	tm.keys("s")
	if s := tm.waitFor("send to which agent?", "▶ 1  agent", "2  fix bug 3", "3  cc"); strings.Contains(s, "sending…") {
		t.Errorf("the list says that it sends. The screen shows:\n%s", s)
	}
	tm.keys("down", "down")
	tm.waitCursor("3  cc")
	tm.keys("up", "up")
	tm.waitCursor("1  agent")
	tm.keys("3") // the number of cc, and not the 3 in a name
	tm.waitCursor("3  cc")
	tm.waitGone("fix bug 3")
	tm.keys("bs")
	tm.waitCursor("1  agent")
	tm.typed("cc")
	tm.waitCursor("3  cc")
	tm.keys("enter")
	tm.waitFor("sent 1 comment to cc")
	rex.expectCalls(t, `block.event {"block_id":"block:cc"`)

	// The first click on an agent only selects it, also if a filter put another
	// agent in the row of the last click.
	sent := strings.Count(rex.calls(t), "block.event")
	comment(tm, "ho")
	tm.keys("s")
	tm.waitCursor("3  cc") // the last one
	tm.click("1  agent", 1)
	tm.waitCursor("1  agent")
	tm.typed("fix")
	tm.waitCursor("2  fix bug 3")
	tm.click("2  fix bug 3", 1)
	tm.keys("bs", "bs", "bs")
	tm.waitFor("send to which agent?", "1  agent")
	if n := strings.Count(rex.calls(t), "block.event"); n != sent {
		t.Fatalf("one click on an agent sends the review. The calls of rex are:\n%s", rex.calls(t))
	}
	tm.click("2  fix bug 3", 2)
	tm.waitFor("sent 1 comment to fix bug 3")
}

// TestSendDuringSlowGit sends to an agent that moved to a directory that rexdiff
// does not know. git says who owns it, but the send does not wait for that.
func TestSendDuringSlowGit(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	rex := newRex(t, repo)
	rex.addAgent(t, "block:cc", "cc", "claude-code")
	rex.write(t, "process.block:cc", recorded(t, "process.json", "{{CWD}}", t.TempDir()))
	bin := tools(t, map[string]string{"git": `case "$*" in
*"-C "*" --show-toplevel")
	echo asked >> "${0%/*}/asked"
	trap 'echo stopped >> "${0%/*}/asked"; exit 1' TERM
	` + waitHeld + ` ;;
esac
` + realGit})
	asked := filepath.Join(bin, "asked")
	log := filepath.Join(t.TempDir(), "log")
	tm := start(t, repo, opts{rex: rex, path: bin, args: []string{"-log", log}})
	tm.waitFor("send → 2 agents")
	comment(tm, "hi")
	rex.write(t, "process.block:pi", recorded(t, "process.json", "{{CWD}}", filepath.Join(repo, "docs")))
	release := hold(t, bin)
	tm.keys("s")
	tm.waitFor("sent 1 comment to agent")
	if s := read(t, asked); strings.Contains(s, "stopped") {
		t.Error("the send waits until rexdiff stops git")
	}
	release()
	rex.setState(t, "working")
	waitFile(t, log, "the start of a turn", func(s string) bool { return strings.Contains(s, `msg="turn start"`) })

	// The next list of agents has no new directory, so git has nothing to say.
	before := read(t, asked)
	rex.addAgent(t, "block:new", "new", "codex")
	rex.add(t, "events", `{"payload":{"event":{"type":"block_closed","payload":{"block_id":"block:cc"}}}}`)
	tm.waitFor("send → 3 agents")
	if now := read(t, asked); now != before {
		t.Errorf("rexdiff asks git again who owns a directory. Before the list:\n%safter it:\n%s", before, now)
	}
}
