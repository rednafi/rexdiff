package render_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/render"
)

func numbered(n int, upper ...int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		word := "line"
		if slices.Contains(upper, i) {
			word = "LINE"
		}
		fmt.Fprintf(&b, "%s %d\n", word, i)
	}
	return b.String()
}

func foldText(fold render.Fold) string {
	return fmt.Sprintf("@%d/%d+%d", fold.Old, fold.New, fold.Lines)
}

func layout(d *render.Diff) []string {
	var out []string
	for _, r := range d.Rows {
		if r.Kind == render.KindHunk {
			out = append(out, foldText(r.Fold))
			continue
		}
		out = append(out, fmt.Sprintf("%d:%d", r.Old, r.New))
	}
	return out
}

func headers(d *render.Diff) string {
	var out []string
	for i, r := range d.Rows {
		if r.Kind == render.KindHunk {
			out = append(out, strings.TrimSpace(ansi.Strip(screenLines(d)[i])))
		}
	}
	return strings.Join(out, "\n")
}

func TestFolds(t *testing.T) {
	t.Parallel()
	oldText, newText := numbered(40), numbered(40, 10, 30)
	header := func(o, n, lines int) []string { return []string{foldText(render.Fold{Old: o, New: n, Lines: lines})} }
	lines := func(lo, hi int) []string {
		var out []string
		for i := lo; i <= hi; i++ {
			out = append(out, fmt.Sprintf("%d:%d", i, i))
		}
		return out
	}
	change := func(n int) []string { return []string{fmt.Sprintf("%d:0", n), fmt.Sprintf("0:%d", n)} }
	// Each change has three lines of context.
	top, middle, tail, none := header(1, 1, 6), header(14, 14, 13), header(34, 34, 7), header(0, 0, 0)
	tests := []struct {
		name     string
		expanded func(render.Fold) bool
		want     []string
	}{
		{"all folded", nil, slices.Concat(
			top, lines(7, 9), change(10), lines(11, 13),
			middle, lines(27, 29), change(30), lines(31, 33),
			tail,
		)},
		{"middle shows", func(fold render.Fold) bool { return fold.New == 14 }, slices.Concat(
			top, lines(7, 9), change(10), lines(11, 29), change(30), lines(31, 33),
			tail,
		)},
		{"top and tail show", func(fold render.Fold) bool { return fold.New != 14 }, slices.Concat(
			none, lines(1, 9), change(10), lines(11, 13),
			middle, lines(27, 29), change(30), lines(31, 40),
		)},
		{"all show", func(render.Fold) bool { return true }, slices.Concat(
			none, lines(1, 9), change(10), lines(11, 29), change(30), lines(31, 40),
		)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			o := render.Options{Width: 60, Expanded: tt.expanded}
			d := render.Render("f.txt", oldText, newText, o)
			if got := layout(d); !slices.Equal(got, tt.want) {
				t.Errorf("layout = \n%v\nwant:\n%v", got, tt.want)
			}
		})
	}

	for _, tt := range []struct {
		o    render.Options
		want string
	}{
		{render.Options{Width: 60}, "…   …   ⋯ 6 unmodified lines  @@ -7,7 +7,7 @@\n" +
			"…   …   ⋯ 13 unmodified lines  @@ -27,7 +27,7 @@\n" +
			"…   …   ⋯ 7 unmodified lines"},
		{render.Options{Width: 60, Split: true}, "…   ⋯ 6 unmodified lines  @@ -7,7 +7,7 @@\n" +
			"…   ⋯ 13 unmodified lines  @@ -27,7 +27,7 @@\n" +
			"…   ⋯ 7 unmodified lines"},
	} {
		d := render.Render("f.txt", oldText, newText, tt.o)
		if got := headers(d); got != tt.want {
			t.Errorf("split %v: headers = \n%s\nwant:\n%s",
				tt.o.Split, got, tt.want)
		}
		for i, l := range screenLines(d) {
			if w := ansi.StringWidth(l); w > tt.o.Width {
				t.Errorf("split %v: line %d is %d cells wide, want %d or fewer",
					tt.o.Split, i, w, tt.o.Width)
			}
		}
	}
}

func TestFoldEdges(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		old, new string
		want     string
	}{
		// Folding the one line between the contexts saves no rows. Thus it
		// is shown.
		{
			"one line", numbered(21), numbered(21, 10, 18),
			"@1/1+6 7:7 8:8 9:9 10:0 0:10 11:11 12:12 13:13 14:14 15:15 16:16 17:17 18:0 0:18 19:19 20:20 21:21",
		},
		{
			"insert at the top", numbered(12), "new\n" + numbered(12),
			"@0/0+0 0:1 1:2 2:3 3:4 @4/5+9",
		},
		{"all new", "", "a\nb\n", "@0/0+0 0:1 0:2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := render.Render("f.txt", tt.old, tt.new, render.Options{Width: 80})
			if got := strings.Join(layout(d), " "); got != tt.want {
				t.Errorf("layout = \n%s\nwant:\n%s", got, tt.want)
			}
			o := render.Options{Width: 80, Split: true}
			split := render.Render("f.txt", tt.old, tt.new, o)
			if got, want := folds(split), folds(d); !slices.Equal(got, want) {
				t.Errorf("split folds = %v, want %v", got, want)
			}
		})
	}
}

func folds(d *render.Diff) []render.Fold {
	var out []render.Fold
	for _, r := range d.Rows {
		if r.Kind == render.KindHunk {
			out = append(out, r.Fold)
		}
	}
	return out
}
