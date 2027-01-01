package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/render"
	"github.com/rednafi/rexdiff/internal/review"
	"github.com/rednafi/rexdiff/internal/testgit"
	"github.com/rednafi/rexdiff/internal/vcs"
)

// A ui is a model with fixed changes and without git, so a test can try many sizes
// and places fast. The test types, clicks and reads the screen, as a user does. If
// files, git or time change, use a simScene.
type ui struct {
	*testing.T
	m *model
}

func newUI(t *testing.T, w, h int, files ...changedFile) *ui {
	t.Helper()
	m := newModel(t.Context(), nil, Options{Repo: &vcs.Repo{}, Wrap: true}, defaultConfig())
	m.unsent = review.NewStore(t.TempDir())
	u := &ui{T: t, m: &m}
	u.resize(w, h)
	u.reload(files...)
	return u
}

func changed(path, oldText, newText string) changedFile {
	f := changedFile{Path: path, Status: vcs.StatusModified, OldText: oldText, NewText: newText, oldHash: textHash(oldText)}
	f.added, f.deleted = render.CountLines(oldText, newText)
	return f
}

// twoFiles has a change, folded lines and a last change in the first file.
func twoFiles() []changedFile {
	lines := numbered(1, 61)
	return []changedFile{
		changed("a_rather_long_name_of_a_file.go", lines, strings.Replace(lines, "line 2\n", "new\n", 1)),
		changed("b.go", "x\n", "y\n"),
	}
}

// reload gives the model the changes of a reload.
func (u *ui) reload(files ...changedFile) {
	u.m.Update(changesMsg{gen: u.m.reloads.gen, files: files})
}

// listFiles gives the model the files of the repository.
func (u *ui) listFiles(paths ...string) {
	var entries []vcs.Entry
	for _, p := range paths {
		entries = append(entries, vcs.Entry{Path: p})
	}
	u.m.Update(filesMsg{gen: u.m.allFiles.listing.gen, entries: entries})
}

// bind gives an action other keys, as the settings do.
func (u *ui) bind(action string, keys ...string) {
	u.m.keys.applyConfig(keybindings{action: keys})
}

func (u *ui) resize(w, h int) { u.m.Update(tea.WindowSizeMsg{Width: w, Height: h}) }

// keys presses keys as the step "key" of the simulation does, such as "] j*3 esc".
func (u *ui) keys(keys string) {
	for _, step := range steps("key " + keys) {
		u.m.Update(tea.KeyPressMsg(parseKey(strings.TrimPrefix(step, "key "))))
	}
}

func (u *ui) typed(text string) {
	for _, r := range text {
		u.m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func (u *ui) paste(text string) { u.m.Update(tea.PasteMsg{Content: text}) }

func (u *ui) screen() string { return ansi.Strip(u.m.View().Content) }

func (u *ui) rows() []string { return strings.Split(u.screen(), "\n") }

func (u *ui) shows(text string) bool { return strings.Contains(u.screen(), text) }

func (u *ui) bottom() string {
	rows := u.rows()
	return strings.TrimSpace(rows[len(rows)-1])
}

// cursorRow is the row of the screen with the cursor, or "".
func (u *ui) cursorRow() string {
	for _, row := range u.rows() {
		if strings.Contains(row, "▶") {
			return row
		}
	}
	return ""
}

// at returns the cell of the first rune of text on the screen.
func (u *ui) at(text string) tea.Mouse {
	u.Helper()
	for y, row := range u.rows() {
		if before, _, ok := strings.Cut(row, text); ok {
			return tea.Mouse{X: ansi.StringWidth(before), Y: y, Button: tea.MouseLeft}
		}
	}
	u.Fatalf("the screen does not show %q:\n%s", text, u.screen())
	return tea.Mouse{}
}

func right(at tea.Mouse, dx int) tea.Mouse { at.X += dx; return at }

func (u *ui) press(at tea.Mouse)   { u.m.Update(tea.MouseClickMsg(at)) }
func (u *ui) move(at tea.Mouse)    { u.m.Update(tea.MouseMotionMsg(at)) }
func (u *ui) release(at tea.Mouse) { u.m.Update(tea.MouseReleaseMsg(at)) }
func (u *ui) click(at tea.Mouse)   { u.press(at); u.release(at) }

func (u *ui) wheel(at tea.Mouse, button tea.MouseButton, n int) {
	at.Button = button
	for range n {
		u.m.Update(tea.MouseWheelMsg(at))
	}
}

// clipboard installs a clipboard tool. copied returns what it got since the last
// call.
func (u *ui) clipboard() (copied func() string) {
	u.Helper()
	dir := u.TempDir()
	testgit.Script(u, dir, "pbcopy", `/bin/cat > "${0%/*}/clip"`+"\n")
	u.m.env = []string{"PATH=" + dir}
	return func() string {
		clip := filepath.Join(dir, "clip")
		b, _ := os.ReadFile(clip)
		_ = os.Remove(clip)
		return string(b)
	}
}

// openList opens a list of submodules with n rows, such as "row 07".
func (u *ui) openList(n int) {
	ov := newOverlay(overlaySubmodules, "submodules")
	ov.input.Placeholder = "filter submodules…"
	var items []overlayItem
	for i := range n {
		name := fmt.Sprintf("row %02d", i)
		items = append(items, overlayItem{label: name, id: name})
	}
	ov.setItems(items)
	u.m.openOverlay(ov)
}
