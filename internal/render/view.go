// Derived from charmbracelet/crush (FSL-1.1-MIT). See ../DERIVED.md.

package render

import (
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/termtext"
)

// view draws the difference between two versions of a file.
type view struct {
	path             string
	oldText, newText string
	split            bool
	width            int
	scrollX          int
	wrap             bool
	signs            bool
	style            style
	expanded         func(Fold) bool
	cache            *Cache

	// prepare sets the fields below.
	hunks         []*hunk
	folds         []Fold // folds[i] is the fold above hunks[i]
	codeWidth     int
	fullCodeWidth int
	extraColOnNew bool // in split view, the new side is one cell wider
	oldNumDigits  int
	newNumDigits  int
}

func (v *view) renderAll() (string, []Row) {
	var b strings.Builder
	var rows []Row
	items := v.items()
	for k := range items {
		it := &items[k]
		for i, l := range v.itemLines(it) {
			b.WriteString(l)
			b.WriteByte('\n')
			r := it.row
			r.Continued = i > 0
			rows = append(rows, r)
		}
	}
	frame := lipgloss.NewStyle()
	if v.width > 0 {
		frame = frame.MaxWidth(v.width)
	}
	return frame.Render(strings.TrimSuffix(b.String(), "\n")), rows
}

func (v *view) prepare() {
	v.computeDiff()
	v.computeNumDigits()
	if v.width <= 0 {
		v.computeCodeWidth()
	} else {
		v.resizeCodeWidth()
	}
}

// lazyLines renders screen lines lazily. It is not safe for concurrent use.
type lazyLines struct {
	render func(k int) (lines []string, final bool)
	start  []int
	lines  []string
	done   []bool // lines[i] is rendered for good
}

// newLazyLines returns n screen lines. start[k] is the first screen line of
// unit k. If render returns too few lines, the rest are blank. If final is
// false, the unit renders again on the next request.
func newLazyLines(n int, start []int, render func(k int) (lines []string, final bool)) *lazyLines {
	return &lazyLines{render: render, start: start, lines: make([]string, n), done: make([]bool, n)}
}

// line returns screen line i.
func (ls *lazyLines) line(i int) string {
	if ls.done[i] {
		return ls.lines[i]
	}
	// A unit with no lines starts at the same line as the next unit. So it
	// is never chosen.
	idx, _ := slices.BinarySearch(ls.start, i+1)
	k := idx - 1
	first, end := ls.start[k], len(ls.lines)
	if k+1 < len(ls.start) {
		end = ls.start[k+1]
	}
	out, final := ls.render(k)
	for j := first; j < end; j++ {
		l := ""
		if j-first < len(out) {
			l = out[j-first]
		}
		ls.lines[j], ls.done[j] = l, final
	}
	return ls.lines[i]
}

// fit pads or cuts l like renderAll. l must contain no tabs.
func (v *view) fit(l string) string {
	if v.width <= 0 {
		return l
	}
	switch w := ansi.StringWidth(l); {
	case w < v.width:
		return l + strings.Repeat(" ", v.width-w)
	case w > v.width:
		return ansi.Truncate(l, v.width, "")
	}
	return l
}

// renderLines returns the lazy lines, their rows and the column positions.
func (v *view) renderLines() (*lazyLines, []Row, geometry) {
	v.prepare()
	if v.width > 0 && v.codeWidth < 1 {
		// The lines can have different widths. Render all to find the
		// widest.
		out, rows := v.renderAll()
		ls := &lazyLines{}
		if len(rows) > 0 {
			ls.lines = strings.Split(out, "\n")
			ls.done = slices.Repeat([]bool{true}, len(ls.lines))
		}
		return ls, rows, v.geometry()
	}
	f := &v.cache.folded
	key := itemsKey{split: v.split, wrap: v.wrap, codeWidth: v.codeWidth, extraColOnNew: v.extraColOnNew}
	if f.items == nil || f.key != key {
		f.key, f.items = key, v.items()
		f.start = make([]int, len(f.items))
		f.rows = make([]Row, 0, len(f.items))
		for k := range f.items {
			it := &f.items[k]
			f.start[k] = len(f.rows)
			for i := range v.itemHeight(it) {
				r := it.row
				r.Continued = i > 0
				f.rows = append(f.rows, r)
			}
		}
	}
	items := f.items
	ls := newLazyLines(len(f.rows), f.start, func(k int) ([]string, bool) {
		out := v.itemLines(&items[k])
		for i, l := range out {
			out[i] = v.fit(l)
		}
		return out, true
	})
	return ls, f.rows, v.geometry()
}

func (v *view) computeDiff() {
	whole, keep := v.cache.unified(v.oldText, v.newText)
	var hidden []Fold
	if whole != nil {
		hidden = hiddenFolds(whole, keep, v.expanded)
	}
	f := &v.cache.folded
	if f.gen == v.cache.diff.gen && slices.Equal(f.hunkFolds, hidden) {
		v.hunks, v.folds = f.hunks, f.folds
		return
	}
	if whole != nil {
		v.hunks, v.folds = foldHunk(whole, keep, hidden)
	}
	*f = foldedDiff{gen: v.cache.diff.gen, hunkFolds: hidden, hunks: v.hunks, folds: v.folds}
}

// Do not modify a foldedDiff after it is built.
type foldedDiff struct {
	gen       int // the Cache diff generation of the hunks
	hunkFolds []Fold
	hunks     []*hunk
	folds     []Fold

	key   itemsKey
	items []item
	rows  []Row
	start []int
}

