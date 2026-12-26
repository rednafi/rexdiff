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
		m.flash("no comments yet")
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
		c := m.comments.Find(it.comment)
		if c == nil {
			return nil
		}
		inChanges := func(f changedFile) bool { return f.Path == c.Path }
		if m.canShow(c) && !m.allFiles.listed && !slices.ContainsFunc(m.changes.files, inChanges) {
			// Only the Files tab can show the comment. Press the key again
			// when the files are there.
			m.setTab(tabAllFiles)
			m.held = append(m.held, msg)
			return nil
		}
		row := ov.cur
		m.closeOverlay()
		if !m.jumpToComment(c) {
			return nil
		}
		m.navigatorFocused = false
		m.scrollToCursor()
		return m.editComment(c, row)
	case key.Matches(msg, k.Delete) && it != nil:
		if c := m.comments.Find(it.comment); c != nil {
			m.deleteComment(c)
		}
		if m.comments.Len() == 0 {
			m.closeOverlay()
			return nil
		}
		m.setCommentItems(ov)
	default:
		m.actionListKey(msg)
	}
	return nil
}

func (m *model) commentsHint() string {
	k := m.keys
	edit := ""
	if it := m.overlay.curItem(); it != nil {
		if c := m.comments.Find(it.comment); c != nil && m.canShow(c) {
			edit = fmt.Sprintf(" · %s edit", firstKey(k.Edit))
		}
	}
	return fmt.Sprintf("%s send %d · esc close · %s copy%s · %s delete · enter jump",
		firstKey(k.Send), m.comments.Len(), firstKey(k.Copy), edit,
		firstKey(k.Delete))
}
