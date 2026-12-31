package tui

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/render"
	"github.com/rednafi/rexdiff/internal/review"
	"github.com/rednafi/rexdiff/internal/rex"
	"github.com/rednafi/rexdiff/internal/termtext"
)

type overlayKind int

const (
	overlayAgents overlayKind = iota
	overlayBase
	overlayCommits
	overlayComments
	overlaySearch
	overlayGotoLine
	overlayQuit
	overlayRepos
	overlaySubmodules
	overlayHelp
)

const (
	itemsPage = 15
	itemsHalf = 8
)

type overlayItem struct {
	label  string
	detail string
	tag    string
	// In the search, a row without an id cannot have the cursor.
	id       string
	line     int    // search only: the line number of a code match, or 0
	isHeader bool   // search only: the heading above a file's code matches
	comment  int    // comment list only: the ID of the comment
	keywords string // help only: lowercase words that find the row but do not show
}

type overlay struct {
	kind       overlayKind
	title      string
	input      textinput.Model
	items      []overlayItem
	shown      []int // indexes into items
	cur        int
	current    int  // the item where the cursor starts
	moved      bool // the user moved the cursor since the last typed text
	rangeStart int  // commit picker only: the item at the start of the range, or -1
	loading    bool
	stop       context.CancelCauseFunc
	agents     []rex.Agent
	search     searchState
	// itemsHi is one past the last visible row.
	itemsLo, itemsHi int
	// Clickable chrome recorded during overlayBox / overlayItems.
	helpCells    []helpCell
	helpGridY    int
	helpTop      int
	helpTotal    int
	hintSpans    []span[uiAction]
	hintY        int
	chipSpans    []span[uiAction]
	scrollCol    int // inner-relative column of scrollbar, or -1
	scrollH      int // visible rows in the scrollbar
	scrollThumbY int // thumb start row within [0, scrollH)
	scrollThumbH int // thumb height in rows
}

func newOverlay(kind overlayKind, title string) *overlay {
	ti := textinput.New()
	ti.Prompt = "› "
	ti.SetVirtualCursor(false) // View puts the terminal's cursor there
	ov := &overlay{kind: kind, title: title, input: ti, rangeStart: -1}
	if ov.hasInput() {
		ov.input.Focus()
	}
	return ov
}

func (ov *overlay) hasInput() bool {
	switch ov.kind {
	case overlayComments, overlayCommits, overlayQuit:
		return false
	}
	return true
}

func (ov *overlay) setItems(items []overlayItem) {
	ov.items = items
	ov.filter()
}

// filter shows all items in the search, because they are already matches.
func (ov *overlay) filter() {
	q := ov.input.Value()
	ov.shown = ov.shown[:0]
	if q == "" || ov.kind == overlaySearch {
		for i := range ov.items {
			ov.shown = append(ov.shown, i)
		}
	} else {
		labels := make([]string, len(ov.items))
		for i, it := range ov.items {
			labels[i] = it.label + " " + it.detail
		}
		ov.shown = append(ov.shown, fuzzyIndices(q, labels)...)
		// Keywords match from the start of a word and come last, so that they
		// add no loose matches and do not change the best one.
		word := " " + strings.ToLower(q)
		for i, it := range ov.items {
			if strings.Contains(" "+it.keywords, word) && !slices.Contains(ov.shown, i) {
				ov.shown = append(ov.shown, i)
			}
		}
	}
	ov.cur = min(ov.cur, max(len(ov.shown)-1, 0))
}

// resetCursor puts the cursor on the best match, which is the first one.
func (ov *overlay) resetCursor() {
	ov.cur, ov.moved = 0, false
	if ov.input.Value() == "" {
		ov.cur = ov.current
	}
}

func (ov *overlay) curItem() *overlayItem {
	if ov.cur < 0 || ov.cur >= len(ov.shown) {
		return nil
	}
	return &ov.items[ov.shown[ov.cur]]
}

func (ov *overlay) move(d int) {
	ov.moved = true
	step := cmp.Compare(d, 0)
	for ; d != 0; d -= step {
		i := ov.cur + step
		for i >= 0 && i < len(ov.shown) && !ov.canHaveCursor(i) {
			i += step
		}
		if i < 0 || i >= len(ov.shown) {
			return
		}
		ov.cur = i
	}
}

