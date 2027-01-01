package tui

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/rednafi/rexdiff/internal/render"
	"github.com/rednafi/rexdiff/internal/vcs"
)

const (
	scrollStep = 8 // columns
	// navigatorWidthStep is in columns for a side list. For a list above
	// or below, it is a percentage of the body rows, but at least one row.
	navigatorWidthStep = 4
)

// isQuit also takes ctrl+c, unless the settings give it to another action.
func (m *model) isQuit(k tea.KeyPressMsg) bool {
	return key.Matches(k, m.keys.Quit) || m.isCtrlC(k)
}

func (m *model) updateNormal(msg tea.KeyPressMsg) tea.Cmd {
	a := m.keys.action(msg)
	if a == nil {
		if m.isQuit(msg) {
			return m.onQuit()
		}
		return nil
	}
	return m.run(a)
}

func (m *model) run(a *keyAction) tea.Cmd {
	if !a.keepView {
		m.followCursor()
	}
	return a.handle(m)
}

func (m *model) onQuit() tea.Cmd {
	if m.comments.Len() > 0 {
		m.openQuit()
		return nil
	}
	m.canceled = nil
	return tea.Quit
}

// onCancel undoes one thing per press: first the selection, then a
// pending jump to another file, then focus in the file list.
func (m *model) onCancel() tea.Cmd {
	switch p := m.curPane(); {
	case p.selStart >= 0:
		p.selStart = -1
	case m.crossStep != 0:
		m.crossStep = 0
	case m.listFocused():
		m.navigatorFocused = false
	}
	return nil
}

func (m *model) onKeys() tea.Cmd {
	return m.openHelp()
}

func (m *model) onTabChanges() tea.Cmd {
	m.setTab(tabChanges)
	return nil
}

func (m *model) onTabAllFiles() tea.Cmd {
	m.setTab(tabAllFiles)
	return nil
}

func (m *model) onTabPR() tea.Cmd {
	m.setTab(tabPR)
	return nil
}

// onPRTab reports whether the PR tab shows, and then tells the user where a
// key of the scopes works.
func (m *model) onPRTab() bool {
	if m.tab != tabPR {
		return false
	}
	m.flashChangesKey()
	return true
}

func (m *model) flashChangesKey() {
	m.flash("press " + firstKey(m.keys.TabChanges) + " for the changes")
}

func (m *model) pickScope(s Scope) tea.Cmd {
	if m.onPRTab() {
		return nil
	}
	switch {
	case s != m.scope:
		m.setScope(s)
	case m.tab != tabChanges:
		m.setTab(tabChanges)
	default:
		m.flash("already showing " + s.label())
	}
	return nil
}

func (m *model) onScopeUncommitted() tea.Cmd { return m.pickScope(ScopeUncommitted) }

func (m *model) onScopeBranch() tea.Cmd { return m.pickScope(ScopeBranch) }

func (m *model) onScopeLastTurn() tea.Cmd { return m.pickScope(ScopeLastTurn) }

func (m *model) onScopeCommits() tea.Cmd {
	if !m.hasPickedCommits() {
		return m.openCommitPicker()
	}
	return m.pickScope(scopeCommits)
}

func (m *model) onFocus() tea.Cmd {
	switch {
	case m.tab == tabPR:
		m.flash("no file list here")
	case m.navigatorHidden:
		m.navigatorHidden = false
		m.rerender()
		m.navigatorFocused = m.navigatorDrawn()
		m.flashIfNoRoom()
	case !m.navigatorDrawn():
		m.flashIfNoRoom()
	case !m.navigatorFocused && len(m.curNavigator().rows) == 0:
		m.flash("no files here")
	default:
		m.navigatorFocused = !m.navigatorFocused
	}
	return nil
}

func (m *model) flashIfNoRoom() {
	if !m.navigatorDrawn() {
		m.flash("no room for the file list")
	}
}

// onEnter opens or closes a directory in the file list, goes from a file
// to its code, or expands a collapsed diff fold in the code pane.
func (m *model) onEnter() tea.Cmd {
	if !m.listFocused() {
		if m.cursorOnFold() {
			p := m.curPane()
			m.expandFold(p.rows[p.cur].Fold)
		}
		return nil
	}
	if dir, ok := m.curNavigator().curDir(); ok {
		m.setDirExpanded(!dir.Expanded)
	} else {
		m.navigatorFocused = false
	}
	return nil
}

func (m *model) step(d int) tea.Cmd {
	if m.listFocused() {
		m.stepNavigatorRow(d)
	} else {
		m.moveCur(d)
	}
	return nil
}

