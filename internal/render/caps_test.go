package render_test

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/render"
)

// longLine returns n bytes that the Java lexer is slow on.
func longLine(n int) string {
	return strings.Repeat("public static lorem ipsum ", n/26+1)[:n]
}

const keywordColor = "\x1b[35m"

// TestLongLinePlain uses a line that takes about 30 s to highlight.
func TestLongLinePlain(t *testing.T) {
	t.Parallel()
	long := longLine(100_000)
	src := "class A {}\n" + long + "\nclass B {}\n"
	for _, wrap := range []bool{false, true} {
		o := render.Options{Width: 80, Wrap: wrap}
		fo := fileOptions(o)
		fo.Cache = &render.Cache{}
		renders := map[string]*render.Diff{
			"Render":     render.Render("A.java", "", src, o),
			"RenderFile": render.File("A.java", src, fo),
		}
		waitHighlighted(t, fo.Cache) // a busy machine can highlight late
		for name, d := range renders {
			var shown []string
			for i := range d.Rows {
				if d.Rows[i].New == 2 {
					shown = append(shown, d.Line(i))
				}
			}
			if len(shown) == 0 {
				t.Fatalf("%s, wrap %v: no rows for the long line", name, wrap)
			}
			if wrap && !strings.Contains(ansi.Strip(strings.Join(shown, "")), long[len(long)-40:]) {
				t.Errorf("%s, wrap %v: the rows do not show the end of the long line", name, wrap)
			}
			for _, l := range shown {
				if strings.Contains(l, keywordColor) {
					t.Fatalf("%s, wrap %v: long line row %.60q… has colors", name, wrap, l)
				}
			}
			if last := d.Line(len(d.Rows) - 1); !strings.Contains(last, keywordColor) {
				t.Errorf("%s, wrap %v: last row %q, want it highlighted", name, wrap, last)
			}
		}
	}
}
