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

func (m *model) mainTitle() string {
	line, _ := m.mainTitleLine()
	return line
}

func (m *model) mainTitleLine() (string, []span[uiAction]) {
	var name, stat string
	switch m.tab {
	case tabChanges:
		if m.scopeLoads() {
			return "", nil
		}
		if f := m.curChangedFile(); f != nil {
			name = f.Path
			if f.OldPath != "" {
				name = f.OldPath + " → " + f.Path
			}
			stat = f.stat()
		}
	case tabAllFiles:
		// The pane has no path for a binary file, but the title names it.
		if e := m.curEntry(); e != nil {
			name = e.Path
		}
	}
	if name == "" {
		if m.navigatorHidden && m.tab != tabPR {
			w := m.mainWidth()
			const label = "files ▸"
			if pad := w - ansi.StringWidth(label) - 1; pad >= 1 {
				var l spanLine[uiAction]
				l.add(strings.Repeat(" ", pad), nil, false)
				l.add(dimStyle.Render(label), (*model).onNavigatorHide, true)
				return l.b.String(), l.spans
			}
		}
		return "", nil
	}
	if src, ok := m.markdownSource(); ok && m.rendered && !m.renderableMarkdown(src) {
		stat = strings.TrimSpace(stat + "  " + dimStyle.Render(render.NoteFileTooBig))
	}
	w := m.mainWidth()
	room := max(w-ansi.StringWidth(stat)-3, 1)
	var l spanLine[uiAction]
	l.add(" ", nil, false)
	l.add(titleStyle.Render(cutStart(name, room)), func(m *model) tea.Cmd {
		m.navigatorFocused = false
		return nil
	}, true)
	l.add("  "+stat, nil, false)

	// Quiet view toggles strictly in spare space (never truncating the path).
	naturalW := 1 + ansi.StringWidth(termtext.Quote(name)) + 2 + ansi.StringWidth(stat)
	spare := w - naturalW - 3
	if spare >= 4 && m.tab != tabPR {
		type chip struct {
			text   string
			active bool
			fn     uiAction
		}
		var cand []chip
		if m.navigatorHidden {
			cand = append(cand, chip{"files ▸", false, (*model).onNavigatorHide})
		}
		if _, ok := m.markdownSource(); ok {
			cand = append(cand, chip{"md", m.rendered, (*model).onRendered})
		}
		if m.canSplit() {
			cand = append(cand, chip{"split", m.splitShown(), (*model).onSplit})
		}
		if m.curPane().diff != nil {
			cand = append(cand, chip{"wrap", m.wrap, (*model).onWrap})
		}
		searchLabel := "search"
		if k := firstKey(m.keys.Search); k != "" {
			searchLabel = k + " search"
		}
		cand = append(cand, chip{searchLabel, false, (*model).onSearch})

		var kept []chip
		used := 0
		for _, c := range cand {
			cw := ansi.StringWidth(c.text)
			gap := 0
			if len(kept) > 0 {
				gap = 2
			}
			if used+gap+cw <= spare {
				kept = append(kept, c)
				used += gap + cw
			}
		}
		if len(kept) > 0 {
			if pad := w - l.x - used - 1; pad >= 2 {
				l.add(strings.Repeat(" ", pad), nil, false)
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
		}
	}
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
		draw = m.renderPR
	}
	p := m.curPane()
	m.keepPlace(p, [2][]int{}, draw)
	if m.draft != nil && m.draft.Side == review.SideOld { // the comment box stays below its line
		if i := p.rowOf(render.SideOld, m.draft.End); i >= 0 {
			p.cur = i
		}
	}
}

func (m *model) sizeCommentInput() { m.commentInput.SetWidth(max(m.mainWidth()-8, 20)) }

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
)

func fileNote(err error) string {
	switch {
	case errors.Is(err, vcs.ErrBinary):
		return noteBinary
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
		if o := m.expandedFolds[f.Path]; o != nil && o.Old != f.oldHash {
			delete(m.expandedFolds, f.Path)
		}
		o := m.diffOptions(p.scrollX)
		comments := m.commentsOn(tabChanges, f.Path)
		o.Expanded = func(fold render.Fold) bool { return m.foldExpanded(f.Path, comments, fold) }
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