func (ov *overlay) canHaveCursor(i int) bool {
	return ov.kind != overlaySearch || ov.items[ov.shown[i]].id != ""
}

// openOverlay ends any drag. Then the button release does not open the
// comment box behind the overlay.
func (m *model) openOverlay(ov *overlay) {
	m.overlay, m.mode = ov, modeOverlay
	m.drag = dragState{}
}

func (m *model) closeOverlay() {
	if ov := m.overlay; ov != nil && ov.stop != nil {
		ov.stop(errClosed)
	}
	if ov := m.overlay; ov != nil && ov.kind == overlaySearch && ov.search.preview != nil && ov.search.preview.file != nil {
		// The preview was the last file rendered, so the cache holds its
		// highlighter. A pane that shows the same file starts it again
		// for the lines that it draws.
		m.cache.StopHighlighting()
	}
	m.overlay, m.mode = nil, modeNormal
	m.stopGrep()
}

func (m *model) openQuit() {
	title := plural(m.comments.Len(), "unsent comment") + " will be lost"
	m.openOverlay(newOverlay(overlayQuit, title))
}

// updateOverlay renders the search preview at once. Then the screen draws
// again while its colors arrive.
func (m *model) updateOverlay(msg tea.KeyPressMsg) tea.Cmd {
	cmd := m.updateOverlayKey(msg)
	m.refreshPreview()
	return cmd
}

func (m *model) updateOverlayKey(msg tea.KeyPressMsg) tea.Cmd {
	ov := m.overlay
	switch ov.kind {
	case overlayHelp:
		return m.updateHelpOverlay(msg)
	case overlayQuit:
		return m.updateQuit(msg)
	case overlayComments:
		return m.updateComments(msg)
	case overlayCommits:
		return m.updateCommitPicker(msg)
	case overlaySearch:
		if key.Matches(msg, overlayKeys.ToggleSearchMode) {
			ov.search.grep, ov.moved = !ov.search.grep, false
			ov.setSearchItems()
			return nil
		}
	}
	switch {
	case key.Matches(msg, overlayKeys.Close):
		m.closeOverlay()
		return nil
	case key.Matches(msg, overlayKeys.Choose):
		return m.choose()
	case ov.moveKey(msg, &m.keys), !ov.hasInput():
		return nil
	}
	if ov.kind == overlayGotoLine {
		if !isLineKey(msg) {
			return nil
		}
		if msg.Text == "$" || (msg.Text != "" && ov.input.Value() == "$") {
			ov.input.SetValue("")
		}
	}
	return m.editInput(msg)
}

// editInput gives a key or a paste to the text input.
func (m *model) editInput(msg tea.Msg) tea.Cmd {
	ov := m.overlay
	prev := ov.input.Value()
	var cmd tea.Cmd
	ov.input, cmd = ov.input.Update(msg)
	if ov.input.Value() != prev {
		return tea.Batch(cmd, m.inputChanged())
	}
	return cmd
}

// editsText reports whether msg belongs to the text input and not to the
// list. The keys that do both move in the list while there is no text.
func (ov *overlay) editsText(msg tea.KeyPressMsg) bool {
	if !ov.hasInput() {
		return false
	}
	switch msg.String() {
	case "home", "end", "ctrl+u", "ctrl+d":
		return ov.input.Value() != ""
	}
	return msg.Text != ""
}

// moveKey reports whether msg was a movement key and moved the cursor. The
// keys in k, which the config can change, win over listKeys.
func (ov *overlay) moveKey(msg tea.KeyPressMsg, k *keyMap) bool {
	return !ov.editsText(msg) && (ov.moveWith(msg, k) || ov.moveWith(msg, &listKeys))
}

// actionListKey is for a key without an action in a list where letters are
// actions, so they cannot filter it.
func (m *model) actionListKey(msg tea.KeyPressMsg) {
	if !m.overlay.moveKey(msg, &m.keys) && msg.Text != "" {
		m.flash("no filter in this list")
	}
}

