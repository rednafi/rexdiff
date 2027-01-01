package tui

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/rednafi/rexdiff/internal/render"
	"github.com/rednafi/rexdiff/internal/review"
	"github.com/rednafi/rexdiff/internal/vcs"
)

func reviewSide(s render.Side) review.Side {
	if s == render.SideOld {
		return review.SideOld
	}
	return review.SideNew
}

func renderSide(s review.Side) render.Side {
	if s == review.SideOld {
		return render.SideOld
	}
	return render.SideNew
}

func newCommentFromRows(path string, side render.Side, rows []render.Row, oldText, newText string) review.Comment {
	var start, end int
	for _, r := range rows {
		n := r.Line(side)
		if n == 0 {
			continue
		}
		if start == 0 || n < start {
			start = n
		}
		end = max(end, n)
	}
	file := newText
	if side == render.SideOld {
		file = oldText
	}
	c := review.NewComment(path, reviewSide(side), start, end, file)
	c.SetSnippet(rowsSnippet(rows, oldText, newText))
	return c
}

func rowsSnippet(rows []render.Row, oldText, newText string) []string {
	oldLines, newLines := render.SplitLines(oldText), render.SplitLines(newText)
	line := func(ls []string, n int) string {
		if n >= 1 && n-1 < len(ls) {
			return ls[n-1]
		}
		return ""
	}
	var out, minus, plus []string
	flush := func() {
		out = append(append(out, minus...), plus...)
		minus, plus = nil, nil
	}
	for _, r := range rows {
		if r.Continued {
			continue
		}
		switch r.Kind {
		case render.KindEqual:
			flush()
			out = append(out, " "+line(newLines, r.New))
		case render.KindAdded:
			plus = append(plus, "+"+line(newLines, r.New))
		case render.KindDeleted:
			minus = append(minus, "-"+line(oldLines, r.Old))
		case render.KindChanged:
			minus = append(minus, "-"+line(oldLines, r.Old))
			plus = append(plus, "+"+line(newLines, r.New))
		}
	}
	flush()
	return out
}

type targetLine struct {
	side render.Side
	line int
}

func (m *model) targetAt(i int, prefer render.Side) *targetLine {
	p := m.curPane()
	if p.path == "" || i < 0 || i >= len(p.rows) {
		return nil
	}
	r := p.rows[i]
	switch {
	case prefer == render.SideOld && r.Old > 0 && r.Kind != render.KindEqual:
		return &targetLine{render.SideOld, r.Old}
	case r.New > 0:
		return &targetLine{render.SideNew, r.New}
	case r.Old > 0:
		return &targetLine{render.SideOld, r.Old}
	}
	return nil
}

func (m *model) curChangedFile() *changedFile {
	if m.changes.cur >= len(m.changes.files) {
		return nil
	}
	return &m.changes.files[m.changes.cur]
}

func (m *model) curEntry() *vcs.Entry {
	if m.allFiles.cur >= len(m.allFiles.entries) {
		return nil
	}
	return &m.allFiles.entries[m.allFiles.cur]
}

func (m *model) contentFor(path string, side render.Side) string {
	if f := m.curChangedFile(); m.tab == tabChanges && f != nil && f.Path == path {
		if side == render.SideOld {
			return f.OldText
		}
		return f.NewText
	}
	if m.tab == tabAllFiles && path == m.allFiles.shownPath {
		return m.allFiles.shownText
	}
	return ""
}

func (m *model) diffRev() string {
	if m.scope == scopeCommits {
		return m.oldest + ".." + m.newest
	}
	return ""
}

func (m *model) anchorOf(t tab) review.Anchor {
	if t == tabChanges {
		return review.Anchor{InDiff: true, Rev: m.diffRev()}
	}
	return review.Anchor{}
}

func (m *model) curAnchor() review.Anchor { return m.anchorOf(m.tab) }

// commentsOn returns the comments that tab t shows on the file at path.
func (m *model) commentsOn(t tab, path string) []*review.Comment {
	if t == tabChanges {
		return m.comments.On(path, m.diffRev())
	}
	// The Files tab has no removed lines.
	return slices.DeleteFunc(m.comments.On(path, ""), func(c *review.Comment) bool { return c.Side == review.SideOld })
}

