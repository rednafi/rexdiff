package render_test

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/rednafi/rexdiff/internal/render"
)

func benchFile(n, edit int) (oldText, newText string) {
	var o, c strings.Builder
	r := rand.New(rand.NewPCG(1, uint64(n))) //nolint:gosec // a fixed seed produces the same files on every run
	for i := range n {
		line := fmt.Sprintf("\tx += compute(%d, \"s%d\") // L%d\n", i, i*7, i)
		if i%20 == 0 {
			line = fmt.Sprintf("func f%d(x int) int { // L%d\n", i, i)
		}
		o.WriteString(line)
		if edit == 1 || r.IntN(edit) == 0 {
			line = strings.Replace(line, "// L", "// M", 1)
		}
		c.WriteString(line)
	}
	return o.String(), c.String()
}

var benchSizes = []struct {
	name    string
	n, edit int
}{
	{"7k-changed", 7_000, 3},
	{"20k-rewrite", 20_000, 1},
	{"50k-scattered", 50_000, 250},
	{"200k-scattered", 200_000, 1000},
}

func screen(d *render.Diff, top int) {
	for i := top; i < min(top+50, len(d.Rows)); i++ {
		d.Line(i)
	}
}

func BenchmarkRender(b *testing.B) {
	for _, s := range benchSizes {
		oldText, newText := benchFile(s.n, s.edit)
		for _, layout := range []string{"unified", "split", "wrap"} {
			o := render.Options{Width: 130, Split: layout == "split", Wrap: layout == "wrap"}
			b.Run(s.name+"/"+layout+"/cold", func(b *testing.B) {
				for b.Loop() {
					o.Cache = &render.Cache{}
					screen(render.Render("x.go", oldText, newText, o), 0)
				}
			})
			b.Run(s.name+"/"+layout+"/scroll", func(b *testing.B) {
				o.Cache = &render.Cache{}
				render.Render("x.go", oldText, newText, o)
				for b.Loop() {
					if !o.Wrap {
						o.ScrollX = 8 - o.ScrollX
					}
					screen(render.Render("x.go", oldText, newText, o), 0)
				}
			})
		}
		b.Run(s.name+"/eager", func(b *testing.B) {
			if s.n > 20_000 {
				b.Skip("an eager render of a large file is slow")
			}
			for b.Loop() {
				render.Render("x.go", oldText, newText, render.Options{Width: 130, Cache: &render.Cache{}})
			}
		})
	}
}

func BenchmarkLines(b *testing.B) {
	oldText, newText := benchFile(50_000, 3)
	o := render.Options{Width: 130, Cache: &render.Cache{}}
	d := render.Render("x.go", oldText, newText, o)
	top := 0
	for b.Loop() {
		if top+50 >= len(d.Rows) {
			b.StopTimer()
			d, top = render.Render("x.go", oldText, newText, o), 0
			b.StartTimer()
		}
		screen(d, top)
		top += 50
	}
}

func BenchmarkRenderFile(b *testing.B) {
	for _, s := range benchSizes {
		srcs := [2]string{}
		srcs[0], srcs[1] = benchFile(s.n, s.edit)
		for _, wrap := range []bool{false, true} {
			b.Run(fmt.Sprintf("%s/wrap=%v", s.name, wrap), func(b *testing.B) {
				o := render.Options{Width: 130, Wrap: wrap, Cache: &render.Cache{}}
				i := 0
				for b.Loop() {
					screen(render.File("x.go", srcs[i%2], fileOptions(o)), 0)
					i++
				}
				render.File("x.go", "", fileOptions(o)) // stops the last background highlighting
			})
		}
	}
}

func BenchmarkCountLines(b *testing.B) {
	for _, s := range benchSizes {
		oldText, newText := benchFile(s.n, s.edit)
		b.Run(s.name, func(b *testing.B) {
			for b.Loop() {
				render.CountLines(oldText, newText)
			}
		})
	}
	oldText, newText := fewValues(25_000)
	b.Run("50k-few-values", func(b *testing.B) {
		for b.Loop() {
			render.CountLines(oldText, newText)
		}
	})
}

// fewValues returns texts made from a few distinct lines. Such texts are
// the slowest input for a render.
func fewValues(n int) (oldText, newText string) {
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // a fixed seed produces the same texts on every run
	values := []string{"a\n", "b\n", "}\n", "\n", "return\n"}
	var o, c strings.Builder
	for range n {
		o.WriteString(values[r.IntN(len(values))])
		c.WriteString(values[r.IntN(len(values))])
	}
	return o.String(), c.String()
}