func (ov *overlay) moveWith(msg tea.KeyPressMsg, k *keyMap) bool {
	switch {
	case key.Matches(msg, k.Down):
		ov.move(1)
	case key.Matches(msg, k.Up):
		ov.move(-1)
	case key.Matches(msg, k.PageDown):
		ov.page(1)
	case key.Matches(msg, k.PageUp):
		ov.page(-1)
	case key.Matches(msg, k.HalfDown):
		ov.move(min(itemsHalf, ov.rows()))
	case key.Matches(msg, k.HalfUp):
		ov.move(-min(itemsHalf, ov.rows()))
	case key.Matches(msg, k.Top):
		ov.move(-len(ov.shown))
	case key.Matches(msg, k.Bottom):
		ov.move(len(ov.shown))
	default:
		return false
	}
	return true
}

// page moves one page down if d is 1, and up if d is -1. In the search, it
// scrolls the preview.
func (ov *overlay) page(d int) {
	if pv := ov.search.preview; pv != nil {
		pv.scroll(d * pv.height)
		return
	}
	ov.move(d * min(itemsPage, ov.rows()))
}

// rows is how many rows of the list the screen shows.
func (ov *overlay) rows() int { return max(ov.itemsHi-ov.itemsLo, 1) }

// updateQuit ignores the Quit key, so that holding q down does not quit.
// Only QuitDiscard quits.
func (m *model) updateQuit(msg tea.KeyPressMsg) tea.Cmd {
	k := m.keys
	switch {
	case key.Matches(msg, k.QuitDiscard):
		m.comments, m.canceled = review.Comments{}, ""
		return tea.Quit
	case m.isQuit(msg):
		return nil
	}
	m.closeOverlay()
	switch {
	case key.Matches(msg, k.Send):
		return m.startSend()
	case key.Matches(msg, k.Copy):
		m.copyComments()
	}
	return nil
}

func (m *model) inputChanged() tea.Cmd {
	ov := m.overlay
	switch ov.kind {
	case overlaySearch:
		ov.moved = false
		return m.startGrep()
	case overlayAgents, overlayBase, overlayRepos, overlaySubmodules, overlayHelp:
		ov.filter()
		ov.resetCursor()
	}
	return nil
}

func (m *model) choose() tea.Cmd {
	ov := m.overlay
	it := ov.curItem()
	switch ov.kind {
	case overlayGotoLine:
		m.closeOverlay()
		m.gotoLine(ov.input.Value())
	case overlaySearch:
		if it == nil || it.id == "" {
			return nil // the files may still load, so keep the query
		}
		m.closeOverlay()
		m.addRecent(it.id)
		m.navigatorFocused = false
		if it.line > 0 {
			m.openMatch(codeMatch{it.id, it.line, it.label, ov.input.Value()})
		} else {
			m.jumpTo(it.id, render.SideNew, 1)
		}
	case overlayBase:
		ref, ok := m.baseRef(it)
		m.closeOverlay()
		if !ok {
			m.flash("no such ref: " + ref)
			return nil
		}
		saved := ref
		if ref == m.defaultBase {
			saved = ""
		}
		ctx, done := m.gitContext("base save")
		defer done(nil)
		if _, err := m.repo.MergeBaseCommit(ctx, ref); err != nil {
			m.flash(err.Error())
			return nil
		}
		if err := m.repo.SaveBase(ctx, saved); err != nil {
			m.flash("base save failed: " + err.Error())
			return nil
		}
		m.base = ref
		m.setScope(ScopeBranch)
	case overlayCommits:
		if it == nil {
			return nil
		}
		m.closeOverlay()
		m.oldest, m.newest = ov.commitRange(it)
		m.setScope(scopeCommits)
	case overlayComments:
		m.closeOverlay()
		if it == nil {
			break
		}
		if c := m.comments.Find(it.comment); c != nil {
			m.navigatorFocused = false
			m.jumpToComment(c)
		}
	case overlayAgents:
		m.closeOverlay()
		if a, ok := ov.agent(it); ok {
			return m.pasteReview(a)
		}
	case overlayRepos:
		if it == nil {
			return nil
		}
		repo := it.id
		return func() tea.Msg { return repoPickedMsg(repo) }
	case overlaySubmodules:
		if it == nil {
			return nil
		}
		m.closeOverlay()
		if it.id == m.repo.Root() {
			return nil
		}
		m.switchRepo, m.switchName = it.id, it.label
		return tea.Quit
	case overlayHelp:
		if it == nil {
			return nil
		}
		return m.runHelpAction(actionByName(it.id))
	}
	m.scrollToCursor()
	return nil
}

const overlayMaxWidth = 104

