package render

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/termtext"
)

// lineNumColor is bright black in the ANSI palette.
const lineNumColor = "8"

// File renders src as [KindEqual] rows with line numbers.
func File(path, src string, o Options) *Diff {
	raw := src
	src, hl := o.Cache.fileColors(path, raw)
	lines := strings.Split(src, "\n")
	n := len(lines)
	if lines[n-1] == "" {
		n--
	}
	digits := len(strconv.Itoa(n))
	numWidth := digits + 2
	f := &fileLines{
		hl:     hl,
		o:      o,
		digits: digits,
		numFmt: lipgloss.NewStyle().Foreground(lipgloss.Color(lineNumColor)).
			Render(" %*d ") + " ",
		codeWidth: o.Width - numWidth - 1,
		blank:     strings.Repeat(" ", numWidth+1),
		src:       lines,
	}
	d := &Diff{newNum: numWidth, texts: [2]string{raw, raw}, wrap: o.Wrap}
	d.codeAt = [2]int{numWidth + 1, numWidth + 1}
	if o.Width > 0 {
		d.codeWidth = [2]int{f.codeWidth, f.codeWidth}
	}
	if !o.Wrap {
		d.scrollX = o.ScrollX
	}
	// Count wrapped parts from plain text, to avoid highlighting here.
	wraps := o.Wrap && o.Width > 0 && f.codeWidth > 0
	start := make([]int, n)
	d.Rows = make([]Row, 0, n)
	for i := range n {
		parts := 1
		if wraps && !fits(f.src[i], f.codeWidth) {
			parts = len(wrapParts(f.plain(i), f.codeWidth))
		}
		start[i] = len(d.Rows)
		for k := range parts {
			d.Rows = append(d.Rows, Row{Kind: KindEqual, Old: i + 1, New: i + 1, Continued: k > 0})
		}
	}
	d.lines = newLazyLines(len(d.Rows), start, f.render)
	d.scrollEnd = func() int {
		widest := 0
		for i := range n {
			widest = max(widest, ansi.StringWidth(f.plain(i)))
		}
		return max(widest-f.codeWidth, 0)
	}
	return d
}

type fileLines struct {
	hl            *highlighter
	o             Options
	digits        int
	codeWidth     int
	numFmt, blank string
	src           []string // as the highlighter got them
}

// render returns final false if the highlighter did not have the line
// ready. The lines then have no colors.
func (f *fileLines) render(i int) (lines []string, final bool) {
	l, _, final := f.hl.line(i)
	parts := fileLineParts(f.plain(i), l, f.codeWidth, f.o)
	out := make([]string, len(parts))
	for k, p := range parts {
		num := f.blank
		if k == 0 {
			num = fmt.Sprintf(f.numFmt, f.digits, i+1)
		}
		line := num + p
		if f.o.Width > 0 { // the number or a wide character can overflow
			line = ansi.Truncate(line, f.o.Width, "")
		}
		out[k] = line
	}
	return out, final
}

// plain matches how the highlighter shows an unhighlighted line.
func (f *fileLines) plain(i int) string { return escape(f.src[i]) }

func fileLineParts(plain, l string, codeWidth int, o Options) []string {
	switch {
	case o.Width > 0 && codeWidth <= 0:
		return []string{""}
	case o.Width > 0 && o.Wrap && fits(plain, codeWidth):
		return []string{l}
	case o.Width > 0 && o.Wrap:
		return wrapCodeLine(plain, l, codeWidth)
	case o.Width > 0:
		return []string{ansi.Truncate(cutLeft(l, o.ScrollX), codeWidth, "…")}
	}
	return []string{cutLeft(l, o.ScrollX)}
}

// fileColors stops the old highlighter when the file changes.
func (c *Cache) fileColors(path, raw string) (string, *highlighter) {
	if c == nil {
		// Nothing stops this highlighter. Its goroutine ends at the end of
		// src.
		src := shownFile(raw)
		return src, fileHighlighter(path, src)
	}
	f := &c.file
	src := f.src
	if f.h == nil || f.raw != raw {
		src = shownFile(raw)
	}
	if f.h == nil || f.path != path || f.src != src {
		if f.h != nil {
			f.h.stopHighlighting() // a Diff that uses it starts it again for the lines it reads
		}
		f.path, f.src, f.h = path, src, fileHighlighter(path, src)
	}
	f.raw = raw
	return src, f.h
}

// StopHighlighting stops the background highlighting of the last file. A
// [Diff] starts it again for the lines it reads.
func (c *Cache) StopHighlighting() {
	if c != nil && c.file.h != nil {
		c.file.h.stopHighlighting()
	}
}

// Highlighting reports whether the last file is still in background
// highlighting. While it is, draw the screen again to get more colors.
func (c *Cache) Highlighting() bool { return c != nil && c.file.h != nil && c.file.h.busy() }

// fileChars replaces a lone CR with a symbol, because chroma treats it as
// a line break. The lines then match those of [SplitLines].
var fileChars = strings.NewReplacer("\r\n", "\n", "\r", crSymbol, "\t", termtext.ExpandTabs("\t"))

func shownFile(raw string) string { return fileChars.Replace(raw) }

func fileHighlighter(path, src string) *highlighter {
	return newHighlighter(path, src, lipgloss.NoColor{}, escapeKeepNewlines, escapeKeepNewlines)
}

func escapeKeepNewlines(s string) string { return eachLine(s, escape) }
