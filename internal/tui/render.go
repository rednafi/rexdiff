package tui

import (
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/render"
	"github.com/rednafi/rexdiff/internal/review"
	"github.com/rednafi/rexdiff/internal/termtext"
	"github.com/rednafi/rexdiff/internal/vcs"
)

const gutter = 1

type titleChip struct {
	text   string
	active bool
	fn     uiAction
}

// addTitleChips right-aligns the chips that fit after the title.
func addTitleChips(l *spanLine[uiAction], w int, chips []titleChip) {
	spare := w - l.x - 3 // 2 columns before the chips, and 1 after them
	used := 0
	var kept []titleChip
	for _, c := range chips {
		need := ansi.StringWidth(c.text)
		if len(kept) > 0 {
			need += 2
		}
		if used+need <= spare {
			kept = append(kept, c)
			used += need
		}
	}
	if len(kept) == 0 {
		return
	}
	l.add(strings.Repeat(" ", w-l.x-used-1), nil, false)
	for i, c := range kept {
		if i > 0 {
			l.add("  ", nil, false)
		}
		st := dimStyle
		if c.active {
			st = accentStyle.Underline(true)
		}
		l.add(st.Render(c.text), c.fn, true)
	}
}

func (m *model) mainTitleLine() (string, []span[uiAction]) {
	if m.tab == tabPR {
		return "", nil
	}
	name, stat := m.curTitlePath(), ""
	if m.tab == tabChanges && name != "" {
		f := m.curChangedFile()
		if f.OldPath != "" {
			name = f.OldPath + " → " + name
		}
		stat = f.stat()
	}
	w := m.mainWidth()
	var l spanLine[uiAction]
	var chips []titleChip
	if m.navigatorHidden {
		chips = append(chips, titleChip{"files ▸", false, (*model).onNavigatorHide})
	}
	if name != "" {
		src, markdown := m.markdownSource()
		if markdown && m.rendered && !m.renderableMarkdown(src) {
			stat = strings.TrimSpace(stat + "  " + dimStyle.Render(render.NoteFileTooBig))
		}
		room := w - ansi.StringWidth(stat) - 3
		if m.navigatorHidden && room >= 16 {
			room -= 10 // a long path must not hide "files ▸"
		}
		l.add(" ", nil, false)
		l.add(titleStyle.Render(cutStart(name, max(room, 1))), func(m *model) tea.Cmd {
			m.navigatorFocused = false
			return nil
		}, true)
		l.add("  "+stat, nil, false)
		if markdown {
			chips = append(chips, titleChip{"md", m.rendered, (*model).onRendered})
		}
		if m.canSplit() {
			chips = append(chips, titleChip{"split", m.splitShown(), (*model).onSplit})
		}
		if m.curPane().diff != nil {
			chips = append(chips, titleChip{"wrap", m.wrap, (*model).onWrap})
		}
		label := strings.TrimSpace(firstKey(m.keys.Search) + " search")
		chips = append(chips, titleChip{label, false, (*model).onSearch})
	}
	addTitleChips(&l, w, chips)
	return l.b.String(), l.spans
}

func cutStart(p string, room int) string {
	p = termtext.Quote(p)
	if ansi.StringWidth(p) > room {
		p = "…" + lastColumns(p, room-1)
	}
	return p
}

func (m *model) codeWidth() int { return m.mainWidth() - gutter }

func (m *model) rerender() {
	m.sizeCommentInput()
	draw := m.renderChanges
	switch m.tab {
	case tabAllFiles:
		draw = m.renderAllFiles
	case tabPR:
		m.renderPR() // which has no source lines for keepPlace
		return
	}
	p := m.curPane()
	m.keepPlace(p, [2][]int{}, draw)
	if m.draft != nil && m.draft.Side == review.SideOld { // the comment box stays below its line
		if i := p.rowOf(render.SideOld, m.draft.End); i >= 0 {
			p.cur = i
		}
	}
}

