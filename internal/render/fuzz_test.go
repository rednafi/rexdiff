package render_test

import (
	"image/color"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/render"
)

var paths = []string{"x.go", "x.py", "x.txt", "x.md", "x.html", "x.json", "Makefile", "x"}

// hostile holds content that can attack a terminal or break the layout.
var hostile = []string{
	"",
	"\n",
	"\n\n\n",
	"a\r\nb\r\n",
	"a\rb\n",
	"\tx := 1\n\t\ty\n",
	"a\x00b\n",
	"\x1b[31mred\x1b[0m\n",
	"\x1b]52;c;aGVsbG8=\x07\n",
	"\x1b]7501;state=idle\x1b\\\n",
	"\u009b31m\u009d0;title\u009c\n",
	"\x9b31m\xff\xfe\n",
	"日本語のテキスト😀👨‍👩‍👧\n",
	"a\u0301\u200d\u202e\n",
	"/*\u202e } \u2066if\u2069 \u2066*/\u200b\ufeff\u061c\u200e\u200f\n",
	strings.Repeat("中\u202e文\u2066", 40) + "\n",
	strings.Repeat("long ", 200) + "\n",
	"no newline at end",
}

var sgr = regexp.MustCompile(`\x1b\[[0-9;:]*m`)

func isBidiControl(r rune) bool {
	return r == '\u061c' || r == '\u200e' || r == '\u200f' ||
		r >= '\u202a' && r <= '\u202e' || r >= '\u2066' && r <= '\u2069'
}

func fuzzOptions(layout, width, scrollX uint8, colored bool) render.Options {
	o := render.Options{
		Split:   layout&1 != 0,
		Wrap:    layout&2 != 0,
		Width:   int(width % 60),
		ScrollX: int(scrollX % 20),
	}
	if colored {
		o.Theme = render.Theme{
			Background: color.Black,
			Foreground: color.White,
		}
	}
	return o
}

func checkLines(t *testing.T, d *render.Diff, o render.Options) {
	t.Helper()
	if len(screenLines(d)) != len(d.Rows) {
		t.Fatalf("%d lines for %d rows, want one line for each row",
			len(screenLines(d)), len(d.Rows))
	}
	for i, l := range screenLines(d) {
		if w := ansi.StringWidth(l); o.Width > 0 && w > o.Width {
			t.Errorf("line %d is %d cells wide, want %d or fewer: %q",
				i, w, o.Width, l)
		}
		rest := sgr.ReplaceAllString(l, "")
		if strings.ContainsFunc(rest, unicode.IsControl) {
			t.Errorf("line %d = %q, want no control characters", i, l)
		}
		if strings.ContainsFunc(rest, isBidiControl) {
			t.Errorf("line %d = %q, want no bidirectional controls", i, l)
		}
	}
}

// checkSameText ignores colors. A long line that misses its highlighting
// time limit shows plain.
func checkSameText(t *testing.T, a, b *render.Diff) {
	t.Helper()
	want := screenLines(a)
	if !slices.Equal(a.Rows, b.Rows) {
		t.Fatalf("rows differ:\n first  %v\n second %v", a.Rows, b.Rows)
	}
	for i := range slices.Backward(b.Rows) {
		if got := ansi.Strip(b.Line(i)); got != ansi.Strip(want[i]) {
			t.Fatalf("line %d = %q, want %q", i, got, ansi.Strip(want[i]))
		}
	}
}

