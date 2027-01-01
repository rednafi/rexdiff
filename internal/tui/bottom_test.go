package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/update"
)

// TestBottomLineKeepsWhatCounts checks the hints that must show in a narrow pane,
// whatever else is on the bottom line.
func TestBottomLineKeepsWhatCounts(t *testing.T) {
	t.Parallel()
	failed := errors.New("paste into agent: a long answer of rex that says what is wrong with the paste, and where")
	release := func(u *ui) { u.m.release = &update.Release{Tag: "v99.0.0"} }
	for _, tt := range []struct {
		name string
		w    int
		do   func(*ui)
		want []string
	}{
		{"a comment", 44, func(u *ui) { u.keys("z ] c") }, []string{"enter save", "esc cancel", ":2"}},
		{"a comment in a very narrow pane", 31, func(u *ui) { u.keys("z ] c") }, []string{"enter save", "esc cancel"}},
		{"a failed send over a comment", 60, func(u *ui) { u.keys("z ] c"); u.m.Update(sentMsg{err: failed}) }, []string{"enter save", "esc cancel", "paste into"}},
		{"a failed send", 70, func(u *ui) { u.m.Update(sentMsg{err: failed}) }, []string{"paste into", "press y to copy"}},
		{"a comment right after esc", 70, func(u *ui) { u.keys("z ] c x esc c") }, []string{"enter save", "esc cancel"}},
		{"the last change of a file", 70, func(u *ui) { u.keys("f ] c x enter F"); u.m.setFlash(""); u.keys("] ]") }, []string{"● 1", "] next file"}},
		{"find after a message", 60, func(u *ui) { u.m.flash("wrap on"); u.keys("ctrl+f l i n e enter") }, []string{"find line", "1/60"}},
		{"find with a long message", 60, func(u *ui) { u.keys("ctrl+f l"); u.m.Update(sentMsg{err: failed}) }, []string{"find l", "paste into"}},
		{"a new version", 150, release, []string{"v99.0.0 is out: press U"}},
		{"a new version and a comment", 150, func(u *ui) { release(u); u.keys("z ] c") }, []string{"✎ a_rather", "enter save"}},
		{
			"an installed version and a comment", 150, func(u *ui) { release(u); u.keys("z ] c"); u.m.Update(updatedMsg{}) },
			[]string{"v99.0.0 is installed. It starts when you are done", "enter save"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			u := newUI(t, tt.w, 24, twoFiles()...)
			tt.do(u)
			got := u.bottom()
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("the bottom line is %q, want %q in it", got, want)
				}
			}
			if w := ansi.StringWidth(got); w > tt.w {
				t.Errorf("the bottom line has %d columns of %d", w, tt.w)
			}
		})
	}
}

// TestBottomLineTellsTheTruth checks that the bottom line names no key that does
// nothing now.
func TestBottomLineTellsTheTruth(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name        string
		do          func(*ui)
		want, lacks string
	}{
		{"a selection", func(u *ui) { u.keys("] v") }, "j/k extend", "go to the code"},
		{"a selection behind the file list", func(u *ui) { u.keys("] v tab") }, "tab go to the code", "extend"},
		{"no pull request", func(u *ui) { u.keys("3"); u.m.Update(prMsg{gen: u.m.pr.fetch.gen, err: errors.New("no remote")}) }, "r refresh", "j/k"},
		{"only a closed directory", func(u *ui) { u.keys("2"); u.listFiles("cmd/a.go", "cmd/b.go") }, "? all keys", "f/F"},
		{"no room for side by side", func(u *ui) { u.keys("|") }, "too narrow for split: press z to hide the file list", "expand"},
		{"a fold without the file list", func(u *ui) { u.keys("z end") }, "? all keys  z show list", "c comment"},
	} {
		u := newUI(t, 160, 24, twoFiles()...)
		tt.do(u)
		if got := u.bottom(); !strings.Contains(got, tt.want) || strings.Contains(got, tt.lacks) {
			t.Errorf("%s: the bottom line is %q, want %q and not %q", tt.name, got, tt.want, tt.lacks)
		}
	}
}
