package render

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/termtext"
)

// Cell reports the source character at 0-based column x of screen line
// row. line is 1-based and index counts runes. After the end of the code,
// index is the line length. ok is false if the cell is not on code.
func (d *Diff) Cell(row, x int) (side Side, line, index int, ok bool) {
	if row < 0 || row >= len(d.Rows) || d.Rows[row].Kind == KindHunk {
		return 0, 0, 0, false
	}
	r := d.Rows[row]
	var onGutter bool
	side, onGutter = d.SideAt(x)
	if !d.split {
		side = SideNew
		if r.New == 0 {
			side = SideOld
		}
	}
	line = r.Line(side)
	if onGutter || line == 0 || x < d.codeAt[side] {
		return 0, 0, 0, false
	}
	text, found := lineAt(d.texts[side], line)
	if !found {
		return 0, 0, 0, false
	}
	col := x - d.codeAt[side] + d.scrollX
	if d.wrap {
		shown := expand(text)
		from, to := d.part(row, side, shown)
		if col >= ansi.StringWidth(shown[from:to]) {
			return side, line, utf8.RuneCountInString(text), true
		}
		col += ansi.StringWidth(shown[:from])
	}
	return side, line, runeAt(text, col), true
}

// RowEnd returns the index of the rune after the code that screen line row shows
// on side. Before the last row of a wrapped line, it is less than the line length.
func (d *Diff) RowEnd(row int, side Side) int {
	text, found := lineAt(d.texts[side], d.Rows[row].Line(side))
	if !found {
		return 0
	}
	if row+1 == len(d.Rows) || !d.Rows[row+1].Continued {
		return utf8.RuneCountInString(text)
	}
	shown := expand(text)
	_, to := d.part(row, side, shown)
	return runeAt(text, ansi.StringWidth(shown[:to]))
}

// CodeWidth returns the code width on side. 0 means no width limit.
func (d *Diff) CodeWidth(side Side) int { return max(d.codeWidth[side], 0) }

// Locate returns the screen line and code column of byte i of the source
// line that starts at screen line row. The column ignores scroll.
func (d *Diff) Locate(row int, side Side, i int) (line, col int) {
	if row < 0 || row >= len(d.Rows) {
		return row, 0
	}
	text, found := lineAt(d.texts[side], d.Rows[row].Line(side))
	if !found {
		return row, 0
	}
	col = ansi.StringWidth(expand(text[:min(max(i, 0), len(text))]))
	if !d.wrap {
		return row, col
	}
	// A long line can have thousands of rows, so go through it only once.
	shown := expand(text)
	for r, end := row, 0; ; r++ {
		from, to := d.nextPart(r, side, shown, end)
		col -= ansi.StringWidth(shown[end:from]) // the spaces that the wrapping dropped
		width := ansi.StringWidth(shown[from:to])
		if col < width || r+1 >= len(d.Rows) || !d.Rows[r+1].Continued {
			return r, col
		}
		col, end = col-width, to
	}
}

// part returns the range of shown, a source line as the screen shows it, that
// screen line row has.
func (d *Diff) part(row int, side Side, shown string) (from, to int) {
	first := row
	for first > 0 && d.Rows[first].Continued {
		first--
	}
	for i := first; i <= row; i++ {
		from, to = d.nextPart(i, side, shown, to)
	}
	return from, to
}

// nextPart is part for a row whose previous row ends at end. It searches, because
// wrapping can drop spaces at the breaks.
func (d *Diff) nextPart(row int, side Side, shown string, end int) (from, to int) {
	seg, rest := d.segment(row, side), shown[end:]
	k := strings.Index(rest, seg)
	if k < 0 { // the mark of the line end comes after the code
		code := strings.Trim(rest, " ")
		if !strings.HasPrefix(seg, code) {
			code = ""
		}
		seg, k = code, strings.Index(rest, code)
	}
	return end + k, end + k + len(seg)
}

func (d *Diff) segment(i int, side Side) string {
	plain := ansi.Strip(d.Line(i))
	end := ansi.StringWidth(plain)
	if d.split && side == SideOld {
		end = d.newNumAt
	}
	return strings.TrimRight(ansi.Cut(plain, d.codeAt[side], end), " ")
}

func expand(line string) string {
	return escape(termtext.ExpandTabs(line))
}

// runeAt returns the rune count if col is past the end.
func runeAt(line string, col int) int {
	i, c := 0, 0
	for line != "" {
		g, _ := ansi.FirstGraphemeCluster(line, ansi.GraphemeWidth)
		w := termtext.TabWidth
		if g != "\t" {
			w = ansi.StringWidth(escape(g))
		}
		if col < c+w {
			return i
		}
		c += w
		i += utf8.RuneCountInString(g)
		line = line[len(g):]
	}
	return i
}

func lineAt(src string, n int) (string, bool) {
	if n <= 0 {
		return "", false
	}
	i := 0
	for l := range strings.Lines(src) {
		i++
		if i == n {
			return trimEOL(l), true
		}
	}
	return "", false
}