func checkRows(t *testing.T, rows []render.Row, oldText, newText string) {
	t.Helper()
	oldCount, newCount := len(render.SplitLines(oldText)), len(render.SplitLines(newText))
	lastOld, lastNew := 0, 0
	for i, r := range rows {
		if r.Old < 0 || r.Old > oldCount || r.New < 0 || r.New > newCount {
			t.Fatalf("row %d = %+v, want Old in 0-%d and New in 0-%d",
				i, r, oldCount, newCount)
		}
		if r.Continued {
			if i == 0 || rows[i-1].Old != r.Old || rows[i-1].New != r.New {
				t.Fatalf("continued row %d = %+v, want the lines of the row above",
					i, r)
			}
			continue
		}
		oldBack := r.Old != 0 && r.Old <= lastOld
		newBack := r.New != 0 && r.New <= lastNew
		if oldBack || newBack {
			t.Fatalf("row %d = %+v, want it after old line %d and new line %d",
				i, r, lastOld, lastNew)
		}
		lastOld, lastNew = max(lastOld, r.Old), max(lastNew, r.New)
	}
}

func FuzzDiff(f *testing.F) {
	for i, s := range hostile {
		f.Add(uint8(i), "a\nb\n", s, uint8(i), uint8(i*7), uint8(i%3), i%2 == 0)
		f.Add(uint8(i), s, "a\n"+s+"b\n", uint8(i+1), uint8(i*5), uint8(0), i%2 == 1)
	}
	f.Add(uint8(0), oldText, newText, uint8(3), uint8(1), uint8(0), false)
	f.Add(uint8(0), "\tx\n", "    x\n", uint8(0), uint8(0), uint8(0), false)
	f.Fuzz(func(
		t *testing.T,
		p uint8,
		oldSrc, newSrc string,
		layout, width, scrollX uint8,
		colored bool,
	) {
		o := fuzzOptions(layout, width, scrollX, colored)
		d := render.Render(paths[int(p)%len(paths)], oldSrc, newSrc, o)
		checkLines(t, d, o)
		checkSameText(t, d, render.Render(paths[int(p)%len(paths)], oldSrc, newSrc, o))
		checkRows(t, d.Rows, oldSrc, newSrc)
		if o.Width == 0 && o.ScrollX == 0 && !strings.Contains(oldSrc+newSrc, "…") {
			for i, l := range screenLines(d) {
				cut := strings.Contains(ansi.Strip(l), "…")
				if cut && d.Rows[i].Kind != render.KindHunk {
					t.Fatalf("line %d = %q, want no cut with no width limit", i, l)
				}
			}
		}

		added, deleted := render.CountLines(oldSrc, newSrc)
		if (added == 0 && deleted == 0) != (len(screenLines(d)) == 0) {
			t.Fatalf("Count = %d, %d and Render has %d lines, "+
				"want zero counts only for zero lines",
				added, deleted, len(screenLines(d)))
		}
		var plus, minus int
		for _, l := range snippet(d.Rows, oldSrc, newSrc) {
			switch l[0] {
			case '+':
				plus++
			case '-':
				minus++
			}
		}
		if plus != added || minus != deleted {
			t.Fatalf("the snippet has +%d -%d, want Count = +%d -%d",
				plus, minus, added, deleted)
		}
	})
}

func FuzzRenderApply(f *testing.F) {
	for _, s := range hostile {
		f.Add("a\nb\n", s)
		f.Add(s, "a\n"+s+"b\n")
	}
	f.Add(oldText, newText)
	f.Add("a\nb\nc\nd\n", "x\nb\ny\nz\nd\n")
	f.Add("a\r\nb\r\n", "a\nb\r\n")
	f.Add("x\ny\nz\n", "y\nx\nz")
	f.Fuzz(func(t *testing.T, oldSrc, newSrc string) {
		o := render.Options{Expanded: func(render.Fold) bool { return true }}
		d := render.Render("x.txt", oldSrc, newSrc, o)
		oldLines := slices.Collect(strings.Lines(oldSrc))
		newLines := slices.Collect(strings.Lines(newSrc))
		if len(d.Rows) == 0 && oldSrc != newSrc {
			t.Fatalf("no rows for different texts %q and %q", oldSrc, newSrc)
		}
		nextOld, nextNew := 1, 1
		for i, r := range d.Rows {
			if r.Continued || r.Kind == render.KindHunk {
				continue
			}
			if r.Kind != render.KindAdded {
				if r.Old != nextOld {
					t.Fatalf("row %d = %+v, want old line %d", i, r, nextOld)
				}
				nextOld++
			}
			if r.Kind != render.KindDeleted {
				if r.New != nextNew {
					t.Fatalf("row %d = %+v, want new line %d", i, r, nextNew)
				}
				nextNew++
			}
			if r.Kind == render.KindEqual && oldLines[r.Old-1] != newLines[r.New-1] {
				t.Fatalf("equal row %d joins different lines %q and %q",
					i, oldLines[r.Old-1], newLines[r.New-1])
			}
		}
		if len(d.Rows) > 0 && (nextOld != len(oldLines)+1 || nextNew != len(newLines)+1) {
			t.Fatalf("the rows end before old line %d and new line %d, want %d and %d",
				nextOld, nextNew, len(oldLines)+1, len(newLines)+1)
		}
	})
}

