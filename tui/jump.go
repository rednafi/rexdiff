package tui

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/rednafi/rexdiff/diff"
	"github.com/rednafi/rexdiff/internal/tree"
	"github.com/rednafi/rexdiff/vcs"
)

// stepHunk arms a jump to the nearest changed file when no hunk is left
// in direction d. A second press opens that file.
func (m *model) stepHunk(d int) {
	armed := m.crossStep == d
	m.crossStep = 0
	p := &m.changes.pane
	switch {
	case m.tab != tabChanges:
		m.flashChangesKey()
		return
	case p.selStart >= 0:
		m.flashSelection()
		return
	}
	if i := nextHunkRow(p.rows, p.cur, d); i >= 0 {
		p.cur = i
		return
	}
	target := m.crossFile(d)
	// A reload may have removed the target file or changed its index.
	crossing := func(f changedFile) bool { return armed && f.Path == m.crossPath }
	if i := slices.IndexFunc(m.changes.files, crossing); i >= 0 {
		target = i
	}
	switch {
	case len(m.changes.files) == 0:
		m.flash("no changes here")
		return
	case target < 0:
		m.flash("no more changes")
		return
	case !armed:
		m.crossStep, m.crossPath = d, m.changes.files[target].Path
		return
	}
	m.revealFile(m.changes.files[target].Path)
	m.setCurFile(target)
	from := -1
	if d < 0 {
		from = len(p.rows)
	}
	p.cur = max(nextHunkRow(p.rows, from, d), 0)
}

func nextHunkRow(rows []diff.Row, from, d int) int {
	isChanged := func(i int) bool {
		k := rows[i].Kind
		return k == diff.KindAdded || k == diff.KindDeleted || k == diff.KindChanged
	}
	for i := from + d; i >= 0 && i < len(rows); i += d {
		if isChanged(i) && (i == 0 || !isChanged(i-1)) {
			return i
		}
	}
	return -1
}

// crossFile follows the order of the file list, not of m.changes.files.
func (m *model) crossFile(d int) int {
	rows := m.changes.navigator.steps()
	from := slices.IndexFunc(rows, func(r tree.Row) bool { return r.File == m.changes.cur })
	for r := nextFile(rows, from, d); r >= 0; r = nextFile(rows, r, d) {
		if i := rows[r].File; m.changes.files[i].added+m.changes.files[i].deleted > 0 {
			return i
		}
	}
	return -1
}

func (m *model) stepComment(d int) {
	p := m.curPane()
	var stops []int
	for _, c := range m.placedComments() {
		stops = append(stops, c.first)
	}
	if len(stops) == 0 {
		m.flash("no comments here")
		return
	}
	slices.Sort(stops)
	k := max(slices.IndexFunc(stops, func(r int) bool { return r > p.cur }), 0)
	if d < 0 {
		k = len(stops) - 1
		if i := slices.IndexFunc(stops, func(r int) bool { return r >= p.cur }); i > 0 {
			k = i - 1
		}
	}
	if stops[k] == p.cur {
		m.flash("no more comments here")
	}
	m.navigatorFocused = false
	p.cur, p.selStart = stops[k], -1
}

// jumpToComment reports whether the pane shows the file of c. If not, the
// screen tells why.
func (m *model) jumpToComment(c *diff.Comment) bool {
	m.pickedComment = c.ID
	switch {
	case !m.canShow(c):
		oldest, newest, _ := strings.Cut(c.Anchor.Rev, "..")
		m.flash("the comment is on " + commitRange(oldest, newest) + ": press " +
			firstKey(m.keys.CommitPick) + " to pick it")
		return false
	case c.Anchor.InDiff && c.Anchor.Rev == m.diffRev():
		m.jumpTo(c.Path, c.Side, c.Start)
	default:
		m.jumpToFile(c.Path, c.Side, c.Start)
	}
	return m.curPane().path == c.Path
}

func (m *model) jumpTo(path string, side diff.Side, line int) {
	inChanges := func(f changedFile) bool { return f.Path == path }
	if i := slices.IndexFunc(m.changes.files, inChanges); i >= 0 {
		m.tab = tabChanges
		m.cache.StopHighlighting()
		m.revealFile(path)
		m.setCurFile(i)
		m.expandFoldAt(side, line)
		jumpToLine(&m.changes.pane, side, line)
		return
	}
	m.jumpToFile(path, side, line)
}

