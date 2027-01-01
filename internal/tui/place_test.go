package tui

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/rednafi/rexdiff/internal/vcs"
)

// TestKeepsViewAfterWheel reads with the wheel, away from the cursor, and then does
// something that does not move the cursor. The text must stay, until the cursor moves.
func TestKeepsViewAfterWheel(t *testing.T) {
	t.Parallel()
	first := func(u *ui) string { return regexp.MustCompile(`line \d+`).FindString(u.screen()) }
	for _, act := range []string{"z", "p", "<", "w", "|", "y", "/ esc", "2 1", "click ×", "click ⇄", "click wrap", "click ? all keys"} {
		u := newUI(t, 120, 24, changed("a.txt", "", numbered(1, 91)))
		u.wheel(u.at("line 5"), tea.MouseWheelDown, 6)
		want := first(u)
		if want == "line 1" || u.cursorRow() != "" {
			t.Fatalf("the wheel does not scroll away from the cursor:\n%s", u.screen())
		}
		if hint, ok := strings.CutPrefix(act, "click "); ok {
			u.click(u.at(hint))
		} else {
			u.keys(act)
		}
		if u.shows("Keys & actions") {
			u.keys("esc")
		}
		u.m.Update(tickMsg{})
		if got := first(u); got != want {
			t.Errorf("after %s, the first line goes from %q to %q", act, want, got)
		}
		if u.keys("j"); u.cursorRow() == "" {
			t.Errorf("after %s and j, the cursor is not on the screen:\n%s", act, u.screen())
		}
	}
}

// TestListKeepsScroll scrolls the file list with the wheel, and clicks a file. The row stays
// under the mouse.
func TestListKeepsScroll(t *testing.T) {
	t.Parallel()
	var files []changedFile
	for i := range 60 {
		files = append(files, changed(fmt.Sprintf("f%02d.txt", i), "", fmt.Sprintf("text of %d\n", i)))
	}
	u := newUI(t, 120, 20, files...)
	u.wheel(u.at("M f00"), tea.MouseWheelDown, 10)
	u.m.Update(tickMsg{})
	file := u.at("M f40")
	if u.click(file); u.at("M f40") != file || !u.shows("text of 40") {
		t.Errorf("a click on f40.txt does not show it, or moves its row:\n%s", u.screen())
	}
}

// TestLayoutKeyShowsCursor changes the layout with the cursor far down. The first frame
// must show the cursor, and not only the one after the next message.
func TestLayoutKeyShowsCursor(t *testing.T) {
	t.Parallel()
	old := numbered(1, 91)
	u := newUI(t, 200, 24, changed("a.txt", old, strings.ReplaceAll(old, "line", "a new line")))
	u.keys("j*50")
	for _, k := range []string{"|", "j", "|", "w", "<", "z", "z", "p", "p", "p"} {
		u.keys(k)
		first := u.screen()
		u.m.Update(tickMsg{})
		if u.screen() != first || u.cursorRow() == "" {
			t.Errorf("%s: the first frame is\n%s\nand the next one is\n%s", k, first, u.screen())
		}
	}
}

// TestNextChangeShowsWhole goes through changes that start above the last row of the
// screen and end below it.
func TestNextChangeShowsWhole(t *testing.T) {
	t.Parallel()
	var before, after strings.Builder
	for n := range 9 {
		same := numbered(10*n, 10*n+5) // too few lines for a fold
		fmt.Fprintf(&before, "old %d\n%s", n, same)
		fmt.Fprintf(&after, "new %d a\nnew %d b\nnew %d c\nend %d\n%s", n, n, n, n, same)
	}
	u := newUI(t, 120, 16, changed("a.txt", before.String(), after.String()))
	for n := range 9 {
		u.keys("]")
		if !strings.Contains(u.cursorRow(), fmt.Sprint("old ", n)) || !u.shows(fmt.Sprint("end ", n)) {
			t.Fatalf("] shows only a part of change %d:\n%s", n, u.screen())
		}
	}
}

// TestWheelReachesLastComment has a comment on the last line that is taller than the rest
// of the pane.
func TestWheelReachesLastComment(t *testing.T) {
	t.Parallel()
	u := newUI(t, 100, 8, twoFiles()...)
	u.keys("f end c")
	u.paste("one\ntwo\nthree\nthe end")
	u.keys("enter home")
	if u.wheel(u.at("@@"), tea.MouseWheelDown, 9); !u.shows("the end") {
		t.Errorf("the wheel does not reach the end of the last comment:\n%s", u.screen())
	}
}

// TestPRKeepsText changes what is above the text of a pull request, or its width.
func TestPRKeepsText(t *testing.T) {
	t.Parallel()
	pr := &vcs.PR{Title: "title", State: vcs.PROpen, Body: "<details><summary>more</summary>\n\n" + numbered(1, 6) + "\n</details>\n\n"}
	for n := range 60 {
		pr.Body += fmt.Sprintf("Paragraph-%d has some words that need more than one row in a narrow pane, as most do.\n\n", n)
	}
	first := func(u *ui) string { return regexp.MustCompile(`Paragraph-\d+`).FindString(u.screen()) }
	for name, change := range map[string]func(*ui){
		"a narrow pane":     func(u *ui) { u.resize(50, 20) },
		"a failed poll":     func(u *ui) { u.m.Update(prMsg{gen: u.m.pr.fetch.gen, err: errors.New("gh failed")}) },
		"details that open": func(u *ui) { u.keys("right") },
	} {
		u := newUI(t, 120, 20, twoFiles()...)
		u.keys("3")
		u.m.Update(prMsg{gen: u.m.pr.fetch.gen, pr: pr})
		if u.keys(": $ enter"); !u.shows("Paragraph-59") {
			t.Errorf("go to the last line does not show it:\n%s", u.screen())
		}
		u.keys("home")
		u.wheel(tea.Mouse{X: 8, Y: 8}, tea.MouseWheelDown, 12)
		want := first(u)
		if change(u); first(u) != want {
			t.Errorf("%s: the first paragraph goes from %s to %s:\n%s", name, want, first(u), u.screen())
		}
	}
}

// TestFindKeepsPlaceOnReload reloads with find on the second match of a line.
func TestFindKeepsPlaceOnReload(t *testing.T) {
	t.Parallel()
	const text = "foo-foo\nbar\nfoo\n"
	u := newUI(t, 100, 24, changed("a.txt", "", text))
	u.keys("ctrl+f f o*2 enter*2")
	if !strings.Contains(u.bottom(), "2/3") {
		t.Fatalf("the bottom line is %q, want 2/3", u.bottom())
	}
	if u.reload(changed("a.txt", "", "new\n"+text)); !strings.Contains(u.bottom(), "2/3") {
		t.Errorf("after a reload, the bottom line is %q, want 2/3", u.bottom())
	}
	if u.keys("shift+enter"); !strings.Contains(u.bottom(), "1/3") {
		t.Errorf("shift+enter does not go to the match before: %q", u.bottom())
	}
}

// TestPRTabKeepsList presses the keys of the file list on the PR tab, which has none. They
// must not change it for the other tabs, where the user sees that only later.
func TestPRTabKeepsList(t *testing.T) {
	t.Parallel()
	u := newUI(t, 120, 24, twoFiles()...)
	before := u.screen()
	u.keys("3 tab p <*2 1")
	if u.m.setFlash(""); u.screen() != before {
		t.Errorf("the keys on the PR tab change the list to\n%s", u.screen())
	}
}