// sizeCommentInput leaves a row for the line of the comment. SetHeight also moves
// the view of the text area to its cursor.
func (m *model) sizeCommentInput() {
	m.commentInput.SetWidth(max(m.mainWidth()-8, 20))
	m.commentInput.SetHeight(clamp(m.shownMainHeight()-1, 1, 3))
}

// minSplitWidth allows two halves of 60 columns with line numbers, and a
// separator column.
const minSplitWidth = 135

func (m *model) splitAllowed() bool {
	if m.tab != tabChanges {
		return false
	}
	f := m.curChangedFile()
	return f != nil && f.Err == nil && !m.renderedShown(f) &&
		f.OldText != "" && f.NewText != "" && f.OldText != f.NewText
}

func (m *model) canSplit() bool { return m.codeWidth() >= minSplitWidth && m.splitAllowed() }

// splitShown keeps the split choice, so the split comes back when the
// pane is wide again.
func (m *model) splitShown() bool {
	return m.split && m.canSplit()
}

func (m *model) renderedShown(f *changedFile) bool {
	return m.rendered && isMarkdown(f.Path) && f.Status != vcs.StatusDeleted && m.renderableMarkdown(f.NewText)
}

func (m *model) markdownOptions() render.MarkdownOptions {
	return render.MarkdownOptions{
		Width:  m.codeWidth(),
		Dark:   m.dark(),
		SeeKey: m.keys.Rendered.Help().Key,
		Cache:  &m.markdown,
	}
}

func (m *model) markdownSource() (src string, ok bool) {
	switch m.tab {
	case tabChanges:
		f := m.curChangedFile()
		if f == nil || !isMarkdown(f.Path) || f.Status == vcs.StatusDeleted || f.OldText == f.NewText {
			return "", false
		}
		src = f.NewText
	case tabAllFiles:
		if e := m.curEntry(); e == nil || !isMarkdown(e.Path) {
			return "", false
		}
		src = m.allFiles.shownText
	}
	return src, src != ""
}

func (m *model) renderableMarkdown(src string) bool {
	return render.RenderableMarkdown(src, &m.markdown)
}

func (m *model) rendersNothing(src string) bool {
	return render.RendersNothing(src, m.markdownOptions())
}

func (m *model) setMarkdown(p *pane, oldText, newText string, rows []render.Row) {
	res := render.MarkdownDiff(oldText, newText, rows, m.markdownOptions())
	p.set(res.Lines, res.Rows)
	p.srcRows, p.lastLine = res.SrcRows, res.LastLine
}

func (m *model) fileOptions(scrollX int) render.Options {
	return render.Options{Width: m.codeWidth(), ScrollX: scrollX, Wrap: m.wrap, Cache: &m.cache}
}

func (m *model) diffOptions(scrollX int) render.Options {
	return render.Options{
		Width:   m.codeWidth(),
		ScrollX: scrollX,
		Wrap:    m.wrap,
		Split:   m.splitShown(),
		Signs:   m.cfg.DiffSigns,
		Theme: render.Theme{
			Background: m.bg,
			Foreground: m.fg,
			Green:      m.green,
			Red:        m.red,
		},
		Cache: &m.cache,
	}
}

func isMarkdown(path string) bool {
	p := strings.ToLower(path)
	return strings.HasSuffix(p, ".md") || strings.HasSuffix(p, ".markdown")
}

const (
	noteBinary = "binary file · no line comments"
	noteTooBig = "file too large to show"
	noteNoRoom = "too many changes to show this file too"
)

func fileNote(err error) string {
	switch {
	case errors.Is(err, vcs.ErrBinary):
		return noteBinary
	case errors.Is(err, vcs.ErrDiffTooBig): // before ErrTooBig, which it wraps
		return noteNoRoom
	case errors.Is(err, vcs.ErrTooBig):
		return noteTooBig
	case errors.Is(err, vcs.ErrLost):
		return vcs.ErrLost.Error()
	}
	return ""
}