// placedComment is a comment with the first and the last row of its lines.
type placedComment struct {
	*review.Comment
	first, last int
}

// placedComments returns the comments that the pane shows, in their order
// below one line. The first one is always on the screen, and the others can be
// too tall. So the one that the user picked is first, and then the newest.
func (m *model) placedComments() []placedComment {
	p := m.curPane()
	comments := m.commentsOn(m.tab, p.path)
	slices.Reverse(comments)
	picked := func(c *review.Comment) bool { return c.ID == m.pickedComment }
	if i := slices.IndexFunc(comments, picked); i > 0 {
		c := comments[i]
		comments = slices.Insert(slices.Delete(comments, i, i+1), 0, c)
	}
	var placed []placedComment
	for _, c := range comments {
		if first, last := p.rowsOf(c); first >= 0 {
			placed = append(placed, placedComment{c, first, last})
		}
	}
	return placed
}

// rowsOf returns -1 if no line of c shows.
func (p *pane) rowsOf(c *review.Comment) (first, last int) {
	rows := p.rows
	if p.srcRows != nil {
		rows = p.srcRows
	}
	side := renderSide(c.Side)
	first, last = -1, -1
	for i, r := range rows {
		if n := r.Line(side); n > 0 && n >= c.Start && n <= c.End {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if p.srcRows == nil || first < 0 {
		return first, last
	}
	return p.rowOf(side, rows[first].Line(side)), p.lineEnd(p.rowOf(side, rows[last].Line(side)))
}

// commentAt returns the first of placed that shows below row i, or else the
// first that has a line on it. It returns nil if there is none.
func (p *pane) commentAt(placed []placedComment, i int) *review.Comment {
	var at *review.Comment
	for _, c := range placed {
		// Added lines can be between the removed lines of c.
		if i < c.first || i > c.last || p.srcRows == nil && p.rows[i].Line(renderSide(c.Side)) == 0 {
			continue
		}
		if c.last == p.lineEnd(i) {
			return c.Comment
		}
		at = cmp.Or(at, c.Comment)
	}
	return at
}

// canShow reports whether a tab can show c without a new pick of commits.
func (m *model) canShow(c *review.Comment) bool {
	return c.Anchor.Rev == "" || c.Anchor.Rev == m.diffRev()
}

// followComments moves cs to where their code is now.
func (m *model) followComments(cs []*review.Comment) {
	if m.comments.Len() == 0 {
		m.commentFiles = nil
	}
	for _, c := range cs {
		if c.Anchor.Rev != "" {
			continue // a commit does not change
		}
		if file, ok := m.commentedFile(c); ok {
			c.Follow(file)
		}
	}
}

// commentedFile returns the side of the file that c is on, as it is now. It
// is "" if the file is gone. ok is false if nobody can tell.
func (m *model) commentedFile(c *review.Comment) (file string, ok bool) {
	if m.tab == tabAllFiles && c.Side == review.SideNew && c.Path == m.allFiles.shownPath {
		return m.allFiles.shownText, m.allFiles.shownErr == nil // c stays beside the code on the screen
	}
	knowsChanges := !m.scopeLoads() && m.diffRev() == ""
	if i := indexOfFile(m.changes.files, c.Path); i >= 0 && knowsChanges {
		f := m.changes.files[i]
		if c.Side == review.SideOld {
			return f.OldText, f.Err == nil
		}
		return f.NewText, f.Err == nil
	}
	if c.Side == review.SideOld && !knowsChanges {
		return "", false
	}
	// Both sides of an unchanged file are the file on disk.
	if !m.exists(c.Path) {
		return "", true
	}
	info, err := os.Stat(filepath.Join(m.repo.Root(), c.Path))
	if err != nil {
		return "", false // a broken symbolic link
	}
	f, ok := m.commentFiles[c.Path]
	if !ok || f.size != info.Size() || !f.modTime.Equal(info.ModTime()) {
		text, err := m.repo.ReadFile(c.Path)
		f = fileCopy{size: info.Size(), modTime: info.ModTime(), text: text, err: err}
		if m.commentFiles == nil {
			m.commentFiles = make(map[string]fileCopy)
		}
		m.commentFiles[c.Path] = f
	}
	return f.text, f.err == nil
}

// followRenames keeps the comments on a file that has another name now, or
// its old name again.
func (m *model) followRenames() {
	if m.diffRev() != "" {
		return // commits do not say what the files are called now
	}
	for _, f := range m.changes.files {
		if f.OldPath == "" {
			continue
		}
		for _, c := range m.comments.All() {
			// Git knows only the first and the last name of a file.
			moved := c.Path == f.OldPath || c.WrittenPath == f.OldPath && !m.exists(c.Path)
			if c.Anchor.Rev == "" && moved {
				c.Path = f.Path
			}
		}
	}
	for _, c := range m.comments.All() {
		if c.Anchor.Rev == "" && !m.exists(c.Path) && m.exists(c.WrittenPath) {
			c.Path = c.WrittenPath
		}
	}
}

func (m *model) exists(path string) bool {
	_, err := os.Lstat(filepath.Join(m.repo.Root(), path))
	return path != "" && err == nil
}

type fileCopy struct {
	size    int64
	modTime time.Time
	text    string
	err     error
}

func (m *model) curComment() *review.Comment {
	p := m.curPane()
	return p.commentAt(m.placedComments(), p.cur)
}

func (p *pane) selRange() (lo, hi int) {
	if p.selStart < 0 {
		return p.cur, p.lineEnd(p.cur)
	}
	return p.span(p.selStart, p.cur)
}

// selRows returns the source rows of the selection. In rendered Markdown,
// it includes the deleted lines between the selected blocks.
func (p *pane) selRows() []render.Row {
	lo, hi := p.selRange()
	if p.srcRows == nil {
		return p.rows[lo : hi+1]
	}
	srcRow := func(side render.Side, line int) int {
		return slices.IndexFunc(p.srcRows, func(r render.Row) bool { return r.Line(side) == line })
	}
	first, last := p.rows[lo], p.rows[hi]
	return p.srcRows[srcRow(sideOf(first), first.Line(sideOf(first))) : srcRow(sideOf(last), p.lastLine[hi])+1]
}

// sideOf is for a row of rendered Markdown. Only the marker of removed lines is
// on the old side.
func sideOf(r render.Row) render.Side {
	if r.New > 0 {
		return render.SideNew
	}
	return render.SideOld
}

func (p *pane) span(a, b int) (lo, hi int) {
	return min(a, b), p.lineEnd(max(a, b))
}

func (m *model) setCommentPlaceholder() {
	m.commentInput.Placeholder = "Add a comment…"
	if len(m.canceled) > 0 {
		m.commentInput.Placeholder += " (↑ restores draft)"
	}
}

func (m *model) openComment(prefer render.Side) tea.Cmd {
	p := m.curPane()
	// The comment shows below the selection, so the last line tells the
	// side. A fold or a header has no line.
	var target *targetLine
	for lo, i := p.selRange(); i >= lo && target == nil; i-- {
		target = m.targetAt(i, prefer)
	}
	if target == nil {
		m.flash("no line to comment on here")
		return nil
	}
	c := newCommentFromRows(
		p.path,
		target.side,
		p.selRows(),
		m.contentFor(p.path, render.SideOld),
		m.contentFor(p.path, render.SideNew),
	)
	c.Anchor = m.curAnchor()
	return m.openCommentBox(&draft{Comment: c, itemRow: -1})
}

// editComment opens the comment list again at itemRow when the box
// closes, if itemRow is 0 or more.
func (m *model) editComment(c *review.Comment, itemRow int) tea.Cmd {
	m.pickedComment = c.ID
	return m.openCommentBox(&draft{Comment: *c, editID: c.ID, itemRow: itemRow})
}

func (m *model) openCommentBox(d *draft) tea.Cmd {
	m.closeFind()
	m.navigatorFocused = false
	m.drag = dragState{} // the release must not open the box again
	m.draft, m.mode = d, modeComment
	m.sizeCommentInput()
	m.setCommentPlaceholder()
	m.commentInput.SetValue(d.Text)
	// The box opens below the cursor, so move the cursor to the last
	// commented line.
	jumpToLine(m.curPane(), renderSide(d.Side), d.End)
	cmd := m.commentInput.Focus()
	// A textarea that was never drawn, as after a restart, scrolls to the
	// cursor only in Update. Its Cursor would be below the box until then.
	m.commentInput, _ = m.commentInput.Update(nil)
	return cmd
}

func (m *model) saveCommentDraft() {
	d := m.draft
	if d == nil {
		return
	}
	text := strings.TrimSpace(m.commentInput.Value())
	edited := m.comments.Find(d.editID)
	switch {
	case text == "" && edited != nil:
		m.flash("comment kept: press " + firstKey(m.keys.Delete) + " to delete it")
	case text == "", edited == nil && text == d.Text: // nothing new, or a comment sent meanwhile
	case edited != nil:
		edited.Text = text
		m.flash("comment updated")
	default:
		c := d.Comment
		c.Text = text
		m.comments.Add(c)
		m.pickedComment = 0
		m.flash("comment added")
	}
	m.closeComment()
}

func (m *model) cancelCommentDraft() {
	m.keepCanceled()
	m.closeComment()
}

func (m *model) updateComment(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.SaveComment):
		m.saveCommentDraft()
		return nil
	case key.Matches(msg, m.keys.Cancel):
		m.cancelCommentDraft()
		return nil
	case msg.Code == tea.KeyUp && m.commentInput.Value() == "" && len(m.canceled) > 0:
		last := len(m.canceled) - 1
		m.commentInput.SetValue(m.canceled[last])
		m.canceled = m.canceled[:last]
		m.setCommentPlaceholder()
		m.commentInput, _ = m.commentInput.Update(nil)
		return nil
	}
	var cmd tea.Cmd
	m.commentInput, cmd = m.commentInput.Update(msg)
	return cmd
}

