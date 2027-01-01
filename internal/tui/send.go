package tui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/proc"
	"github.com/rednafi/rexdiff/internal/rex"
)

// maxSend is in bytes. Rex limits one paste to about 64 KB, so
// rex.Client.SendReview sends a long review in parts.
const maxSend = 256 << 10

// fetchAgents also asks git about the directories that m.ownsDir does not
// know. A send does not wait for that.
func (m *model) fetchAgents(msg agentsMsg) tea.Cmd {
	c, repo := m.rex, m.repo
	known := maps.Clone(m.ownsDir)
	msg.gen = m.agentsGen
	return m.timed(rexTimeout, "agent list", func(ctx context.Context) tea.Msg {
		agents, err := c.Agents(ctx)
		isRexdiff := func(a rex.Agent) bool { return a.Status.App == appName }
		agents = slices.DeleteFunc(agents, isRexdiff)
		if !msg.send && errors.Is(err, rex.ErrAgentCheck) {
			err = nil // a turn needs only the agents that answer, but a send needs all
		}
		if err == nil && !msg.send {
			msg.owns = make(map[string]bool, len(agents))
			for _, a := range agents {
				_, cached := known[a.Cwd]
				_, done := msg.owns[a.Cwd]
				if a.Cwd == "" || cached || done {
					continue
				}
				if in, oerr := repo.Owns(ctx, a.Cwd); oerr == nil {
					msg.owns[a.Cwd] = in
				}
			}
		}
		msg.agents, msg.err = agents, err
		return msg
	})
}

const rexTimeout = 10 * time.Second

// inRepo counts an empty dir, which is unknown, as inside.
func (m *model) inRepo(dir string) bool { return dir == "" || m.repo.Contains(dir) }

func (m *model) agent(block string) *agentState {
	a := m.agents[block]
	if a == nil {
		a = &agentState{}
		m.agents[block] = a
	}
	return a
}

// onEvent forgets all agents after a reconnection and lists them again.
// Then the next state does not start a turn.
func (m *model) onEvent(e rex.Event) tea.Cmd {
	switch e.Kind {
	case rex.EventError:
		m.log.Warn("rex events failed", "err", e.Err)
		return nil
	case rex.EventReconnect:
		m.tracker.MarkGap()
		clear(m.agents)
		m.agentsSampled = false
		m.agentsGen++
		return m.fetchAgents(agentsMsg{})
	case rex.EventClosed:
		delete(m.agents, e.Block)
		m.agentsGen++ // a list on its way can still have the block
		return tea.Batch(m.observeTurn(), m.fetchAgents(agentsMsg{}))
	case rex.EventStatus:
		var askCwd tea.Cmd
		app, state := e.Status.App, e.Status.State
		m.log.Debug("status", "block", e.Block, "app", app, "state", state)
		a := m.agent(e.Block)
		a.app, a.state, a.since = app, state, cmp.Or(e.Status.At, time.Now())
		// The agent can have moved to another directory since its last turn.
		if state != rex.StateWorking && app != appName {
			askCwd = m.askCwd(e.Block)
		}
		return tea.Batch(askCwd, m.observeTurn())
	}
	return nil
}

// onAgents ignores the states in a list from before a reconnection or the end
// of a block, because they can be out of date.
func (m *model) onAgents(msg agentsMsg) tea.Cmd {
	stale := msg.gen != m.agentsGen
	if stale && !msg.send {
		return nil // a new list follows
	}
	if !stale {
		for dir, in := range msg.owns {
			m.cacheOwns(dir, in)
		}
		m.storeAgents(msg.agents)
	}
	switch {
	case stale:
		// A stale list says nothing about the current connection.
	case msg.err == nil:
		m.agentsSampled = true
	case !m.agentsSampled && !msg.send:
		// Turns cannot be tracked until a list succeeds, so try again
		// later.
		m.log.Warn("agent list failed", "err", msg.err)
		m.sampleRetry.fail(time.Now())
	}
	// storeAgents resets each agent's state, including any cwd request in
	// progress, so observeTurn may ask for the cwd again.
	turn := m.observeTurn()
	if !msg.send {
		return turn
	}
	// The model already waits for the answer of turn, so run it whatever
	// happens to the send.
	return tea.Batch(turn, m.sendToAgent(msg))
}

