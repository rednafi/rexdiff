package tui

import (
	"slices"

	"github.com/rednafi/rexdiff/internal/render"
	"github.com/rednafi/rexdiff/internal/review"
)

func (m *model) cursorOnFold() bool {
	p := m.curPane()
	return m.tab == tabChanges && p.cur < len(p.rows) && p.rows[p.cur].Fold.Lines > 0
}

// expandedFolds uses old line numbers, because they stay valid while the
// agent edits the file. The ranges apply only while the old content has
// the hash Old.
type expandedFolds struct {
	Old    uint64   `json:"old"`
	Ranges [][2]int `json:"ranges"` // inclusive first and last lines
}

// foldsOf returns nil if the user opened the folds of another old content. They
// stay for a scope that has it again.
func (m *model) foldsOf(f *changedFile) *expandedFolds {
	if o := m.expandedFolds[f.Path]; o != nil && o.Old == f.oldHash {
		return o
	}
	return nil
}

func (m *model) foldExpanded(f *changedFile, comments []*review.Comment, fold render.Fold) bool {
	// A fold that overlaps an expanded range is shown. Undoing a change
	// next to a range creates a larger fold, which is then shown in full.
	if o := m.foldsOf(f); o != nil && slices.ContainsFunc(o.Ranges, func(r [2]int) bool {
		return fold.Old <= r[1] && fold.Old+fold.Lines-1 >= r[0]
	}) {
		return true
	}
	for _, c := range comments {
		lo := fold.New
		if c.Side == review.SideOld {
			lo = fold.Old
		}
		if c.Start < lo+fold.Lines && c.End >= lo {
			return true
		}
	}
	return false
}

func (m *model) expandFold(fold render.Fold) {
	p := &m.changes.pane
	f := m.curChangedFile()
	if f == nil {
		return
	}
	if m.expandedFolds == nil {
		m.expandedFolds = map[string]*expandedFolds{}
	}
	o := m.foldsOf(f)
	if o == nil {
		o = &expandedFolds{Old: f.oldHash}
		m.expandedFolds[f.Path] = o
	}
	o.Ranges = append(o.Ranges, [2]int{fold.Old, fold.Old + fold.Lines - 1})
	m.rerender()
	p.cur = max(p.rowOf(render.SideNew, fold.New), 0)
}

func (m *model) cursorInExpandedFold() bool {
	p := m.curPane()
	f := m.curChangedFile()
	if m.tab != tabChanges || f == nil || p.cur >= len(p.rows) {
		return false
	}
	o := m.foldsOf(f)
	row := p.rows[p.cur]
	line := row.Old
	if o == nil || line == 0 || row.Kind != render.KindEqual || row.Fold.Lines > 0 {
		return false
	}
	return slices.ContainsFunc(o.Ranges, func(r [2]int) bool { return inRange(r, line) })
}

func (m *model) canCollapseFold() bool {
	return m.curPane().scrollX == 0 && m.cursorInExpandedFold()
}

// collapseFold needs canCollapseFold to be true.
func (m *model) collapseFold() {
	p := m.curPane()
	f := m.curChangedFile()
	o := m.foldsOf(f)
	line := p.rows[p.cur].Old
	o.Ranges = slices.DeleteFunc(o.Ranges, func(r [2]int) bool { return inRange(r, line) })
	if len(o.Ranges) == 0 {
		delete(m.expandedFolds, f.Path)
	}
	m.rerender()
	i := slices.IndexFunc(p.rows, func(r render.Row) bool { return foldHas(r.Fold, render.SideOld, line) })
	if i < 0 {
		m.flash("a comment keeps the fold open")
		return
	}
	p.cur, p.selStart = i, -1 // the selection could end inside the new fold
}

func (m *model) expandFoldAt(side render.Side, line int) {
	for _, r := range m.changes.pane.rows {
		if foldHas(r.Fold, side, line) {
			m.expandFold(r.Fold)
			return
		}
	}
}

func foldStart(fold render.Fold, side render.Side) int {
	if side == render.SideOld {
		return fold.Old
	}
	return fold.New
}

func foldEnd(fold render.Fold, side render.Side) int {
	if fold.Lines == 0 {
		return 0
	}
	return foldStart(fold, side) + fold.Lines - 1
}

func foldHas(fold render.Fold, side render.Side, line int) bool {
	return fold.Lines > 0 && line >= foldStart(fold, side) && line <= foldEnd(fold, side)
}

func inRange(r [2]int, line int) bool { return line >= r[0] && line <= r[1] }
