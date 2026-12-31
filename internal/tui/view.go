package tui

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/render"
	"github.com/rednafi/rexdiff/internal/review"
	"github.com/rednafi/rexdiff/internal/termtext"
	"github.com/rednafi/rexdiff/internal/vcs"
)

// The colors are ANSI palette indexes, so they follow the terminal theme.
var (
	dimColor     = lipgloss.Color("8")
	dimStyle     = lipgloss.NewStyle().Foreground(dimColor)
	boldStyle    = lipgloss.NewStyle().Bold(true)
	addedStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	deletedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	accentStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("3")).Bold(true)
	noteStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	headerStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("4"))
	findStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("6")).Bold(true)
	titleStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("5"))
)

func truncate(s string, w int) string { return ansi.Truncate(s, max(w, 0), "…") }

func (m *model) dark() bool {
	return m.bg == nil || tea.BackgroundColorMsg{Color: m.bg}.IsDark()
}

func (m *model) highlightStyle() lipgloss.Style {
	if m.bg == nil {
		return lipgloss.NewStyle().Reverse(true)
	}
	tint := lipgloss.Lighten(m.bg, 0.15)
	if !m.dark() {
		tint = lipgloss.Darken(m.bg, 0.15)
	}
	return lipgloss.NewStyle().Bold(true).Background(tint)
}

type headerAction int

const (
	headerNone headerAction = iota
	headerSubmodule
	headerTabChanges
	headerTabAllFiles
	headerTabPR
	headerScope0  // the first scope; add the scope's index for the others
	headerBase    = headerScope0 + headerAction(len(scopes))
	headerCommits = headerBase + 1
	headerOpenPR  = headerBase + 2
	headerAgent   = headerBase + 3
)

// uiAction is a concrete click handler invoked on the UI goroutine.
type uiAction func(*model) tea.Cmd

type span[T any] struct {
	x0, x1 int
	val    T
}

type spanLine[T any] struct {
	b     strings.Builder
	spans []span[T]
	x     int // columns
}

func (l *spanLine[T]) add(s string, val T, clickable bool) {
	w := lipgloss.Width(s)
	if clickable {
		l.spans = append(l.spans, span[T]{l.x, l.x + w, val})
	}
	l.b.WriteString(s)
	l.x += w
}

func hitSpan[T any](spans []span[T], x int) (T, bool) {
	s, ok := spanAt(spans, x)
	return s.val, ok
}

func spanAt[T any](spans []span[T], x int) (span[T], bool) {
	for _, s := range spans {
		if x >= s.x0 && x < s.x1 {
			return s, true
		}
	}
	return span[T]{}, false
}

func (m *model) header() (string, []span[headerAction]) {
	var l spanLine[headerAction]
	if m.repoName != "" {
		name := " " + titleStyle.Render(cutStart(m.repoName, m.w/4))
		if m.hasSubmodules {
			l.add(name+dimStyle.Render(" ▾")+" ", headerSubmodule, true)
		} else {
			l.add(name+" ", headerNone, false)
		}
	}
	for i, t := range []string{"Changes", "Files", "PR"} {
		name := dimStyle.Render(t)
		if tab(i) == m.tab {
			name = t
		}
		l.add(" "+boldStyle.Render(strconv.Itoa(i+1))+" "+name+" ", headerTabChanges+headerAction(i), true)
	}
	sep := dimStyle.Render(" │ ")
	switch m.tab {
	case tabChanges:
		l.add(sep, headerNone, false)
		var all spanLine[headerAction]
		m.addScopes(&all, scopes[:])
		if l.x+all.x > m.w {
			m.addScopes(&l, []Scope{m.scope}) // what the diff compares must stay
		} else {
			m.addScopes(&l, scopes[:])
		}
	case tabPR:
		if pr := m.pr.pr; pr != nil && pr.URL != "" {
			l.add(sep, headerNone, false)
			l.add(dimStyle.Render(string(pr.Forge)+" ↗ "), headerOpenPR, true)
		}
	}
	if right := m.agentLabel(); right != "" {
		if pad := m.w - l.x - lipgloss.Width(right) - 1; pad > 0 {
			l.add(strings.Repeat(" ", pad), headerNone, false)
			l.add(right, headerAgent, true)
		}
	}
	return truncate(l.b.String(), m.w), l.spans
}

