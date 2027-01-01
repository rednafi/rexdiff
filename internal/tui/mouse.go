package tui

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/render"
)

// clickWaits reports whether a click waits for what loads. One on a tab leaves the
// load, and drops the keys that wait for it. One on the code does nothing, because
// other code comes.
func (m *model) clickWaits(mouse tea.Mouse) bool {
	if !m.waiting() || m.overlay != nil {
		return false
	}
	_, spans := m.header()
	if a, ok := hitSpan(spans, mouse.X); ok && mouse.Y == 0 && a >= headerTabChanges && a <= headerTabPR {
		m.held = nil
		return false
	}
	x, y := mouse.X-m.mainX(), mouse.Y-m.mainY()
	return x < 0 || x >= m.mainWidth() || y < 0 || y >= m.mainHeight()
}

func (m *model) onClick(mouse tea.Mouse) tea.Cmd {
	if mouse.Button != tea.MouseLeft {
		return nil
	}
	m.drag = dragState{}
	// A fast second click is for what the first one hit, and not for what came
	// under the mouse when a list closed or moved.
	if c := &m.shifted; c.x == mouse.X && c.y == mouse.Y && time.Since(c.at) < clickInterval {
		c.at = time.Now()
		return nil
	}
	ov, hidden, position := m.overlay, m.navigatorHidden, m.navigatorPosition
	defer func() {
		if ov != nil && m.overlay != ov || m.navigatorHidden != hidden || m.navigatorPosition != position {
			m.shifted, m.click = clickState{at: time.Now(), x: mouse.X, y: mouse.Y}, clickState{}
		}
	}()
	if m.overlay != nil {
		m.crossStep = 0
		return m.clickOverlay(mouse)
	}
	if y := mouse.Y - bodyY - m.shownBodyHeight(); y >= 0 {
		// Hit-test the currently rendered footer before clearing crossStep so
		// clicking an armed "] next file" / "[ prev file" hits its span.
		var fn uiAction
		if y == len(m.noticeLines()) && mouse.X > 0 {
			line, spans := m.footerLine(m.shownHits())
			if s, ok := spanAt(spans, mouse.X-1); ok && s.val != nil {
				if m.hintMoved(mouse.X, ansi.Strip(ansi.Cut(line, s.x0, s.x1))) {
					return nil
				}
				fn = s.val
			}
		}
		m.crossStep = 0
		if fn == nil {
			return nil
		}
		if m.mode != modeNormal {
			m.followCursor()
			return fn(m)
		}
		p, cur := m.curPane(), m.curPane().cur
		cmd := fn(m)
		if p.cur != cur {
			m.followCursor()
		}
		return cmd
	}
	m.crossStep = 0
	if m.mode == modeComment {
		return nil
	}
	if mouse.Y == 0 {
		_, spans := m.header()
		if a, ok := hitSpan(spans, mouse.X); ok {
			return m.clickHeader(a)
		}
		return nil
	}
	// Time the next click from the end of this one, so that a slow copy
	// does not break a triple click.
	defer func() { m.click.at = time.Now() }()
	if m.inSep(mouse.X, mouse.Y) {
		m.drag = dragState{sep: true}
		return nil
	}
	if m.inNavigator(mouse.X, mouse.Y) {
		y := mouse.Y - m.navigatorY()
		if y == 0 {
			_, spans := m.navigatorHeader(m.navigatorWidth())
			if fn, ok := hitSpan(spans, mouse.X-m.navigatorX()); ok && fn != nil {
				return fn(m)
			}
		}
		// Find keeps the keys, and an empty list has no row for them.
		m.navigatorFocused = m.mode != modeFind && len(m.curNavigator().rows) > 0
		m.followCursor()
		if y == 0 {
			return nil
		}
		r := m.navigatorStart(m.navigatorRows()) + y - 1
		if m.countClick(mouse) >= 2 {
			m.copyWithCount(m.navigatorRowPath(r))
		} else {
			m.clickNavigatorRow(r)
		}
		return nil
	}
	if m.tab != tabPR && mouse.Y == m.mainY()-1 && mouse.X >= m.mainX() && mouse.X < m.mainX()+m.mainWidth() {
		_, spans := m.mainTitleLine()
		if fn, ok := hitSpan(spans, mouse.X-m.mainX()); ok && fn != nil {
			titlePath := m.curTitlePath()
			if m.countClick(mouse) >= 2 && titlePath != "" && mouse.X-m.mainX() < spans[0].x1 {
				m.copyWithCount(titlePath)
				return nil
			}
			return fn(m)
		}
		m.navigatorFocused = false
		return nil
	}
	cmd := m.clickMain(mouse)
	m.followCursor()
	return cmd
}

