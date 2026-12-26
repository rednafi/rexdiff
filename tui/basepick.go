package tui

import (
	"context"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/rednafi/rexdiff/vcs"
)

const branchTimeout = 5 * time.Second

type branchesMsg struct {
	ov       *overlay
	branches []string
	err      error
}

func (m *model) openBasePicker() tea.Cmd {
	switch {
	case m.onPRTab():
		return nil
	case m.baseFromFlag:
		m.flash("the -base flag sets the base")
		return nil
	}
	ov := newOverlay(overlayBase, "base branch for the branch scope (or type any ref)")
	repo := m.repo
	cmd, stop := m.stoppable(branchTimeout, "branch list", func(ctx context.Context) tea.Msg {
		branches, err := repo.Branches(ctx)
		return branchesMsg{ov: ov, branches: branches, err: err}
	})
	ov.loading, ov.stop = true, stop
	m.openOverlay(ov)
	return cmd
}

func (m *model) onBranches(msg branchesMsg) {
	ov := msg.ov
	if m.overlay != ov {
		return // the user closed the list
	}
	ov.loading, ov.stop = false, nil
	if msg.err != nil {
		m.closeOverlay()
		m.flash("branch list failed: " + msg.err.Error())
		return
	}
	prBase := ""
	if pr := m.pr.pr; pr != nil && pr.State == vcs.PROpen {
		prBase = pr.Base
	}
	defaultBase := strings.TrimPrefix(m.defaultBase, "origin/")
	current := strings.TrimPrefix(m.base, "origin/")
	// Each group keeps the order of msg.branches, which is newest first.
	var groups [3][]overlayItem
	for _, b := range msg.branches {
		var tags []string
		name, g := strings.TrimPrefix(b, "origin/"), 2
		if name == prBase {
			tags, g = append(tags, "pr base"), 0
		}
		if name == defaultBase {
			tags, g = append(tags, "default"), min(g, 1)
		}
		if name == current {
			tags = append(tags, "current")
		}
		groups[g] = append(groups[g], overlayItem{label: b, id: b, tag: strings.Join(tags, " ")})
	}
	items := slices.Concat(groups[:]...)
	ov.current = max(slices.IndexFunc(items, func(it overlayItem) bool {
		return strings.TrimPrefix(it.id, "origin/") == current
	}), 0)
	ov.setItems(items)
	ov.resetCursor()
}

// baseRef prefers a valid typed ref, such as a tag, over the first match.
// A match that the user moves the cursor to wins over the typed text.
func (m *model) baseRef(it *overlayItem) (ref string, ok bool) {
	ctx, done := m.gitContext("base resolve")
	defer done(nil)
	ref = strings.TrimSpace(m.overlay.input.Value())
	_, err := m.repo.ResolveRev(ctx, ref)
	if it != nil && (ref == "" || err != nil || m.overlay.cur > 0) {
		ref = it.id
		_, err = m.repo.ResolveRev(ctx, ref)
	}
	return ref, ref != "" && err == nil
}