func (m *model) addScopes(l *spanLine[headerAction], shown []Scope) {
	for _, s := range shown {
		style := dimStyle
		if s == m.scope {
			style = lipgloss.NewStyle()
		}
		l.add(style.Render(s.label()), headerScope0+headerAction(slices.Index(scopes[:], s)), true)
		l.add("  ", headerNone, false)
	}
	switch m.scope {
	case ScopeBranch:
		if m.baseFromFlag {
			l.add(dimStyle.Render("vs ")+m.base, headerNone, false)
		} else {
			l.add(dimStyle.Render("vs ")+m.base+dimStyle.Render(" ▾"), headerBase, true)
		}
	case scopeCommits:
		l.add(m.commitsLabel(), headerCommits, true)
	case ScopeLastTurn:
		if label := m.turnLabel(); label != "" {
			l.add(label, headerNone, false)
		}
	}
}

func (m *model) commitsLabel() string {
	if m.newest == "" {
		return "pick" + dimStyle.Render(" ▾")
	}
	return commitRange(m.oldest, m.newest) + dimStyle.Render(" ▾")
}

func commitRange(oldest, newest string) string {
	if oldest == newest {
		return shortSHA(newest)
	}
	return shortSHA(oldest) + ".." + shortSHA(newest)
}

func shortSHA(s string) string { return s[:min(len(s), 7)] }

// turnLabel returns "" for a turn saved by an earlier run. The Changes tab
// explains it. A turn without changes shows only if no turn has some.
func (m *model) turnLabel() string {
	t := m.turn
	if t == nil {
		t = m.pendingTurn
	}
	if t == nil || t.app == "" {
		return ""
	}
	ago := time.Since(t.at).Round(time.Second)
	app := termtext.Quote(t.app) // the agent reports the app name, so quote it
	switch {
	case t.running && m.agentWaits:
		return noteStyle.Render("● ") + app + dimStyle.Render(" waits for you · "+ago.String())
	case t.running:
		return noteStyle.Render("● ") + app + dimStyle.Render(" working · "+ago.String())
	}
	return app + dimStyle.Render(" · "+ago.String()+" ago")
}

func (m *model) agentLabel() string {
	if m.rex == nil {
		return dimStyle.Render("not in Rex")
	}
	n := 0
	for block, a := range m.agents {
		if a.state != "" && a.app != appName && block != m.rex.Block() {
			n++
		}
	}
	if n == 0 {
		return dimStyle.Render("no agent")
	}
	if m.comments.Len() > 0 {
		return accentStyle.Render("send → ") + boldStyle.Render(plural(n, "agent"))
	}
	return dimStyle.Render("send → ") + plural(n, "agent")
}

func statusMark(s vcs.FileStatus) string {
	switch s {
	case vcs.StatusAdded:
		return addedStyle.Render("A")
	case vcs.StatusDeleted:
		return deletedStyle.Render("D")
	case vcs.StatusModified:
		return noteStyle.Render("M")
	case vcs.StatusRenamed:
		return noteStyle.Render("R")
	}
	return " "
}