// curTitlePath is the path in the title, or "". The pane has no path for a binary
// file, but the title names it.
func (m *model) curTitlePath() string {
	switch f, e := m.curChangedFile(), m.curEntry(); {
	case m.tab == tabChanges && f != nil && !m.scopeLoads():
		return f.Path
	case m.tab == tabAllFiles && e != nil:
		return e.Path
	}
	return ""
}

func (m *model) clickMain(mouse tea.Mouse) tea.Cmd {
	h := m.mainHeight()
	y := mouse.Y - m.mainY()
	if y < 0 || y >= h || mouse.X < m.mainX() || mouse.X >= m.mainX()+m.mainWidth() {
		return nil
	}
	m.navigatorFocused = false
	_, rowAt, commentAt := m.mainLines(h, nil)
	if y >= len(rowAt) {
		return nil
	}
	p := m.curPane()
	if c := commentAt[y]; c != nil {
		p.selStart = -1
		return m.editComment(c, -1)
	}
	if rowAt[y] < 0 {
		return nil
	}
	x := mouse.X - m.mainX() - gutter
	if n := m.countClick(mouse); n >= 2 {
		if text := m.clickText(rowAt[y], x, n); text != "" {
			m.copyWithCount(text)
			return nil
		}
	}
	link := ""
	if p.diff == nil { // rendered Markdown or the PR tab
		link = linkAt(p.line(rowAt[y]), x)
	} else if line, char, ok := m.textAt(rowAt[y], x); ok {
		link = urlAt(line, char)
	}
	if !isWebURL(link) {
		link = ""
	}
	if line, ok := m.pr.summaries[rowAt[y]]; ok && m.tab == tabPR && link == "" {
		m.click = clickState{} // the next click closes it again
		m.toggleDetails(line)
		return nil
	}
	p.cur, p.selStart = p.lineStart(rowAt[y]), -1
	if m.cursorOnFold() {
		m.expandFold(p.rows[p.cur].Fold)
		m.click = clickState{} // the next click is on another row
		return nil
	}
	side, onGutter := p.side(x)
	m.drag = dragState{
		active: true,
		gutter: onGutter,
		prefer: side,
		startY: rowAt[y],
		startX: x,
		endY:   rowAt[y],
		endX:   x,
		link:   link,
	}
	return nil
}

func linkAt(line string, x int) string {
	w := ansi.StringWidth(line)
	if x < 0 || x >= w {
		return ""
	}
	buf := uv.NewScreenBuffer(w, 1)
	uv.NewStyledString(line).Draw(buf, buf.Bounds())
	return buf.CellAt(x, 0).Link.URL
}

var urlPattern = regexp.MustCompile("(?i)https?://[^\\s\"'`<>\\\\]+")

// urlAt returns the URL at a rune of a source line, or "".
func urlAt(line string, char int) string {
	for _, at := range urlPattern.FindAllStringIndex(line, -1) {
		url := trimURL(line[at[0]:at[1]])
		start := utf8.RuneCountInString(line[:at[0]])
		if char >= start && char < start+utf8.RuneCountInString(url) {
			return url
		}
	}
	return ""
}

// trimURL cuts the punctuation of the text around a URL. A URL can end in
// a bracket that it opens.
func trimURL(url string) string {
	for {
		cut := strings.TrimRight(url, ".,:;!?]}")
		if strings.Count(cut, ")") > strings.Count(cut, "(") {
			cut = strings.TrimSuffix(cut, ")")
		}
		if cut == url {
			return url
		}
		url = cut
	}
}