func (m *model) deleteComment(c *review.Comment) {
	m.canceled = append(m.canceled, c.Text)
	m.comments.Delete(c.ID)
	m.flash("comment deleted: ↑ in an empty comment box brings the text back")
}

// keepCanceled keeps the text that a cancel drops, so that a stray Esc does
// not lose it. The up key in an empty box brings it back.
func (m *model) keepCanceled() {
	text := m.typedText()
	if text == "" {
		return
	}
	m.canceled = append(m.canceled, text)
	m.flash("not saved: ↑ in an empty comment box brings the text back")
}

// typedText returns the text in the comment box, or "" if there is nothing
// to lose.
func (m *model) typedText() string {
	text := m.commentInput.Value()
	if m.mode != modeComment || strings.TrimSpace(text) == "" || text == m.draft.Text {
		return ""
	}
	return text
}

func (m *model) closeComment() {
	row := m.draft.itemRow
	m.mode, m.draft = modeNormal, nil
	m.curPane().selStart = -1
	m.commentInput.Blur()
	m.reloadIfDue()
	if row >= 0 && m.comments.Len() > 0 {
		m.openComments()
		m.overlay.cur = min(row, len(m.overlay.shown)-1)
	}
}

func nearestNewLine(rows []render.Row, i int) int {
	if j := slices.IndexFunc(rows[i:], func(r render.Row) bool { return r.New > 0 }); j >= 0 {
		return rows[i+j].New
	}
	for _, r := range slices.Backward(rows[:i]) {
		if r.New > 0 {
			return r.New
		}
	}
	return 1
}

func (m *model) onEdit() tea.Cmd {
	if m.curPane().selStart >= 0 {
		m.flashSelection()
		return nil
	}
	if c := m.curComment(); c != nil {
		return m.editComment(c, -1)
	}
	p := m.curPane()
	path := p.path
	if e := m.curEntry(); m.tab == tabAllFiles && e != nil { // a file with only a note has no pane path
		path = e.Path
	}
	if path == "" {
		m.flash("no file to open here")
		return nil
	}
	return m.launchEditor(path, nearestNewLine(p.rows, p.cur))
}
