package render_test

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/render"
)

// checkLazy reads lines from last to first, so no line relies on earlier ones.
func checkLazy(t *testing.T, eager, lazy *render.Diff) {
	t.Helper()
	want := screenLines(eager)
	if !slices.Equal(eager.Rows, lazy.Rows) {
		t.Fatalf("lazy rows differ:\n eager %v\n lazy  %v", eager.Rows, lazy.Rows)
	}
	if len(lazy.Rows) != len(want) {
		t.Fatalf("rows = %d, want %d", len(lazy.Rows), len(want))
	}
	for i := range slices.Backward(lazy.Rows) {
		if got := lazy.Line(i); got != want[i] {
			t.Fatalf("lazy line %d = %q, want %q", i, got, want[i])
		}
	}
}

// checkLazyFile waits for the highlighter, so that no line shows plain.
func checkLazyFile(t *testing.T, path, src string, o render.Options) {
	t.Helper()
	o.Cache = &render.Cache{}
	eager := render.File(path, src, fileOptions(o))
	waitHighlighted(t, o.Cache)
	checkLazy(t, eager, render.File(path, src, fileOptions(o)))
}

// lazyFile keeps lines under 256 bytes, below the long-line time limit.
func lazyFile(n int, edit bool) string {
	var b strings.Builder
	b.WriteString("package x\n\n")
	for i := range n {
		switch {
		case i%17 == 0:
			fmt.Fprintf(&b, "\tlong%d := %q\n", i, strings.Repeat("word ", 5+i%40))
		case i%13 == 0:
			fmt.Fprintf(&b, "\t\tw%d := \"日本語のテキスト😀 %s\"\n", i, strings.Repeat("中文", i%30))
		case i%11 == 0 && edit:
			fmt.Fprintf(&b, "\tx%d := %d // edited\r\n", i, i)
		default:
			fmt.Fprintf(&b, "\tx%d := %d\n", i, i)
		}
	}
	return b.String()
}

func TestLazy(t *testing.T) {
	t.Parallel()
	oldSrc, newSrc := lazyFile(300, false), lazyFile(310, true)
	for _, split := range []bool{false, true} {
		for _, wrap := range []bool{false, true} {
			for _, width := range []int{0, 1, 10, 30, 80, 141} {
				for _, scrollX := range []int{0, 9} {
					name := fmt.Sprintf("split=%v,wrap=%v,width=%d,scrollX=%d", split, wrap, width, scrollX)
					t.Run(name, func(t *testing.T) {
						t.Parallel()
						expanded := func(f render.Fold) bool { return f.Old%2 == 0 }
						o := render.Options{
							Split: split, Wrap: wrap, Width: width, ScrollX: scrollX,
							Signs: scrollX > 0, Expanded: expanded,
							Theme: render.Theme{Background: color.Black, Foreground: color.White},
						}
						lo := o
						lo.Cache = &render.Cache{}
						checkLazy(t, render.Render("x.go", oldSrc, newSrc, o), render.Render("x.go", oldSrc, newSrc, lo))
						checkLazyFile(t, "x.go", newSrc, o)
						for _, s := range hostile {
							checkLazy(t, render.Render("x.txt", "a\n"+s, s+"b\n", o), render.Render("x.txt", "a\n"+s, s+"b\n", lo))
							checkLazyFile(t, "x.txt", s, o)
						}
					})
				}
			}
		}
	}
	// Color codes between the runes of an emoji can change its width.
	wide := []string{"é 日本\n", "x := 👨‍👩 + 🇬🇧 é\n", "x := 👨‍👩 + 🇬🇧 " + strings.Repeat("日本 ", 20) + "\n"}
	for width := range 40 {
		o := render.Options{Wrap: true, Width: width, Theme: render.Theme{Background: color.Black, Foreground: color.White}}
		lo := o
		lo.Cache = &render.Cache{}
		for _, s := range wide {
			checkLazy(t, render.Render("x.go", "a\n"+s, s+"b\n", o), render.Render("x.go", "a\n"+s, s+"b\n", lo))
			checkLazyFile(t, "x.go", s, o)
		}
	}
}

func TestCacheKeepsDiff(t *testing.T) {
	t.Parallel()
	oldSrc, newSrc := lazyFile(120, false), lazyFile(110, true)
	c := &render.Cache{}
	for range 2 {
		for _, split := range []bool{true, false} {
			for _, wrap := range []bool{false, true} {
				for _, all := range []bool{false, true} {
					for _, width := range []int{90, 60} {
						for _, scrollX := range []int{0, 7} {
							expanded := func(render.Fold) bool { return all }
							o := render.Options{Split: split, Wrap: wrap, Width: width, ScrollX: scrollX, Expanded: expanded}
							want := render.Render("x.go", oldSrc, newSrc, o)
							o.Cache = c
							checkLazy(t, want, render.Render("x.go", oldSrc, newSrc, o))
						}
					}
				}
			}
		}
	}
}

func waitHighlighted(t *testing.T, c *render.Cache) {
	t.Helper()
	for deadline := time.Now().Add(time.Minute); c.Highlighting(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the highlighting runs for a minute")
		}
	}
}

// TestFileKeepsLines renders another file with the same Cache. That stops
// the first highlighter, but the lazy Diff must still highlight.
func TestFileKeepsLines(t *testing.T) {
	t.Parallel()
	// The clock of synctest stands still while a highlighter works. With a real
	// clock, a busy machine can use up its lexBudget, and then the rest of the
	// lines stay plain.
	synctest.Test(t, func(t *testing.T) {
		src := lazyFile(3000, false)
		o := render.Options{Width: 80, Cache: &render.Cache{}}
		big := render.File("x.go", src, fileOptions(o))
		render.File("y.go", "package y\n", fileOptions(o))
		wc := &render.Cache{}
		want := render.File("x.go", src, render.Options{Width: 80, Cache: wc})
		waitHighlighted(t, wc)
		// The line shows plain until the lazy Diff highlights it again.
		last := len(big.Rows) - 1
		deadline := time.Now().Add(time.Minute)
		for got := big.Line(last); got != want.Line(last); got = big.Line(last) {
			if ansi.Strip(got) != ansi.Strip(want.Line(last)) || time.Now().After(deadline) {
				t.Fatalf("last line = %q, want %q", got, want.Line(last))
			}
			time.Sleep(time.Millisecond)
		}
	})
}
