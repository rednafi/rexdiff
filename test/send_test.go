package test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/rednafi/rexdiff/internal/testgit"
)

// TestCommentListKeys copies and sends from the comment list.
func TestCommentListKeys(t *testing.T) {
	t.Parallel()
	repo, clip := newRepo(t), clipboard(t)
	rex := newRex(t, repo)
	tm := start(t, repo, opts{rex: rex, path: clip, env: clipEnv})
	tm.waitFor("send → 1 agent")
	comment(tm, "one")
	tm.keys("l")
	tm.waitFor("Comments (1)", "send 1", "copy")
	tm.keys("y")
	tm.waitGone("Comments (1)", "💬") // the list has no comments left, so it closes
	waitFile(t, filepath.Join(clip, "clip"), "one", func(s string) bool { return strings.Contains(s, "one") })
	comment(tm, "two")
	tm.keys("l")
	tm.waitFor("Comments (1)")
	tm.keys("s")
	tm.waitGone("Comments (1)", "💬")
	rex.expectCalls(t, `\ntwo`)
}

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

// TestSendWithOpenBox opens a comment box while rexdiff asks Rex for the
// agents. The list of agents must not hide the box.
func TestSendWithOpenBox(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	rex := newRex(t, repo)
	rex.addAgent(t, "block:cc", "cc", "claude-code")
	rex.status(t, "block:cc", "claude-code", "blocked")
	slow := tools(t, map[string]string{"rex": `case "$*" in *list_blocks*) ` + waitHeld + ` ;; esac
exec "` + filepath.Join(rex.dir, "rex") + `" "$@"
`})
	tm := start(t, repo, opts{rex: rex, env: []string{"REX_BIN_DIR=" + slow}})
	tm.waitFor("send → 2 agents")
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
}

// The click on the agents in the header sends, as s does.
func TestHeaderSend(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	tm := start(t, repo, opts{rex: newRex(t, repo)})
	tm.waitFor("send → 1 agent")
	comment(tm, "hi")
	tm.click("send → 1 agent", 1)
	tm.waitFor("sent 1 comment to agent")
	tm.waitGone("💬")
}

// TestAgentClosesInTurn checks that a turn ends when its agent closes.
func TestAgentClosesInTurn(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	rex := newRex(t, repo)
	log := filepath.Join(t.TempDir(), "log")
	tm := start(t, repo, opts{rex: rex, args: []string{"-log", log}})
	tm.waitFor("send → 1 agent")
	rex.setState(t, "working")
	waitFile(t, log, "the start of a turn", func(s string) bool { return strings.Contains(s, `msg="turn start"`) })
	testgit.WriteFile(t, repo, "t.go", "package a\n")
	tm.keys("t")
	tm.waitFor("pi working", "A t.go")
	rex.add(t, "events", `{"payload":{"event":{"type":"block_closed","payload":{"block_id":"block:pi"}}}}`)
	tm.waitGone("pi working")
	tm.waitFor("no agent", "ago", "A t.go")
}
