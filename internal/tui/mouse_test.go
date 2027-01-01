package tui

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/rednafi/rexdiff/internal/update"
)

// TestDragCopies drags over code and checks what the clipboard gets.
func TestDragCopies(t *testing.T) {
	t.Parallel()
	const long = "alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu nu xi omicron pi rho sigma"
	sides := changed("a.txt", "old_alpha old_beta\n", "new_one new_two\n")
	for _, tt := range []struct {
		name   string
		w      int
		file   changedFile
		from   string
		fromDX int // the start is so many columns after from
		to     string
		toDX   int
		want   string
	}{
		{name: "the last line without a newline", w: 100, file: changed("a.txt", "x\n", "hello world"), from: "ello", to: "wor", toDX: 2, want: "ello wor"},
		{name: "a line with a new line end", w: 100, file: changed("a.txt", "hello\r\n", "hello\n"), from: "ello", to: "llo", toDX: 1, want: "ell"},
		{name: "the space after a wrapped row", w: 63, file: changed("a.txt", "", long+"\n"), from: "beta", to: "alpha", toDX: 38, want: "beta gamma delta epsilon zeta"},
		{name: "from the space after a wrapped row", w: 64, file: changed("a.txt", "", long+"\n"), from: "alpha", fromDX: 36, to: "theta", toDX: 4, want: " eta theta"},
		{name: "the space after a wrapped row that is gone", w: 63, file: changed("a.txt", long+"\n", "x\n"), from: "beta", to: "alpha", toDX: 38, want: "beta gamma delta epsilon zeta"},
		{name: "into the line numbers of a wrapped line", w: 63, file: changed("a.txt", "", "first\n"+long+"\n"), from: "first", to: "alpha", toDX: -8, want: "first\na"},
		{name: "up to a joined emoji", w: 100, file: changed("a.txt", "", "read 👩\u200d👧 now\n"), from: "ead", to: "👩", want: "ead 👩\u200d👧"},
		{name: "old code into the new side", w: 190, file: sides, from: "alpha", to: "new_one", toDX: 4, want: "alpha old_beta"},
		{name: "new code into the old side", w: 190, file: sides, from: "one", to: "old_alpha", toDX: 5, want: "new_o"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) { // the time limit of a copy must not count on a busy computer
				u := newUI(t, tt.w, 24, tt.file)
				copied := u.clipboard()
				u.keys("|") // the panes of the other cases are too narrow for it
				u.press(right(u.at(tt.from), tt.fromDX))
				end := right(u.at(tt.to), tt.toDX)
				u.move(end)
				u.release(end)
				if got := copied(); got != tt.want {
					t.Errorf("the drag copies %q, want %q. The screen shows:\n%s", got, tt.want, u.screen())
				}
			})
		})
	}
}

// TestDragGoesOn starts a drag on a link, presses the right button in the middle,
// and ends it in the first cell of the screen. That copies, and opens no link.
func TestDragGoesOn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		u := newUI(t, 100, 24, changed("a.txt", "", "one\nsee https://example.com/foo now\n"))
		copied := u.clipboard()
		u.press(u.at("https"))
		other := u.at("one")
		other.Button = tea.MouseRight
		u.click(other)
		corner := tea.Mouse{Button: tea.MouseLeft}
		u.move(corner)
		u.release(corner)
		if got := copied(); !strings.HasSuffix(got, "see h") {
			t.Errorf("the drag copies %q, want the text up to the link. The bottom line is %q", got, u.bottom())
		}
	})
}

// TestReloadDuringDrag changes the file under a drag. The drag stays on its code,
// or ends if the file goes away.
func TestReloadDuringDrag(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const text = "one\ntwo\nthree\nfour\n"
		a, b := changed("a.txt", "", text), changed("b.txt", "", "other\nlines\n")

		u := newUI(t, 100, 24, a, b)
		copied := u.clipboard()
		u.press(u.at("two"))
		u.move(right(u.at("three"), 4))
		u.reload(changed("a.txt", "", "new\nlines\n"+text), b)
		u.release(right(u.at("three"), 4))
		if got := copied(); got != "two\nthree" {
			t.Errorf("after lines above it, the drag copies %q, want two and three", got)
		}

		u = newUI(t, 100, 24, a, b)
		number := right(u.at("two"), -4)
		u.press(number)
		u.reload(b)
		u.move(right(number, 1))
		u.release(number)
		if u.shows("enter save") {
			t.Errorf("a drag over the line numbers of a.txt comments on b.txt:\n%s", u.screen())
		}

		u = newUI(t, 100, 24, a)
		copied = u.clipboard()
		u.press(u.at("two"))
		u.move(u.at("three"))
		u.resize(60, 24)
		u.release(u.at("three"))
		if got := copied(); got != "" {
			t.Errorf("a drag goes on after a resize, with the rows of the old size, and copies %q", got)
		}
	})
}

