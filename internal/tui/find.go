package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/render"
)

const maxFindQuery = 256

// findState caches the matches of the last search in hits, because View
// needs them on every frame.
type findState struct {
	input textinput.Model
	hits  findCache
	// at is the match of the last step in its line, which is at row.
	row, at  int
	fromList bool // Esc gives the focus back to the file list
}

// findCache keys the matches on the query, the tab and the pane's render
// count. A pane's rows, lines, path and texts change only when it renders
// again, and each render increments the count.
type findCache struct {
	q       string
	tab     tab
	renders int
	hits    []findHit
}

// findHit has row as the first pane row of the line. For a line inside a
// fold, row is the fold row and line is the new-side line number.
// Otherwise line is 0. at is the byte offset of the match in its line.
type findHit struct {
	row, line, at int
}

func (m *model) canFind() bool {
	if m.tab == tabPR {
		return false
	}
	return slices.ContainsFunc(m.curPane().rows, func(r render.Row) bool {
		return r.Old > 0 || r.New > 0 || r.Fold.Lines > 0 // a note has none
	})
}

// openFind opens the bar even when there is nothing to find, such as for
// a binary file. Then the next keys go into the query and do not run
// commands.
func (m *model) openFind() tea.Cmd {
	ti := newInput("find ")
	ti.CharLimit = maxFindQuery
	ti.Placeholder = "Find in file…"
	m.find = findState{input: ti, fromList: m.navigatorFocused}
	m.mode, m.navigatorFocused = modeFind, false
	m.curPane().selStart = -1
	return m.find.input.Focus()
}

func (m *model) closeFind() {
	if m.mode == modeFind {
		m.mode = modeNormal
	}
	m.find = findState{}
}

func (m *model) cancelFind() {
	m.navigatorFocused = m.find.fromList
	m.closeFind()
}

func (m *model) updateFind(msg tea.KeyPressMsg) tea.Cmd {
	m.setFlash("") // the count of the matches has the same place
	if msg.Code == tea.KeyEscape || m.isCtrlC(msg) {
		m.cancelFind()
		return nil
	}
	d := 1
	switch msg.String() {
	case "enter", "down", "ctrl+n":
	case "shift+enter", "up", "ctrl+p":
		d = -1
	default:
		return m.editFind(msg)
	}
	m.stepFind(d)
	return nil
}

// editFind gives a key or a paste to the find bar.
func (m *model) editFind(msg tea.Msg) tea.Cmd {
	prev := m.find.input.Value()
	var cmd tea.Cmd
	m.find.input, cmd = m.find.input.Update(msg)
	if m.find.input.Value() != prev {
		m.find.at = 0
	}
	return cmd
}

func (m *model) findSource() (oldLines, newLines []string) {
	switch m.tab {
	case tabChanges:
		if f := m.curChangedFile(); f != nil {
			return m.findSides.of(f.OldText, f.NewText)
		}
	case tabAllFiles:
		return m.findSides.of("", m.allFiles.shownText)
	}
	return nil, nil
}

// sideLines caches the split lines of the last pair of sides. Then find
// does not split the file again on every frame.
type sideLines struct {
	old, new           string
	oldLines, newLines []string
}

func (s *sideLines) of(oldText, newText string) ([]string, []string) {
	if oldText != s.old || newText != s.new {
		*s = sideLines{oldText, newText, render.SplitLines(oldText), render.SplitLines(newText)}
	}
	return s.oldLines, s.newLines
}

// findHits matches the source text, not the line numbers. A match on both
// sides of a line counts once.
func (m *model) findHits(q string) []findHit {
	if q == "" || !m.canFind() {
		return nil
	}
	p := m.curPane()
	next := findCache{q: q, tab: m.tab, renders: p.renders}
	c := &m.find.hits
	if c.q == next.q && c.tab == next.tab && c.renders == next.renders {
		return c.hits
	}
	oldLines, newLines := m.findSource()
	next.hits = p.findHits(q, oldLines, newLines)
	*c = next
	return next.hits
}

// findText returns line n, with spaces for its tabs, as in the find bar.
func findText(lines []string, n int) string {
	if n < 1 || n > len(lines) {
		return ""
	}
	return strings.ReplaceAll(lines[n-1], "\t", " ")
}

func (p *pane) findHits(q string, oldLines, newLines []string) []findHit {
	var hits []findHit
	add := func(row, line int, text string) (found bool) {
		all := searchAll(text, q)
		for _, at := range all {
			hits = append(hits, findHit{row, line, at})
		}
		return len(all) > 0
	}
	for i, r := range p.rows {
		switch {
		case p.srcRows != nil:
			// In rendered Markdown, a match points at the start of its
			// block, just as the cursor does.
			if !r.Continued && searchMatches(p.blockText(i), q) {
				hits = append(hits, findHit{row: i})
			}
		case r.Continued:
		case r.Fold.Lines > 0:
			for n := r.Fold.New; n < r.Fold.New+r.Fold.Lines; n++ {
				add(i, n, findText(newLines, n))
			}
		case r.Old > 0 || r.New > 0:
			if !add(i, 0, findText(newLines, r.New)) {
				add(i, 0, findText(oldLines, r.Old))
			}
		}
	}
	return hits
}

