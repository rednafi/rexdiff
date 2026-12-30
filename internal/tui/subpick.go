package tui

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/rednafi/rexdiff/internal/review"
	"github.com/rednafi/rexdiff/internal/vcs"
)

const submoduleListTimeout = 10 * time.Second

type submodulesMsg struct {
	ov      *overlay
	items   []overlayItem
	current int
	err     error
}

func (m *model) openSubmodulePicker() tea.Cmd {
	ov := newOverlay(overlaySubmodules, "submodules")
	repo, env := m.repo, m.env
	cmd, stop := m.stoppable(submoduleListTimeout, "submodules", func(ctx context.Context) tea.Msg {
		items, current, err := listSubmoduleItems(ctx, env, repo)
		return submodulesMsg{ov: ov, items: items, current: current, err: err}
	})
	ov.loading, ov.stop = true, stop
	m.openOverlay(ov)
	return cmd
}

func (m *model) onSubmodules(msg submodulesMsg) {
	ov := msg.ov
	if m.overlay != ov {
		return // the user closed the list
	}
	ov.loading, ov.stop = false, nil
	if msg.err != nil {
		m.closeOverlay()
		m.flash("submodule list failed: " + msg.err.Error())
		return
	}
	if len(msg.items) == 0 {
		m.closeOverlay()
		m.flash("no submodules here")
		return
	}
	ov.current = msg.current
	ov.setItems(msg.items)
	ov.resetCursor()
}

// listSubmoduleItems returns the superproject and all checked-out submodules,
// with changed or commented submodules first, followed by clean ones.
func listSubmoduleItems(ctx context.Context, env []string, repo *vcs.Repo) (items []overlayItem, current int, err error) {
	parent := repo
	super, err := repo.Superproject(ctx)
	if err != nil {
		return nil, 0, err
	}
	if super != "" {
		p, err := vcs.Open(ctx, env, super)
		if err != nil {
			return nil, 0, err
		}
		defer func() { _ = p.Close() }()
		parent = p
	}
	all, err := parent.Submodules(ctx)
	if err != nil {
		return nil, 0, err
	}
	checkedOut := slices.DeleteFunc(all, func(s vcs.Submodule) bool { return !s.CheckedOut })
	if len(checkedOut) == 0 {
		return nil, 0, nil
	}
	slices.SortFunc(checkedOut, func(a, b vcs.Submodule) int { return strings.Compare(a.Path, b.Path) })

	// Best-effort status check: on huge trees or if git status fails, still
	// show every checked-out submodule instead of failing the picker.
	changedSet := map[string]bool{}
	if changed, cerr := parent.ChangedSubmodules(ctx); cerr == nil {
		for _, p := range changed {
			changedSet[p] = true
		}
	}

	rootName := filepath.Base(parent.Root())
	var parentTag string
	if parent.Root() == repo.Root() {
		parentTag = "current"
	}
	items = append(items, overlayItem{label: rootName, id: parent.Root(), tag: parentTag})

	var dirty, clean []overlayItem
	addSub := func(baseRoot, labelPrefix string, s vcs.Submodule, isChanged bool) {
		abs := filepath.Join(baseRoot, filepath.FromSlash(s.Path))
		hasUnsent := review.HasUnsent(s.StateDir)
		var tags []string
		if isChanged {
			tags = append(tags, "changed")
		}
		if hasUnsent {
			tags = append(tags, "comments")
		}
		if abs == repo.Root() {
			tags = append(tags, "current")
		}
		it := overlayItem{
			label: filepath.Join(labelPrefix, filepath.FromSlash(s.Path)),
			id:    abs,
			tag:   strings.Join(tags, " "),
		}
		if isChanged || hasUnsent {
			dirty = append(dirty, it)
		} else {
			clean = append(clean, it)
		}
	}
	for _, s := range checkedOut {
		addSub(parent.Root(), rootName, s, changedSet[s.Path])
	}

	// If currently inside a submodule that itself has checked-out nested
	// submodules, include them too so nested submodules remain reachable.
	if repo != parent {
		if nested, nerr := repo.Submodules(ctx); nerr == nil {
			nested = slices.DeleteFunc(nested, func(s vcs.Submodule) bool { return !s.CheckedOut })
			if len(nested) > 0 {
				slices.SortFunc(nested, func(a, b vcs.Submodule) int { return strings.Compare(a.Path, b.Path) })
				nestedChanged := map[string]bool{}
				if nc, ncerr := repo.ChangedSubmodules(ctx); ncerr == nil {
					for _, p := range nc {
						nestedChanged[p] = true
					}
				}
				rel, _ := filepath.Rel(parent.Root(), repo.Root())
				prefix := filepath.Join(rootName, rel)
				for _, s := range nested {
					addSub(repo.Root(), prefix, s, nestedChanged[s.Path])
				}
			}
		}
	}

	items = append(append(items, dirty...), clean...)
	cur := max(slices.IndexFunc(items, func(it overlayItem) bool { return it.id == repo.Root() }), 0)
	return items, cur, nil
}
