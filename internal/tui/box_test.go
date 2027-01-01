package tui

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/rex"
)

// openBox opens each box that takes text, with ten rows in a list.
var openBox = map[string]func(*ui){
	"submodules": func(u *ui) { u.openList(10) },
	"base": func(u *ui) {
		u.keys("B")
		u.m.Update(branchesMsg{ov: u.m.overlay, branches: strings.Fields("main v1 v2 v3 v4 v5 v6 v7 v8 v9")})
	},
	"help":       func(u *ui) { u.keys("?") },
	"search":     func(u *ui) { u.keys("/"); u.listFiles("a.go", "b.go") },
	"go to line": func(u *ui) { u.keys(":") },
}

// TestBoxStaysWhileTyping types a filter that finds less and less. The line of the
// input must not move, and the header and the bottom line stay free.
func TestBoxStaysWhileTyping(t *testing.T) {
	t.Parallel()
	for name, open := range openBox {
		for _, h := range []int{24, 50} {
			u := newUI(t, 100, h, twoFiles()...)
			open(u)
			y := u.at("›").Y
			for _, text := range []string{"v", "1", "z"} {
				u.typed(text)
				if got := u.at("›").Y; got != y {
					t.Errorf("%s in %d rows: after %q, the input goes from row %d to %d", name, h, text, y, got)
				}
			}
			if rows := u.rows(); !strings.Contains(rows[0], "1 Changes") || !strings.Contains(rows[h-1], "? all keys") {
				t.Errorf("%s in %d rows covers the header or the bottom line:\n%s", name, h, u.screen())
			}
		}
	}
}

// TestEnterNeedsARow presses enter where the box offers nothing to enter. The box
// stays, and its hint does not name enter.
func TestEnterNeedsARow(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{"submodules": "zzz", "base": "  ", "help": "zzz", "search": "zzz", "go to line": ""} {
		u := newUI(t, 100, 24, twoFiles()...)
		openBox[name](u)
		u.typed(text)
		before := u.screen()
		if strings.Contains(before, "enter ") {
			t.Errorf("%s: the hint names enter, which has nothing to pick:\n%s", name, before)
		}
		if u.keys("enter"); u.screen() != before {
			t.Errorf("%s: enter changes the screen to\n%s", name, u.screen())
		}
	}
}

// TestBoxClicks clicks each cell of a list. A row selects what it shows, also if the
// box is too narrow for its input or too short for its rows. The rest does nothing.
func TestBoxClicks(t *testing.T) {
	t.Parallel()
	number := regexp.MustCompile(`\d\d`) // a narrow box cuts the start of "row 01"
	for _, size := range [][2]int{{17, 24}, {20, 24}, {24, 24}, {60, 1}, {60, 2}, {60, 3}, {60, 4}, {60, 24}} {
		u := newUI(t, size[0], size[1], twoFiles()...)
		open := func() { u.openList(3) }
		open()
		box, x, y, _ := u.m.overlayBox()
		for dy, line := range strings.Split(ansi.Strip(box), "\n") {
			w := ansi.StringWidth(line)
			for dx := range w {
				want, inside := "row 00", dx >= 2 && dx < w-2
				if n := number.FindString(line); inside && n != "" {
					want = "row " + n
				}
				if inside && (strings.Contains(line, "▶") || strings.Contains(line, "enter") || strings.Contains(line, "esc")) {
					continue // a click there picks the row or closes the list
				}
				open()
				u.click(tea.Mouse{X: x + dx, Y: y + dy, Button: tea.MouseLeft})
				if u.m.overlay == nil || u.m.overlay.curItem().label != want {
					t.Fatalf("in %v, a click on column %d of %q does not leave the cursor on %s:\n%s", size, dx, line, want, u.screen())
				}
			}
		}
	}
}

// TestNarrowBoxHints clicks the hint of a box with a query that is too long for it.
func TestNarrowBoxHints(t *testing.T) {
	t.Parallel()
	for name, open := range map[string]func(*ui){
		"list":   func(u *ui) { u.openList(3) },
		"search": func(u *ui) { u.listFiles("a.go"); u.keys("/") },
		"help":   func(u *ui) { u.keys("?") },
	} {
		for w := 19; w <= 24; w++ { // narrower ones cut the hint
			u := newUI(t, w, 24, twoFiles()...)
			open(u)
			u.typed("a query that is too long")
			before := u.screen()
			if u.click(u.at("esc")); u.screen() == before {
				t.Errorf("%s at %d columns: a click on esc does nothing:\n%s", name, w, before)
			}
		}
	}
}