// blockText joins the lines of a rendered Markdown block, because the wrap
// can split what the user looks for.
func (p *pane) blockText(i int) string {
	var words []string
	for _, l := range p.lines[i : p.lineEnd(i)+1] {
		words = append(words, strings.Trim(ansi.Strip(l), " ▎│")) // the bars of a change and of a quote
	}
	return strings.Join(words, " ")
}

func (m *model) findPlace(hits []findHit) (hitsBefore int, on bool) {
	cur, at := m.curPane().lineStart(m.curPane().cur), 0
	if cur == m.find.row {
		at = m.find.at
	}
	for _, h := range hits {
		switch {
		case h.row < cur, h.row == cur && h.line == 0 && h.at < at:
			hitsBefore++
		case h.row == cur && h.line == 0:
			return hitsBefore, true
		}
	}
	return hitsBefore, false
}

func (m *model) stepFind(d int) {
	hits := m.findHits(m.find.input.Value())
	if len(hits) == 0 {
		return
	}
	hitsBefore, on := m.findPlace(hits)
	n := len(hits)
	i := (hitsBefore + n - 1) % n
	if d > 0 {
		i = hitsBefore % n
		if on {
			i = (hitsBefore + 1) % n
		}
	}
	h, p := hits[i], m.curPane()
	if h.line == 0 {
		p.cur = h.row
	} else {
		m.expandFold(p.rows[h.row].Fold)
		jumpToLine(p, render.SideNew, h.line)
	}
	m.find.row, m.find.at, m.find.fromList = p.lineStart(p.cur), h.at, false
	m.showMatch(m.find.input.Value(), h.at)
}

// showMatch scrolls to the first match of q from byte from on in the line of
// the cursor.
func (m *model) showMatch(q string, from int) {
	p := m.curPane()
	if p.diff == nil || p.srcRows != nil {
		return
	}
	row := p.lineStart(p.cur)
	if row >= len(p.rows) {
		return
	}
	oldLines, newLines := m.findSource()
	side, found := render.SideNew, searchAll(findText(newLines, p.rows[row].New), q)
	if len(found) == 0 {
		side, found = render.SideOld, searchAll(findText(oldLines, p.rows[row].Old), q)
	}
	i := slices.IndexFunc(found, func(at int) bool { return at >= from })
	if i < 0 {
		return
	}
	at := found[i]
	line, col := p.diff.Locate(row, side, at)
	if m.wrap {
		m.scrollToCursor()
		if h := max(m.mainHeight(), 1); line >= p.top+h {
			p.top = clamp(line-h/3, row, max(p.lineEnd(row)-h+1, row))
			p.following = false
		}
		return
	}
	if x := scrollTo(col, ansi.StringWidth(q), p.scrollX, p.diff.CodeWidth(side)); x != p.scrollX {
		p.scrollX = x
		m.rerender()
	}
}

// scrollTo returns the first column that a view of w columns shows, so that
// a match of width qw at col is in view. It keeps x if x does.
func scrollTo(col, qw, x, w int) int {
	if w <= 0 || (col >= x && col+qw <= x+w) {
		return x
	}
	return max(col-w/3, 0)
}

func (m *model) shownHits() []findHit {
	if m.mode != modeFind {
		return nil
	}
	return m.findHits(m.find.input.Value())
}

func (m *model) findBand(hits []findHit) (string, []span[uiAction]) {
	status, style := "", dimStyle
	switch {
	case m.flashText != "":
		status, style = m.flashText, accentStyle
	case !m.canFind():
		status = "nothing to find here"
	case m.find.input.Value() != "":
		hitsBefore, on := m.findPlace(hits)
		switch {
		case len(hits) == 0:
			status = "no matches"
		case on:
			status = fmt.Sprintf("%d/%d", hitsBefore+1, len(hits))
		default:
			status = strconv.Itoa(len(hits))
		}
	}
	fw := m.footerWidth()
	status = truncate(status, max(fw-min(fw/2, 20)-1, 1)) // the query needs some room
	// Quiet right-aligned controls when space permits.
	showNav := len(hits) > 0 && fw >= ansi.StringWidth(status)+24
	showEsc := fw >= ansi.StringWidth(status)+18
	rightW := ansi.StringWidth(status)
	if showNav {
		rightW += 5 // "  ↑ ↓"
	}
	if showEsc {
		rightW += 5 // "  esc"
	}
	w := max(fw-rightW-1, 1)
	fitInput(&m.find.input, w-ansi.StringWidth(m.find.input.Prompt)-1)
	band := truncate(m.find.input.View(), w)
	var l spanLine[uiAction]
	l.add(band, nil, false)
	if pad := fw - l.x - rightW; pad > 0 {
		l.add(strings.Repeat(" ", pad), nil, false)
	}
	if status != "" {
		l.add(style.Render(status), nil, false)
	}
	if showNav {
		l.add("  ", nil, false)
		l.add(dimStyle.Render("↑"), func(m *model) tea.Cmd { m.stepFind(-1); return nil }, true)
		l.add(" ", nil, false)
		l.add(dimStyle.Render("↓"), func(m *model) tea.Cmd { m.stepFind(1); return nil }, true)
	}
	if showEsc {
		l.add("  ", nil, false)
		l.add(dimStyle.Render("esc"), func(m *model) tea.Cmd { m.cancelFind(); return nil }, true)
	}
	return cutLine(l.b.String(), l.spans, fw)
}