func (m *model) onDown() tea.Cmd { return m.step(1) }

func (m *model) onUp() tea.Cmd { return m.step(-1) }

func (m *model) onTop() tea.Cmd { return m.jumpEnd(-1) }

func (m *model) onBottom() tea.Cmd { return m.jumpEnd(1) }

// jumpEnd goes to the first row if d is -1, and to the last if d is 1.
func (m *model) jumpEnd(d int) tea.Cmd {
	if m.listFocused() {
		m.stepNavigatorRow(d * len(m.curNavigator().rows))
		return nil
	}
	p := m.curPane()
	if m.tab == tabPR {
		m.moveCur(d * p.count())
		return nil
	}
	p.cur = 0
	if d > 0 {
		p.cur = p.lineStart(p.last())
	}
	return nil
}

func (m *model) onPageDown() tea.Cmd { return m.step(m.pageRows()) }

func (m *model) onPageUp() tea.Cmd { return m.step(-m.pageRows()) }

func (m *model) onHalfDown() tea.Cmd { return m.step(max(m.pageRows()/2, 1)) }

func (m *model) onHalfUp() tea.Cmd { return m.step(-max(m.pageRows()/2, 1)) }

func (m *model) pageRows() int {
	if m.listFocused() {
		return max(m.navigatorRows()-1, 1) // without the title
	}
	return max(m.mainHeight(), 1)
}

// moveCur moves the cursor by d rows. A move down always leaves the
// cursor line. The cursor stays on the first row of a wrapped line. So a
// line taller than the screen scrolls until its end or start shows. A move
// up onto such a line shows its end. On the PR tab, which has no cursor, the
// text moves.
func (m *model) moveCur(d int) {
	p := m.curPane()
	if m.tab == tabPR {
		p.top = max(p.top+d, 0) // scrollToCursor stops it at the last page
		return
	}
	h := max(m.mainHeight(), 1)
	first, last := p.lineStart(p.cur), p.lineEnd(p.cur)
	if end := last - h + 1; end > first { // the top row that shows the end of the line
		top := clamp(p.top, first, end)
		if d > 0 && top < end || d < 0 && top > first {
			p.top, p.following = clamp(top+d, first, end), false
			return
		}
	}
	to := clamp(p.cur+d, 0, p.last())
	if d > 0 {
		if last == p.last() {
			p.following = p.top <= first
			return
		}
		to = max(to, last+1)
	}
	p.cur, p.following = to, true
	if first, last := p.lineStart(to), p.lineEnd(to); d < 0 && last-first+1 > h {
		p.cur, p.top, p.following = first, last-h+1, false
	}
}

func (m *model) onNextHunk() tea.Cmd {
	m.stepHunk(1)
	return nil
}

func (m *model) onPrevHunk() tea.Cmd {
	m.stepHunk(-1)
	return nil
}

func (m *model) onNextFile() tea.Cmd {
	m.stepFile(1)
	return nil
}

func (m *model) onPrevFile() tea.Cmd {
	m.stepFile(-1)
	return nil
}

func (m *model) onExpand() tea.Cmd {
	p := m.curPane()
	switch {
	case m.cursorOnDir():
		m.setDirExpanded(true)
	case m.notInCode():
	case m.cursorOnFold():
		m.expandFold(p.rows[p.cur].Fold)
	case m.tab == tabPR:
		m.setAllDetails(true)
	default:
		m.scrollSidewaysKey(scrollStep)
	}
	return nil
}

func (m *model) onCollapse() tea.Cmd {
	switch {
	case m.cursorOnDir():
		m.setDirExpanded(false)
	case m.notInCode():
	case m.canCollapseFold():
		m.collapseFold()
	case m.tab == tabPR:
		m.setAllDetails(false)
	default:
		m.scrollSidewaysKey(-scrollStep)
	}
	return nil
}

// scrollSidewaysKey is scrollSideways for a key, which must not be silent.
func (m *model) scrollSidewaysKey(d int) {
	before := m.curPane().scrollX
	switch {
	case m.scrollSideways(d):
		if m.curPane().scrollX == before {
			m.flash("no more code to scroll to")
		}
	case m.curPane().diff == nil:
		m.flash("no code to scroll here")
	default:
		m.flash("press " + firstKey(m.keys.Wrap) + " to turn off wrap and scroll sideways")
	}
}

// scrollSideways reports false if the pane cannot scroll sideways.
func (m *model) scrollSideways(d int) bool {
	p := m.curPane()
	if m.wrap || p.diff == nil {
		return false
	}
	p.scrollX = clamp(p.scrollX+d, 0, p.diff.ScrollEnd())
	m.rerender()
	return true
}

