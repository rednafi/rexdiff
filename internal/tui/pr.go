package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/render"
	"github.com/rednafi/rexdiff/internal/termtext"
	"github.com/rednafi/rexdiff/internal/vcs"
)

const (
	// Poll because changes on the forge leave no trace in the local
	// repository.
	prInterval = time.Minute
	prTimeout  = time.Minute
)

type prFetch struct {
	gen      int // the latest fetch. Results of older fetches are stale.
	inFlight bool
	polled   time.Time
	stop     context.CancelCauseFunc
	// trailing is true if a non-forced request arrived during a fetch.
	trailing  bool
	branchGen int    // the latest read of the branch. Older results are stale.
	branch    string // the branch at the last ref change
	seen      bool   // the watcher has reported refs at least once
}

func (m *model) requestPR(force bool) tea.Cmd {
	f := &m.pr.fetch
	f.polled = time.Now()
	if !force && f.inFlight {
		f.trailing = true
		return nil
	}
	return m.fetchPR()
}

func (m *model) fetchPR() tea.Cmd {
	f := &m.pr.fetch
	if f.stop != nil {
		f.stop(errSuperseded)
	}
	f.gen++
	repo, gen := m.repo, f.gen
	hosts := vcs.Hosts{
		GitHub: m.cfg.GitHubHost,
		GitLab: m.cfg.GitLabHost,
		Azure:  m.cfg.AzureHost,
	}
	cmd, stop := m.stoppable(prTimeout, "pull request read", func(ctx context.Context) tea.Msg {
		pr, err := repo.PR(ctx, hosts)
		return prMsg{gen: gen, pr: pr, err: err}
	})
	f.inFlight, f.trailing, f.stop = true, false, stop
	return cmd
}

func (m *model) reloadPR() tea.Cmd {
	m.pr.fetch.branchGen++
	repo, gen := m.repo, m.pr.fetch.branchGen
	return m.timed(gitTimeout, "git branch", func(ctx context.Context) tea.Msg {
		b, err := repo.Branch(ctx)
		return prBranchMsg{gen: gen, branch: b, err: err}
	})
}

// A detached HEAD during a rebase is not a branch switch.
func (m *model) onPRBranch(msg prBranchMsg) tea.Cmd {
	f := &m.pr.fetch
	if msg.gen != f.branchGen {
		return nil
	}
	b := msg.branch
	if msg.err != nil || b == "HEAD" {
		b = f.branch
	}
	oldBranch := f.branch
	f.branch = b
	if !f.seen {
		f.seen = true
		if msg.gen == 1 {
			return nil // the startup report; Init already fetches the PR
		}
		if m.pr.pr != nil && b != "" && m.pr.pr.Head != b {
			m.pr.pr, m.pr.err = nil, ""
		}
		cmd := m.requestPR(true)
		m.renderPR()
		return cmd
	}
	if oldBranch != "" && b != oldBranch {
		m.pr.pr, m.pr.err = nil, ""
		cmd := m.requestPR(true)
		m.renderPR()
		return cmd
	}
	return m.requestPR(false)
}

func prStateStyle(s vcs.PRState) lipgloss.Style {
	switch s {
	case vcs.PROpen:
		return addedStyle
	case vcs.PRMerged:
		return headerStyle
	case vcs.PRClosed:
		return deletedStyle
	}
	return dimStyle
}

func (m *model) renderPR() { m.pr.pane.keepText(m.drawPR) }

// keepText draws p again and keeps the words at its top there. They can be on
// another row, because of a new width, an error above them, or open details.
func (p *pane) keepText(draw func()) {
	top := min(p.top, len(p.lines))
	above, _ := squash(p.lines[:top])
	words, _ := squash(p.lines[top:])
	words = words[:min(len(words), 80)] // enough to find the place
	draw()
	if above == "" || words == "" {
		return
	}
	text, starts := squash(p.lines)
	best := -1 // the match nearest to the old place
	for at := range text {
		if strings.HasPrefix(text[at:], words) && (best < 0 || abs(at-len(above)) < abs(best-len(above))) {
			best = at
		}
	}
	if best >= 0 {
		row, _ := slices.BinarySearch(starts, best+1)
		p.top = row - 1
	}
}

func abs(n int) int { return max(n, -n) }

// squash joins lines without their styles and spaces, which a new width changes.
// Line i starts at starts[i].
func squash(lines []string) (text string, starts []int) {
	var b strings.Builder
	for _, l := range lines {
		starts = append(starts, b.Len())
		for word := range strings.FieldsSeq(ansi.Strip(l)) {
			b.WriteString(word)
		}
	}
	return b.String(), starts
}

