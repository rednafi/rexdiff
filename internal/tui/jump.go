package tui

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/rednafi/rexdiff/internal/render"
	"github.com/rednafi/rexdiff/internal/review"
	"github.com/rednafi/rexdiff/internal/vcs"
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
		m.showHunk(i)
		return
	}
	target := m.crossFile(d)
	// A reload may have removed the target file or changed its index.
	if i := indexOfFile(m.changes.files, m.crossPath); armed && i >= 0 {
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
	m.showHunk(max(nextHunkRow(p.rows, from, d), 0))
}

// showHunk puts the cursor on the first row of a change, and shows all its rows
// if there is room.
func (m *model) showHunk(i int) {
	m.navigatorFocused = false
	p, end := &m.changes.pane, i
	for end+1 < len(p.rows) && isChanged(p.rows[end+1]) {
		end++
	}
	p.cur, p.top = i, max(p.top, min(i, end-m.shownMainHeight()+1))
}

func isChanged(r render.Row) bool {
	return r.Kind == render.KindAdded || r.Kind == render.KindDeleted || r.Kind == render.KindChanged
}

func nextHunkRow(rows []render.Row, from, d int) int {
	for i := from + d; i >= 0 && i < len(rows); i += d {
		if isChanged(rows[i]) && (i == 0 || !isChanged(rows[i-1])) {
			return i
		}
	}
	return -1
}

// crossFile follows the order of the file list, not of m.changes.files.
func (m *model) crossFile(d int) int {
	rows := m.changes.navigator.steps()
	from := slices.IndexFunc(rows, func(r treeRow) bool { return r.File == m.changes.cur })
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
func (m *model) jumpToComment(c *review.Comment) bool {
	m.pickedComment = c.ID
	switch {
	case !m.canShow(c):
		oldest, newest, _ := strings.Cut(c.Anchor.Rev, "..")
		m.flash("the comment is on " + commitRange(oldest, newest) + ": press " +
			firstKey(m.keys.CommitPick) + " to pick it")
		return false
	case c.Anchor.InDiff && c.Anchor.Rev == m.diffRev():
		m.jumpTo(c.Path, renderSide(c.Side), c.Start)
	default:
		m.jumpToFile(c.Path, renderSide(c.Side), c.Start)
	}
	return m.curPane().path == c.Path
}

// jumpTo shows the file at line in the changes, or else in the Files tab. If line
// is 0, it only opens the file.
func (m *model) jumpTo(path string, side render.Side, line int) {
	i := indexOfFile(m.changes.files, path)
	// A file with only a new mode or a new name has no lines in the changes.
	hasLines := func(f changedFile) bool { return f.Err != nil || f.OldText != f.NewText }
	if i >= 0 && (line == 0 || hasLines(m.changes.files[i])) {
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

// mustListFor reports whether path is not in the list of the Files tab, and the
// list is too old to say that there is no such file.
func (m *model) mustListFor(path string) bool {
	af := &m.allFiles
	isOld := !af.listed || m.allFilesPending || af.listing.running || af.listing.want
	return isOld && !slices.ContainsFunc(af.entries, func(e vcs.Entry) bool { return e.Path == path })
}

func (m *model) jumpToFile(path string, side render.Side, line int) {
	if m.mustListFor(path) {
		m.setTab(tabAllFiles)
		m.allFiles.listed, m.allFiles.jump = false, &fileJump{path, side, line}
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
	if side == render.SideOld { // the Files tab shows only the new side
		m.flash("the removed line is not in the file now")
	}
	jumpToLine(&m.allFiles.pane, render.SideNew, line)
}

// jumpToLine goes to the nearest line if the pane does not show line, for
// example because the file is now shorter.
func jumpToLine(p *pane, side render.Side, line int) {
	if line == 0 {
		return
	}
	if i := p.rowOf(side, line); i >= 0 {
		p.cur = i
	} else if slices.ContainsFunc(p.rows, func(r render.Row) bool { return r.Line(side) > 0 }) {
		p.cur = p.lineStart(lineRow(p.rows, side, line))
	}
}

// rowOf maps a line inside a rendered Markdown block to the first row of
// the block or list item.
func (p *pane) rowOf(side render.Side, line int) int {
	shows := func(r render.Row) bool { return r.Line(side) == line }
	if i := slices.IndexFunc(p.rows, shows); i >= 0 {
		return i
	}
	i := slices.IndexFunc(p.srcRows, shows)
	if i < 0 {
		return -1
	}
	if side == render.SideOld {
		for k, r := range p.rows {
			if r.Kind == render.KindDeleted && line >= r.Old && line <= p.lastLine[k] {
				return k
			}
		}
	}
	// The other rows show only the new side. An old line maps to the first new
	// line from it on, or to the last new line before it.
	newLine := 1
	if j := slices.IndexFunc(p.srcRows[i:], func(r render.Row) bool { return r.New > 0 }); j >= 0 {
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
	side := render.SideOld
	if slices.ContainsFunc(p.rows, func(r render.Row) bool { return r.New > 0 }) {
		side = render.SideNew
	}
	last := 0
	for _, r := range p.rows {
		last = max(last, r.Line(side), foldEnd(r.Fold, side))
	}
	if last == 0 {
		p.cur = clamp(n, 1, len(p.rows)) - 1
		if m.tab == tabPR {
			p.top = p.cur // scrollToCursor stops it at the last page
		}
		return
	}
	n = clamp(n, 1, last)
	if m.tab == tabChanges {
		m.expandFoldAt(side, n)
	}
	jumpToLine(p, side, n)
}

func lineRow(rows []render.Row, side render.Side, line int) int {
	if i := slices.IndexFunc(rows, func(r render.Row) bool { return r.Line(side) == line }); i >= 0 {
		return i
	}
	if i := slices.IndexFunc(rows, func(r render.Row) bool { return r.Line(side) > line }); i >= 0 {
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
	// The input edits its text with keys such as ctrl+w.
	if msg.Mod&^tea.ModShift != 0 {
		return msg.Text == ""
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