// TestHelpClicks runs actions of the help with the mouse. No click quits, because a
// stray one would close the review.
func TestHelpClicks(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ filter, on, want string }{
		{"", "go to line", "line number or $"},
		{"", "quit", "Keys & actions"},
		{"all files", "2  all files", "loading files…"},
		{"all files", "enter run", "loading files…"},
		{"quit", "q  quit", "Keys & actions"},
		{"quit", "enter run", "Keys & actions"},
		{"zzz", "esc clear", "type to filter"},
	} {
		u := newUI(t, 120, 50, twoFiles()...)
		u.keys("?")
		u.typed(tt.filter)
		if u.click(u.at(tt.on)); !u.shows(tt.want) {
			t.Errorf("with the filter %q, a click on %q does not show %q:\n%s", tt.filter, tt.on, tt.want, u.screen())
		}
	}
}

// TestHelpFilter types words of the labels and of the guide. A row has one action, so
// that enter does what the row says.
func TestHelpFilter(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		filter string
		want   []string // all the rows
	}{
		{"move up", []string{"k  move up"}},
		{"bottom", []string{"End  bottom"}},
		{"hunk", []string{"]  next change", "[  prev change"}},
		{"Fold", []string{"←  scroll left, fold", "→  scroll right, unfold"}},
		{"unfold", []string{"→  scroll right, unfold"}},
		{"resize", []string{"<  widen list", ">  narrow list"}},
		{"file list", []string{"p  move list", "z  hide list", "<  widen list", ">  narrow list"}},
		{"pull request", []string{"3  PR", "o  open PR in browser"}},
		{"repository", []string{"R  switch submodule"}},
		{"reload", []string{"r  refresh"}},
		{"zzz", nil},
	} {
		u := newUI(t, 120, 30, twoFiles()...)
		u.keys("?")
		u.typed(tt.filter)
		var got []string
		for i := range u.m.overlay.shown {
			got = append(got, u.m.overlay.items[u.m.overlay.shown[i]].label)
		}
		if fmt.Sprint(got) != fmt.Sprint(tt.want) {
			t.Errorf("%q finds %q, want %q", tt.filter, got, tt.want)
		}
	}
}

// TestHelpKey presses keys in the help that the settings open with other keys. A letter
// is always text, so that the filter can find each action.
func TestHelpKey(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		bound, keys string
		want        string // on the input line, or "" if the help closes
	}{
		{"?", "?", ""},
		{"?", "a ?", "› a?"},
		{"h", "h i", "› hi"},
		{"h ?", "?", ""},
		{"ctrl+g", "a ctrl+g", ""},
	} {
		u := newUI(t, 120, 32, twoFiles()...)
		u.bind("keys", strings.Fields(tt.bound)...)
		u.keys(strings.Fields(tt.bound)[0] + " " + tt.keys)
		if open := u.shows("Keys & actions"); open != (tt.want != "") || !u.shows(tt.want) {
			t.Errorf("with the help on %q, the keys %q leave it open: %v, want %q:\n%s", tt.bound, tt.keys, open, tt.want, u.screen())
		}
	}
}

// TestHelpEnd goes to the end of the help with the key and with the wheel. The scrollbar
// takes two columns, so at some widths the help is longer than without it.
func TestHelpEnd(t *testing.T) {
	t.Parallel()
	for w := 24; w <= 140; w += 2 {
		u := newUI(t, w, 20, twoFiles()...)
		u.keys("? end")
		byKey := u.screen()
		u.wheel(tea.Mouse{X: w / 2, Y: 8}, tea.MouseWheelDown, 20)
		if byWheel := u.screen(); byKey != byWheel || !strings.Contains(byKey, "all keys") {
			t.Fatalf("in %d columns, End shows\n%s\nand the wheel shows\n%s", w, byKey, byWheel)
		}
	}
}

// TestScrollbar drags the scrollbar down and back. The wheel beside the box does not
// scroll it.
func TestScrollbar(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		open  func(*ui)
		first string
	}{
		"list": {func(u *ui) { u.openList(60) }, "row 00"},
		"help": {func(u *ui) { u.keys("?") }, "Navigate"},
	} {
		u := newUI(t, 80, 22, twoFiles()...)
		tt.open(u)
		thumb := u.at("┃")
		u.press(thumb)
		down := thumb
		down.Y += 4
		if u.move(down); u.shows(tt.first) {
			t.Errorf("%s: a drag of the scrollbar does not scroll:\n%s", name, u.screen())
		}
		if u.move(thumb); !u.shows(tt.first) {
			t.Errorf("%s: a drag back to the start does not go back:\n%s", name, u.screen())
		}
		u.release(thumb)
		if u.wheel(tea.Mouse{Y: 5}, tea.MouseWheelDown, 9); !u.shows(tt.first) {
			t.Errorf("%s: the wheel beside the box scrolls it:\n%s", name, u.screen())
		}
	}
}