func (m *model) renderChanges() {
	p := &m.changes.pane
	f := m.curChangedFile()
	if f == nil {
		p.path = ""
		p.set(nil, nil)
		return
	}
	p.path = f.Path
	m.followComments(m.comments.On(f.Path, ""))
	switch {
	case f.Err != nil:
		m.setNote(p, fileNote(f.Err))
	case f.OldText == f.NewText:
		note := "no change to the content"
		if f.OldMode != "" {
			note = "mode changed from " + f.OldMode + " to " + f.NewMode + ", " + note
		}
		if f.OldPath != "" {
			note = "renamed from " + termtext.Quote(f.OldPath) + ", " + note
		}
		m.setNote(p, note)
	case m.renderedShown(f):
		all := func(render.Fold) bool { return true }
		// Only the rows are needed, so the lines are not rendered.
		d := render.Render(f.Path, f.OldText, f.NewText, render.Options{Expanded: all, Cache: &m.cache})
		m.setMarkdown(p, f.OldText, f.NewText, d.Rows)
	default:
		o := m.diffOptions(p.scrollX)
		comments := m.commentsOn(tabChanges, f.Path)
		o.Expanded = func(fold render.Fold) bool { return m.foldExpanded(f, comments, fold) }
		p.setDiff(render.Render(f.Path, f.OldText, f.NewText, o))
	}
}

// setNote wraps the note, so that each line on the screen is a row of p.
func (m *model) setNote(p *pane, note string) {
	lines := render.WrapNote(note, m.codeWidth())
	rows := make([]render.Row, len(lines))
	for i := range rows {
		rows[i].Continued = i > 0
	}
	p.set(lines, rows)
}

// renderAllFiles reads the file again only if the selection changed or
// the last read failed.
func (m *model) renderAllFiles() {
	af := &m.allFiles
	if e := m.curEntry(); e != nil && e.Path == af.shownPath && af.shownErr == nil {
		m.showFile(af.shownPath, af.shownText, nil)
		return
	}
	af.shownPath = "" // no file has the path "", so reloadShownFile always renders
	m.reloadShownFile()
}

func (m *model) reloadShownFile() {
	p := &m.allFiles.pane
	if m.allFiles.cur >= len(m.allFiles.entries) {
		p.path, m.allFiles.shownPath = "", ""
		p.set(nil, nil)
		return
	}
	path := m.allFiles.entries[m.allFiles.cur].Path
	content, err := m.repo.ReadFile(path)
	if err == nil {
		m.readErr = ""
	}
	shown := err == nil && m.allFiles.shownErr == nil &&
		content == m.allFiles.shownText && m.allFiles.shownPath == path
	if shown {
		return
	}
	var moved [2][]int
	if path == m.allFiles.shownPath {
		moved[render.SideNew] = render.MovedLines(m.allFiles.shownText, content)
	}
	m.allFiles.shownText, m.allFiles.shownPath, m.allFiles.shownErr = content, path, err
	m.keepPlace(p, moved, func() { m.showFile(path, content, err) })
}

func (m *model) showFile(path, content string, err error) {
	p := &m.allFiles.pane
	p.path = path
	m.followComments(m.comments.On(path, ""))
	note := fileNote(err)
	rendered := m.rendered && isMarkdown(path) && m.renderableMarkdown(content)
	if note != "" || err != nil || rendered {
		// The previous file may still be highlighted in the background.
		m.cache.StopHighlighting()
	}
	switch {
	case note != "":
		p.path = ""
		m.setNote(p, note)
	case err != nil:
		// Each change of the files reads the file again. Log each error
		// only once.
		if text := err.Error(); text != m.readErr {
			m.readErr = text
			m.log.Warn("read file failed", "path", path, "err", err)
		}
		text := "could not read this file"
		if why := notFile(m.repo.Root(), path); why == isSubmodule {
			text = why + ": open rexdiff in it to review it"
		}
		p.path = ""
		m.setNote(p, text)
	case rendered:
		m.setMarkdown(p, "", content, nil)
	default:
		p.setDiff(render.File(path, content, m.fileOptions(p.scrollX)))
	}
}
