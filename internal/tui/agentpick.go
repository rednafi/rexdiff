package tui

import (
	"fmt"
	"slices"

	"github.com/rednafi/rexdiff/internal/rex"
)

func (m *model) openAgentPicker(agents []rex.Agent) {
	ov := newOverlay(overlayAgents, "send to which agent?")
	ov.input.Placeholder = "filter agents…"
	ov.agents = agents
	var items []overlayItem
	for i, a := range agents {
		detail := a.Status.App + " · " + string(a.Status.State)
		if a.Status.State == rex.StateBlocked {
			detail = a.Status.App + " · at a prompt"
		}
		if a.Window != "" {
			detail += " · " + a.Window
		}
		tag := ""
		switch a.Block {
		case m.lastSent:
			tag, ov.current = "last used", i
		case m.beside:
			tag = "opened beside"
			if m.lastSent == "" {
				ov.current = i
			}
		}
		items = append(items, overlayItem{
			label:  fmt.Sprintf("%d  %s", i+1, a.Name), // so that a digit finds the row
			detail: detail,
			tag:    tag,
			id:     a.Block,
		})
	}
	ov.setItems(items)
	ov.resetCursor()
	m.openOverlay(ov)
	m.setFlash("") // nothing is sent yet
}

func (ov *overlay) agent(it *overlayItem) (a rex.Agent, ok bool) {
	if it == nil {
		return rex.Agent{}, false
	}
	i := slices.IndexFunc(ov.agents, func(a rex.Agent) bool { return a.Block == it.id })
	if i < 0 {
		return rex.Agent{}, false
	}
	return ov.agents[i], true
}