func (m *model) navigatorHeader(w int) (string, []span[uiAction]) {
	title := fmt.Sprintf("Changes (%d)", max(len(m.changes.files), m.changes.tooMany))
	switch {
	case m.tab == tabChanges && m.scopeLoads():
		return truncate(" "+headerStyle.Render("Changes"), w), nil
	case m.tab == tabAllFiles:
		title = fmt.Sprintf("Files (%d)", m.allFiles.fileCount)
		if n := m.allFiles.more; n > 0 {
			title += fmt.Sprintf(" … %d more files not listed", n)
		}
	}
	var l spanLine[uiAction]
	left := " " + headerStyle.Render(title)
	l.add(truncate(left, w), nil, false)
	// Render quiet right-aligned controls only in spare space.
	spare := w - l.x - 1
	type navControl struct {
		text string
		fn   uiAction
	}
	var controls []navControl
	if spare >= 5 {
		controls = append(controls, navControl{"⇄", (*model).onNavigatorPosition})
	}
	if spare >= 2 {
		controls = append(controls, navControl{"×", (*model).onNavigatorHide})
	}
	if len(controls) > 0 {
		ctrlW := 0
		for i, c := range controls {
			if i > 0 {
				ctrlW += 2
			}
			ctrlW += ansi.StringWidth(c.text)
		}
		if pad := w - l.x - ctrlW - 1; pad >= 1 {
			l.add(strings.Repeat(" ", pad), nil, false)
			for i, c := range controls {
				if i > 0 {
					l.add("  ", nil, false)
				}
				l.add(dimStyle.Render(c.text), c.fn, true)
			}
		}
	}
	return truncate(l.b.String(), w), l.spans
}

func (m *model) navigatorLines(h int) []string {
	t := m.curNavigator()
	if t == nil {
		return nil
	}
	w := m.navigatorWidth()
	hdr, _ := m.navigatorHeader(w)
	if m.tab == tabChanges && m.scopeLoads() {
		return []string{hdr}
	}
	out := []string{hdr}
	for i := m.navigatorStart(h); i < len(t.rows) && len(out) < h; i++ {
		// A long name or count must not wrap the row onto the next line.
		r := truncate(m.navigatorRow(t.rows[i], w), w)
		if i == t.cur {
			r = m.highlightRow(r, w)
		}
		out = append(out, r)
	}
	return out
}

func (m *model) navigatorRow(r treeRow, w int) string {
	// Deep in directories, the indent must leave room for the name.
	indent := strings.Repeat(" ", min(2*r.Depth, w/3))
	switch {
	case r.File < 0:
		return m.dirRow(r, indent, w)
	case m.tab == tabChanges:
		return m.changesRow(m.changes.files[r.File], indent, r.Name, w)
	}
	return m.allFilesRow(m.allFiles.entries[r.File], indent, r.Name, w)
}

func (m *model) dirRow(r treeRow, indent string, w int) string {
	arrow, mark := "▸", ""
	if r.Expanded {
		arrow = "▾"
	}
	if m.tab == tabAllFiles && !r.Expanded && r.Changed {
		mark = noteStyle.Render("•")
	}
	room := w - ansi.StringWidth(indent) - lipgloss.Width(mark) - 4
	st := boldStyle
	if r.Ignored {
		st = dimStyle
	}
	name := st.Render(fitName(r.Name+"/", room))
	return " " + indent + dimStyle.Render(arrow) + " " + name + " " + mark
}

func (m *model) changesRow(f changedFile, indent, name string, w int) string {
	if f.OldPath != "" {
		name = f.OldPath + " → " + name
	}
	stat := f.stat()
	if c := len(m.commentsOn(tabChanges, f.Path)); c > 0 {
		mark := accentStyle.Render(fmt.Sprintf("●%d", c))
		stat = mark + " " + stat
		// The mark takes the room of the counts, not that of the name.
		if ansi.StringWidth(termtext.Quote(path.Base(name))) > navigatorNameRoom(indent, stat, w) {
			stat = mark
		}
	}
	return navigatorRowText(indent, statusMark(f.Status), name, stat, w)
}

func (m *model) allFilesRow(e vcs.Entry, indent, name string, w int) string {
	if e.Ignored {
		return dimStyle.Render(navigatorRowText(indent, " ", name, "", w))
	}
	stat := ""
	if c := len(m.commentsOn(tabAllFiles, e.Path)); c > 0 {
		stat = accentStyle.Render(fmt.Sprintf("●%d", c))
	}
	return navigatorRowText(indent, " ", name, stat, w)
}

func (m *model) highlightRow(r string, w int) string {
	style := m.highlightStyle()
	r = ansi.Strip(r) // each color in the row would end the background
	if !m.navigatorFocused {
		return style.Width(w).Render(r)
	}
	return accentStyle.Inherit(style).Render("▎") + style.Width(w-1).Render(ansi.TruncateLeft(r, 1, ""))
}

