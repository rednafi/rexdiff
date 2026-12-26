package tui

import (
	"context"
	"maps"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/rednafi/rexdiff/rex"
)

type member struct {
	block, app string
	state      rex.State
	since      time.Time // when Rex received the state
}

// If a directory is not known, ok is false. Then ask is that agent's block
// if Rex can tell the directory.
func (m *model) turnMembers() (ms []member, ask string, ok bool) {
	var beside []member
	for _, block := range slices.Sorted(maps.Keys(m.agents)) {
		a := m.agents[block]
		if a.state == "" || a.app == appName || (m.rex != nil && block == m.rex.Block()) {
			continue
		}
		if !a.hasCwd {
			if m.rex == nil {
				return nil, "", false
			}
			return nil, block, false
		}
		in, err := m.owns(a.cwd)
		if err != nil {
			// Every event tries again, so log each distinct error only
			// once.
			if text := err.Error(); text != m.ownsErr {
				m.ownsErr = text
				m.log.Warn("agent membership failed", "err", err)
			}
			return nil, "", false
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
	return ms, "", true
}

func (m *model) askCwd(block string) tea.Cmd {
	a := m.agents[block]
	if a.asking {
		return nil
	}
	a.asking = true
	c := m.rex
	return m.timed(rexTimeout, "rex cwd", func(ctx context.Context) tea.Msg {
		cwd, err := c.Cwd(ctx, block)
		return cwdMsg{block: block, cwd: cwd, err: err}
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
	return m.observeTurn()
}

// owns caches each answer. The top of the working tree does not move, and
// every Rex event asks again on the UI goroutine.
func (m *model) owns(dir string) (bool, error) {
	if in, ok := m.ownsDir[dir]; ok {
		return in, nil
	}
	ctx, done := m.gitContext("owns")
	in, err := m.repo.Owns(ctx, dir)
	done(nil)
	if err == nil {
		if m.ownsDir == nil {
			m.ownsDir = map[string]bool{}
		}
		m.ownsDir[dir] = in
	}
	return in, err
}

func (m *model) observeTurn() tea.Cmd {
	if !m.agentsSampled {
		return nil
	}
	ms, ask, ok := m.turnMembers()
	if ask != "" {
		return m.askCwd(ask)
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
	missedStart := m.tracker.MissedStart(states...) && !isRunning
	missedEnd := m.tracker.MissedEnd(states...) && isRunning
	started, ended := m.tracker.Observe(states...)
	switch {
	case missedStart:
		return m.forgetTurn()
	case started:
		return m.startTurn(ms)
	case ended, missedEnd:
		return m.endTurn()
	}
	return nil
}

func (m *model) turnWaitNote() string {
	if m.turnRaced {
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
	m.pendingTurn = nil
	m.turnGen++
	// A turn starts only when some member is working, so i is valid.
	i := slices.IndexFunc(ms, func(a member) bool { return a.state == rex.StateWorking })
	gen, a, repo, watch := m.turnGen, ms[i], m.repo, m.watch
	return m.timed(reloadTimeout, "turn snapshot", func(ctx context.Context) tea.Msg {
		tree, err := repo.SnapshotTree(ctx)
		msg := turnStartMsg{gen: gen, agent: a, tree: tree, snapped: time.Now(), err: err}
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
	gen     int    // the value of model.turnGen when the snapshot started
	agent   member // the first working agent in the turn
	tree    string
	snapped time.Time // when the snapshot finished
	write   time.Time // the last write before snapped, or zero
	raced   bool      // write happened in the window just before the snapshot
	err     error
}

// onTurnStart keeps the turn pending until it changes a file. A write from
// raceBefore before the start up to the snapshot can be in the snapshot.
// Then it forgets the turn.
func (m *model) onTurnStart(msg turnStartMsg) tea.Cmd {
	if msg.gen != m.turnGen {
		return nil
	}
	if msg.err != nil {
		m.log.Warn("turn snapshot failed", "err", msg.err)
		return m.forgetTurn()
	}
	a := msg.agent
	if msg.raced {
		m.log.Debug("turn raced", "block", a.block, "write", msg.write)
		return m.forgetTurn()
	}
	m.log.Debug("turn start", "block", a.block, "tree", msg.tree)
	m.pendingTurn = &turnState{
		app:     a.app,
		tree:    msg.tree,
		running: true,
		at:      time.Now(),
	}
	return nil
}

func (m *model) scheduleTurnCheck(end bool) tea.Cmd {
	if m.turnChecking && !end {
		return nil
	}
	m.turnChecking = m.turnChecking || !end
	p, gen, repo := m.pendingTurn, m.turnGen, m.repo
	return m.timed(reloadTimeout, "turn check", func(ctx context.Context) tea.Msg {
		tree, err := repo.SnapshotTree(ctx)
		return turnCheckMsg{turn: p, gen: gen, end: end, tree: tree, err: err}
	})
}

type turnCheckMsg struct {
	turn *turnState
	gen  int  // the value of model.turnGen when the check started
	end  bool // the check was made at the end of the turn
	tree string
	err  error
}

func (m *model) onTurnCheck(msg turnCheckMsg) tea.Cmd {
	if !msg.end {
		m.turnChecking = false
	}
	switch {
	case msg.err != nil:
		m.log.Warn("turn change check failed", "err", msg.err)
		if msg.end && msg.gen == m.turnGen {
			return m.forgetTurn()
		}
	case msg.tree == msg.turn.tree:
		// Nothing changed during the turn.
	case msg.end && msg.gen == m.turnGen:
		return m.promoteTurn(msg.turn)
	case !msg.end && msg.turn == m.pendingTurn:
		return m.promoteTurn(msg.turn)
	}
	return nil
}

// forgetTurn is for a new turn whose start state is not known.
func (m *model) forgetTurn() tea.Cmd {
	m.turn, m.turnRaced = nil, true
	if m.scope == ScopeLastTurn {
		m.requestReload()
	}
	return m.saveTurn(turnState{})
}

func (m *model) promoteTurn(t *turnState) tea.Cmd {
	m.turn, m.turnRaced = t, false
	if m.pendingTurn == t {
		m.pendingTurn = nil
	}
	if m.scope == ScopeLastTurn {
		m.requestReload()
	}
	return m.saveTurn(*t)
}

// saveTurn deletes the saved turn if t has no tree.
func (m *model) saveTurn(t turnState) tea.Cmd {
	repo, log := m.repo, m.log
	return m.timed(reloadTimeout, "turn save", func(ctx context.Context) tea.Msg {
		err := repo.SaveTurn(ctx, t.tree)
		if err == nil && t.tree != "" && !t.running {
			err = repo.SaveTurnEnd(ctx)
		}
		if err != nil {
			log.Warn("turn baseline ref write failed", "err", err)
		}
		return nil
	})
}

// endTurn checks the pending turn. Changes after the end do not belong to
// the turn.
func (m *model) endTurn() tea.Cmd {
	m.turnGen++ // ignore a turn start whose snapshot has not arrived yet
	var cmds []tea.Cmd
	if p := m.pendingTurn; p != nil {
		p.running, p.at = false, time.Now()
		cmds = append(cmds, m.scheduleTurnCheck(true))
		m.pendingTurn = nil
	}
	if t := m.turn; t != nil && t.running {
		t.running, t.at = false, time.Now()
		cmds = append(cmds, m.saveTurn(*t))
	}
	if m.scope == ScopeLastTurn {
		m.requestReload()
	}
	return tea.Batch(cmds...)
}