func (m *model) overlayWidth() int {
	return max(min(m.w-4, overlayMaxWidth), 1)
}

func (m *model) searchInner() int { return max(m.overlayWidth()-4, 1) }

func clipSpans[T any](spans []span[T], maxW int, truncated bool) []span[T] {
	limit := maxW
	if truncated {
		limit = max(maxW-1, 0) // exclude the trailing "…" cell
	}
	var out []span[T]
	for _, s := range spans {
		if s.x0 >= 0 && s.x1 <= limit {
			out = append(out, s)
		}
	}
	return out
}

func (m *model) helpMaxHeight() (maxH int, compact bool) {
	compact = m.h <= 10
	overhead := 6
	if compact {
		overhead = 5
	}
	return max(m.h-overhead, 1), compact
}

// overlayBox puts row i of the list at line itemsY+i of the box. Mouse
// clicks use this.
func (m *model) overlayBox() (box string, x, y, itemsY int) {
	ov := m.overlay
	ov.helpCells, ov.hintSpans, ov.chipSpans = nil, nil, nil
	ov.helpGridY, ov.helpTotal, ov.hintY = -1, 0, -1
	ov.scrollCol, ov.scrollH, ov.scrollThumbY, ov.scrollThumbH = -1, 0, 0, 0
	w := m.overlayWidth()
	inner := max(w-4, 1)
	lines := []string{truncate(headerStyle.Render(ov.title), inner)}
	switch ov.kind {
	case overlayQuit:
		hint, spans := m.quitHint()
		ov.hintY, ov.hintSpans = len(lines)+2, clipSpans(spans, inner, ansi.StringWidth(hint) > inner) // +1 blank +1 border
		lines = append(lines, "", truncate(hint, inner))
	case overlaySearch:
		lines, itemsY = m.searchLines(inner)
	case overlayHelp:
		lines = append(lines, ov.inputLine(inner))
		maxH, compact := m.helpMaxHeight()
		if ov.input.Value() == "" {
			g := m.layoutHelpGrid(inner)
			ov.helpTotal = len(g.lines)
			ov.helpTop = clamp(ov.helpTop, 0, g.maxTop)
			ov.helpGridY = len(lines) + 1 // +1 border
			visEnd := min(ov.helpTop+maxH, len(g.lines))
			visRows := g.lines[ov.helpTop:visEnd]
			for _, c := range g.cells {
				if c.y >= ov.helpTop && c.y < visEnd {
					ov.helpCells = append(ov.helpCells, helpCell{
						x0: c.x0, x1: c.x1, y: c.y - ov.helpTop, action: c.action,
					})
				}
			}
			if g.scroll {
				visH := len(visRows)
				ov.scrollCol, ov.scrollH = inner-1, visH
				thumbH := max(visH*visH/len(g.lines), 1)
				thumbY := 0
				if g.maxTop > 0 {
					thumbY = ov.helpTop * (visH - thumbH) / g.maxTop
				}
				ov.scrollThumbY, ov.scrollThumbH = thumbY, thumbH
				padRow := lipgloss.NewStyle().Width(g.width)
				for i, row := range visRows {
					bar := dimStyle.Render("│")
					if i >= thumbY && i < thumbY+thumbH {
						bar = "┃"
					}
					lines = append(lines, padRow.Render(row)+" "+bar)
				}
			} else {
				lines = append(lines, visRows...)
			}
		} else {
			rows, start := m.overlayItems(inner, maxH)
			itemsY = len(lines) + 1 - start
			lines = append(lines, rows...)
		}
		hint, spans := m.helpHint()
		clipped := clipSpans(spans, inner, ansi.StringWidth(hint) > inner)
		if compact {
			ov.hintY, ov.hintSpans = len(lines)+1, clipped
			lines = append(lines, truncate(hint, inner))
		} else {
			ov.hintY, ov.hintSpans = len(lines)+2, clipped
			lines = append(lines, "", truncate(hint, inner))
		}
	default:
		if ov.hasInput() {
			lines = append(lines, ov.inputLine(inner))
		}
		rows, start := m.overlayItems(inner, m.h-10)
		itemsY = len(lines) + 1 - start // + 1 for the top border
		lines = append(lines, rows...)
		hintOf := m.pickerHint
		switch ov.kind {
		case overlayComments:
			hintOf = m.commentsHint
		case overlayCommits:
			hintOf = m.commitHint
		}
		hint, spans := hintOf()
		ov.hintY, ov.hintSpans = len(lines)+2, clipSpans(spans, inner, ansi.StringWidth(hint) > inner)
		lines = append(lines, "", truncate(hint, inner))
	}
	// On a short terminal, cut the content so that the whole box, with its
	// borders, stays on the screen.
	lines = strings.Split(lipgloss.NewStyle().Width(inner).Render(strings.Join(lines, "\n")), "\n")
	lines = lines[:min(len(lines), max(m.h-2, 1))]
	if ov.hintY > len(lines) {
		ov.hintY, ov.hintSpans = -1, nil
	}
	// A row that is cut off takes no click, because the border is there now.
	if ov.helpGridY >= 0 {
		shownRows := max(len(lines)+1-ov.helpGridY, 0)
		ov.helpCells = slices.DeleteFunc(ov.helpCells, func(c helpCell) bool {
			return c.y < 0 || c.y >= shownRows
		})
		ov.scrollH = min(ov.scrollH, shownRows)
	} else {
		shownRows := max(len(lines)+1-itemsY-ov.itemsLo, 0)
		ov.itemsHi = min(ov.itemsHi, ov.itemsLo+shownRows)
		ov.scrollH = min(ov.scrollH, shownRows)
	}
	box = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(dimColor).
		Padding(0, 1).
		Width(w).
		Render(strings.Join(lines, "\n"))
	x = max((m.w-lipgloss.Width(box))/2, 0)
	// Center vertically while leaving the header line free if there is room.
	free := m.h - lipgloss.Height(box)
	y = max(free/2, min(free, 1), 0)
	return box, x, y, itemsY
}