func (m *model) navigatorStart(h int) int {
	if t := m.curNavigator(); t != nil {
		return t.start(h - 1)
	}
	return 0
}

func navigatorNameRoom(indent, stat string, w int) int {
	return w - ansi.StringWidth(indent) - lipgloss.Width(stat) - 4
}

func navigatorRowText(indent, mark, p, stat string, w int) string {
	return " " + indent + mark + " " + fitName(p, navigatorNameRoom(indent, stat, w)) + " " + stat
}

func fitName(p string, room int) string {
	if q := termtext.Quote(p); ansi.StringWidth(q) <= room {
		p = q
	} else if base := q[strings.LastIndexByte(strings.TrimSuffix(q, "/"), '/')+1:]; ansi.StringWidth(base)+2 <= room {
		p = "…/" + base
	} else {
		p = "…" + lastColumns(q, room-1)
	}
	// Pad by display width, not by rune count. A wide character cut in
	// half leaves a column to pad.
	return p + strings.Repeat(" ", max(room-ansi.StringWidth(p), 0))
}

// lastColumns drops a wide character that does not fit whole. So the
// result can be a column short of n.
func lastColumns(s string, n int) string {
	n = max(n, 0)
	w := ansi.StringWidth(s)
	cut := max(w-n, 0)
	end := ansi.TruncateLeft(s, cut, "")
	// TruncateLeft keeps a wide character that the cut falls inside.
	for ansi.StringWidth(end) > n {
		cut++
		end = ansi.TruncateLeft(s, cut, "")
	}
	return end
}

// mainLines sets rowAt[y] to -1 for a note, a comment or the comment box,
// and commentAt[y] to the comment on line y. It also sets m.commentBoxLine.
func (m *model) mainLines(h int, hits []findHit) (lines []string, rowAt []int, commentAt []*review.Comment) {
	p := m.curPane()
	m.commentBoxLine = -1
	if note := m.emptyNote(); note != "" {
		lines, rowAt = m.noteLines(note, h)
		return lines, rowAt, make([]*review.Comment, len(lines))
	}
	placed := m.placedComments()
	lo, hi := m.highlightRange()
	add := func(l string, row int, c *review.Comment) {
		lines, rowAt, commentAt = append(lines, l), append(rowAt, row), append(commentAt, c)
	}
	addBelow := func(l string, c *review.Comment) {
		if len(lines) < h {
			add(l, -1, c)
		}
	}
	marked := map[int]bool{}
	for _, hit := range hits {
		if hit.line == 0 { // a match inside a fold has no row of its own
			marked[hit.row] = true
		}
	}
	for i := p.top; i < p.count() && len(lines) < h; i++ {
		add(m.rowMark(i, placed, lo, hi, marked[i])+p.line(i), i, nil)
		// The box is above the other comments of the line, which can be
		// taller than the pane.
		if m.mode == modeComment && i == p.lineEnd(p.cur) {
			if len(lines) < h {
				m.commentBoxLine = len(lines)
			}
			for _, l := range m.commentBox() {
				addBelow(l, nil)
			}
		}
		for _, c := range m.commentsBelow(placed, i) {
			for _, l := range m.commentLines(c) {
				addBelow(l, c)
			}
		}
	}
	return lines, rowAt, commentAt
}

func (m *model) noteLines(note string, h int) (lines []string, rowAt []int) {
	lines = render.WrapNote(note, m.mainWidth())
	if min(h, m.h-1-m.footerHeight()) > len(lines) {
		lines = slices.Insert(lines, 0, "")
	}
	return lines, slices.Repeat([]int{-1}, len(lines))
}

