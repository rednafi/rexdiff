// Package render draws file diffs, single files, and Markdown for a terminal,
// with syntax highlighting and cell-to-source mapping.
package render

import (
	"image/color"
	"slices"
	"strings"
)

// Kind is the kind of a rendered row.
type Kind int

// The kinds of row.
const (
	KindHunk Kind = iota // no source line
	KindEqual
	KindAdded
	KindDeleted
	KindChanged // a deleted and an added line side by side, in split view
)

// Side identifies one version of a file.
type Side int

// The two sides of a file.
const (
	SideOld Side = iota
	SideNew
)

// Row describes the source lines that one rendered line shows.
type Row struct {
	Kind Kind
	// Old and New are 1-based. 0 means no line on that side.
	Old, New int
	// Continued is true if the row wraps the line of the row above.
	Continued bool
	// Fold is set only on hunk headers.
	Fold Fold
}

// Line returns the row's line number on side.
func (r Row) Line(side Side) int {
	if side == SideOld {
		return r.Old
	}
	return r.New
}

// Fold is a run of hidden equal lines. Old and New number its first line.
type Fold struct {
	Old, New, Lines int
}

// Theme sets the colors. The lightness of Background selects dark or
// light diff colors.
type Theme struct {
	// Background and Foreground are nil if the terminal does not report
	// them.
	Background, Foreground color.Color
	// Green and Red tint changed lines. Nil means fixed colors.
	Green, Red color.Color
}

func (t Theme) dark() bool {
	if t.Background == nil {
		return true
	}
	r, g, b, _ := t.Background.RGBA()
	hi, lo := max(r, g, b), min(r, g, b)
	return float64(hi+lo)/2/0xffff < 0.5
}

// Options controls how [Render] and [File] draw a file.
type Options struct {
	Split bool
	// Width is in cells. Zero means no limit.
	Width int
	// ScrollX is in cells. Wrap ignores it.
	ScrollX int
	Wrap    bool
	// Expanded reports whether a fold is open. Nil keeps all folds hidden.
	Expanded func(Fold) bool
	// Signs uses + and - instead of a colored bar.
	Signs bool
	Theme Theme
	// Cache is nil for no reuse.
	Cache *Cache
}

// Diff is a rendered diff or file. Do not modify Rows, because later renders
// can share them. A Diff is not safe for concurrent use.
type Diff struct {
	Rows  []Row
	lines *lazyLines

	split    bool
	oldNum   int // width of the old line-number column
	newNum   int // width of the new line-number column
	newNumAt int

	texts  [2]string
	codeAt [2]int
	// codeWidth is 0 if the lines have no width limit.
	codeWidth [2]int
	scrollX   int // 0 when wrapping
	scrollEnd func() int
	wrap      bool
}

// Render returns the diff from oldText to newText, highlighted for path.
func Render(path, oldText, newText string, o Options) *Diff {
	cache := o.Cache
	if cache == nil {
		cache = &Cache{}
	}
	v := &view{
		path:     path,
		oldText:  oldText,
		newText:  newText,
		split:    o.Split,
		width:    o.Width,
		scrollX:  o.ScrollX,
		wrap:     o.Wrap,
		signs:    o.Signs,
		style:    terminalStyle(o.Theme.Background, o.Theme.Foreground, o.Theme.Green, o.Theme.Red, o.Theme.dark()),
		expanded: o.Expanded,
		cache:    cache,
	}
	ls, rows, g := v.renderLines()
	d := &Diff{
		Rows:      rows,
		lines:     ls,
		split:     o.Split,
		texts:     [2]string{oldText, newText},
		wrap:      o.Wrap,
		scrollEnd: v.scrollEnd,
		oldNum:    g.oldNum,
		newNum:    g.newNum,
		newNumAt:  g.newNumStart,
		codeAt:    [2]int{g.oldCode, g.newCode},
	}
	if !o.Wrap {
		d.scrollX = o.ScrollX
	}
	if o.Width > 0 {
		d.codeWidth = [2]int{o.Width - g.oldCode, o.Width - g.newCode}
		if o.Split {
			d.codeWidth[SideOld] = g.newNumStart - g.oldCode
		}
	}
	return d
}

// Line returns screen line i, which belongs to Rows[i].
func (d *Diff) Line(i int) string { return d.lines.line(i) }

// ScrollEnd returns the ScrollX that shows the end of the longest line. It
// reads all the lines on each call.
func (d *Diff) ScrollEnd() int { return d.scrollEnd() }

// SideAt reports the side of 0-based column x and if x is on a line number.
func (d *Diff) SideAt(x int) (side Side, onGutter bool) {
	if d.split {
		switch {
		case x < d.oldNum:
			return SideOld, true
		case x >= d.newNumAt && x < d.newNumAt+d.newNum:
			return SideNew, true
		case x >= d.newNumAt:
			return SideNew, false
		}
		return SideOld, false
	}
	if x < d.oldNum {
		return SideOld, true
	}
	return SideNew, x < d.oldNum+d.newNum
}

// SplitLines splits s into lines without their LF or CRLF endings. A final
// line ending gives no empty line.
func SplitLines(s string) []string {
	lines := slices.Collect(strings.Lines(s))
	for i, l := range lines {
		lines[i] = trimEOL(l)
	}
	return lines
}

func trimEOL(line string) string {
	return strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
}
