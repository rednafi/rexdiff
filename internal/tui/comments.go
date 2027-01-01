package tui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
)

func (m *model) openComments() {
	if m.comments.Len() == 0 {
		m.flashNoComments()
		return
	}
	ov := newOverlay(overlayComments, "")
	m.setCommentItems(ov)
	m.openOverlay(ov)
}

func (m *model) setCommentItems(ov *overlay) {
	m.followComments(m.comments.All())
	ov.title = fmt.Sprintf("Comments (%d)", m.comments.Len())
	var items []overlayItem
	for _, c := range m.comments.All() {
		tag := ""
		if c.Stale {
			tag = "stale"
		}
		text, _, _ := strings.Cut(c.Text, "\n")
		items = append(items, overlayItem{
			label:   c.Location(),
			detail:  text,
			tag:     tag,
			comment: c.ID,
		})
	}
	ov.setItems(items)
}

// editCommentMsg edits the comment with this ID once the Files tab can show it.
type editCommentMsg struct{ id int }

func (m *model) updateComments(msg tea.KeyPressMsg) tea.Cmd {
	ov, k := m.overlay, m.keys
	it := ov.curItem()
	switch {
	case key.Matches(msg, k.Comments, k.Cancel):
		m.closeOverlay()
	case key.Matches(msg, overlayKeys.Choose):
		return m.choose()
	case key.Matches(msg, k.Send):
		return m.startSend()
	case key.Matches(msg, k.Copy):
		m.copyComments()
	case key.Matches(msg, k.Edit) && it != nil:
		return m.editSelectedComment()
	case key.Matches(msg, k.Delete) && it != nil:
		m.deleteSelectedComment()
	default:
		m.actionListKey(msg)
	}
	return nil
}

func (m *model) editSelectedComment() tea.Cmd {
	it := m.overlay.curItem()
	if it == nil {
		return nil
	}
	return m.editListedComment(it.comment)
}

// editListedComment edits the comment with this ID from the comment list. It
// does nothing if a send took the comment in the meantime.
func (m *model) editListedComment(id int) tea.Cmd {
	c := m.comments.Find(id)
	if c == nil {
		return nil
	}
	if m.canShow(c) && m.mustListFor(c.Path) && (!c.Anchor.InDiff || indexOfFile(m.changes.files, c.Path) < 0) {
		// Only the Files tab can show the comment. Retry once filesMsg arrives.
		m.setTab(tabAllFiles)
		m.allFiles.listed = false
		m.held = append(m.held, editCommentMsg{id: c.ID})
		return nil
	}
	row := slices.IndexFunc(m.overlay.items, func(it overlayItem) bool { return it.comment == c.ID })
	m.closeOverlay()
	if !m.jumpToComment(c) {
		return nil
	}
	m.navigatorFocused = false
	return m.editComment(c, row)
}

func (m *model) deleteSelectedComment() {
	ov := m.overlay
	it := ov.curItem()
	if it == nil {
		return
	}
	if c := m.comments.Find(it.comment); c != nil {
		m.deleteComment(c)
	}
	if m.comments.Len() == 0 {
		m.closeOverlay()
		return
	}
	m.setCommentItems(ov)
}

func (m *model) commentsHint() (string, []span[uiAction]) {
	k := m.keys
	var l spanLine[uiAction]
	sep := func() { l.add(dimStyle.Render(" · "), nil, false) }
	add := func(text string, fn uiAction) { l.add(dimStyle.Render(text), fn, fn != nil) }
	add(fmt.Sprintf("%s send %d", firstKey(k.Send), m.comments.Len()), func(m *model) tea.Cmd {
		return m.startSend()
	})
	sep()
	add("esc close", func(m *model) tea.Cmd { m.closeOverlay(); return nil })
	sep()
	add(firstKey(k.Copy)+" copy", func(m *model) tea.Cmd {
		m.copyComments()
		return nil
	})
	if it := m.overlay.curItem(); it != nil {
		if c := m.comments.Find(it.comment); c != nil && m.canShow(c) {
			sep()
			add(firstKey(k.Edit)+" edit", (*model).editSelectedComment)
		}
	}
	sep()
	add(firstKey(k.Delete)+" delete", func(m *model) tea.Cmd {
		m.deleteSelectedComment()
		return nil
	})
	sep()
	add("enter jump", (*model).choose)
	return l.b.String(), l.spans
}