// TestDragPastComments moves one row below the pane, with a comment that takes rows
// of the screen.
func TestDragPastComments(t *testing.T) {
	t.Parallel()
	u := newUI(t, 100, 14, changed("a.txt", "", numbered(1, 61)))
	u.keys("] j c")
	u.paste("1\n2\n3\n4\n5")
	u.keys("enter")
	u.press(u.at("line 1"))
	bottom := tea.Mouse{X: 20, Y: 12, Button: tea.MouseLeft}
	u.move(bottom)
	if !strings.Contains(u.cursorRow(), "line 6") {
		t.Fatalf("the drag is not on the last row of the pane:\n%s", u.screen())
	}
	bottom.Y++
	u.move(bottom)
	if got := u.cursorRow(); !strings.Contains(got, "line 7") {
		t.Errorf("one row lower, the drag goes from line 6 to %q", got)
	}
}

// TestSecondClickDoesNothing clicks twice on a control that closes or moves a list.
// The second click must not hit what comes under the mouse.
func TestSecondClickDoesNothing(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		open func(*ui)
		on   string
	}{
		{"the cross of the file list", func(*ui) {}, "×"},
		{"the arrows of the file list", func(*ui) {}, "⇄"},
		{"show list", func(u *ui) { u.keys("z") }, "show list"},
		{"a match of the search", func(u *ui) { u.keys("/"); u.listFiles("a.txt"); u.typed("a.txt") }, "▶ a.txt"},
		{"a key in the help", func(u *ui) { u.keys("?") }, "hide list"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				u := newUI(t, 120, 30, changed("a.txt", "", numbered(1, 30)))
				u.keys("]")
				tt.open(u)
				at := u.at(tt.on)
				u.click(at)
				first := u.screen()
				u.click(at)
				if second := u.screen(); second != first {
					t.Errorf("the second click acts too. After the first one:\n%s\nafter the second one:\n%s", first, second)
				}
				time.Sleep(time.Second)
				if u.click(at); u.screen() == first {
					t.Error("a later click does nothing")
				}
			})
		})
	}
}

// TestNextChangeClicks clicks one place again and again. The bottom line changes with
// each click, and must keep ] there.
func TestNextChangeClicks(t *testing.T) {
	t.Parallel()
	two := func(name string) changedFile { return changed(name, "1\n2\n3\n4\n5\n", "1x\n2\n3\n4\n5x\n") }
	files := []changedFile{two("a.go"), two("b.go"), two("c.go")}
	for _, tt := range []struct {
		name, keys string
		files      []changedFile
		clicks     int
		want       string // the title after the clicks
		cursor     string
	}{
		// Each file has two changes, and a press between two files says where the next one goes.
		{"through three files", "", files, 8, "c.go", "5"},
		{"from the file list", "tab", files, 1, "a.go", "1"},
		{"on a fold, without the file list", "z end", twoFiles(), 2, "b.go", "x"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			u := newUI(t, 160, 30, tt.files...)
			u.keys(tt.keys)
			next := u.at("]/[")
			for range tt.clicks {
				u.click(next)
			}
			if title := strings.TrimSpace(u.rows()[1]); !strings.HasPrefix(title, tt.want) || !strings.HasSuffix(strings.TrimRight(strings.Split(u.cursorRow(), "│")[0], " "), " "+tt.cursor) {
				t.Errorf("after %d clicks on ], want the cursor on %q of %s. The screen shows:\n%s", tt.clicks, tt.cursor, tt.want, u.screen())
			}
			if strings.Contains(u.bottom(), "go to the code") {
				t.Error("the file list still has the focus")
			}
		})
	}
}