// inputLine draws the input in one line of at most inner columns. A wrapped line
// would move the rows below it away from where a click finds them.
func (ov *overlay) inputLine(inner int) string {
	// The input is one column wider than its width, for the cursor at its end.
	ov.input.SetWidth(max(inner-ansi.StringWidth(ov.input.Prompt)-1, 1))
	return truncate(ov.input.View(), inner)
}

// overlayCursor says where the cursor of the overlay's input is on the
// screen, for a box drawn at x, y and h lines tall.
func (m *model) overlayCursor(x, y, h int) *tea.Cursor {
	ov := m.overlay
	if !ov.hasInput() {
		return nil
	}
	c := ov.input.Cursor()
	if c == nil {
		return nil
	}
	// The input is under the title, but the first line in the search.
	row := 1
	if ov.kind == overlaySearch {
		row = 0
	}
	if 1+row >= h-1 { // cut off on a short terminal
		return nil
	}
	c.X += x + 2 // the border and the padding
	c.Y += y + 1 + row
	return c
}

func (m *model) quitHint() (string, []span[uiAction]) {
	k, n := m.keys, m.comments.Len()
	var l spanLine[uiAction]
	sep := func() { l.add(dimStyle.Render(" · "), nil, false) }
	l.add(dimStyle.Render(fmt.Sprintf("%s quit (%d pending)", firstKey(k.QuitDiscard), n)), func(m *model) tea.Cmd {
		m.comments, m.canceled = review.Comments{}, ""
		return tea.Quit
	}, true)
	sep()
	l.add(dimStyle.Render("esc cancel"), func(m *model) tea.Cmd { m.closeOverlay(); return nil }, true)
	sep()
	l.add(dimStyle.Render(fmt.Sprintf("%s send %d", firstKey(k.Send), n)), func(m *model) tea.Cmd {
		m.closeOverlay()
		return m.startSend()
	}, true)
	sep()
	l.add(dimStyle.Render(firstKey(k.Copy)+" copy"), func(m *model) tea.Cmd {
		m.closeOverlay()
		m.copyComments()
		return nil
	}, true)
	return l.b.String(), l.spans
}

// pickerHint is the hint of the lists and inputs that only pick something.
func (m *model) pickerHint() (string, []span[uiAction]) {
	var l spanLine[uiAction]
	if verb := m.overlay.enterVerb(); verb != "" {
		l.add(dimStyle.Render("enter "+verb), (*model).choose, true)
		l.add(dimStyle.Render(" · "), nil, false)
	}
	if m.overlay.kind == overlayRepos { // there is no review to go back to
		l.add(dimStyle.Render("esc quit"), func(*model) tea.Cmd { return tea.Quit }, true)
	} else {
		l.add(dimStyle.Render("esc cancel"), func(m *model) tea.Cmd { m.closeOverlay(); return nil }, true)
	}
	return l.b.String(), l.spans
}