// onWrap does nothing outside a diff, because rendered Markdown does its
// own wrapping.
func (m *model) onWrap() tea.Cmd {
	if m.curPane().diff == nil {
		m.flash("no code to wrap here")
		return nil
	}
	m.wrap = !m.wrap
	m.changes.pane.scrollX, m.allFiles.pane.scrollX = 0, 0
	m.rerender()
	// If each line fits, the screen looks the same.
	if m.wrap {
		m.flash("wrap on")
	} else {
		m.flash("wrap off")
	}
	return nil
}

func (m *model) onSelect() tea.Cmd {
	p := m.curPane()
	switch {
	case p.selStart >= 0:
		p.selStart = -1
	case m.notInCode():
	case m.targetAt(p.cur, render.SideNew) != nil:
		p.selStart = p.cur
	default:
		m.flash("no line to select here")
	}
	return nil
}

func (m *model) onComment() tea.Cmd {
	if m.notInCode() {
		return nil
	}
	return m.openComment(render.SideNew)
}

func (m *model) flashSelection() {
	m.flash(firstKey(m.keys.Cancel) + " clears the selection first")
}

// notInCode reports whether the file list has the focus, and then tells
// the user how to get to the code.
func (m *model) notInCode() bool {
	if !m.listFocused() {
		return false
	}
	m.flash("press " + firstKey(m.keys.Focus) + " to go to the code")
	return true
}

func (m *model) onDelete() tea.Cmd {
	if m.notInCode() {
		return nil
	}
	c := m.curComment()
	if c == nil {
		m.flash("no comment here")
		return nil
	}
	m.deleteComment(c)
	return nil
}

func (m *model) onNextComment() tea.Cmd {
	m.stepComment(1)
	return nil
}

func (m *model) onPrevComment() tea.Cmd {
	m.stepComment(-1)
	return nil
}

func (m *model) onComments() tea.Cmd {
	m.openComments()
	return nil
}

func (m *model) onCopy() tea.Cmd {
	m.copyComments()
	return nil
}

func (m *model) onSearch() tea.Cmd {
	m.openSearch()
	return nil
}

func (m *model) onGotoLine() tea.Cmd {
	ov := newOverlay(overlayGotoLine, "go to line (1 first, $ last)")
	ov.input.Placeholder = "line number or $"
	m.openOverlay(ov)
	return nil
}

func (m *model) onRendered() tea.Cmd {
	src, ok := m.markdownSource()
	switch {
	case !ok:
		m.flash("no Markdown to render here")
		return nil
	case !m.rendered && m.rendersNothing(src):
		m.flash("nothing here renders")
		return nil
	}
	p := m.curPane()
	at := m.targetAt(p.cur, render.SideNew)
	m.rendered = !m.rendered
	m.rerender()
	if at != nil && m.tab == tabChanges { // the source can fold the line
		m.expandFoldAt(at.side, at.line)
		jumpToLine(p, at.side, at.line)
	}
	return nil
}

func (m *model) onSplit() tea.Cmd {
	shown := m.splitShown()
	switch {
	case m.canSplit():
		m.split = !shown
		m.rerender()
	case m.splitAllowed() && m.w-gutter >= minSplitWidth: // the file list beside the code takes the room
		m.flash("too narrow for split: press " + firstKey(m.keys.NavigatorHide) + " to hide the file list")
	case m.splitAllowed():
		m.flash("too narrow for split")
	default:
		m.flash("no two sides to show here")
	}
	return nil
}

// needNavigator reports whether the file list shows, and tells the user if
// it does not. A key must not change a list that the user cannot see.
func (m *model) needNavigator() bool {
	switch {
	case m.tab == tabPR:
		m.flash("no file list here")
	case m.navigatorHidden:
		m.flash("press " + firstKey(m.keys.NavigatorHide) + " to show the file list")
	}
	return m.navigatorShown()
}

func (m *model) onNavigatorPosition() tea.Cmd {
	if !m.needNavigator() {
		return nil
	}
	for range positions {
		m.navigatorPosition = m.navigatorPosition.next()
		if m.navigatorDrawn() {
			break
		}
	}
	m.rerender()
	m.flashIfNoRoom()
	return nil
}

func (m *model) onNavigatorHide() tea.Cmd {
	if m.tab == tabPR {
		m.flash("no file list here")
		return nil
	}
	m.navigatorHidden = !m.navigatorHidden
	if m.navigatorHidden {
		m.navigatorFocused = false
	}
	m.rerender()
	if !m.navigatorHidden {
		m.flashIfNoRoom()
	}
	return nil
}

