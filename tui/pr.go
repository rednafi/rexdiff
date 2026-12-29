package tui

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/rednafi/rexdiff/diff"
	"github.com/rednafi/rexdiff/internal/termtext"
	"github.com/rednafi/rexdiff/vcs"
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
	trailing bool
	branch   string // the branch at the last ref change
	seen     bool   // the watcher has reported refs at least once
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

// A detached HEAD during a rebase is not a branch switch.
func (m *model) reloadPR() tea.Cmd {
	f := &m.pr.fetch
	ctx, done := m.gitContext("branch")
	b, err := m.repo.Branch(ctx)
	done(nil)
	if err != nil || b == "HEAD" {
		b = f.branch
	}
	oldBranch := f.branch
	f.branch = b
	if !f.seen { // the first report comes at startup, and Init already fetches the PR
		f.seen = true
		return nil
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

func (m *model) renderPR() {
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
	r := m.markdownRenderer(m.codeWidth() - 4)
	var lines []string
	add := func(ls ...string) {
		for _, l := range ls {
			lines = append(lines, wrapLine(l, m.codeWidth())...)
		}
	}
	add("")
	if m.pr.err != "" {
		add("  "+deletedStyle.Render("refresh failed: "+termtext.Quote(m.pr.err)), "")
	}
	add(prHeader(pr)...)
	add(checkLines(pr)...)
	add("")
	// A poll usually finds the same texts, so the texts rendered last time
	// come from a cache.
	mc := &m.markdown
	cached := mc.pr
	if r == nil || mc.r != r {
		cached = nil
	}
	used := map[string][]string{}
	truncated := dimStyle.Render("  … truncated · " + firstKey(m.keys.OpenPR) + " to open in browser")
	work := 0 // the work of the texts rendered so far, as markdownWork counts it
	addText := func(text string) {
		src, cut := m.prText(text)
		note, w := prTextNote(src)
		if note == "" && work+w > maxMarkdownWork {
			note = notePRTextTooBig
		}
		out, ok := cached[src]
		switch {
		case note != "":
			out = sourceLines(note, src, m.codeWidth()-4)
		case !ok:
			out = renderMarkdown(r, src).lines
		}
		if note == "" {
			work += w
			used[src] = out
		}
		for _, l := range out {
			line, summary, ok := cutSummaryMark(l, text)
			if ok {
				m.pr.summaries[len(lines)] = summary
			}
			add(line)
		}
		if cut {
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
	if r != nil && mc.r == r {
		mc.pr = used
	}
	p.set(lines, make([]diff.Row, len(lines)))
}

// Limits on PR text, because a long or hostile body makes each poll slow.
// The Markdown block and file work limits also apply.
const (
	maxPRTextBytes = 16 << 10
	maxDetails     = 64
)

const (
	notePRTextTooBig  = "  text too large to render · source below"
	notePRTextTooDeep = "  text nested too deeply to render · source below"
)

func prTextNote(src string) (note string, work int) {
	switch note, work := blockNote(src); note {
	case "":
		return "", work
	case noteBlockTooDeep:
		return notePRTextTooDeep, 0
	}
	return notePRTextTooBig, 0
}

func (m *model) prText(text string) (md string, cut bool) {
	src := text
	if len(src) > maxPRTextBytes {
		src, cut = strings.ToValidUTF8(src[:maxPRTextBytes], ""), true
		if i := strings.LastIndexByte(src, '\n'); i > 0 {
			src = src[:i]
		}
	}
	return m.renderDetails(text, src), cut
}

var (
	detailsTagRE  = regexp.MustCompile(`(?i)<details[^>]*>|</details>`)
	detailsOpenRE = regexp.MustCompile(`(?i)\sopen[\s=/>]`)
	summaryRE     = regexp.MustCompile(`(?is)\A\s*<summary[^>]*>(.*?)</summary>`)
)

// detailsID identifies a <details> block of the pull request.
type detailsID struct {
	text string // the body or the comment that has the block
	n    rune   // the number of blocks before it in text
}

// detailsState says which <details> blocks are open. If none is set, the
// "open" attribute of a block decides.
type detailsState struct {
	all  *bool              // set by the arrow keys
	each map[detailsID]bool // set by clicks after that
}

func (s *detailsState) open(id detailsID, tag string) bool {
	if open, ok := s.each[id]; ok {
		return open
	}
	if s.all != nil {
		return *s.all
	}
	return detailsOpenRE.MatchString(tag)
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

const (
	arrowClosed = "▸"
	arrowOpen   = "▾"
)

// A summary line has a private character after its arrow. It holds the
// number of the block, so that the block is still known after glamour
// renders the line. There is one character for each of maxDetails blocks.
const firstSummaryMark = '\ue000'

var summaryMarkRE = regexp.MustCompile(`([▸▾])([\x{e000}-\x{e03f}])`)

// cutSummaryMark replaces the mark in a rendered line of text with a
// space. ok is false if the line has none.
func cutSummaryMark(l, text string) (line string, s summaryLine, ok bool) {
	at := summaryMarkRE.FindStringSubmatchIndex(l)
	if at == nil {
		return l, summaryLine{}, false
	}
	mark, _ := utf8.DecodeRuneInString(l[at[4]:])
	s.id = detailsID{text, mark - firstSummaryMark}
	s.open = l[at[2]:at[3]] == arrowOpen
	return l[:at[4]] + " " + l[at[5]:], s, true
}

// renderDetails replaces each <details> block with its summary line. A
// block must start with a <summary>. Tags that do not form a block stay as
// they are. So do the tags after the first maxDetails opening tags. src
// can be a cut text, and id is the whole one.
func (m *model) renderDetails(id, src string) string {
	type block struct {
		n    rune
		tag  string
		text strings.Builder
	}
	var open []*block
	var out strings.Builder
	emit := func(s string) {
		if len(open) == 0 {
			out.WriteString(s)
		} else {
			open[len(open)-1].text.WriteString(s)
		}
	}
	at, opened := 0, rune(0)
	for _, t := range detailsTagRE.FindAllStringIndex(src, -1) {
		tag := src[t[0]:t[1]]
		closing := strings.HasPrefix(tag, "</")
		if !closing && opened == maxDetails {
			continue
		}
		emit(src[at:t[0]])
		at = t[1]
		if !closing {
			open = append(open, &block{n: opened, tag: tag})
			opened++
			continue
		}
		done := false
		for !done && len(open) > 0 {
			b := open[len(open)-1]
			open = open[:len(open)-1]
			text := b.text.String()
			if sub := summaryRE.FindStringSubmatchIndex(text); sub != nil {
				shown := m.pr.details.open(detailsID{id, b.n}, b.tag)
				emit(detailsLine(b.n, shown, text[sub[2]:sub[3]], text[sub[1]:]))
				done = true
			} else {
				emit(b.tag + text) // not a block, so its tag is text
			}
		}
		if !done {
			emit(tag)
		}
	}
	emit(src[at:])
	for _, b := range open { // blocks that are never closed are text
		out.WriteString(b.tag)
		out.WriteString(b.text.String())
	}
	return out.String()
}

func detailsLine(n rune, open bool, summary, body string) string {
	summary = string(firstSummaryMark+n) + strings.Join(strings.Fields(summary), " ")
	if open {
		return "\n\n" + arrowOpen + summary + "\n\n" + body + "\n\n"
	}
	return "\n\n" + arrowClosed + summary + "\n\n"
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
