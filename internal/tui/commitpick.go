package tui

import (
	"context"
	"fmt"
	"slices"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/rednafi/rexdiff/internal/vcs"
)

const commitTimeout = 10 * time.Second

type commitsMsg struct {
	ov      *overlay
	commits []vcs.Commit
	since   string // merge base, or "" for the most recent commits
	err     error
}

// hasPickedCommits returns false if an amend or a rebase replaced the picked
// commits.
func (m *model) hasPickedCommits() bool {
	if m.newest == "" {
		return false
	}
	ctx, done := m.gitContext("commit check")
	defer done(nil)
	return m.repo.InHistory(ctx, m.newest)
}

// Listing can be slow in a large repository. So the picker shows a loading
// state, and closing it stops the listing.
func (m *model) openCommitPicker() tea.Cmd {
	if m.onPRTab() {
		return nil
	}
	ov := newOverlay(overlayCommits, "commits")
	repo, base := m.repo, m.base
	cmd, stop := m.stoppable(commitTimeout, "commit list", func(ctx context.Context) tea.Msg {
		since, err := repo.MergeBaseCommit(ctx, base)
		if head, headErr := repo.ResolveRev(ctx, "HEAD"); err != nil || headErr != nil || since == head {
			since = ""
		}
		commits, err := repo.Commits(ctx, since)
		return commitsMsg{ov: ov, commits: commits, since: since, err: err}
	})
	ov.loading, ov.stop = true, stop
	m.openOverlay(ov)
	return cmd
}

// onCommits does nothing if the picker that asked for the commits has
// closed. This stops a slow list from opening the picker again.
func (m *model) onCommits(msg commitsMsg) {
	ov := msg.ov
	if m.overlay != ov || m.tab == tabPR {
		return
	}
	if msg.err != nil {
		m.closeOverlay()
		m.flash("commit list failed: " + msg.err.Error())
		return
	}
	ov.loading, ov.stop = false, nil
	commits := msg.commits
	title := fmt.Sprintf("commits · last %d", vcs.LastCommits)
	switch {
	case msg.since != "" && len(commits) >= vcs.MaxCommits:
		title = fmt.Sprintf("commits · newest %d over %s", len(commits), m.base)
	case msg.since != "":
		title = fmt.Sprintf("commits · %d over %s", len(commits), m.base)
	}
	ov.title = title
	var items []overlayItem
	for _, c := range commits {
		items = append(items, overlayItem{
			label:  c.Short + "  " + c.Subject,
			detail: c.Author + ", " + c.When,
			id:     c.SHA,
		})
	}
	ov.setItems(items)
	isSHA := func(sha string) func(overlayItem) bool {
		return func(it overlayItem) bool { return it.id == sha }
	}
	newest := slices.IndexFunc(items, isSHA(m.newest))
	oldest := slices.IndexFunc(items, isSHA(m.oldest))
	if m.newest != "" && newest >= 0 && oldest >= 0 {
		ov.cur = newest
		if oldest > newest {
			ov.rangeStart = oldest
		}
	}
}

func (m *model) updateCommitPicker(msg tea.KeyPressMsg) tea.Cmd {
	ov, k := m.overlay, m.keys
	switch {
	case key.Matches(msg, overlayKeys.Close) && ov.rangeStart >= 0:
		ov.rangeStart = -1
	case key.Matches(msg, overlayKeys.Close, k.CommitPick):
		m.closeOverlay()
	case key.Matches(msg, overlayKeys.Choose):
		return m.choose()
	case key.Matches(msg, k.Select) && ov.cur < len(ov.shown):
		m.toggleCommitRange()
	default:
		m.actionListKey(msg)
	}
	return nil
}

func (m *model) toggleCommitRange() {
	ov := m.overlay
	if ov == nil || ov.cur >= len(ov.shown) {
		return
	}
	if ov.rangeStart == ov.shown[ov.cur] {
		ov.rangeStart = -1
	} else {
		ov.rangeStart = ov.shown[ov.cur]
	}
}

func (m *model) commitHint() (string, []span[uiAction]) {
	ov, k := m.overlay, m.keys
	var l spanLine[uiAction]
	if ov.loading || len(ov.shown) == 0 {
		l.add(dimStyle.Render("esc cancel"), func(m *model) tea.Cmd { m.closeOverlay(); return nil }, true)
		return l.b.String(), l.spans
	}
	open, esc := "open", "cancel"
	escFn := func(m *model) tea.Cmd { m.closeOverlay(); return nil }
	if ov.rangeStart >= 0 {
		esc = "clear"
		escFn = func(m *model) tea.Cmd { m.overlay.rangeStart = -1; return nil }
		if n := max(ov.rangeStart, ov.cur) - min(ov.rangeStart, ov.cur) + 1; n > 1 {
			open = fmt.Sprintf("open %d", n)
		}
	}
	sep := func() { l.add(dimStyle.Render(" · "), nil, false) }
	l.add(dimStyle.Render("enter "+open), (*model).choose, true)
	sep()
	l.add(dimStyle.Render("esc "+esc), escFn, true)
	sep()
	l.add(dimStyle.Render(fmt.Sprintf("%s/%s move", firstKey(k.Down), firstKey(k.Up))), nil, false)
	sep()
	l.add(dimStyle.Render(firstKey(k.Select)+" select"), func(m *model) tea.Cmd { m.toggleCommitRange(); return nil }, true)
	return l.b.String(), l.spans
}

func (ov *overlay) commitRange(it *overlayItem) (oldest, newest string) {
	if ov.rangeStart < 0 {
		return it.id, it.id
	}
	a, b := ov.rangeStart, ov.shown[ov.cur]
	return ov.items[max(a, b)].id, ov.items[min(a, b)].id
}