func (m *model) emptyNote() string {
	p := m.curPane()
	switch {
	case m.tab == tabChanges && m.scopeLoads():
		return "loading changes…"
	case p.count() > 0:
		return ""
	case p.note != "":
		return termtext.Quote(p.note) // the note may come from git or a forge
	case m.tab == tabPR && m.pr.fetch.inFlight:
		return "loading the pull request…"
	case m.tab == tabAllFiles && m.allFiles.entries == nil && m.allFiles.listErr != "":
		return termtext.Quote(m.allFiles.listErr)
	case m.tab == tabAllFiles && m.allFiles.entries == nil && (m.allFiles.listing.running || m.allFiles.listing.want):
		return "loading files…"
	case m.tab == tabAllFiles && len(m.allFiles.entries) == 0:
		return "no files"
	case m.tab == tabAllFiles && p.path != "":
		return "empty file"
	}
	return ""
}

func (m *model) highlightRange() (lo, hi int) {
	p := m.curPane()
	switch {
	case m.drag.active && m.drag.moved:
		return p.span(m.drag.startRow, p.cur)
	case p.selStart >= 0:
		return p.selRange()
	}
	return -1, -1
}

func (m *model) rowMark(i int, placed []placedComment, lo, hi int, hit bool) string {
	p := m.curPane()
	// A line taller than the pane can start above the top. Then the top
	// row shows the cursor while the line is in view.
	cur := i == p.cur || i == p.top && p.cur < p.top && p.lineEnd(p.cur) >= p.top
	switch {
	case cur && m.tab != tabPR:
		return accentStyle.Render("▶")
	case lo >= 0 && i >= lo && i <= hi:
		return accentStyle.Render("┃")
	case hit:
		return findStyle.Render("≈")
	case !p.cont(i) && p.commentAt(placed, i) != nil:
		return accentStyle.Render("●")
	}
	return " "
}

// commentsBelow returns the comments that show below row i.
func (m *model) commentsBelow(placed []placedComment, i int) []*review.Comment {
	var below []*review.Comment
	for _, c := range placed {
		edited := m.mode == modeComment && c.ID == m.draft.editID
		if c.last == i && !edited {
			below = append(below, c.Comment)
		}
	}
	return below
}

// commentBoxIndent is the indent of the comment box in the main pane.
const commentBoxIndent = "    "

func (m *model) commentBox() []string {
	var box []string
	for l := range strings.SplitSeq(m.commentInput.View(), "\n") {
		box = append(box, commentBoxIndent+l)
	}
	return box
}

func (m *model) commentLines(c *review.Comment) []string {
	prefix := "    💬 "
	if c.Stale {
		prefix += accentStyle.Render("stale") + " "
	}
	room := m.mainWidth() - ansi.StringWidth(prefix)
	var out []string
	for l := range strings.SplitSeq(c.Text, "\n") {
		if ansi.StringWidth(l) > room { // a line that fits keeps its spaces
			l = render.WrapWords(l, room)
		}
		for part := range strings.SplitSeq(l, "\n") {
			out = append(out, prefix+noteStyle.Render(part))
			prefix = "       "
		}
	}
	return out
}

// scrollToCursor shows the end of a tall cursor line while the comment box
// is open, and its start when the box is closed. The comments below the line
// show too if there is room.
func (m *model) scrollToCursor() {
	// A hidden file list keeps its top row for when it is shown again.
	if t, h := m.curNavigator(), m.navigatorRows()-1; t != nil && m.navigatorWidth() > 0 && h > 0 {
		t.scrollToCursor(h)
	}
	p := m.curPane()
	h := m.shownMainHeight()
	if m.tab == tabChanges && m.scopeLoads() {
		return // the place in the old diff is for the new one
	}
	if !p.following {
		p.top = min(p.top, max(p.count()-h, 0))
		return
	}
	p.cur = p.lineStart(p.cur)
	placed := m.placedComments()
	last, box := p.cur, m.linesBelow(placed, p.lineEnd(p.cur))
	if m.mode == modeComment {
		last = p.lineEnd(p.cur)
		box += lipgloss.Height(m.commentInput.View())
	}
	// Each row takes at least one line. So row last is not visible if it
	// is h or more rows below the top.
	p.top = clampTop(keepInView(p.top, last, h), p.count(), h)
	if p.top >= last {
		return
	}
	if m.emptyNote() != "" {
		p.top = last
		return
	}
	// The end of the cursor line must land on screen line 0 to h-1-box.
	// The top never moves above its current value.
	end := p.lineEnd(p.cur)
	top, used := end, 0
	for top > p.top {
		n := 1 + m.linesBelow(placed, top-1)
		if used+n+1+box > h {
			break
		}
		used += n
		top--
	}
	p.top = min(top, last)
}