// TestQuitPromptLosesNothing clicks each cell of the hint of a narrow prompt. Only a whole
// "Q quit" drops the comments, and the way back is always there.
func TestQuitPromptLosesNothing(t *testing.T) {
	t.Parallel()
	for w := 9; w <= 44; w++ {
		u := newUI(t, w, 12, twoFiles()...)
		for range 12 {
			u.keys("] c x enter")
		}
		u.keys("q")
		if u.click(tea.Mouse{Button: tea.MouseLeft}); u.m.overlay == nil {
			t.Fatalf("in %d columns, a click beside the prompt closes it", w)
		}
		_, _, y, _ := u.m.overlayBox()
		y += u.m.overlay.hintY
		hint := u.rows()[y]
		if w >= 20 && !strings.Contains(hint, "esc cancel") {
			t.Errorf("in %d columns, the hint is %q, want esc cancel in it", w, hint)
		}
		for x := range w {
			before, _, found := strings.Cut(hint, "Q quit")
			if at := ansi.StringWidth(before); found && x >= at && x < at+len("Q quit") {
				continue
			}
			if u.m.overlay == nil {
				u.keys("q")
			}
			if u.click(tea.Mouse{X: x, Y: y, Button: tea.MouseLeft}); u.m.comments.Len() != 12 {
				t.Fatalf("in %d columns, a click on column %d of %q drops the comments", w, x, hint)
			}
		}
	}
}

// TestKeysOfBoxes presses keys that must do the same in each box.
func TestKeysOfBoxes(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		keys, text string
		want       bool // text shows after the keys
	}{
		{"? ctrl+c", "Keys & actions", false},
		{"/ ctrl+c", "results", false},
		{"ctrl+f ctrl+c", "Find in file…", false},
		{"] c x enter q ctrl+c", "will be lost", true}, // it must not lose comments
		{"/ shift+tab", "type to search code", true},
		{"shift+tab", "tab go to the code", true},
		{": 1 2 3 home right ctrl+k", "› 1 ", true},
	} {
		for _, quit := range []string{"q", "ctrl+c"} { // the settings can give ctrl+c to quit
			u := newUI(t, 120, 24, twoFiles()...)
			u.bind("quit", quit)
			u.keys(strings.ReplaceAll(tt.keys, " q ", " "+quit+" "))
			if u.shows(tt.text) != tt.want {
				t.Errorf("with quit on %s, the keys %q show %q: %v, want %v:\n%s", quit, tt.keys, tt.text, !tt.want, tt.want, u.screen())
			}
		}
	}
}

// TestHighlightHasNoHole checks the row under the cursor, with a detail and a tag.
func TestHighlightHasNoHole(t *testing.T) {
	t.Parallel()
	u := newUI(t, 80, 24, twoFiles()...)
	u.m.lastSent = "b"
	u.m.openAgentPicker([]rex.Agent{{Block: "a", Name: "claude"}, {Block: "b", Name: "codex", Status: rex.Status{App: "codex", State: "idle"}}})
	at := u.at("▶ 2")
	buf := uv.NewScreenBuffer(80, 24)
	uv.NewStyledString(u.m.View().Content).Draw(buf, buf.Bounds())
	for x := at.X; buf.CellAt(x+2, at.Y).Content != "│"; x++ { // up to the padding and the border
		if c := buf.CellAt(x, at.Y); c.Style.Bg == nil && c.Style.Attrs&uv.AttrReverse == 0 {
			t.Fatalf("column %d of the row is not highlighted: %q", x, u.rows()[at.Y])
		}
	}
}

// TestListSaysThatItLoads filters a list before its rows are there.
func TestListSaysThatItLoads(t *testing.T) {
	t.Parallel()
	u := newUI(t, 100, 24)
	u.openList(0)
	u.m.overlay.loading = true
	u.typed("lib")
	if !u.shows("loading submodules…") || u.shows("no matches") {
		t.Errorf("the list says that there is no match, but it still loads:\n%s", u.screen())
	}
}
