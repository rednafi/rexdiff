package tui

import (
	"cmp"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	navigatorSidePct      = 22
	maxNavigatorSideWidth = 40 // caps the default width, unless minNavigatorPct requires more
	navigatorStackPct     = 25
	minNavigatorPct       = 15
	maxNavigatorSidePct   = 60
	maxNavigatorStackPct  = 50

	// minMainWidth includes the gutter.
	minMainWidth = 24
	sepWidth     = 2 // " │" between the panes
	bodyY        = 1
)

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

// takeLines returns at most n LF-separated lines from s without allocating a slice.
func takeLines(s string, n int) string {
	if n <= 0 {
		return ""
	}
	for i := range len(s) {
		if s[i] == '\n' {
			n--
			if n == 0 {
				return s[:i]
			}
		}
	}
	return s
}

func (m *model) navigatorShown() bool { return !m.navigatorHidden && m.tab != tabPR }

// navigatorDrawn is false if the screen has no room for the file list.
func (m *model) navigatorDrawn() bool { return m.navigatorSize() > 0 }

func (m *model) listFocused() bool {
	return m.navigatorFocused && m.navigatorDrawn() && len(m.curNavigator().rows) > 0
}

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

// clampNavigatorWidth returns 0 if there is no room for a list with names that the
// user can read.
func (m *model) clampNavigatorWidth(w int) int {
	w = clamp(w, max(m.w*minNavigatorPct/100, minNavigatorWidth), m.w*maxNavigatorSidePct/100)
	if w = min(w, m.w-sepWidth-minMainWidth); w < minNavigatorWidth {
		return 0
	}
	return w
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

func (m *model) heightAbove(footerHeight int) int { return max(m.h-footerHeight-1, 3) }

func (m *model) bodyHeight() int { return m.heightAbove(m.footerHeight()) }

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