// linesBelow must match how mainLines adds comment lines.
func (m *model) linesBelow(placed []placedComment, i int) int {
	n := 0
	for _, c := range m.commentsBelow(placed, i) {
		n += len(m.commentLines(c))
	}
	return n
}

func (m *model) footer(hits []findHit) string {
	line, _ := m.footerLine(hits)
	if m.noticeText() != "" {
		notice := termtext.Quote(m.noticeText()) // the notice may contain a path
		line = deletedStyle.Render(render.WrapWords(notice, m.footerWidth())) + "\n" + line
	}
	return inset(line)
}

// noticeText puts a failed save first, because the user can lose text.
func (m *model) noticeText() string { return cmp.Or(m.unsentErr, m.notice) }

func (m *model) footerWidth() int { return max(m.w-1, 1) }

func inset(s string) string { return " " + strings.ReplaceAll(s, "\n", "\n ") }

func (m *model) footerLine(hits []findHit) (string, []span[uiAction]) {
	if m.mode == modeFind {
		return m.findBand(hits)
	}
	w := m.footerWidth()
	var l spanLine[uiAction]
	var badge string
	var badgeAct uiAction
	switch {
	case m.flashText != "":
		badge = accentStyle.Render(m.flashText)
	case m.mode != modeComment && m.changesNote() != "":
		badge = accentStyle.Render(termtext.Quote(m.changesNote()))
	case m.releaseShown():
		badge = accentStyle.Render(m.releaseBadge())
		badgeAct = (*model).startUpdate
	case m.mode == modeComment && m.draft != nil:
		c := m.draft.Comment
		c.Path = path.Base(c.Path) // the title has the whole path
		badge = accentStyle.Render("✎ " + c.Location())
	case m.comments.Len() > 0:
		badge = accentStyle.Render("● " + plural(m.comments.Len(), "unsent comment"))
		badgeAct = func(m *model) tea.Cmd { m.openComments(); return nil }
	}
	if badge != "" {
		if ansi.StringWidth(badge) > w {
			badge = truncate(badge, w)
			// Keep the visible badge prefix clickable (excluding the trailing "…")
			// so narrow panes keep the release update click target working.
			l.add(badge, nil, false)
			if badgeAct != nil && w > 1 {
				l.spans = append(l.spans, span[uiAction]{x0: 0, x1: w - 1, val: badgeAct})
			}
		} else {
			l.add(badge, badgeAct, badgeAct != nil)
		}
	}
	hints := m.footerHints()
	const (
		ellipsis      = " …"
		ellipsisWidth = 2
	)
	for i, h := range hints {
		kt := h.keyText()
		if kt == "" || h.desc == "" {
			continue
		}
		sep := ""
		if l.x > 0 {
			sep = helpGap
		}
		itemW := ansi.StringWidth(sep) + ansi.StringWidth(kt) + 1 + ansi.StringWidth(h.desc)
		hasMore := i+1 < len(hints)
		need := itemW
		if hasMore {
			need += ellipsisWidth
		}
		if l.x > 0 && l.x+need > w {
			if l.x+ellipsisWidth <= w {
				l.add(dimStyle.Render(ellipsis), nil, false)
			}
			break
		}
		if sep != "" {
			l.add(sep, nil, false)
		}
		if len(h.keys) == 1 {
			l.add(boldStyle.Render(h.keys[0].text)+" "+dimStyle.Render(h.desc), h.keys[0].fn, h.keys[0].fn != nil)
			continue
		}
		for ki, kp := range h.keys {
			if ki > 0 {
				l.add(boldStyle.Render("/"), nil, false)
			}
			l.add(boldStyle.Render(kp.text), kp.fn, kp.fn != nil)
		}
		l.add(" "+dimStyle.Render(h.desc), nil, false)
	}
	raw := l.b.String()
	return truncate(raw, w), clipSpans(l.spans, w, ansi.StringWidth(raw) > w)
}

