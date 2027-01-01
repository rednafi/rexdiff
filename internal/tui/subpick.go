package tui

import (
	"context"
	"fmt"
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

type hasSubmodulesMsg struct {
	has  bool
	name string
}

// checkSubmodules checks asynchronously whether the repository has checked-out
// submodules or sits inside a superproject, without running git status.
func (m *model) checkSubmodules() tea.Cmd {
	repo := m.repo
	return m.timed(submoduleListTimeout, "submodule check", func(ctx context.Context) tea.Msg {
		if super, err := repo.Superproject(ctx); err == nil && super != "" {
			rel, _ := filepath.Rel(super, repo.Root())
			return hasSubmodulesMsg{has: true, name: filepath.Join(filepath.Base(super), rel)}
		}
		all, err := repo.Submodules(ctx)
		if err != nil {
			return hasSubmodulesMsg{}
		}
		has := slices.ContainsFunc(all, func(s vcs.Submodule) bool { return s.CheckedOut })
		if !has {
			return hasSubmodulesMsg{}
		}
		return hasSubmodulesMsg{has: true, name: filepath.Base(repo.Root())}
	})
}

func (m *model) openSubmodulePicker() tea.Cmd {
	ov := newOverlay(overlaySubmodules, "submodules")
	ov.input.Placeholder = "filter submodules…"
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
	ov.loading, ov.stop = false, nil
	ov.title = fmt.Sprintf("submodules (%d)", len(msg.items))
	ov.current = msg.current
	ov.setItems(msg.items)
	ov.resetCursor()
}

// checkedOutSubmodules returns r's checked-out submodules sorted by path and
// a best-effort set of those with uncommitted changes.
func checkedOutSubmodules(ctx context.Context, r *vcs.Repo) ([]vcs.Submodule, map[string]bool, error) {
	all, err := r.Submodules(ctx)
	if err != nil {
		return nil, nil, err
	}
	subs := slices.DeleteFunc(all, func(s vcs.Submodule) bool { return !s.CheckedOut })
	if len(subs) == 0 {
		return nil, nil, nil
	}
	slices.SortFunc(subs, func(a, b vcs.Submodule) int { return strings.Compare(a.Path, b.Path) })
	// Best-effort status check: on huge trees or if git status fails, still
	// show every checked-out submodule instead of failing the picker.
	changed := map[string]bool{}
	if cs, cerr := r.ChangedSubmodules(ctx); cerr == nil {
		for _, p := range cs {
			changed[p] = true
		}
	}
	return subs, changed, nil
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
	subs, changedSet, err := checkedOutSubmodules(ctx, parent)
	if err != nil || len(subs) == 0 {
		return nil, 0, err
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
	for _, s := range subs {
		addSub(parent.Root(), rootName, s, changedSet[s.Path])
	}

	// If currently inside a submodule that itself has checked-out nested
	// submodules, include them too so nested submodules remain reachable.
	if repo != parent {
		if nested, nestedChanged, nerr := checkedOutSubmodules(ctx, repo); nerr == nil && len(nested) > 0 {
			rel, _ := filepath.Rel(parent.Root(), repo.Root())
			prefix := filepath.Join(rootName, rel)
			for _, s := range nested {
				addSub(repo.Root(), prefix, s, nestedChanged[s.Path])
			}
		}
	}

	items = slices.Concat(items, dirty, clean)
	// Keep changed/commented submodules visible at the top when the list is
	// long; otherwise start on the current repository.
	cur := 0
	if len(dirty) == 0 {
		cur = max(slices.IndexFunc(items, func(it overlayItem) bool { return it.id == repo.Root() }), 0)
	}
	return items, cur, nil
}