func (m *model) inNavigator(x, y int) bool {
	lw, ly := m.navigatorWidth(), m.navigatorY()
	return lw > 0 && x >= m.navigatorX() && x < m.navigatorX()+lw && y >= ly && y < ly+m.navigatorRows()
}

func (m *model) inSep(x, y int) bool {
	switch {
	case !m.navigatorDrawn() || y < bodyY || y >= bodyY+m.shownBodyHeight():
		return false
	case m.navigatorPosition.stacked():
		return y == m.ruleY()
	}
	return x >= m.sepX() && x < m.sepX()+sepWidth
}

// dragSep puts the "│" of the separator at column x, or its "─" at line y.
func (m *model) dragSep(x, y int) {
	if !m.navigatorDrawn() { // z can hide the list during the drag
		return
	}
	switch m.navigatorPosition {
	case positionRight:
		m.resizeNavigator(m.w - 1 - x)
	case positionLeft:
		m.resizeNavigator(x - (sepWidth - 1))
	case positionBottom:
		m.resizeNavigator(bodyY + m.bodyHeight() - y)
	case positionTop:
		m.resizeNavigator(y - bodyY + 1)
	}
}

func (m *model) onDrag(mouse tea.Mouse) {
	if mouse.Button != tea.MouseLeft {
		return
	}
	if m.drag.sep {
		m.dragSep(mouse.X, mouse.Y)
		return
	}
	if m.drag.overlayScroll && m.overlay != nil {
		m.dragOverlayScroll(mouse.Y)
		return
	}
	if !m.drag.active {
		return
	}
	p := m.curPane()
	h := m.mainHeight()
	y := mouse.Y - m.mainY()
	switch {
	case y < 0:
		p.top, y = max(p.top-1, 0), 0
	case y >= h:
		p.top = min(p.top+1, m.maxMainTop(m.placedComments(), h))
	}
	_, rowAt, _ := m.mainLines(h, nil)
	for yy := min(y, len(rowAt)-1); yy >= 0; yy-- {
		if rowAt[yy] >= 0 {
			p.cur = rowAt[yy]
			break
		}
	}
	m.drag.endY, m.drag.endX = p.cur, mouse.X-m.mainX()-gutter
	p.cur = p.lineStart(p.cur)
	m.drag.moved = p.cur != p.lineStart(m.drag.startY)
	if m.drag.moved || m.drag.endX != m.drag.startX {
		m.click = clickState{} // a drag does not count as a click
	}
}

// hintClick is the last click that ran a hint of the bottom line.
type hintClick struct {
	at    time.Time
	x     int
	hint  string
	flash string // the message beside the hints at that time, or ""
}

// hintSettle is how long a click in the same place can still be for the hint
// that was there before a message came or went.
const hintSettle = time.Second

// hintMoved reports whether a click at column x repeats the last one, but a
// leading footer change has put hint there in the meantime. If not, the
// click counts as the last one.
func (m *model) hintMoved(x int, hint string) bool {
	last, now := &m.hintClick, time.Now()
	lead, _ := m.footerBadge(m.footerWidth())
	recent := min(now.Sub(last.at), now.Sub(m.flashMoved)) < hintSettle
	if recent && x == last.x && hint != last.hint && lead != last.flash {
		last.at = now // more fast clicks are not for hint either
		return true
	}
	*last = hintClick{at: now, x: x, hint: hint, flash: lead}
	return false
}

const clickInterval = 400 * time.Millisecond

const maxClicks = 3

type clickState struct {
	at   time.Time
	x, y int
	n    int
}

func (m *model) countClick(mouse tea.Mouse) int {
	c, now := m.click, time.Now()
	n := 1
	if c.n > 0 && c.x == mouse.X && c.y == mouse.Y && now.Sub(c.at) < clickInterval {
		n = min(c.n+1, maxClicks)
	}
	m.click = clickState{at: now, x: mouse.X, y: mouse.Y, n: n}
	return n
}

func (m *model) navigatorRowPath(r int) string {
	t := m.curNavigator()
	if t == nil || r < 0 || r >= len(t.rows) {
		return ""
	}
	if row := t.rows[r]; row.File >= 0 {
		return t.entries[row.File].Path
	}
	return t.rows[r].Dir
}