// itemsKey holds every input, other than hunks, of items and their heights.
type itemsKey struct {
	split, wrap   bool
	codeWidth     int
	extraColOnNew bool
}

// Do not modify the result of unified, because c keeps it.
func (c *Cache) unified(oldText, newText string) (h *hunk, keep []bool) {
	u := &c.diff
	if u.gen > 0 && u.oldText == oldText && u.newText == newText {
		return u.hunk, u.keep
	}
	u.hunk, u.keep = lineDiff(oldText, newText), nil
	if u.hunk != nil {
		// A fold hides only equal lines, so these steps give the same
		// result before and after folding.
		markEndings(u.hunk)
		replaceTabs(u.hunk)
		u.keep = keptLines(u.hunk)
	}
	u.oldText, u.newText = oldText, newText
	u.gen++
	return u.hunk, u.keep
}

const crMark = "^M"

const noNewlineMark = "  \\ No newline at end of file"

// markEndings removes the CR from each line ending. If a deleted and added
// pair differs only by a CR, the line with the CR gets crMark.
func markEndings(h *hunk) {
	ls := h.Lines
	for i := 0; i < len(ls); {
		deleted := i
		for i < len(ls) && ls[i].Kind == KindDeleted {
			i++
		}
		ins := i
		for i < len(ls) && ls[i].Kind == KindAdded {
			i++
		}
		for k := 0; deleted+k < ins && ins+k < i; k++ {
			markPair(&ls[deleted+k], &ls[ins+k])
		}
		if i == deleted {
			i++
		}
	}
	for i := range ls {
		ls[i].Content, _ = cutCR(ls[i].Content, "")
		if ls[i].Kind != KindEqual && !strings.HasSuffix(ls[i].Content, "\n") {
			ls[i].Content += noNewlineMark
		}
	}
}

func markPair(oldLine, newLine *diffLine) {
	o, oCR := cutCR(oldLine.Content, "")
	n, nCR := cutCR(newLine.Content, "")
	if oCR != nCR && o == n {
		oldLine.Content, _ = cutCR(oldLine.Content, crMark)
		newLine.Content, _ = cutCR(newLine.Content, crMark)
	}
}

// The last line of a file can end in a CR without an LF.
func cutCR(line, mark string) (string, bool) {
	body, cr := strings.CutSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if !cr {
		return line, false
	}
	return body + mark + line[len(body)+1:], true
}

// replaceTabs runs after the diff, so a tab changed to spaces still
// counts as a change.
func replaceTabs(h *hunk) {
	for i := range h.Lines {
		h.Lines[i].Content = termtext.ExpandTabs(h.Lines[i].Content)
	}
}

func (v *view) computeNumDigits() {
	for _, h := range v.hunks {
		oldNum := len(strconv.Itoa(h.OldStart + len(h.Lines)))
		newNum := len(strconv.Itoa(h.NewStart + len(h.Lines)))
		v.oldNumDigits = max(v.oldNumDigits, oldNum)
		v.newNumDigits = max(v.newNumDigits, newNum)
	}
}

func (v *view) computeCodeWidth() {
	for i, h := range v.hunks {
		v.codeWidth = max(v.codeWidth, ansi.StringWidth(v.headerText(i)))
		for _, l := range h.Lines {
			w := ansi.StringWidth(escape(strings.TrimSuffix(l.Content, "\n"))) + 1
			v.codeWidth = max(v.codeWidth, w)
		}
	}
	v.fullCodeWidth = v.codeWidth + leadingMarksWidth
}

// scrollEnd returns the ScrollX that shows the end of the longest line.
func (v *view) scrollEnd() int {
	widest := 0
	for _, h := range v.hunks {
		for _, l := range h.Lines {
			widest = max(widest, ansi.StringWidth(escape(strings.TrimSuffix(l.Content, "\n"))))
		}
	}
	return max(widest-v.codeWidth, 0)
}

func (v *view) resizeCodeWidth() {
	fullNumWidth := v.oldNumDigits + v.newNumDigits
	fullNumWidth += lineNumPadding * 4

	if v.split {
		remainingWidth := v.width - fullNumWidth - leadingMarksWidth*2
		v.codeWidth = remainingWidth / 2
		v.extraColOnNew = remainingWidth%2 != 0
	} else {
		v.codeWidth = v.width - fullNumWidth - leadingMarksWidth
	}
	v.fullCodeWidth = v.codeWidth + leadingMarksWidth
}

// geometry describes the columns of view.renderLines.
type geometry struct {
	oldNum      int // width in cells
	newNum      int // width in cells
	newNumStart int // 0-based column
	oldCode     int // 0-based column
	newCode     int // 0-based column
}

func (v *view) geometry() geometry {
	g := geometry{
		oldNum: v.oldNumDigits + lineNumPadding*2,
		newNum: v.newNumDigits + lineNumPadding*2,
	}
	g.newNumStart = g.oldNum
	if v.split {
		g.newNumStart = g.oldNum + v.fullCodeWidth
		g.oldCode = g.oldNum + leadingMarksWidth
		g.newCode = g.newNumStart + g.newNum + leadingMarksWidth
		return g
	}
	g.oldCode = g.oldNum + g.newNum + leadingMarksWidth
	g.newCode = g.oldCode
	return g
}