func (m *model) footerHints() []footerHint {
	keys := m.keys
	if m.splitShown() {
		keys.Split.SetHelp(keys.Split.Help().Key, "top to bottom")
	}
	p, t, inList := m.curPane(), m.curNavigator(), m.listFocused()
	hk := helpKeys{
		keys:                 keys,
		mode:                 m.mode,
		tab:                  m.tab,
		hasFiles:             t != nil && len(t.rows) > 0,
		hasLines:             p.path != "" && slices.ContainsFunc(p.rows, func(r render.Row) bool { return r.Old+r.New > 0 }),
		hasComments:          m.comments.Len() > 0,
		hasPR:                m.pr.pr != nil && m.pr.pr.URL != "",
		canSplit:             m.canSplit(),
		listFocused:          inList,
		selecting:            p.selStart >= 0,
		cursorOnFold:         !inList && m.cursorOnFold(),
		cursorInExpandedFold: !inList && m.canCollapseFold(),
		crossStep:            m.crossStep,
	}
	return hk.shortHints()
}

func (m *model) releaseShown() bool {
	return m.release != nil && m.flashText == "" && m.changesNote() == "" && m.mode != modeFind
}

func (m *model) footerHeight() int {
	return 1 + m.noticeHeight()
}

func (m *model) noticeHeight() int {
	if m.noticeText() == "" {
		return 0
	}
	return lipgloss.Height(render.WrapWords(termtext.Quote(m.noticeText()), m.footerWidth()))
}

// View renders the screen.
func (m *model) View() tea.View {
	if !m.sized {
		// Draw nothing until the terminal reports its size, because a
		// frame drawn at the guessed size would flash up wrong.
		v := tea.NewView("")
		v.AltScreen = true
		return v
	}
	hits := m.shownHits()
	header, _ := m.header()
	footer := m.footer(hits)
	footerHeight := lipgloss.Height(footer)
	screen := header + "\n" + footer
	if body := m.body(footerHeight, hits); body != "" {
		screen = header + "\n" + body + "\n" + footer
	}
	cursor := m.inputCursor(lipgloss.Height(screen))
	if m.overlay != nil {
		screen, cursor = m.withOverlay(screen)
	}
	// On a small terminal, the parts keep their minimum sizes and overflow.
	screen = fitScreen(screen, max(m.w, 1), max(m.h, 1))
	if cursor != nil && (cursor.X < 0 || cursor.X >= m.w || cursor.Y < 0 || cursor.Y >= m.h) {
		cursor = nil
	}
	v := tea.NewView(screen)
	v.Cursor = cursor
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.ReportFocus = true
	v.KeyboardEnhancements.ReportAlternateKeys = true // for settingKey and layoutKey
	// Letters come as escape codes too, so that they carry the key of the US
	// layout for layoutKey; the text keeps dead keys and accents.
	v.KeyboardEnhancements.ReportAllKeysAsEscapeCodes = true
	v.KeyboardEnhancements.ReportAssociatedText = true
	v.ProgramStatus = m.programStatus()
	return v
}