// enterVerb says what Enter does in a picker, or "" if it has nothing to pick.
func (ov *overlay) enterVerb() string {
	verb, ok := "open", ov.curItem() != nil
	switch ov.kind {
	case overlayAgents:
		verb = "send"
	case overlaySubmodules:
		verb = "switch"
	case overlayBase:
		verb, ok = "compare", ok || ov.typedRef() != ""
	case overlayGotoLine:
		verb = "go"
		_, ok = parseLineNum(ov.input.Value())
	}
	if !ok || ov.loading {
		return ""
	}
	return verb
}

func (m *model) helpHint() (string, []span[uiAction]) {
	var l spanLine[uiAction]
	sep := func() { l.add(dimStyle.Render(" · "), nil, false) }
	if m.overlay.input.Value() != "" {
		if len(m.overlay.shown) > 0 {
			l.add(dimStyle.Render("enter run"), func(m *model) tea.Cmd {
				if it := m.overlay.curItem(); it != nil && quits(it.id) {
					return nil // as for a click on the row
				}
				return m.choose()
			}, true)
			sep()
		}
		l.add(dimStyle.Render("esc clear"), func(m *model) tea.Cmd {
			m.clearHelpFilter()
			return nil
		}, true)
		return l.b.String(), l.spans
	}
	l.add(dimStyle.Render("type to filter · click action"), nil, false)
	sep()
	l.add(dimStyle.Render(m.helpCloseKeys()+" close"), func(m *model) tea.Cmd {
		m.closeOverlay()
		return nil
	}, true)
	return l.b.String(), l.spans
}

// firstRow scrolls only as far as the cursor needs, so that a click does not
// move the rows. A heading or "… more" beside the cursor shows with it.
func (ov *overlay) firstRow(maxRows int) int {
	lo, hi := ov.cur, ov.cur+1
	for lo > 0 && !ov.canHaveCursor(lo-1) {
		lo--
	}
	for hi < len(ov.shown) && !ov.canHaveCursor(hi) {
		hi++
	}
	first := clamp(ov.itemsLo, hi-maxRows, lo)
	return max(clamp(first, ov.cur-maxRows+1, len(ov.shown)-maxRows), 0)
}

func (m *model) overlayItems(inner, limit int) (rows []string, start int) {
	ov := m.overlay
	maxRows := min(len(ov.shown), max(limit, 1))
	start = ov.firstRow(maxRows)
	ov.itemsLo, ov.itemsHi = start, start+maxRows
	scroll := len(ov.shown) > maxRows && inner >= 10
	itemW := inner
	thumbTop, thumbEnd := 0, 0
	if scroll {
		itemW = inner - 2
		ov.scrollCol, ov.scrollH = inner-1, maxRows
		thumbSize := max(maxRows*maxRows/len(ov.shown), 1)
		if maxStart := len(ov.shown) - maxRows; maxStart > 0 {
			thumbTop = start * (maxRows - thumbSize) / maxStart
		}
		thumbEnd = thumbTop + thumbSize
		ov.scrollThumbY, ov.scrollThumbH = thumbTop, thumbSize
	}
	padRow := func(s string) string {
		s = ansi.Truncate(s, itemW, "")
		return s + strings.Repeat(" ", max(itemW-ansi.StringWidth(s), 0))
	}
	for i := start; i < len(ov.shown) && i < start+maxRows; i++ {
		it := ov.items[ov.shown[i]]
		var row string
		if !ov.canHaveCursor(i) {
			style := dimStyle
			if it.isHeader {
				style = headerStyle
			}
			row = "  " + truncate(style.Render(cutStart(it.label, itemW-2)), itemW-2)
			if scroll {
				row = padRow(row)
			}
		} else {
			if ov.kind == overlayCommits && ov.rangeStart == ov.shown[i] {
				it.tag = "range start"
			}
			text := ov.rowText(it, itemW-2)
			if i == ov.cur {
				row = m.highlightStyle().Width(itemW).Render("▶ " + text)
			} else {
				row = "  " + text
				if scroll {
					row = padRow(row)
				}
			}
		}
		if scroll {
			k := i - start
			bar := dimStyle.Render("│")
			if k >= thumbTop && k < thumbEnd {
				bar = "┃"
			}
			row += " " + bar
		}
		rows = append(rows, row)
	}
	switch {
	case ov.search.grep && ov.search.err != "":
		rows = append(rows, deletedStyle.Render("  "+termtext.Quote(ov.search.err)))
	case len(ov.shown) == 0:
		if note := m.emptyListNote(); note != "" {
			row := dimStyle.Render("  " + note)
			if ov.kind != overlaySearch { // which can show a long error, and has no hints below
				row = truncate(row, inner)
			}
			rows = append(rows, row)
		}
	}
	return rows, start
}