// clickText returns the word under x for a double click, and the source
// line for a triple click.
func (m *model) clickText(i, x, n int) string {
	line, char, ok := m.textAt(i, x)
	if !ok || n >= maxClicks {
		return line
	}
	runes := []rune(line)
	isWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }
	if char >= len(runes) || !isWord(runes[char]) {
		return ""
	}
	s, e := char, char+1
	for s > 0 && isWord(runes[s-1]) {
		s--
	}
	for e < len(runes) && isWord(runes[e]) {
		e++
	}
	return string(runes[s:e])
}

// textAt returns the text as shown on screen for a pane without a render.
func (m *model) textAt(i, x int) (line string, char int, ok bool) {
	p := m.curPane()
	if i < 0 || i >= p.count() {
		return "", 0, false
	}
	if p.diff == nil {
		line = p.shownText(i)
		for rest := line; rest != ""; {
			// A sum of the widths of the runes is wrong for an emoji of
			// more than one rune.
			cluster, w := ansi.FirstGraphemeCluster(rest, ansi.GraphemeWidth)
			if x -= w; x < 0 {
				break
			}
			char += utf8.RuneCountInString(cluster)
			rest = rest[len(cluster):]
		}
		return line, char, true
	}
	side, n, char, ok := p.diff.Cell(i, x)
	if !ok {
		return "", 0, false
	}
	if lines := render.SplitLines(m.contentFor(p.path, side)); n <= len(lines) {
		return lines[n-1], char, true
	}
	return "", 0, false
}

// shownText is line i as text, without the bar that marks a changed block of
// Markdown.
func (p *pane) shownText(i int) string {
	line := strings.TrimRight(ansi.Strip(p.line(i)), " ")
	if text, ok := strings.CutPrefix(line, "▎"); ok && p.srcRows != nil {
		line = " " + text
	}
	return line
}

func (m *model) copyWithCount(text string) {
	if text != "" {
		m.copyText(text, "copied "+plural(utf8.RuneCountInString(text), "char"), nil)
	}
}

func (m *model) onMouseUp(mouse tea.Mouse) tea.Cmd {
	if mouse.Button != tea.MouseLeft && mouse.Button != tea.MouseNone { // old terminals do not name it
		return nil
	}
	d := m.drag
	m.drag = dragState{}
	if d.active && d.link != "" && m.click.n > 0 && m.click.x == mouse.X && m.click.y == mouse.Y {
		return m.openURL(d.link, "link")
	}
	p := m.curPane()
	// A reload during the drag can leave the pane shorter than the
	// starting row.
	if !d.active || d.startY >= len(p.rows) {
		return nil
	}
	if d.gutter {
		if d.moved {
			p.selStart = p.lineStart(d.startY)
		}
		return m.openComment(d.prefer)
	}
	m.copyWithCount(m.dragText(d))
	return nil
}

// dragChar returns the rune at an end of a drag, on the side where the drag
// started. In the blank space after a wrapped row, it returns the rune after the
// row, and past is true.
func (m *model) dragChar(y, x int, side render.Side) (char int, past bool) {
	p := m.curPane()
	if m.splitShown() {
		step := 1 // to the new side, which is at the right
		if side == render.SideOld {
			step = -1
		}
		for at, _ := p.side(x); at != side; at, _ = p.side(x) {
			x += step
		}
	}
	line, char, onCode := m.textAt(y, x)
	if onCode && p.diff != nil && p.cont(y+1) && char == utf8.RuneCountInString(line) {
		onSide, _, _, _ := p.diff.Cell(y, x) // in the unified view, the row tells the side
		return p.diff.RowEnd(y, onSide), true
	}
	return char, false
}