// body draws the main pane and the file list, between the header and the
// footer.
func (m *model) body(footerHeight int, hits []findHit) string {
	height := m.heightAbove(footerHeight)
	body, mainExact := m.mainPane(height, hits)
	listWidth, listHeight := m.navigatorWidth(), m.navigatorHeight(height)
	switch {
	case listHeight > 0:
		list, _ := box(m.navigatorLines(listHeight-1), listWidth, listHeight-1)
		rule := dimStyle.Render(strings.Repeat("─", m.w))
		parts := []string{body, rule, list}
		if m.navigatorPosition == positionTop {
			parts = []string{list, rule, body}
		}
		body = lipgloss.JoinVertical(lipgloss.Left, parts...)
	case listWidth > 0 && !m.navigatorPosition.stacked():
		list, listExact := box(m.navigatorLines(height), listWidth, height)
		sep := dimStyle.Render(strings.TrimSuffix(strings.Repeat(" │\n", height), "\n"))
		parts := []string{body, sep, list}
		if m.navigatorPosition == positionLeft {
			parts = []string{list, sep, body}
		}
		if mainExact && listExact {
			body = joinColumns(parts...)
		} else {
			body = lipgloss.JoinHorizontal(lipgloss.Top, parts...)
		}
	}
	// On a short terminal, the body keeps its minimum height and can push
	// the footer off the screen. Cut the body instead, so that the find
	// bar and the key help stay visible.
	if room := max(m.h-1-footerHeight, 0); lipgloss.Height(body) > room {
		body = takeLines(body, room)
	}
	return body
}

// mainPane draws the title and the lines of the current pane. exact is as
// for box.
func (m *model) mainPane(bodyHeight int, hits []findHit) (block string, exact bool) {
	width, height := m.mainWidth(), m.mainHeightOf(bodyHeight)
	if m.titleHeight() == 0 {
		lines, _, _ := m.mainLines(height, hits)
		return box(lines, width, height)
	}
	title := m.mainTitle()
	if title == "" && m.emptyNote() != "" {
		// With no file to name, the note of an empty pane starts on the
		// title line, so that a short terminal still shows it.
		lines, _, _ := m.mainLines(height+1, hits)
		return box(lines, width, height+1)
	}
	lines, _, _ := m.mainLines(height, hits)
	block, exact = box(lines, width, height)
	if titleWidth := ansi.StringWidth(title); titleWidth <= width {
		title += strings.Repeat(" ", width-titleWidth)
	} else {
		exact = false
	}
	return title + "\n" + block, exact
}

// inputCursor is the place of the terminal's own cursor while the user types
// a comment or a find query, or nil. An input method shows the text being
// composed there. Call it after body, which sets m.commentBoxLine.
func (m *model) inputCursor(screenHeight int) *tea.Cursor {
	switch {
	case m.mode == modeComment && m.commentBoxLine >= 0:
		c := m.commentInput.Cursor()
		if c == nil || m.commentBoxLine+c.Y >= m.shownMainHeight() {
			return nil
		}
		c.X = m.mainX() + min(len(commentBoxIndent)+c.X, m.mainWidth()-1)
		c.Y += m.mainY() + m.commentBoxLine
		return c
	case m.mode == modeFind:
		c := m.find.input.Cursor()
		if c == nil {
			return nil
		}
		c.X = min(1+c.X, m.footerWidth()) // + 1 for the inset
		c.Y = screenHeight - 1
		return c
	}
	return nil
}

// withOverlay draws the open overlay over screen.
func (m *model) withOverlay(screen string) (string, *tea.Cursor) {
	overlayBlock, x, y, _ := m.overlayBox()
	// A layer drawn on its own ignores its X and Y and fills the canvas, so
	// the layers go through a compositor.
	canvas := lipgloss.NewCanvas(m.w, m.h)
	canvas.Compose(lipgloss.NewCompositor(
		lipgloss.NewLayer(screen),
		lipgloss.NewLayer(overlayBlock).X(x).Y(y).Z(1),
	))
	return canvas.Render(), m.overlayCursor(x, y, lipgloss.Height(overlayBlock))
}

func (m *model) programStatus() *tea.ProgramStatus {
	msg := "reviewing " + plural(max(len(m.changes.files), m.changes.tooMany), "file")
	if n := m.comments.Len(); n > 0 {
		msg = plural(n, "unsent comment")
	}
	return idleStatus(msg)
}

// idleStatus goes to Rex with OSC 7501. Rex shows it in its tabs and
// sidebar. The Rex action finds an open rexdiff by it.
func idleStatus(msg string) *tea.ProgramStatus {
	return &tea.ProgramStatus{
		State:   tea.ProgramStateIdle,
		App:     appName,
		Title:   appName,
		Message: msg,
	}
}
