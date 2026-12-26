package diffview_test

import (
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/diffview"
)

func newHighlighter(path, src string) *diffview.Highlighter {
	return diffview.NewHighlighter(path, src, lipgloss.NoColor{}, escapeLines, escapeLines)
}

func escapeLines(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = diffview.Escape(l)
	}
	return strings.Join(lines, "\n")
}

func wait(t *testing.T, h *diffview.Highlighter) {
	t.Helper()
	for deadline := time.Now().Add(time.Minute); h.Busy(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the highlighting runs for a minute")
		}
	}
}

func colored(s string) bool { return strings.Contains(s, "\x1b[") }

func TestHighlighterLongLine(t *testing.T) {
	t.Parallel()
	long := "var s = \"\x07" + strings.Repeat("x", 5000) + "\""
	h := newHighlighter("x.go", "package a\n"+long+"\nfunc f() {}\n")
	wait(t, h)
	if l, _, _ := h.Line(0); !colored(l) {
		t.Errorf("line 0 = %q, want colors", l)
	}
	if l, _, _ := h.Line(1); l != diffview.Escape(long) {
		t.Errorf("line 1 = %.40q…, want the line plain and escaped", l)
	}
	if l, _, _ := h.Line(2); !colored(l) {
		t.Errorf("line 2 = %q, want colors", l)
	}
}

func TestHighlighterLargeFile(t *testing.T) {
	t.Parallel()
	if raceOn {
		t.Skip("the race detector makes each line miss its highlighting time limit")
	}
	comment := "// " + strings.Repeat("x", 1400)
	src := "package a\n" + strings.Repeat(comment+"\n", 400) + "func f() {}\n" // about 560 KB
	h := newHighlighter("x.go", src)
	wait(t, h)
	for i, want := range map[int]string{0: "package a", 401: "func f() {}"} {
		if l, _, _ := h.Line(i); !colored(l) || ansi.Strip(l) != want {
			t.Errorf("line %d = %.40q…, want it highlighted", i, l)
		}
	}
	// A long line has a time limit. A busy machine can pause for longer, and
	// the line is then plain, so do not rely on one line.
	n := 0
	for i := 1; i <= 400; i++ {
		l, _, _ := h.Line(i)
		if ansi.Strip(l) != comment {
			t.Fatalf("line %d = %.40q…, want the text of the comment", i, l)
		}
		if colored(l) {
			n++
		}
	}
	if n < 200 {
		t.Errorf("%d of 400 long lines have colors, want most", n)
	}
}

func TestHighlighterSlow(t *testing.T) {
	t.Parallel()
	// The Java lexer takes about a second on these lines.
	words := "lorem ipsum dolor sit amet consectetur adipiscing elit sed do eiusmod tempor\n"
	src := strings.Repeat(words, 300) + "class A {}\n"
	h := newHighlighter("x.java", src)
	defer h.Stop()
	start := time.Now()
	l, ok, final := h.Line(300)
	if !ok || final || l != "class A {}" {
		t.Errorf("Line(300) = %q, %v, %v, want the line plain and not final", l, ok, final)
	}
	for i := 299; i > 259; i-- {
		if _, _, final := h.Line(i); final {
			t.Errorf("Line(%d) is final before lexing passes line 300", i)
		}
	}
	if d := time.Since(start); d > 250*time.Millisecond && !raceOn {
		t.Errorf("41 lines took %v, want Line to give up waiting sooner", d)
	}
}

func TestHighlighterStop(t *testing.T) {
	t.Parallel()
	h := newHighlighter("x.java", slowJava())
	if !h.Busy() {
		t.Error("Busy = false at the start, want true while lexing")
	}
	h.Stop()
	start := time.Now()
	wait(t, h)
	if d := time.Since(start); d > time.Second && !raceOn {
		t.Errorf("lexing runs %v after Stop, want at most a second", d)
	}
}

