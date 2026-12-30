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
	headerTabChanges
	headerTabAllFiles
	headerTabPR
	headerScope0  // the first scope; add the scope's index for the others
	headerBase    = headerScope0 + headerAction(len(scopes))
	headerCommits = headerBase + 1
	headerAgent   = headerBase + 2
)

type headerSpan struct {
	x0, x1 int
	action headerAction
}

type headerLine struct {
	b     strings.Builder
	spans []headerSpan
	x     int // columns
}

func (l *headerLine) add(s string, action headerAction) {
	w := lipgloss.Width(s)
	if action != headerNone {
		l.spans = append(l.spans, headerSpan{l.x, l.x + w, action})
	}
	l.b.WriteString(s)
	l.x += w
}

func (m *model) header() (string, []headerSpan) {
	var l headerLine
	if m.repoName != "" {
		l.add(" "+titleStyle.Render(cutStart(m.repoName, m.w/4))+" ", headerNone)
	}
	for i, t := range []string{"Changes", "Files", "PR"} {
		name := dimStyle.Render(t)
		if tab(i) == m.tab {
			name = t
		}
		l.add(" "+boldStyle.Render(strconv.Itoa(i+1))+" "+name+" ", headerTabChanges+headerAction(i))
	}
	sep := dimStyle.Render(" │ ")
	switch m.tab {
	case tabChanges:
		l.add(sep, headerNone)
		var all headerLine
		m.addScopes(&all, scopes[:])
		if l.x+all.x > m.w {
			m.addScopes(&l, []Scope{m.scope}) // what the diff compares must stay
		} else {
			m.addScopes(&l, scopes[:])
		}
	case tabPR:
		if pr := m.pr.pr; pr != nil && pr.URL != "" {
			l.add(sep, headerNone)
			l.add(dimStyle.Render(string(pr.Forge)+" "), headerNone)
		}
	}
	if right := m.agentLabel(); right != "" {
		if pad := m.w - l.x - lipgloss.Width(right) - 1; pad > 0 {
			l.add(strings.Repeat(" ", pad), headerNone)
			l.add(right, headerAgent)
		}
	}
	return truncate(l.b.String(), m.w), l.spans
}

func (m *model) addScopes(l *headerLine, shown []Scope) {
	for _, s := range shown {
		style := dimStyle
		if s == m.scope {
			style = lipgloss.NewStyle()
		}
		l.add(style.Render(s.label()), headerScope0+headerAction(slices.Index(scopes[:], s)))
		l.add("  ", headerNone)
	}
	switch m.scope {
	case ScopeBranch:
		l.add(dimStyle.Render("vs ")+m.base+dimStyle.Render(" ▾"), headerBase)
	case scopeCommits:
		l.add(m.commitsLabel(), headerCommits)
	case ScopeLastTurn:
		if label := m.turnLabel(); label != "" {
			l.add(label, headerNone)
		}
	}
}