// dragText includes the runes at both ends. A drag that ends on its start
// rune is a click and returns "".
func (m *model) dragText(d dragState) string {
	p := m.curPane()
	a, b := d.startY, d.endY // rendered Markdown copies the text as shown on screen
	if p.srcRows == nil {
		a, b = p.lineStart(a), p.lineStart(b)
	}
	ca, pastA := m.dragChar(d.startY, d.startX, d.prefer)
	cb, pastB := m.dragChar(d.endY, d.endX, d.prefer)
	if a > b || a == b && ca > cb {
		a, b, ca, cb, pastB = b, a, cb, ca, pastA
	}
	if pastB {
		cb-- // the last rune of the row
	}
	// A reload during the drag can leave the pane shorter than the drag.
	if a == b && ca == cb || b >= p.count() {
		return ""
	}
	var lines []string
	if p.srcRows != nil {
		for i := a; i <= b; i++ {
			lines = append(lines, p.shownText(i))
		}
	} else {
		lines = m.sourceLines(a, p.lineEnd(b), d.prefer)
	}
	if len(lines) == 0 {
		return ""
	}
	if p.diff != nil && p.rows[b].Kind == render.KindHunk {
		cb = math.MaxInt - 1 // a fold has no runes, so take its lines whole
	}
	last := []rune(lines[len(lines)-1])
	cb = min(cb, len(last))
	end, _ := ansi.FirstGraphemeCluster(string(last[cb:]), ansi.GraphemeWidth)
	lines[len(lines)-1] = string(last[:cb]) + end
	first := []rune(lines[0])
	lines[0] = string(first[min(ca, len(first)):])
	return strings.Join(lines, "\n")
}

// sourceLines includes the hidden lines of a fold. A note has no source
// lines, so it gives its text.
func (m *model) sourceLines(lo, hi int, prefer render.Side) []string {
	p := m.curPane()
	var out []string
	var src [2][]string
	for i := lo; i <= hi; i++ {
		if p.cont(i) {
			continue
		}
		if p.diff == nil {
			out = append(out, strings.TrimRight(ansi.Strip(p.line(i)), " "))
			continue
		}
		fold := p.rows[i].Fold
		side, line, n := prefer, foldStart(fold, prefer), fold.Lines
		if target := m.targetAt(i, prefer); target != nil {
			side, line, n = target.side, target.line, 1
		}
		if n == 0 {
			continue
		}
		if src[side] == nil {
			src[side] = render.SplitLines(m.contentFor(p.path, side))
		}
		end := min(line-1+n, len(src[side]))
		out = append(out, src[side][min(line-1, end):end]...)
	}
	return out
}

const wheelStep = 3

func (m *model) onWheel(mouse tea.Mouse) {
	if m.waiting() && m.overlay == nil {
		return // the rows on the way are others
	}
	var d, dx int
	switch mouse.Button {
	case tea.MouseWheelDown:
		d = 1
	case tea.MouseWheelUp:
		d = -1
	case tea.MouseWheelRight:
		dx = 1
	case tea.MouseWheelLeft:
		dx = -1
	default:
		return
	}
	if mouse.Mod.Contains(tea.ModShift) && dx == 0 {
		dx = d
	}
	if y := mouse.Y - bodyY; m.overlay == nil && (y < 0 || y >= m.shownBodyHeight()) {
		return
	}
	m.click = clickState{} // the next click is on another row
	sideways := dx != 0 && m.overlay == nil && !m.inNavigator(mouse.X, mouse.Y)
	if sideways && m.scrollSideways(dx*scrollStep) {
		return
	}
	if d == 0 {
		return
	}
	if ov := m.overlay; ov != nil {
		box, x, y, _ := m.overlayBox()
		if mouse.X < x || mouse.X >= x+lipgloss.Width(box) || mouse.Y < y || mouse.Y >= y+lipgloss.Height(box) {
			return
		}
		if pv := ov.search.preview; pv != nil && mouse.Y >= y+ov.search.previewY {
			pv.scroll(wheelStep * d)
			return
		}
		if ov.kind == overlayHelp && ov.input.Value() == "" {
			maxH, _ := m.helpMaxHeight()
			ov.helpTop = clamp(ov.helpTop+wheelStep*d, 0, max(ov.helpTotal-maxH, 0))
			return
		}
		ov.move(d)
		m.refreshPreview()
		return
	}
	if t := m.curNavigator(); t != nil && m.inNavigator(mouse.X, mouse.Y) {
		h := m.navigatorRows() - 1
		t.top = clampTop(t.start(h)+wheelStep*d, len(t.rows), max(h, 1))
		t.following = false
		return
	}
	p := m.curPane()
	h := m.mainHeight()
	p.top = clamp(p.top+wheelStep*d, 0, m.maxMainTop(m.placedComments(), h))
	p.following = false
}