// sendToAgent sends the review to the only agent that works here or beside
// rexdiff, or lets the user pick one.
func (m *model) sendToAgent(msg agentsMsg) tea.Cmd {
	m.sends--
	switch {
	case msg.err != nil && len(msg.agents) == 0:
		m.flashCopy(msg.err.Error())
		return nil
	case m.comments.Len() == 0: // copied or deleted since s
		m.flashNoComments()
		return nil
	}
	choices := msg.agents
	here := func(a rex.Agent) bool { return m.inRepo(a.Cwd) }
	elsewhere := func(a rex.Agent) bool { return !here(a) && a.Block != m.beside }
	if slices.ContainsFunc(choices, here) {
		choices = slices.DeleteFunc(choices, elsewhere)
	}
	switch {
	case len(choices) == 0:
		m.flashCopy("no agent in this session")
		return nil
	case len(choices) == 1 && !elsewhere(choices[0]) && msg.err == nil:
		return m.pasteReview(choices[0])
	case m.mode != modeNormal && !m.inCommentsOverlay():
		// A picker on top of the comment box could hide it and lose the
		// comment. The picker can replace the comment list.
		m.flash("several agents: close the box, then press " +
			firstKey(m.keys.Send) + " to pick one")
		return nil
	}
	m.openAgentPicker(choices)
	if msg.err != nil { // the picker can lack an agent
		m.flash(msg.err.Error())
	}
	return nil
}

func (m *model) storeAgents(agents []rex.Agent) {
	for _, a := range agents {
		listed := agentState{
			app:    a.Status.App,
			state:  a.Status.State,
			since:  cmp.Or(a.Status.At, time.Now()),
			cwd:    a.Cwd,
			hasCwd: a.Cwd != "", // if false, askCwd asks Rex for it
		}
		known := m.agent(a.Block)
		if known.since.After(listed.since) { // an event came while Rex made the list
			listed.app, listed.state, listed.since = known.app, known.state, known.since
		}
		*known = listed
	}
}

func (m *model) commentTexts() map[int]string {
	texts := map[int]string{}
	for _, c := range m.comments.All() {
		texts[c.ID] = c.Text
	}
	return texts
}

// reviewText names each file from agentDir, so that the agent opens the
// right file.
func (m *model) reviewText(agentDir string) string {
	m.followComments(m.comments.All())
	return m.comments.Review(m.cfg.ReviewPrefix, m.repo.PathFrom(agentDir))
}

func (m *model) pasteReview(a rex.Agent) tea.Cmd {
	// The newline keeps the next review on its own line if the user has not
	// pressed Enter by then.
	text, sent := m.reviewText(a.Cwd)+"\n", m.commentTexts()
	if len(text) > maxSend {
		m.flashCopy("review too large to send")
		return nil
	}
	m.sends++
	c := m.rex
	return m.timed(rexTimeout, "send", func(ctx context.Context) tea.Msg {
		// onSent ignores sent when err is set.
		return sentMsg{agent: a, sent: sent, err: sendReview(ctx, c, a, text)}
	})
}

