package tui

import (
	"context"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/rednafi/rexdiff/vcs"
)

type reposMsg struct {
	members []vcs.Member
	err     error
}

func (m *model) openRepoPicker() tea.Cmd {
	repo := m.repo
	return m.timed(branchTimeout, "repository list", func(ctx context.Context) tea.Msg {
		members, err := repo.Workspace(ctx)
		return reposMsg{members: members, err: err}
	})
}

func (m *model) onRepos(msg reposMsg) {
	switch {
	case msg.err != nil:
		m.flash("repository list failed: " + msg.err.Error())
		return
	case len(msg.members) < 2:
		m.flash("no submodules here")
		return
	case m.overlay != nil:
		return
	case m.mode != modeNormal:
		// A picker on top of the comment box could hide it and lose the
		// comment.
		m.flash("close the box, then press " + firstKey(m.keys.RepoPick) + " to pick a repo")
		return
	}
	// The outermost repository has the shortest root, and the others
	// are named by their paths below it.
	top := msg.members[0].Root
	for _, mb := range msg.members {
		if len(mb.Root) < len(top) {
			top = mb.Root
		}
	}
	ov := newOverlay(overlayRepos, "review which repository?")
	var items []overlayItem
	for i, mb := range msg.members {
		label := filepath.Base(top)
		if rel, err := filepath.Rel(top, mb.Root); err == nil && rel != "." {
			label = rel
		}
		tag := ""
		if mb.Root == m.repo.Root() {
			tag, ov.cur = "current", i
		}
		items = append(items, overlayItem{
			label:  label,
			detail: plural(mb.Changes, "change"),
			tag:    tag,
			id:     mb.Root,
		})
	}
	ov.setItems(items)
	m.openOverlay(ov)
}

// switchRepo quits so that Run returns root and main starts rexdiff in it.
// Comments exist only in memory and name paths of this repository, so a
// switch with comments would lose them.
func (m *model) switchRepo(root string) tea.Cmd {
	if root == m.repo.Root() {
		return nil
	}
	if n := m.comments.Len(); n > 0 {
		m.flash("send or delete your " + plural(n, "comment") + " before you switch")
		return nil
	}
	m.switchTo = root
	return tea.Quit
}