func (m *model) drawPR() {
	p := &m.pr.pane
	p.path, p.note = "", ""
	m.pr.summaries = map[int]summaryLine{}
	pr := m.pr.pr
	if pr == nil {
		p.note = m.pr.err
		if p.note == "" && !m.pr.fetch.inFlight {
			p.note = vcs.ErrNoPR.Error()
		}
		p.set(nil, nil)
		return
	}
	var lines []string
	add := func(ls ...string) {
		for _, l := range ls {
			lines = append(lines, render.WrapLine(l, m.codeWidth())...)
		}
	}
	add("")
	if m.pr.err != "" {
		add("  "+deletedStyle.Render("refresh failed: "+termtext.Quote(m.pr.err)), "")
	}
	add(prHeader(pr)...)
	add(checkLines(pr)...)
	add("")
	truncated := dimStyle.Render("  … truncated · " + firstKey(m.keys.OpenPR) + " to open in browser")
	opts := m.markdownOptions()
	budget := render.MaxMarkdownWork
	addText := func(text string) {
		isOpen := func(block int, attrOpen bool) bool {
			return m.pr.details.open(detailsID{text, block}, attrOpen)
		}
		res := render.PRDetails(text, isOpen, budget, opts)
		budget -= res.Work
		base := len(lines)
		for _, s := range res.Summaries {
			m.pr.summaries[base+s.Line] = summaryLine{
				id:   detailsID{text, s.Block},
				open: s.Open,
			}
		}
		lines = append(lines, res.Lines...)
		if res.Cut {
			add("", truncated)
		}
	}
	if strings.TrimSpace(pr.Body) != "" {
		addText(pr.Body)
	}
	if n := pr.OlderComments; n > 0 {
		add("", dimStyle.Render("  … "+plural(n, "older comment")+" · "+firstKey(m.keys.OpenPR)+" to open in browser"))
	}
	now := time.Now()
	for _, c := range pr.Comments {
		add("", "  "+headerStyle.Render(c.Author)+"  "+dimStyle.Render(age(c.When, now)))
		addText(c.Body)
	}
	p.set(lines, make([]render.Row, len(lines)))
}

// detailsID identifies a <details> block of the pull request.
type detailsID struct {
	text string // the body or the comment that has the block
	n    int    // the number of blocks before it in text
}

// detailsState says which <details> blocks are open. If none is set, the
// "open" attribute of a block decides.
type detailsState struct {
	all  *bool              // set by the arrow keys
	each map[detailsID]bool // set by clicks after that
}

func (s *detailsState) open(id detailsID, attrOpen bool) bool {
	if open, ok := s.each[id]; ok {
		return open
	}
	if s.all != nil {
		return *s.all
	}
	return attrOpen
}

func (m *model) setAllDetails(open bool) {
	if len(m.pr.summaries) == 0 {
		m.flash("no folded text here")
		return
	}
	m.pr.details = detailsState{all: &open}
	m.renderPR()
}

func (m *model) toggleDetails(line summaryLine) {
	if m.pr.details.each == nil {
		m.pr.details.each = map[detailsID]bool{}
	}
	m.pr.details.each[line.id] = !line.open
	m.renderPR()
}

type summaryLine struct {
	id   detailsID
	open bool
}

// age parses when as RFC 3339.
func age(when string, now time.Time) string {
	t, err := time.Parse(time.RFC3339, when)
	if err != nil {
		return ""
	}
	const day = 24 * time.Hour
	d := max(now.Sub(t), 0)
	for _, u := range []struct {
		size time.Duration
		name string
	}{{365 * day, "y"}, {7 * day, "w"}, {day, "d"}, {time.Hour, "h"}, {time.Minute, "m"}} {
		if d >= u.size {
			return fmt.Sprintf("%d%s", int64(d/u.size), u.name)
		}
	}
	return fmt.Sprintf("%ds", int64(d/time.Second))
}

func prHeader(pr *vcs.PR) []string {
	title := boldStyle.Render(pr.Title)
	number := dimStyle.Render(fmt.Sprintf("#%d", pr.Number))
	state := prStateStyle(pr.State).Render("● " + string(pr.State))
	return []string{
		fmt.Sprintf("  %s %s", title, number),
		fmt.Sprintf(
			"  %s  %s → %s  %s  %s",
			state,
			pr.Head,
			pr.Base,
			dimStyle.Render("by "+pr.Author),
			dimStyle.Hyperlink(pr.URL).Render(pr.URL),
		),
	}
}

func checkLines(pr *vcs.PR) []string {
	t := pr.Tally
	if t.Total() == 0 {
		return nil
	}
	lines := []string{fmt.Sprintf(
		"  checks: %s  %s  %s",
		addedStyle.Render(fmt.Sprintf("✓ %d", t.Pass+t.Skip)),
		deletedStyle.Render(fmt.Sprintf("✗ %d", t.Fail)),
		noteStyle.Render(fmt.Sprintf("◌ %d", t.Pending)),
	)}
	listed := 0
	for _, c := range pr.Checks {
		if c.Result == vcs.ResultFail {
			lines = append(lines, "    "+deletedStyle.Render("✗ ")+c.Name)
			listed++
		}
	}
	if n := t.Fail - listed; n > 0 {
		lines = append(lines, dimStyle.Render("    … "+plural(n, "more failed check")))
	}
	return lines
}

func (m *model) onPR(msg prMsg) tea.Cmd {
	f := &m.pr.fetch
	if msg.gen != f.gen {
		return nil
	}
	f.inFlight, f.stop = false, nil
	var next tea.Cmd
	if f.trailing {
		next = m.fetchPR()
	}
	// If a fetch fails, keep showing the last pull request that was
	// fetched. ErrNoPR does not count as a failure.
	if msg.err != nil && m.pr.pr != nil && !errors.Is(msg.err, vcs.ErrNoPR) {
		m.pr.err = msg.err.Error()
		m.renderPR()
		return next
	}
	m.pr.pr, m.pr.err = msg.pr, ""
	if msg.err != nil {
		m.pr.err = msg.err.Error()
	}
	m.renderPR()
	// Restore the scroll position from before a restart.
	if p := m.pr.place; p != nil && msg.err == nil && msg.pr != nil {
		m.pr.place = nil
		m.pr.pane.restore(*p)
	}
	return next
}