func sendReview(ctx context.Context, c *rex.Client, a rex.Agent, text string) error {
	err := c.SendReview(ctx, a.Block, text)
	if err == nil {
		return nil
	}
	if partly, ok := errors.AsType[*rex.PasteError](err); ok {
		return fmt.Errorf("only %d of %d parts reached %s, clear its input: %w",
			partly.Pasted, partly.Parts, a.Name, partly.Err)
	}
	switch {
	case errors.Is(err, rex.ErrAgentCheck):
		return fmt.Errorf("check %s: %w", a.Name, err)
	case errors.Is(err, rex.ErrAgentClosed):
		return fmt.Errorf("%s closed", a.Name)
	case errors.Is(err, rex.ErrAgentBlocked):
		return fmt.Errorf("answer %s's prompt first", a.Name)
	case errors.Is(err, context.DeadlineExceeded): // the paste can have arrived
		return fmt.Errorf("no answer from Rex, look at the input of %s before you send again", a.Name)
	default:
		return fmt.Errorf("paste into %s: %w", a.Name, err)
	}
}

// onSent keeps comments that the user added or changed during the send. The
// focus moves last, so that a slow Rex does not leave the review unsent.
func (m *model) onSent(msg sentMsg) tea.Cmd {
	m.sends--
	if msg.err != nil {
		m.flashCopy(msg.err.Error())
		return nil
	}
	m.clearComments(msg.sent)
	m.lastSent = msg.agent.Block
	sent := plural(len(msg.sent), "comment")
	m.flash(fmt.Sprintf("sent %s to %s", sent, msg.agent.Name))
	if !m.cfg.focusesAgent() {
		return nil
	}
	c := m.rex
	return m.timed(rexTimeout, "focus", func(ctx context.Context) tea.Msg {
		_ = c.Focus(ctx, msg.agent.Block) // the agent has the review anyway
		return nil
	})
}

func (m *model) startSend() tea.Cmd {
	switch {
	case m.comments.Len() == 0:
		m.flashNoComments()
		return nil
	case m.rex == nil:
		m.flashCopy("not in Rex")
		return nil
	case m.sends > 0:
		m.flash("a send runs")
		return nil
	}
	m.flash("sending…")
	m.sends++
	return m.fetchAgents(agentsMsg{send: true})
}

func (m *model) copyComments() {
	if m.comments.Len() == 0 {
		m.flashNoComments()
		return
	}
	var agentDir string
	if a := m.agents[m.beside]; a != nil {
		agentDir = a.cwd
	}
	texts := m.commentTexts()
	m.copyText(m.reviewText(agentDir), "copied "+plural(len(texts), "comment"), texts)
}

const copyTimeout = 2 * time.Second

// copyText waits for the copy, so that copies happen in order.
func (m *model) copyText(text, success string, texts map[int]string) {
	ctx, cancel := proc.WithTimeout(m.ctx, copyTimeout, "copy")
	defer cancel(nil)
	err := writeClipboard(ctx, m.env, text)
	switch {
	case errors.Is(err, errNoClipboardTool):
		m.flash("copy failed: install wl-clipboard, xclip, or xsel")
	case err != nil:
		m.log.Warn("copy failed", "err", err)
		m.flash("copy failed")
	default:
		m.clearComments(texts)
		m.flash(success)
	}
}

func (m *model) inCommentsOverlay() bool {
	return m.overlay != nil && m.overlay.kind == overlayComments
}

// clearComments keeps a comment whose text no longer matches, because the
// user edited it in the meantime.
func (m *model) clearComments(texts map[int]string) {
	for id, text := range texts {
		if c := m.comments.Find(id); c != nil && c.Text == text {
			m.comments.Delete(id)
		}
	}
	switch inQuit := m.overlay != nil && m.overlay.kind == overlayQuit; {
	case !inQuit && !m.inCommentsOverlay():
	case m.comments.Len() == 0:
		m.closeOverlay()
	case inQuit:
		m.openQuit() // with the new number
	default:
		m.setCommentItems(m.overlay)
	}
}

// flashCopy cuts why, and not what the user can do.
func (m *model) flashCopy(why string) {
	hint := ", press " + firstKey(m.keys.Copy) + " to copy"
	m.flash(truncate(why, max(m.footerWidth()-ansi.StringWidth(hint), 1)) + hint)
}

func (m *model) flashNoComments() {
	m.flash("no comments yet, press " + firstKey(m.keys.Comment) + " on a line to add one")
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}