func (m *model) clickOverlay(mouse tea.Mouse) tea.Cmd {
	box, x, y, itemsY := m.overlayBox()
	w, h := lipgloss.Width(box), lipgloss.Height(box)
	inBox := mouse.X >= x && mouse.X < x+w && mouse.Y >= y && mouse.Y < y+h
	if !inBox {
		if m.overlay.kind != overlayQuit && m.overlay.kind != overlayRepos {
			m.closeOverlay()
		}
		return nil
	}
	ov := m.overlay
	inner := m.overlayInner()
	innerX := mouse.X - (x + 2) // border + left padding
	boxY := mouse.Y - y
	inInner := innerX >= 0 && innerX < inner

	// Clickable search mode chips (files / code) on the input row.
	if ov.kind == overlaySearch && boxY == 1 {
		if inInner {
			if fn, ok := hitSpan(ov.chipSpans, innerX); ok && fn != nil {
				return fn(m)
			}
		}
		return nil
	}
	// Clickable hint bar at the bottom of the overlay.
	if ov.hintY >= 0 && boxY == ov.hintY {
		if inInner {
			if fn, ok := hitSpan(ov.hintSpans, innerX); ok && fn != nil {
				return fn(m)
			}
		}
		return nil
	}
	// Click or drag on the right-edge scrollbar column (both help grid and item lists).
	if ov.scrollCol >= 0 && inInner && innerX >= ov.scrollCol && ov.scrollH > 0 {
		topRow := itemsY + ov.itemsLo
		if ov.kind == overlayHelp && ov.helpGridY >= 0 {
			topRow = ov.helpGridY
		}
		if boxY >= topRow && boxY < topRow+ov.scrollH {
			rel := boxY - topRow
			if rel >= ov.scrollThumbY && rel < ov.scrollThumbY+ov.scrollThumbH {
				// Pressed on the thumb itself: record initial top + Y so
				// sideways motion never shifts the viewport.
				startTop := ov.itemsLo
				if ov.kind == overlayHelp && ov.helpGridY >= 0 {
					startTop = ov.helpTop
				}
				m.drag = dragState{
					overlayScroll:         true,
					overlayScrollThumb:    true,
					overlayScrollStartY:   mouse.Y,
					overlayScrollStartTop: startTop,
				}
				return nil
			}
			m.drag = dragState{overlayScroll: true, overlayScrollOffset: ov.scrollThumbH / 2}
			m.dragOverlayScroll(mouse.Y)
			return nil
		}
	}
	// Clickable categorized grid cells inside floating help.
	if ov.kind == overlayHelp && ov.helpGridY >= 0 {
		if inInner {
			gy := boxY - ov.helpGridY
			for _, c := range ov.helpCells {
				if gy == c.y && innerX >= c.x0 && innerX < c.x1 {
					return m.runHelpAction(c.action)
				}
			}
		}
		return nil
	}

	idx := mouse.Y - y - itemsY
	onItem := idx >= ov.itemsLo && idx < min(len(ov.shown), ov.itemsHi)
	if !inInner || !onItem || !ov.canHaveCursor(idx) {
		return nil
	}
	ov.moved = true
	if ov.kind == overlayCommits && mouse.Mod.Contains(tea.ModShift) {
		switch {
		case ov.rangeStart < 0 && idx != ov.cur && ov.cur < len(ov.shown):
			ov.rangeStart = ov.shown[ov.cur]
			ov.cur = idx
		case ov.rangeStart >= 0 && ov.shown[idx] != ov.rangeStart:
			ov.cur = idx
		default:
			ov.cur = idx
			m.toggleCommitRange()
		}
		return nil
	}
	if ov.kind == overlayHelp {
		if quits(ov.items[ov.shown[idx]].id) {
			return nil
		}
		ov.cur = idx
		return m.choose()
	}
	again := ov.clicked == ov.shown[idx]
	ov.clicked = ov.shown[idx]
	if idx == ov.cur {
		if ov.kind == overlaySearch && m.listLoads() || ov.kind == overlayAgents && !again {
			return nil // only a second click on the same agent sends the review
		}
		return m.choose()
	}
	ov.cur = idx
	m.refreshPreview()
	return nil
}