func (m *model) commitsLabel() string {
	if m.newest == "" {
		return "pick ▾"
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

func (m *model) navigatorLines(h int) []string {
	t := m.curNavigator()
	if t == nil {
		return nil
	}
	w := m.navigatorWidth()
	title := fmt.Sprintf("Changes (%d)", max(len(m.changes.files), m.changes.tooMany))
	switch {
	case m.tab == tabChanges && m.scopeLoads():
		return []string{truncate(" "+headerStyle.Render("Changes"), w)}
	case m.tab == tabAllFiles:
		title = fmt.Sprintf("Files (%d)", m.allFiles.fileCount)
		if n := m.allFiles.more; n > 0 {
			title += fmt.Sprintf(" … %d more files not listed", n)
		}
	}
	out := []string{truncate(" "+headerStyle.Render(title), w)}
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
	lines = wrapNote(note, m.mainWidth())
	if min(h, m.h-1-m.footerHeight()) > len(lines) {
		lines = slices.Insert(lines, 0, "")
	}
	return lines, slices.Repeat([]int{-1}, len(lines))
}

// wrapNote returns the lines of a note in w columns.
func wrapNote(note string, w int) []string {
	lines := strings.Split(wrapWords(note, w-len(noteMargin)), "\n")
	for i, l := range lines {
		lines[i] = noteMargin + dimStyle.Render(l)
	}
	return lines
}

const noteMargin = "  "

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
			l = wrapWords(l, room)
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
	line := m.footerLine(hits)
	if m.noticeText() != "" {
		notice := termtext.Quote(m.noticeText()) // the notice may contain a path
		line = deletedStyle.Render(wrapWords(notice, m.footerWidth())) + "\n" + line
	}
	return inset(line)
}

// noticeText puts a failed save first, because the user can lose text.
func (m *model) noticeText() string { return cmp.Or(m.unsentErr, m.notice) }

func (m *model) footerWidth() int { return max(m.w-1, 1) }

func inset(s string) string { return " " + strings.ReplaceAll(s, "\n", "\n ") }

// wrapWords does not use [ansi.Wrap], because that can let a line run
// past w at a hyphen.
func wrapWords(s string, w int) string {
	w = max(w, 1)
	var lines []string
	line := ""
	for word := range strings.FieldsSeq(s) {
		switch {
		case line == "":
			line = word
		case ansi.StringWidth(line)+1+ansi.StringWidth(word) <= w:
			line += " " + word
		default:
			lines = append(lines, line)
			line = word
		}
		if ansi.StringWidth(line) > w {
			// If the first character is wider than w, Hardwrap starts with an
			// empty line.
			parts := strings.Split(strings.TrimPrefix(ansi.Hardwrap(line, w, true), "\n"), "\n")
			lines = append(lines, parts[:len(parts)-1]...)
			line = parts[len(parts)-1]
		}
	}
	return strings.Join(append(lines, line), "\n")
}

func (m *model) footerLine(hits []findHit) string {
	if m.mode == modeFind {
		return m.findBand(hits)
	}
	w := m.footerWidth()
	var badge string
	switch {
	case m.flashText != "":
		badge = accentStyle.Render(m.flashText)
	case m.mode != modeComment && m.changesNote() != "":
		badge = accentStyle.Render(termtext.Quote(m.changesNote()))
	case m.releaseShown():
		badge = accentStyle.Render(m.releaseBadge())
	case m.mode == modeComment && m.draft != nil:
		c := m.draft.Comment
		c.Path = path.Base(c.Path) // the title has the whole path
		badge = accentStyle.Render("✎ " + c.Location())
	case m.comments.Len() > 0:
		badge = accentStyle.Render("● " + plural(m.comments.Len(), "unsent comment"))
	}
	keys := m.keys
	if m.splitShown() {
		keys.Split.SetHelp(keys.Split.Help().Key, "top to bottom")
	}
	if m.fullHelpShown() {
		h := fullHelp(m.help, &keys, w)
		if badge != "" {
			h = badge + "\n" + h
		}
		return h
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
	m.help.SetWidth(w)
	if badge != "" {
		m.help.SetWidth(max(w-lipgloss.Width(badge)-len(helpGap), 10))
		return truncate(badge+helpGap+m.help.ShortHelpView(hk.short()), w)
	}
	return m.help.ShortHelpView(hk.short())
}

// fullHelpShown is false while the user types, because the keys then have
// other uses.
func (m *model) fullHelpShown() bool {
	return m.help.ShowAll && m.mode != modeFind && m.mode != modeComment
}

func (m *model) releaseShown() bool {
	return m.release != nil && m.flashText == "" && m.changesNote() == "" && m.mode != modeFind
}

// footerHeight renders only the full key list, because only it can take
// more than one line.
func (m *model) footerHeight() int {
	n := 1
	if m.fullHelpShown() {
		n = lipgloss.Height(m.footerLine(nil))
	}
	return n + m.noticeHeight()
}

func (m *model) noticeHeight() int {
	if m.noticeText() == "" {
		return 0
	}
	return lipgloss.Height(wrapWords(termtext.Quote(m.noticeText()), m.footerWidth()))
}

func (m *model) heightAbove(footer string) int {
	return max(m.h-lipgloss.Height(footer)-1, 3)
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
	screen := header + "\n" + footer
	if body := m.body(footer, hits); body != "" {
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
	v.KeyboardEnhancements.ReportAlternateKeys = true // for settingKey
	v.ProgramStatus = m.programStatus()
	return v
}

// body draws the main pane and the file list, between the header and the
// footer.
func (m *model) body(footer string, hits []findHit) string {
	height := m.heightAbove(footer)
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
	if room := max(m.h-1-lipgloss.Height(footer), 0); lipgloss.Height(body) > room {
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

// box joins lines into a block of w columns and h lines. If exact is false,
// a line with a wide character at the edge can be one column short.
func box(lines []string, w, h int) (block string, exact bool) {
	if out, ok := paddedBox(lines, w, h); ok {
		return out, true
	}
	return styledBox(lines, w, h), false
}

// joinColumns is [lipgloss.JoinHorizontal] without width measurement. Each
// block must have the same number of lines, all as wide as the block.
func joinColumns(blocks ...string) string {
	split := make([][]string, len(blocks))
	for i, b := range blocks {
		split[i] = strings.Split(b, "\n")
	}
	var b strings.Builder
	for i := range split[0] {
		if i > 0 {
			b.WriteByte('\n')
		}
		for _, lines := range split {
			if i < len(lines) {
				b.WriteString(lines[i])
			}
		}
	}
	return b.String()
}

func styledBox(lines []string, w, h int) string {
	st := lipgloss.NewStyle().Width(w).MaxWidth(w).Height(h).MaxHeight(h)
	return st.Render(strings.Join(lines, "\n"))
}

// paddedBox is a fast styledBox. It fails on lines that the style would
// change: too wide, or with a tab or carriage return.
func paddedBox(lines []string, w, h int) (string, bool) {
	if w <= 0 || h <= 0 {
		return "", false
	}
	var b strings.Builder
	b.Grow(h * (w + 1))
	n := 0
	for _, l := range lines {
		if n == h {
			break
		}
		lw := ansi.StringWidth(l)
		if lw > w || strings.ContainsAny(l, "\t\r\n") {
			return "", false
		}
		if n > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(l)
		b.WriteString(strings.Repeat(" ", w-lw))
		n++
	}
	for ; n < h; n++ {
		if n > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(strings.Repeat(" ", w))
	}
	return b.String(), true
}

// fitScreen acts as a style with MaxWidth and MaxHeight. Like that style,
// it pads each line to the width of the widest line.
func fitScreen(screen string, w, h int) string {
	slow := func() string { return lipgloss.NewStyle().MaxWidth(w).MaxHeight(h).Render(screen) }
	if strings.ContainsAny(screen, "\t\r") {
		return slow()
	}
	lines := strings.Split(screen, "\n")
	widths := make([]int, len(lines))
	widest := 0
	for i, l := range lines {
		widths[i] = ansi.StringWidth(l)
		widest = max(widest, widths[i])
	}
	if widest > w {
		return slow()
	}
	lines = lines[:min(len(lines), h)]
	for i, l := range lines {
		lines[i] = l + strings.Repeat(" ", widest-widths[i])
	}
	return strings.Join(lines, "\n")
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

const (
	navigatorSidePct      = 22
	maxNavigatorSideWidth = 40 // caps the default width, unless minNavigatorPct requires more
	navigatorStackPct     = 25
	minNavigatorPct       = 15
	maxNavigatorSidePct   = 60
	maxNavigatorStackPct  = 50
)

func (m *model) navigatorShown() bool { return !m.navigatorHidden && m.tab != tabPR }

// navigatorDrawn is false if the screen has no room for the file list.
func (m *model) navigatorDrawn() bool { return m.navigatorSize() > 0 }

func (m *model) listFocused() bool { return m.navigatorFocused && m.navigatorDrawn() }

// navigatorSize is the width of the file list, or its height above or below
// the code.
func (m *model) navigatorSize() int {
	if m.navigatorPosition.stacked() {
		return m.navigatorHeight(m.bodyHeight())
	}
	return m.navigatorWidth()
}

func (m *model) navigatorSideWidth() int {
	return m.clampNavigatorWidth(cmp.Or(m.navigatorWidthSet, min(m.w*navigatorSidePct/100, maxNavigatorSideWidth)))
}

func (m *model) clampNavigatorWidth(w int) int {
	w = min(max(w, m.w*minNavigatorPct/100), m.w*maxNavigatorSidePct/100)
	return max(min(w, m.w-sepWidth-minMainWidth), 0)
}

func (m *model) navigatorWidth() int {
	switch {
	case !m.navigatorShown():
		return 0
	case m.navigatorPosition.stacked():
		return m.w
	}
	return m.navigatorSideWidth()
}

// navigatorHeight includes the rule. It is 0 if the rule and title leave
// no room for a file.
func (m *model) navigatorHeight(h int) int {
	if !m.navigatorShown() || !m.navigatorPosition.stacked() {
		return 0
	}
	if lh := shareOf(h, m.navigatorPct); lh > 2 {
		return lh
	}
	return 0
}

// minMainWidth includes the gutter.
const minMainWidth = 24

func (m *model) mainWidth() int {
	w := m.w
	if !m.navigatorPosition.stacked() && m.navigatorDrawn() {
		w -= m.navigatorWidth() + sepWidth
	}
	return max(w, minMainWidth)
}

func (m *model) mainHeight() int { return m.mainHeightOf(m.bodyHeight()) }

func (m *model) mainHeightOf(h int) int { return max(h-m.navigatorHeight(h)-m.titleHeight(), 0) }

func (m *model) titleHeight() int {
	if m.tab == tabPR {
		return 0
	}
	return 1
}

func (m *model) bodyHeight() int { return max(m.h-m.footerHeight()-1, 3) }

// shownBodyHeight is less than bodyHeight when View cuts the body on a
// short terminal.
func (m *model) shownBodyHeight() int {
	return min(m.bodyHeight(), max(m.h-1-m.footerHeight(), 0))
}

func (m *model) shownMainHeight() int {
	room := m.shownBodyHeight() - m.titleHeight()
	if m.navigatorPosition == positionTop {
		room -= m.navigatorHeight(m.bodyHeight())
	}
	return max(min(m.mainHeight(), room), 1)
}

func (m *model) mainX() int {
	if m.navigatorPosition == positionLeft && m.navigatorWidth() > 0 {
		return m.navigatorWidth() + sepWidth
	}
	return 0
}

func (m *model) mainY() int {
	if m.navigatorPosition == positionTop {
		return bodyY + m.navigatorHeight(m.bodyHeight()) + m.titleHeight()
	}
	return bodyY + m.titleHeight()
}

func (m *model) navigatorX() int {
	if m.navigatorPosition == positionRight {
		return m.mainWidth() + sepWidth
	}
	return 0
}

// sepX is for a file list beside the code.
func (m *model) sepX() int {
	if m.navigatorPosition == positionRight {
		return m.mainWidth()
	}
	return m.navigatorWidth()
}

// ruleY is for a file list above or below the code.
func (m *model) ruleY() int {
	if m.navigatorPosition == positionBottom {
		return m.navigatorY() - 1
	}
	return m.navigatorY() + m.navigatorRows()
}

func (m *model) navigatorY() int {
	if m.navigatorPosition == positionBottom {
		return bodyY + m.titleHeight() + m.mainHeight() + 1
	}
	return bodyY
}

// navigatorRows includes the title.
func (m *model) navigatorRows() int {
	h := m.bodyHeight()
	if m.navigatorPosition.stacked() {
		return max(m.navigatorHeight(h)-1, 0)
	}
	return h
}

const sepWidth = 2 // " │" between the panes

const bodyY = 1