func FuzzSnippetSameInLayouts(f *testing.F) {
	f.Add(oldText, newText)
	f.Add("a\nb\nc\nd\n", "x\nb\ny\nz\nd\n")
	f.Add("\tx\r\n", "\ty\n")
	f.Fuzz(func(t *testing.T, oldSrc, newSrc string) {
		u := render.Render("x.txt", oldSrc, newSrc, render.Options{})
		o := render.Options{Split: true, Width: 30, Wrap: true}
		s := render.Render("x.txt", oldSrc, newSrc, o)
		got, want := snippet(s.Rows, oldSrc, newSrc), snippet(u.Rows, oldSrc, newSrc)
		if !slices.Equal(got, want) {
			t.Fatalf("split snippet = %q, want the unified snippet %q",
				got, want)
		}
	})
}

func FuzzFile(f *testing.F) {
	for i, s := range hostile {
		f.Add(uint8(i), s, uint8(i), uint8(i*7), uint8(i%3), i%2 == 0)
	}
	src := "package x\n\nfunc f() {\n\treturn\n}\n"
	f.Add(uint8(0), src, uint8(2), uint8(14), uint8(0), false)
	f.Fuzz(func(
		t *testing.T,
		p uint8,
		src string,
		layout, width, scrollX uint8,
		colored bool,
	) {
		o := fuzzOptions(layout, width, scrollX, colored)
		d := render.File(paths[int(p)%len(paths)], src, fileOptions(o))
		checkLazyFile(t, paths[int(p)%len(paths)], src, o)
		checkLines(t, d, o)
		checkRows(t, d.Rows, src, src)
		n := 0
		for _, r := range d.Rows {
			if !r.Continued {
				n++
			}
		}
		if want := len(render.SplitLines(src)); n != want {
			t.Fatalf("RenderFile gives %d rows, want %d", n, want)
		}
	})
}

func FuzzCountLines(f *testing.F) {
	for _, s := range hostile {
		f.Add(s, "a\n")
	}
	f.Fuzz(func(t *testing.T, a, b string) {
		if added, deleted := render.CountLines(a, a); added != 0 || deleted != 0 {
			t.Errorf("CountLines(%q, %q) = %d, %d, want 0, 0", a, a, added, deleted)
		}
		na, nb := len(render.SplitLines(a)), len(render.SplitLines(b))
		if added, deleted := render.CountLines("", a); added != na || deleted != 0 {
			t.Errorf("CountLines(\"\", %q) = %d, %d, want %d, 0",
				a, added, deleted, na)
		}
		if added, deleted := render.CountLines(a, ""); added != 0 || deleted != na {
			t.Errorf("CountLines(%q, \"\") = %d, %d, want 0, %d",
				a, added, deleted, na)
		}
		added, deleted := render.CountLines(a, b)
		if added < 0 || deleted < 0 || added > nb || deleted > na {
			t.Errorf("CountLines(%q, %q) = %d, %d, want 0-%d, 0-%d",
				a, b, added, deleted, nb, na)
		}
	})
}