// rowText fits a row in w columns. It keeps what tells the rows apart: the
// tag, the end of a path and the match in a line of code.
func (ov *overlay) rowText(it overlayItem, w int) string {
	tag := ""
	if it.tag != "" {
		tag = "  " + accentStyle.Render(it.tag)
	}
	textWidth := max(w-ansi.StringWidth(tag), 0)
	label, detail := termtext.Quote(it.label), ""
	if it.detail != "" {
		detail = "  " + dimStyle.Render(termtext.Quote(it.detail))
	}
	switch {
	case it.line > 0:
		num := fmt.Sprintf("%5d: ", it.line)
		label = num + cutToMatch(it.label, ov.input.Value(), textWidth-len(num))
	case ov.kind == overlaySearch, ov.kind == overlayRepos, ov.kind == overlaySubmodules, ov.kind == overlayComments:
		// A long text after the path can take half of the row.
		label = cutStart(it.label, max(textWidth-ansi.StringWidth(detail), textWidth/2))
	}
	return truncate(truncate(label+detail, textWidth)+tag, w)
}

// cutToMatch cuts the start of a line of code if its match with q would not
// show in w columns.
func cutToMatch(line, q string, w int) string {
	shown := func(s string) string { return termtext.Quote(termtext.ExpandTabs(s)) }
	at := searchIndex(line, q)
	if at < 0 {
		return shown(line)
	}
	col := ansi.StringWidth(shown(line[:at]))
	if x := scrollTo(col, ansi.StringWidth(q), 0, w); x > 0 {
		return "…" + ansi.TruncateLeft(shown(line), x+1, "")
	}
	return shown(line)
}

func (m *model) emptyListNote() string {
	ov := m.overlay
	loading := m.listLoads()
	switch {
	case ov.kind == overlayGotoLine:
		return ""
	case ov.kind == overlayCommits && loading:
		return "loading commits…"
	case ov.kind == overlayCommits:
		return "no commits yet"
	case ov.kind == overlayBase && loading:
		return "loading branches…"
	case ov.kind == overlaySubmodules && loading:
		return "loading submodules…"
	case ov.kind == overlaySearch && ov.search.grep && loading:
		return "searching…"
	case ov.kind == overlaySearch && ov.search.grep && strings.TrimSpace(ov.input.Value()) == "":
		return "type to search code"
	case ov.kind == overlaySearch && m.allFiles.listErr != "":
		return termtext.Quote(m.allFiles.listErr)
	case ov.kind == overlaySearch && loading:
		return "loading files…"
	case ov.kind == overlayBase && ov.typedRef() != "":
		return "no matches · enter tries it as a ref"
	}
	return "no matches"
}

// listLoads reports whether the rows of the list are not there yet, or are
// those of an older query.
func (m *model) listLoads() bool {
	ov := m.overlay
	switch {
	case ov.kind != overlaySearch:
		return ov.loading
	case ov.search.grep:
		return m.grepStop != nil
	}
	l := &m.allFiles.listing
	return ov.search.findingFiles || len(ov.shown) == 0 && (l.running || l.want)
}

// needsRows reports whether msg acts on the rows of the list.
func (ov *overlay) needsRows(msg tea.KeyPressMsg, k *keyMap) bool {
	if ov.editsText(msg) {
		return false
	}
	keys := slices.Concat(k.moveKeys(), listKeys.moveKeys(), []key.Binding{overlayKeys.Choose, k.Select})
	return key.Matches(msg, keys...)
}