func (m *model) onNavigatorGrow() tea.Cmd {
	m.stepNavigatorSize(1)
	return nil
}

func (m *model) onNavigatorShrink() tea.Cmd {
	m.stepNavigatorSize(-1)
	return nil
}

func (m *model) onUpdate() tea.Cmd {
	if m.release == nil {
		m.flash("no new version to install")
		return nil
	}
	return m.startUpdate()
}

func (m *model) stepNavigatorSize(d int) {
	if !m.needNavigator() {
		return
	}
	if !m.navigatorDrawn() {
		m.flashIfNoRoom()
		return
	}
	step := navigatorWidthStep
	if m.navigatorPosition.stacked() {
		step = max(m.bodyHeight()*navigatorWidthStep/100, 1)
	}
	before, width, pct := m.navigatorSize(), m.navigatorWidthSet, m.navigatorPct
	m.resizeNavigator(before + d*step)
	if m.navigatorSize() != before {
		return
	}
	// Keep the size that the user set, for a larger terminal.
	m.navigatorWidthSet, m.navigatorPct = width, pct
	if d > 0 {
		m.flash("the file list cannot get larger")
	} else {
		m.flash("the file list cannot get smaller")
	}
}

// resizeNavigator takes a size as [model.navigatorSize] gives it.
func (m *model) resizeNavigator(size int) {
	if m.navigatorPosition.stacked() {
		h := m.bodyHeight()
		pct := (size*100 + h - 1) / h // rounded up, because shareOf rounds down
		m.navigatorPct = clamp(pct, minNavigatorPct, maxNavigatorStackPct)
	} else {
		m.navigatorWidthSet = m.clampNavigatorWidth(size)
	}
	m.rerender()
}

func (m *model) onOpenPR() tea.Cmd {
	pr := m.pr.pr
	if pr == nil || pr.URL == "" {
		m.flash("no PR to open")
		return nil
	}
	kind := "PR"
	if pr.Forge == vcs.ForgeGitLab {
		kind = "MR"
	}
	return m.openURL(pr.URL, kind)
}

func (m *model) openURL(url, what string) tea.Cmd {
	wait, err := urlOpenerCmd(m.ctx, m.env, m.cfg, url)
	if err != nil {
		m.flash("open failed: " + err.Error())
		return nil
	}
	m.flash("opened " + what + " in browser")
	return wait
}

func (m *model) onRefresh() tea.Cmd {
	m.flash("refreshing")
	m.requestReload()
	if m.tab == tabAllFiles {
		m.reloadAllFiles()
	}
	if m.tab != tabPR {
		return nil
	}
	cmd := m.requestPR(true)
	m.renderPR()
	return cmd
}

func (m *model) setTab(t tab) {
	m.tab, m.waitingMatch, m.allFiles.jump = t, nil, nil
	m.drag = dragState{}
	if t == tabPR {
		m.closeFind()
	}
	if t != tabAllFiles {
		// No other tab shows the file that the Files tab highlights.
		m.cache.StopHighlighting()
	}
	switch t {
	case tabAllFiles:
		if m.allFiles.entries == nil || m.allFilesPending {
			m.reloadAllFiles()
		}
	case tabChanges:
		m.requestReloadIfChanged()
	}
	// The layout, wrapping or terminal colors may have changed while
	// another tab was shown.
	m.rerender()
}

func (m *model) setScope(s Scope) {
	m.tab, m.scope, m.shownTrees = tabChanges, s, ""
	m.shownScope = "" // the changes are those of another scope until the reload ends
	m.cache.StopHighlighting()
	m.requestReload()
	m.changes.pane.selStart = -1
	m.crossStep = 0
	m.drag = dragState{}
}

func (m *model) curFileIndex() int {
	if m.tab == tabAllFiles {
		return m.allFiles.cur
	}
	return m.changes.cur
}

func (m *model) setCurFile(i int) {
	m.followCursor()
	if t := m.curNavigator(); t != nil {
		if r := t.rowOf(i); r >= 0 {
			t.cur = r
		}
	}
	m.crossStep = 0
	switch m.tab {
	case tabChanges:
		if i < 0 || i >= len(m.changes.files) {
			return
		}
		m.changes.cur = i
		m.changes.pane.reset()
		m.renderChanges()
	case tabAllFiles:
		if i < 0 || i >= len(m.allFiles.entries) {
			return
		}
		m.allFiles.cur = i
		m.allFiles.pane.reset()
		m.renderAllFiles()
	}
	m.drag = dragState{}
}