// TestHintClickAfterMessage clicks one place of the bottom line while a message comes
// and goes. The message puts "? all keys" in the place of "c comment".
func TestHintClickAfterMessage(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		u := newUI(t, 160, 30, twoFiles()...)
		u.keys("]")
		hint := u.at("c comment")
		if u.click(hint); !u.shows("enter save") {
			t.Fatal("a click on c comment opens no comment box")
		}
		u.keys("esc")
		u.m.flash("ten column")
		if got := u.at("? all keys"); got != hint {
			t.Fatalf("the message puts ? all keys at %+v, want %+v", got, hint)
		}
		for range 3 {
			time.Sleep(hintSettle - time.Millisecond)
			if u.click(hint); u.shows("Keys & actions") {
				t.Fatal("a fast click opens the help, which the message moved there")
			}
		}
		time.Sleep(hintSettle)
		if u.click(hint); !u.shows("Keys & actions") {
			t.Fatal("after a pause, a click on ? all keys does nothing")
		}
		u.keys("esc")
		time.Sleep(flashTimeout)
		u.m.Update(tickMsg{})
		if u.click(hint); u.shows("enter save") {
			t.Error("a click opens the comment box, whose hint came when the message went")
		}
		time.Sleep(hintSettle)
		if u.click(hint); !u.shows("enter save") {
			t.Error("after a pause, a click on c comment does nothing")
		}
	})
}

// TestMouseWhileScopeLoads uses the mouse after a key for another scope. The code under
// the mouse goes away, so a click there does nothing. The hints stay, so a click on one
// waits for the load.
func TestMouseWhileScopeLoads(t *testing.T) {
	t.Parallel()
	u := newUI(t, 100, 14, changed("a.txt", "", numbered(1, 61)))
	number, before := right(u.at("line 5"), -4), u.screen()
	u.keys("b")
	u.click(number)
	u.wheel(number, tea.MouseWheelDown, 3)
	u.reload(changed("a.txt", "", numbered(1, 61)))
	u.keys("u")
	if u.reload(changed("a.txt", "", numbered(1, 61))); u.screen() != before {
		t.Errorf("the mouse acts on the code of the next scope:\n%s", u.screen())
	}

	u.keys("b")
	if u.click(u.at("? all keys")); u.shows("Keys & actions") {
		t.Error("the help opens during the load, and then its keys wait")
	}
	if u.reload(twoFiles()...); !u.shows("Keys & actions") {
		t.Error("a click on ? all keys during the load is lost")
	}
}

// TestWheel turns the wheel over the header, which scrolls nothing, and over the code.
// Two fast clicks that hit two rows are no double click, also if the wheel puts both
// under the mouse.
func TestWheel(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		u := newUI(t, 100, 14, changed("a.txt", "", numbered(1, 61)))
		copied := u.clipboard()
		before := u.screen()
		if u.wheel(tea.Mouse{X: 3}, tea.MouseWheelDown, 1); u.screen() != before {
			t.Errorf("the wheel over the header scrolls:\n%s", u.screen())
		}
		code := u.at("line 5")
		u.click(code)
		if u.wheel(code, tea.MouseWheelDown, 1); u.shows("line 1 ") {
			t.Errorf("the wheel over the code does not scroll it:\n%s", u.screen())
		}
		u.click(code)
		u.click(u.at("line 9"))
		if got := copied(); got != "" {
			t.Errorf("clicks on three rows copy %q", got)
		}
	})
}

// TestStrayClicks clicks the hint of the key that quits, and a message over the offer of
// an update. A stray click must not even ask, and not update.
func TestStrayClicks(t *testing.T) {
	t.Parallel()
	u := newUI(t, 140, 24, twoFiles()...)
	u.keys("] c x enter")
	before := u.screen()
	if u.click(u.at("q quit")); u.screen() != before {
		t.Errorf("a click on q quit changes the screen to\n%s", u.screen())
	}

	u.m.release = &update.Release{Tag: "v99.0.0"}
	u.m.flash("no more files")
	u.click(u.at("no more files"))
	if u.m.setFlash(""); !u.shows("v99.0.0 is out") {
		t.Errorf("a click on a message starts the update:\n%s", u.screen())
	}
}

// TestScopeButton clicks the button for the next scope of a narrow header. It skips the
// commits if the user picked none, because that only opens a list.
func TestScopeButton(t *testing.T) {
	t.Parallel()
	u := newUI(t, 52, 24, twoFiles()...)
	for _, scope := range []string{"uncommitted ⇄", "branch ⇄", "last turn ⇄", "uncommitted ⇄"} {
		u.click(u.at(scope)) // fails if another scope shows
		u.reload(twoFiles()...)
	}
}
