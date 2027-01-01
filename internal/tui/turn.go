package tui

import (
	"context"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/rednafi/rexdiff/internal/rex"
)

type member struct {
	block, app string
	state      rex.State
	since      time.Time // when Rex received the state
}

// If a directory or its repository membership is not known yet, ok is false.
// Then askBlock or askDir names what to query asynchronously.
func (m *model) turnMembers() (ms []member, askBlock, askDir string, ok bool) {
	var beside []member
	for _, block := range slices.Sorted(maps.Keys(m.agents)) {
		a := m.agents[block]
		if a.state == "" || a.app == appName || (m.rex != nil && block == m.rex.Block()) {
			continue
		}
		if !a.hasCwd {
			if m.rex == nil {
				return nil, "", "", false
			}
			return nil, block, "", false
		}
		in, known := m.ownsDir[a.cwd]
		if !known {
			return nil, "", a.cwd, false
		}
		agent := member{block, a.app, a.state, a.since}
		switch {
		case in:
			ms = append(ms, agent)
		case block == m.beside:
			beside = append(beside, agent)
		}
	}
	m.ownsErr = ""
	if len(ms) == 0 {
		// The agent beside rexdiff can work above the repository, for example
		// in the parent of a submodule.
		ms = beside
	}
	return ms, "", "", true
}

func (m *model) askCwd(block string) tea.Cmd {
	a := m.agents[block]
	if a.asking {
		return nil
	}
	a.asking = true
	c, repo := m.rex, m.repo
	return m.timed(rexTimeout, "rex cwd", func(ctx context.Context) tea.Msg {
		cwd, err := c.Cwd(ctx, block)
		msg := cwdMsg{block: block, cwd: cwd, err: err}
		if err == nil {
			if in, oerr := repo.Owns(ctx, cwd); oerr == nil {
				msg.owns, msg.hasOwns = in, true
			}
		}
		return msg
	})
}

// onCwd lets the next state change ask again after an error.
func (m *model) onCwd(msg cwdMsg) tea.Cmd {
	a := m.agents[msg.block]
	if a == nil {
		return nil // the block has closed
	}
	a.asking = false
	if msg.err != nil {
		m.log.Debug("agent cwd failed", "block", msg.block, "err", msg.err)
		return nil
	}
	a.cwd, a.hasCwd = msg.cwd, true
	if msg.hasOwns {
		m.cacheOwns(msg.cwd, msg.owns)
	}
	return m.observeTurn()
}

func (m *model) cacheOwns(dir string, in bool) {
	if m.ownsDir == nil {
		m.ownsDir = map[string]bool{}
	}
	m.ownsDir[dir] = in
}

func (m *model) askOwns(dir string) tea.Cmd {
	if m.ownsAsking[dir] {
		return nil
	}
	if m.ownsAsking == nil {
		m.ownsAsking = map[string]bool{}
	}
	m.ownsAsking[dir] = true
	repo := m.repo
	return m.timed(gitTimeout, "owns", func(ctx context.Context) tea.Msg {
		in, err := repo.Owns(ctx, dir)
		return ownsMsg{dir: dir, in: in, err: err}
	})
}

func (m *model) onOwns(msg ownsMsg) tea.Cmd {
	delete(m.ownsAsking, msg.dir)
	if msg.err != nil {
		// Every event tries again, so log each distinct error only once.
		if text := msg.err.Error(); text != m.ownsErr {
			m.ownsErr = text
			m.log.Warn("agent membership failed", "err", msg.err)
		}
		return nil
	}
	m.ownsErr = ""
	m.cacheOwns(msg.dir, msg.in)
	return m.observeTurn()
}

func (m *model) observeTurn() tea.Cmd {
	if !m.agentsSampled {
		return nil
	}
	ms, askBlock, askDir, ok := m.turnMembers()
	if askBlock != "" {
		return m.askCwd(askBlock)
	}
	if askDir != "" {
		return m.askOwns(askDir)
	}
	if !ok {
		return nil // keep the previous state
	}
	states := make([]rex.State, len(ms))
	for i, a := range ms {
		states[i] = a.state
	}
	m.agentWaits = slices.Contains(states, rex.StateBlocked) && !slices.Contains(states, rex.StateWorking)
	here := len(ms) > 0
	if m.agentInRepo == nil || *m.agentInRepo != here {
		m.agentInRepo = new(here)
		if m.scope == ScopeLastTurn && m.turn == nil {
			m.requestReload() // show the updated waiting message
		}
	}
	isRunning := m.pendingTurn != nil || m.turn != nil && m.turn.running
	switch m.tracker.Observe(states...) {
	case rex.TurnMissedStart:
		if !isRunning {
			m.turns++
			return m.forgetTurn(m.turns)
		}
	case rex.TurnStarted:
		return m.startTurn(ms)
	case rex.TurnEnded:
		return m.endTurn()
	case rex.TurnMissedEnd:
		if isRunning {
			return m.endTurn()
		}
	}
	return nil
}

func (m *model) turnWaitNote() string {
	if m.pendingTurn != nil {
		return "no changes in this turn yet"
	}
	if m.turnUnknown {
		return "the last turn started before rexdiff could snapshot it"
	}
	if m.agentInRepo != nil && !*m.agentInRepo {
		return "no agent works here"
	}
	return "waiting for the first turn"
}

// raceBefore is how long an agent can write files before Rex receives the
// working state.
const raceBefore = time.Second