func (m *model) jumpToFile(path string, side diff.Side, line int) {
	if m.allFiles.entries == nil {
		m.ensureAllFiles()
		m.allFiles.jump = &fileJump{path, side, line}
		return
	}
	i := slices.IndexFunc(m.allFiles.entries, func(e vcs.Entry) bool { return e.Path == path })
	if i < 0 {
		m.flash("no such file: " + path)
		return
	}
	m.tab = tabAllFiles
	m.revealFile(path)
	m.setCurFile(i)
	if side == diff.SideOld { // the Files tab shows only the new side
		m.flash("the removed line is not in the file now")
	}
	jumpToLine(&m.allFiles.pane, diff.SideNew, line)
}

// jumpToLine goes to the nearest line if the pane does not show line, for
// example because the file is now shorter.
func jumpToLine(p *pane, side diff.Side, line int) {
	if i := p.rowOf(side, line); i >= 0 {
		p.cur = i
	} else if slices.ContainsFunc(p.rows, func(r diff.Row) bool { return r.Line(side) > 0 }) {
		p.cur = p.lineStart(lineRow(p.rows, side, line))
	}
}

// rowOf maps a line inside a rendered Markdown block to the first row of
// the block or list item.
func (p *pane) rowOf(side diff.Side, line int) int {
	shows := func(r diff.Row) bool { return r.Line(side) == line }
	if i := slices.IndexFunc(p.rows, shows); i >= 0 {
		return i
	}
	i := slices.IndexFunc(p.srcRows, shows)
	if i < 0 {
		return -1
	}
	if side == diff.SideOld {
		for k, r := range p.rows {
			if r.Kind == diff.KindDeleted && line >= r.Old && line <= p.lastLine[k] {
				return k
			}
		}
	}
	// The other rows show only the new side. An old line maps to the first new
	// line from it on, or to the last new line before it.
	newLine := 1
	if j := slices.IndexFunc(p.srcRows[i:], func(r diff.Row) bool { return r.New > 0 }); j >= 0 {
		newLine = p.srcRows[i+j].New
	} else {
		for _, r := range p.srcRows[:i] {
			newLine = max(newLine, r.New)
		}
	}
	last := -1
	for k, r := range p.rows {
		if r.New == 0 {
			continue
		}
		last = k
		if p.lastLine[k] >= newLine {
			break
		}
	}
	return p.lineStart(max(last, 0))
}

// gotoLine treats the number as a row number in a pane without line
// numbers.
func (m *model) gotoLine(text string) {
	p := m.curPane()
	n, ok := parseLineNum(text)
	if !ok || len(p.rows) == 0 {
		return
	}
	m.navigatorFocused = false
	side := diff.SideOld
	if slices.ContainsFunc(p.rows, func(r diff.Row) bool { return r.New > 0 }) {
		side = diff.SideNew
	}
	last := 0
	for _, r := range p.rows {
		last = max(last, r.Line(side), foldEnd(r.Fold, side))
	}
	if last == 0 {
		p.cur = min(max(n, 1), len(p.rows)) - 1
		return
	}
	n = min(max(n, 1), last)
	if m.tab == tabChanges {
		m.expandFoldAt(side, n)
	}
	jumpToLine(p, side, n)
}

func lineRow(rows []diff.Row, side diff.Side, line int) int {
	if i := slices.IndexFunc(rows, func(r diff.Row) bool { return r.Line(side) == line }); i >= 0 {
		return i
	}
	if i := slices.IndexFunc(rows, func(r diff.Row) bool { return r.Line(side) > line }); i >= 0 {
		return i
	}
	for i, r := range slices.Backward(rows) {
		if r.Line(side) > 0 {
			return i
		}
	}
	return len(rows) - 1
}

func parseLineNum(s string) (n int, ok bool) {
	if s == "$" {
		return math.MaxInt, true
	}
	if s == "" || strings.Trim(s, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		n = math.MaxInt // too many digits for an int
	}
	return n, true
}

func isLineKey(msg tea.KeyPressMsg) bool {
	if msg.Mod&^tea.ModShift != 0 {
		return false
	}
	switch msg.Code {
	case tea.KeyBackspace, tea.KeyDelete, tea.KeyLeft, tea.KeyRight, tea.KeyHome, tea.KeyEnd:
		return true
	}
	return len(msg.Text) == 1 && strings.ContainsAny(msg.Text, "0123456789$")
}

// placeLine finds the line in "a.go:33:5", as a compiler prints a place.
var placeLine = regexp.MustCompile(`:(\d+)`)

func pastedLine(text string) (line string, ok bool) {
	line = strings.Trim(strings.TrimSpace(text), "`'\"“”‘’()[]<>:.,;")
	if place := placeLine.FindStringSubmatch(line); place != nil {
		line = place[1]
	}
	_, ok = parseLineNum(line)
	return line, ok
}