// A stopped Highlighter must leave no goroutine behind, or synctest finds a
// deadlock. One that starts again must give the lines of one that did not
// stop, also inside a comment that spans the place where it stopped.
func TestHighlighterStopAgain(t *testing.T) {
	t.Parallel()
	src := "package a\n" + strings.Repeat("var x = 1\n", 300) +
		"/*\n" + strings.Repeat("comment\n", 300) + "*/\nfunc f() {}\n"
	want := newHighlighter("a.go", src)
	wait(t, want)
	synctest.Test(t, func(t *testing.T) {
		newHighlighter("a.go", src).Stop()
		h := newHighlighter("a.go", src)
		h.Line(0)
		h.Stop()
		synctest.Wait()
		for i := range strings.Count(src, "\n") {
			w, _, _ := want.Line(i)
			if l, _, final := h.Line(i); l != w || !final {
				t.Fatalf("line %d = %q, final %v, want %q, final", i, l, final, w)
			}
		}
	})
}

func TestHighlighterTypicalFile(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	b.WriteString("package a\n\nimport \"fmt\"\n\n")
	for i := 0; b.Len() < 100<<10; i++ {
		fmt.Fprintf(&b, "// F%d prints its argument.\nfunc F%d(x int) string {\n\treturn fmt.Sprintf(\"%%d: %%s\", x, \"text\")\n}\n\n", i, i)
	}
	src := b.String()
	h := newHighlighter("a.go", src)
	defer h.Stop()
	wait(t, h)
	lines := []int{0, 2}
	if !raceOn { // the race detector makes lexing slower than its time limit
		lines = append(lines, strings.Count(src[:strings.LastIndex(src, "func ")], "\n"))
	}
	for _, i := range lines {
		if l, _, final := h.Line(i); !final || !colored(l) {
			t.Errorf("line %d = %q, final %v, want it highlighted", i, l, final)
		}
	}
}

// ansi.Wrap puts empty lines in a long run of hyphens.
func TestWrapHyphens(t *testing.T) {
	t.Parallel()
	line := "+" + strings.Repeat("-", 45) + "+"
	parts := diffview.WrapParts(line, 20)
	if len(parts) != 3 || strings.Join(parts, "") != line {
		t.Errorf("WrapParts = %q, want 3 parts that join to the line", parts)
	}
	if parts := diffview.WrapParts("", 20); len(parts) != 1 {
		t.Errorf("WrapParts of an empty line = %q, want one part", parts)
	}
}

// Colors can split a grapheme cluster. WrapLine must still break where
// WrapParts does.
func TestWrapLine(t *testing.T) {
	t.Parallel()
	family := "👨\u200d👩\u200d👧" // one cluster of five runes
	plain := strings.Repeat("ab "+family+" cd ", 20)
	red, reset := "\x1b[31m", "\x1b[m"
	// Color each rune of the cluster on its own, as a lexer can.
	code := strings.ReplaceAll(plain, family, red+"👨"+reset+"\u200d"+red+"👩"+reset+"\u200d👧")
	code = strings.ReplaceAll(code, "ab", red+"ab"+reset)
	for _, width := range []int{1, 3, 7, 10, 25} {
		want := diffview.WrapParts(plain, width)
		got := diffview.WrapLine(plain, code, width)
		if len(got) != len(want) {
			t.Fatalf("width %d: %d parts, want %d", width, len(got), len(want))
		}
		for k := range got {
			if ansi.Strip(got[k]) != want[k] {
				t.Fatalf("width %d: part %d = %q, want the text %q", width, k, got[k], want[k])
			}
		}
		if !colored(strings.Join(got, "")) {
			t.Errorf("width %d: the parts have no colors", width)
		}
	}
	if got := diffview.WrapLine(plain, "other", 10); strings.Join(got, "") != strings.Join(diffview.WrapParts(plain, 10), "") {
		t.Errorf("WrapLine with other text = %q, want the plain parts", got)
	}
}

// The Java lexer takes about 30 s on this text as a whole.
func slowJava() string {
	return strings.Repeat(strings.Repeat("lorem ipsum dolor sit amet ", 7)+"\n", 500) + "class A {}\n"
}

func TestHighlighterBudget(t *testing.T) {
	t.Parallel()
	src := slowJava()
	h := newHighlighter("x.java", src)
	start := time.Now()
	wait(t, h)
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("lexing took %v, want it to stop after its budget", d)
	}
	if l, ok, final := h.Line(500); !ok || !final || l != "class A {}" {
		t.Errorf("Line(500) = %q, %v, %v, want the line plain and final", l, ok, final)
	}
}