func (m *model) startTurn(ms []member) tea.Cmd {
	// A turn starts only when some member is working, so i is valid.
	i := slices.IndexFunc(ms, func(a member) bool { return a.state == rex.StateWorking })
	m.turns++
	t := &turnState{number: m.turns, app: ms[i].app, running: true, at: time.Now()}
	m.pendingTurn = t
	m.showTurn()
	a, repo, watch := ms[i], m.repo, m.watch
	return m.timed(reloadTimeout, "turn snapshot", func(ctx context.Context) tea.Msg {
		tree, _, err := repo.Snapshot(ctx)
		msg := turnStartMsg{turn: t, agent: a, tree: tree, snapped: time.Now(), err: err}
		if watch != nil && err == nil {
			// LastWrite waits for a watcher check, so do not call it in
			// Update. A write after the snapshot does not hide one before it.
			w, err := watch.LastWrite(ctx, msg.snapped)
			msg.write, msg.err = w, err
			msg.raced = !w.Before(a.since.Add(-raceBefore)) && !w.After(msg.snapped)
		}
		return msg
	})
}

type turnStartMsg struct {
	turn    *turnState
	agent   member // the first working agent in the turn
	tree    string
	snapped time.Time // when the snapshot finished
	write   time.Time // the last write before snapped, or zero
	raced   bool      // write happened in the window just before the snapshot
	err     error
}

// onTurnStart forgets the turn if its snapshot can have a write of the agent:
// one from raceBefore before the start up to the snapshot.
func (m *model) onTurnStart(msg turnStartMsg) tea.Cmd {
	t := msg.turn
	if msg.err != nil || msg.raced {
		if msg.err != nil {
			m.log.Warn("turn snapshot failed", "err", msg.err)
		} else {
			m.log.Debug("turn raced", "block", msg.agent.block, "write", msg.write)
		}
		if t == m.pendingTurn {
			m.pendingTurn = nil
		}
		return m.forgetTurn(t.number)
	}
	m.log.Debug("turn start", "block", msg.agent.block, "tree", msg.tree)
	t.tree = msg.tree
	// The turn can have changed a file since the snapshot, and have ended.
	return m.checkTurn(t)
}

// checkTurn finds out whether t has changed a file.
func (m *model) checkTurn(t *turnState) tea.Cmd {
	end, repo := !t.running, m.repo
	if m.turnChecking && !end {
		m.turnCheckAgain = true // the check in progress can miss the last write
		return nil
	}
	m.turnChecking = m.turnChecking || !end
	return m.timed(reloadTimeout, "turn check", func(ctx context.Context) tea.Msg {
		tree, _, err := repo.Snapshot(ctx)
		return turnCheckMsg{turn: t, end: end, tree: tree, err: err}
	})
}

type turnCheckMsg struct {
	turn *turnState
	end  bool // the check was made at the end of the turn
	tree string
	err  error
}

func (m *model) onTurnCheck(msg turnCheckMsg) tea.Cmd {
	checkAgain := !msg.end && m.turnCheckAgain
	if !msg.end {
		m.turnChecking, m.turnCheckAgain = false, false
	}
	switch {
	case msg.err != nil:
		m.log.Warn("turn change check failed", "err", msg.err)
		if msg.end {
			return m.forgetTurn(msg.turn.number)
		}
	case msg.tree == msg.turn.tree:
		// Nothing changed during the turn.
	case msg.end || msg.turn == m.pendingTurn:
		return m.promoteTurn(msg.turn)
	}
	if t := m.pendingTurn; checkAgain && t != nil && t.tree != "" {
		return m.checkTurn(t)
	}
	return nil
}

// forgetTurn is for a turn whose start state is not known.
func (m *model) forgetTurn(number int) tea.Cmd {
	if number < m.shownTurn {
		return nil // a later turn shows
	}
	m.shownTurn, m.turn, m.turnUnknown = number, nil, true
	m.showTurn()
	return m.saveTurn(turnState{})
}

func (m *model) promoteTurn(t *turnState) tea.Cmd {
	if m.pendingTurn == t {
		m.pendingTurn = nil
	}
	if t.number < m.shownTurn {
		return nil // a later turn shows
	}
	m.shownTurn, m.turn, m.turnUnknown = t.number, t, false
	m.showTurn()
	return m.saveTurn(*t)
}

// showTurn shows the changes of the last turn, or why there are none.
func (m *model) showTurn() {
	if m.scope == ScopeLastTurn {
		m.requestReload()
	}
}

// turnSaver writes only the latest turn, because two saves can run in any order.
type turnSaver struct {
	mu     sync.Mutex // held during a save
	latest atomic.Pointer[turnState]
}

// saveTurn deletes the saved turn if t has no tree.
func (m *model) saveTurn(t turnState) tea.Cmd {
	repo, log, saves := m.repo, m.log, m.turnSaves
	saves.latest.Store(&t)
	return m.timed(reloadTimeout, "turn save", func(ctx context.Context) tea.Msg {
		saves.mu.Lock()
		defer saves.mu.Unlock()
		t := saves.latest.Load()
		if err := repo.SaveTurn(ctx, t.tree, t.tree != "" && !t.running); err != nil {
			log.Warn("turn baseline ref write failed", "err", err)
		}
		return nil
	})
}

// endTurn checks the pending turn. Changes after the end do not belong to
// the turn.
func (m *model) endTurn() tea.Cmd {
	var cmds []tea.Cmd
	if t := m.pendingTurn; t != nil {
		t.running, t.at = false, time.Now()
		m.pendingTurn = nil
		if t.tree != "" { // or onTurnStart checks it
			cmds = append(cmds, m.checkTurn(t))
		}
	}
	if t := m.turn; t != nil && t.running {
		t.running, t.at = false, time.Now()
		cmds = append(cmds, m.saveTurn(*t))
	}
	m.showTurn()
	return tea.Batch(cmds...)
}