func (m *model) dragOverlayScroll(mouseY int) {
	_, _, y, itemsY := m.overlayBox()
	ov := m.overlay
	if ov == nil || ov.scrollH <= 0 {
		return
	}
	if ov.kind == overlayHelp && ov.helpGridY >= 0 {
		maxTop := max(ov.helpTotal-ov.scrollH, 0)
		if maxTop == 0 {
			return
		}
		track := max(ov.scrollH-ov.scrollThumbH, 1)
		if m.drag.overlayScrollThumb {
			dy := mouseY - m.drag.overlayScrollStartY
			ov.helpTop = clamp(m.drag.overlayScrollStartTop+dy*maxTop/track, 0, maxTop)
			return
		}
		thumbY := clamp(mouseY-(y+ov.helpGridY)-m.drag.overlayScrollOffset, 0, track)
		ov.helpTop = clamp(thumbY*maxTop/track, 0, maxTop)
		return
	}
	if len(ov.shown) <= ov.scrollH {
		return
	}
	maxStart := len(ov.shown) - ov.scrollH
	track := max(ov.scrollH-ov.scrollThumbH, 1)
	if m.drag.overlayScrollThumb {
		dy := mouseY - m.drag.overlayScrollStartY
		next := clamp(m.drag.overlayScrollStartTop+dy*maxStart/track, 0, maxStart)
		if next == ov.itemsLo {
			return // the list does not move, so the cursor stays too
		}
		ov.itemsLo = next
	} else {
		thumbY := clamp(mouseY-(y+itemsY+ov.itemsLo)-m.drag.overlayScrollOffset, 0, track)
		ov.itemsLo = clamp(thumbY*maxStart/track, 0, maxStart)
	}
	end := min(ov.itemsLo+ov.scrollH-1, len(ov.shown)-1)
	cur := clamp(ov.cur, ov.itemsLo, end)
	if !ov.canHaveCursor(cur) {
		if found := ov.nearestCursorable(cur, ov.itemsLo, end); found >= 0 {
			cur = found
		}
	}
	ov.cur, ov.moved = cur, true
	m.refreshPreview()
}

func (ov *overlay) nearestCursorable(cur, lo, hi int) int {
	for i := cur; i <= hi; i++ {
		if ov.canHaveCursor(i) {
			return i
		}
	}
	for i := cur - 1; i >= lo; i-- {
		if ov.canHaveCursor(i) {
			return i
		}
	}
	for i := hi + 1; i < len(ov.shown); i++ {
		if ov.canHaveCursor(i) {
			return i
		}
	}
	for i := lo - 1; i >= 0; i-- {
		if ov.canHaveCursor(i) {
			return i
		}
	}
	return -1
}

func (m *model) clickHeader(a headerAction) tea.Cmd {
	switch {
	case a == headerSubmodule:
		return m.openSubmodulePicker()
	case a >= headerTabChanges && a <= headerTabPR:
		m.setTab(tab(a - headerTabChanges))
	case a >= headerScope0 && a < headerBase:
		s := scopes[a-headerScope0]
		if s == scopeCommits && !m.hasPickedCommits() {
			return m.openCommitPicker()
		}
		return m.pickScope(s)
	case a == headerBase:
		return m.openBasePicker()
	case a == headerCommits:
		return m.openCommitPicker()
	case a == headerOpenPR:
		return m.onOpenPR()
	case a == headerAgent:
		return m.startSend()
	case a == headerScopeCycle:
		i := slices.Index(scopes[:], m.scope) + 1
		if scopes[i%len(scopes)] == scopeCommits && !m.hasPickedCommits() {
			i++
		}
		return m.pickScope(scopes[i%len(scopes)])
	}
	return nil
}
