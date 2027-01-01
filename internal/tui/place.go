package tui

import (
	"slices"

	"github.com/rednafi/rexdiff/internal/render"
)

// reading is a file of the Changes tab, and the place of the user in it. The
// zero value is no file.
type reading struct {
	file     changedFile
	rows     []render.Row
	cur, top int
	instead  string // the file that shows now, or "" for none
}

func (m *model) readingNow() reading {
	f, p := m.curChangedFile(), &m.changes.pane
	if f == nil {
		return reading{}
	}
	return reading{file: *f, rows: p.rows, cur: p.cur, top: p.top}
}

// indexIn returns -1 if the file is not in files. A file can have a new name.
func (r reading) indexIn(files []changedFile) int {
	if r.file.Path == "" {
		return -1
	}
	if i := indexOfFile(files, r.file.Path); i >= 0 {
		return i
	}
	return slices.IndexFunc(files, func(f changedFile) bool { return f.OldPath == r.file.Path })
}

// spot is the code in a row. It finds the row again after a new render.
type spot struct {
	row     int // for a row without code, which keeps its number
	side    render.Side
	line    int  // 0 for a row without code
	oldLine int  // the old line of a row that shows both, or 0
	removed bool // the row has only removed lines
	below   int  // how many rows the row is below the start of its line
}

func (p *pane) spotAt(i int) spot {
	s := spot{row: i}
	if i < 0 || i >= len(p.rows) {
		return s
	}
	first := p.lineStart(i)
	r := p.rows[first]
	s.removed, s.below = r.Kind == render.KindDeleted, i-first
	switch {
	case r.Kind == render.KindHunk && first == 0:
		// The top of the diff stays the top.
	case r.Fold.Lines > 0:
		// An edit beside a fold shows the lines at its ends, but not the
		// ones in its middle.
		s.side, s.line = render.SideNew, r.Fold.New+r.Fold.Lines/2
	case r.New > 0:
		s.side, s.line, s.oldLine = render.SideNew, r.New, r.Old
	case r.Old > 0:
		s.side, s.line = render.SideOld, r.Old
	}
	return s
}

// in returns s after an edit. moved is as for keepPlace.
func (s spot) in(moved [2][]int) spot {
	place := func(side render.Side, line int) int {
		if lines := moved[side]; line < len(lines) {
			return lines[line]
		}
		return line
	}
	hadLine := s.line > 0
	s.line = place(s.side, s.line)
	if hadLine && s.line == 0 && s.oldLine > 0 { // the new file is empty or gone
		s.side, s.line, s.removed = render.SideOld, place(render.SideOld, s.oldLine), true
	}
	return s
}

func (p *pane) rowOfSpot(s spot) int {
	row := -1
	if s.line > 0 {
		row = slices.IndexFunc(p.rows, func(r render.Row) bool {
			return r.Line(s.side) == s.line && (r.Kind == render.KindDeleted) == s.removed
		})
		if row < 0 {
			row = p.rowOf(s.side, s.line)
		}
		if row < 0 {
			row = slices.IndexFunc(p.rows, func(r render.Row) bool { return foldHas(r.Fold, s.side, s.line) })
		}
	}
	if row < 0 {
		return min(s.row, p.last())
	}
	return min(row+s.below, p.lineEnd(row))
}

// keepPlace draws p again. The cursor, the selection and the top row stay on
// their code. moved has the result of [render.MovedLines] for each side, or nil
// if the text is the same.
func (m *model) keepPlace(p *pane, moved [2][]int, draw func()) {
	rows := []*int{&p.cur, &p.selStart}
	if p.top > 0 {
		rows = append(rows, &p.top)
	}
	if m.drag.active && p == m.curPane() {
		rows = append(rows, &m.drag.startY, &m.drag.endY)
	}
	if m.mode == modeFind && p == m.curPane() {
		rows = append(rows, &m.find.row)
	}
	spots := make([]spot, len(rows))
	for i, row := range rows {
		spots[i] = p.spotAt(*row)
	}
	if p.hidden.line > 0 && p.hidden.row == p.cur {
		spots[0] = p.hidden
	}
	draw()
	if p.diff != nil && p.scrollX > 0 {
		if end := p.diff.ScrollEnd(); p.scrollX > end { // the lines are shorter now
			p.scrollX = end
			draw()
		}
	}
	for i, row := range rows {
		spots[i] = spots[i].in(moved)
		*row = p.rowOfSpot(spots[i])
	}
	p.hidden = spot{}
	if s := spots[0]; s.line > 0 && p.cur < len(p.rows) && foldHas(p.rows[p.cur].Fold, s.side, s.line) {
		p.hidden = s
		p.hidden.row = p.cur
	}
}
