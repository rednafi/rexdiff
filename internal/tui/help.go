package tui

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type helpCell struct {
	x0, x1, y int
	action    *keyAction
}

type helpGroup struct {
	title   string
	entries []helpEntry
}

type helpKeyPart struct {
	text   string
	action *keyAction
}

type helpEntry struct {
	keys []helpKeyPart
	desc string
}

func (e helpEntry) keyText() string {
	parts := make([]string, len(e.keys))
	for i, k := range e.keys {
		parts[i] = k.text
	}
	return strings.Join(parts, "/")
}

func (m *model) openHelp() tea.Cmd {
	ov := newOverlay(overlayHelp, "Keys & actions")
	ov.input.Placeholder = "filter actions…"
	ov.setItems(m.helpFilterItems())
	m.openOverlay(ov)
	return nil
}

// shownKeys returns m.keys with the labels that fit the layout on the screen.
func (m *model) shownKeys() keyMap {
	keys := m.keys
	if m.splitShown() {
		keys.Split.SetHelp(keys.Split.Help().Key, "top to bottom")
	}
	if m.navigatorHidden {
		keys.NavigatorHide.SetHelp(keys.NavigatorHide.Help().Key, "show list")
	}
	if m.navigatorPosition.stacked() {
		keys.NavigatorShrink.SetHelp(keys.NavigatorShrink.Help().Key, "shorter list")
	}
	return keys
}

// helpFilterItems returns one filterable item per bound keyAction, each with
// its own single key and single-action description so filtering never surfaces
// paired labels that run a different command.
func (m *model) helpFilterItems() []overlayItem {
	keys := m.shownKeys()
	var items []overlayItem
	for i := range keyActions {
		a := &keyActions[i]
		if a.name == "" || a.name == "quit-discard" || a.name == "keys" {
			continue
		}
		b := a.field(&keys)
		if len(b.Keys()) == 0 {
			continue
		}
		kt := firstKey(*b)
		desc := m.helpActionDesc(a.name, b.Help().Desc)
		if kt == "" || desc == "" {
			continue
		}
		items = append(items, overlayItem{
			label:    kt + "  " + desc,
			detail:   helpGroupOf(a.name),
			id:       a.name,
			keywords: helpKeywords(a.name, b.Keys()),
		})
	}
	return items
}

// helpAliases has words that neither the label nor the name of an action has.
var helpAliases = map[string]string{
	"navigator-grow":     "resize file list",
	"navigator-shrink":   "resize file list",
	"navigator-hide":     "file list",
	"navigator-position": "file list",
	"open-pr":            "pull request",
	"refresh":            "reload",
	"switch-submodule":   "repository",
	"tab-pr":             "pull request",
}

// helpKeywords returns the name of the action in the settings, its aliases and
// its keys after the first one, which the label shows.
func helpKeywords(name string, keys []string) string {
	words := []string{strings.ReplaceAll(name, "-", " ")}
	if alias := helpAliases[name]; alias != "" {
		words = append(words, alias)
	}
	for _, k := range keys[1:] {
		words = append(words, settingKeyName(k))
	}
	return strings.ToLower(strings.Join(words, " "))
}

func (m *model) helpActionDesc(name, fallback string) string {
	switch name {
	case "down":
		return "move down"
	case "up":
		return "move up"
	case "page-up":
		return "page up"
	case "half-down":
		return "half page down"
	case "top":
		return "top"
	case "next-hunk":
		return "next change"
	case "next-file":
		return "next file"
	case "collapse":
		return "scroll left, fold"
	case "expand":
		return "scroll right, unfold"
	case "tab-changes":
		return "changes"
	case "next-comment":
		return "next comment"
	case "navigator-grow":
		if m.navigatorPosition.stacked() {
			return "taller list"
		}
		return "widen list"
	}
	return fallback
}

// helpTable has the actions in each row of each group of the help.
var helpTable = []struct {
	title string
	rows  [][]string
}{
	{"Navigate", [][]string{
		{"down", "up"},
		{"page-up", "page-down"},
		{"half-down", "half-up"},
		{"top", "bottom"},
		{"next-hunk", "prev-hunk"},
		{"next-file", "prev-file"},
		{"focus"},
		{"collapse", "expand"},
		{"goto-line"},
	}},
	{"Compare", [][]string{
		{"tab-changes", "tab-all-files", "tab-pr"},
		{"scope-uncommitted"},
		{"scope-branch"},
		{"scope-last-turn"},
		{"scope-commits"},
		{"base-pick"},
		{"commit-pick"},
		{"switch-submodule"},
	}},
	{"Review", [][]string{
		{"select"},
		{"comment"},
		{"edit"},
		{"edit-diff"},
		{"delete"},
		{"next-comment", "prev-comment"},
		{"comments"},
		{"send"},
		{"copy"},
	}},
	{"View", [][]string{
		{"search"},
		{"find"},
		{"rendered"},
		{"split"},
		{"wrap"},
		{"navigator-position"},
		{"navigator-hide"},
		{"navigator-grow", "navigator-shrink"},
	}},
	{"Other", [][]string{{"open-pr"}, {"refresh"}, {"update"}, {"keys"}, {"quit"}}},
}

func helpGroupOf(name string) string {
	for _, g := range helpTable {
		if slices.ContainsFunc(g.rows, func(row []string) bool { return slices.Contains(row, name) }) {
			return g.title
		}
	}
	return ""
}

func actionByName(name string) *keyAction {
	for i := range keyActions {
		if keyActions[i].name == name {
			return &keyActions[i]
		}
	}
	return nil
}

// helpGroups returns the rows of helpTable with the keys that the user has.
func (m *model) helpGroups() []helpGroup {
	keys := m.shownKeys()
	var groups []helpGroup
	for _, t := range helpTable {
		g := helpGroup{title: t.title}
		for _, names := range t.rows {
			if e := newHelpEntry(&keys, names); len(e.keys) > 0 {
				g.entries = append(g.entries, e)
			}
		}
		if len(g.entries) > 0 {
			groups = append(groups, g)
		}
	}
	return groups
}

// newHelpEntry leaves out the actions that have no key.
func newHelpEntry(keys *keyMap, names []string) helpEntry {
	var e helpEntry
	label := ""
	for _, name := range names {
		a := actionByName(name)
		b := a.field(keys)
		text := firstKey(*b)
		if text == "" {
			continue
		}
		if len(e.keys) == 0 {
			label, e.desc = b.Help().Key, b.Help().Desc
		}
		if quits(name) {
			a = nil
		}
		e.keys = append(e.keys, helpKeyPart{text: text, action: a})
	}
	// The label of a pair is shorter than its keys, such as ctrl+d/u.
	short := strings.Split(label, "/")
	isSlash := func(k helpKeyPart) bool { return k.text == "/" }
	if len(e.keys) > 1 && len(e.keys) == len(short) && !slices.ContainsFunc(e.keys, isSlash) {
		for i := range short {
			e.keys[i].text = cmp.Or(short[i], e.keys[i].text)
		}
	}
	return e
}

type helpBlock struct {
	lines []string
	cells []helpCell // y is 0-based within the block; x0/x1 are 0..width
	width int
}

func renderHelpGroup(g helpGroup, keyW int) helpBlock {
	var blk helpBlock
	blk.lines = append(blk.lines, headerStyle.Render(g.title))
	blk.width = ansi.StringWidth(g.title)
	for _, e := range g.entries {
		y := len(blk.lines)
		kt := e.keyText()
		pad := strings.Repeat(" ", keyW-ansi.StringWidth(kt)+1)
		line := boldStyle.Render(kt) + pad + dimStyle.Render(e.desc)
		w := keyW + 1 + ansi.StringWidth(e.desc)
		blk.lines = append(blk.lines, line)
		blk.width = max(blk.width, w)
		if len(e.keys) == 1 {
			if e.keys[0].action != nil {
				blk.cells = append(blk.cells, helpCell{x0: 0, x1: w, y: y, action: e.keys[0].action})
			}
			continue
		}
		x := 0
		for i, p := range e.keys {
			if i > 0 {
				x++ // "/"
			}
			pw := ansi.StringWidth(p.text)
			if p.action != nil {
				blk.cells = append(blk.cells, helpCell{x0: x, x1: x + pw, y: y, action: p.action})
			}
			x += pw
		}
	}
	return blk
}

// helpGridLines lays out the categorized reference groups in 3, 2, or 1
// columns inside inner, wrapping extra groups vertically from top to bottom
// so the floating panel keeps a fixed width and grows vertically.
func (m *model) helpGridLines(inner int) (lines []string, cells []helpCell) {
	groups := m.helpGroups()
	if len(groups) == 0 {
		return nil, nil
	}
	const colGap = 2
	var (
		nCols  int
		colW   []int
		blocks []helpBlock
	)
	for _, n := range []int{3, 2, 1} {
		cols := min(n, len(groups))
		kw := make([]int, cols)
		for i, g := range groups {
			c := i % cols
			for _, e := range g.entries {
				kw[c] = max(kw[c], ansi.StringWidth(e.keyText()))
			}
		}
		blks := make([]helpBlock, len(groups))
		cw := make([]int, cols)
		for i, g := range groups {
			c := i % cols
			blks[i] = renderHelpGroup(g, kw[c])
			cw[c] = max(cw[c], blks[i].width)
		}
		totalW := (cols - 1) * colGap
		for _, w := range cw {
			totalW += w
		}
		if totalW <= inner || n == 1 {
			nCols, colW, blocks = cols, cw, blks
			break
		}
	}

	for bandStart := 0; bandStart < len(blocks); bandStart += nCols {
		if bandStart > 0 {
			lines = append(lines, "")
		}
		bandEnd := min(bandStart+nCols, len(blocks))
		bandH := 0
		for i := bandStart; i < bandEnd; i++ {
			bandH = max(bandH, len(blocks[i].lines))
		}
		baseY := len(lines)
		for row := range bandH {
			var b strings.Builder
			for ci := range bandEnd - bandStart {
				if ci > 0 {
					b.WriteString(strings.Repeat(" ", colGap))
				}
				blk := blocks[bandStart+ci]
				var text string
				if row < len(blk.lines) {
					text = blk.lines[row]
				}
				b.WriteString(text)
				if ci < bandEnd-bandStart-1 {
					if pad := colW[ci] - ansi.StringWidth(text); pad > 0 {
						b.WriteString(strings.Repeat(" ", pad))
					}
				}
			}
			lines = append(lines, truncate(b.String(), inner))
		}
		x := 0
		for ci := range bandEnd - bandStart {
			if ci > 0 {
				x += colGap
			}
			for _, cell := range blocks[bandStart+ci].cells {
				x0 := x + cell.x0
				x1 := min(x+cell.x1, inner)
				if x+cell.x1 > inner {
					// Exclude the trailing "…" cell when a row is truncated,
					// while keeping the visible key prefix clickable.
					x1 = min(x1, max(inner-1, 0))
				}
				if x0 < x1 {
					cells = append(cells, helpCell{
						x0:     x0,
						x1:     x1,
						y:      baseY + cell.y,
						action: cell.action,
					})
				}
			}
			x += colW[ci]
		}
	}
	return lines, cells
}

// helpGrid is the grid as the box of the help shows it.
type helpGrid struct {
	lines  []string
	cells  []helpCell
	width  int  // without the scrollbar
	scroll bool // the box has a scrollbar
	maxTop int  // the top line at the end of the grid
}

// layoutHelpGrid makes room for a scrollbar if the grid is taller than the box.
// The narrower grid can have more lines.
func (m *model) layoutHelpGrid(inner int) helpGrid {
	maxH, _ := m.helpMaxHeight()
	g := helpGrid{width: inner}
	g.lines, g.cells = m.helpGridLines(g.width)
	if len(g.lines) > maxH && inner >= 10 {
		g.scroll, g.width = true, inner-2
		g.lines, g.cells = m.helpGridLines(g.width)
	}
	g.maxTop = max(len(g.lines)-maxH, 0)
	return g
}

// quits reports whether the action with this name ends rexdiff. A click in the
// help must not run it, because a stray one would close the review.
func quits(name string) bool { return name == "quit" || name == "quit-discard" }

func (m *model) runHelpAction(a *keyAction) tea.Cmd {
	if a == nil {
		return nil
	}
	m.closeOverlay()
	if a.name == "keys" {
		return nil
	}
	return m.run(a)
}

func (m *model) clearHelpFilter() {
	ov := m.overlay
	ov.input.SetValue("")
	ov.filter()
	ov.resetCursor()
	ov.helpTop = 0
}

// isLetter reports whether the key with this bubbletea name types a letter.
func isLetter(name string) bool {
	r, size := utf8.DecodeRuneInString(name)
	return size == len(name) && unicode.IsLetter(r)
}

// closesHelp reports whether msg is a key of the help and not text for the
// filter. A letter is always text, so that with the help on "h" the user can
// still find "hide list". A sign such as "?" is text only after other text.
func (m *model) closesHelp(msg tea.KeyPressMsg) bool {
	msg = settingKey(msg)
	switch {
	case !key.Matches(msg, m.keys.Keys):
		return false
	case msg.Text == "":
		return true
	}
	return m.overlay.input.Value() == "" && !isLetter(msg.Text)
}

// helpCloseKeys names the keys that close the help while there is no filter.
func (m *model) helpCloseKeys() string {
	names := slices.DeleteFunc(slices.Clone(m.keys.Keys.Keys()), isLetter)
	if len(names) == 0 {
		return "esc"
	}
	return firstKey(key.NewBinding(key.WithKeys(names...))) + " or esc"
}

func (m *model) updateHelpOverlay(msg tea.KeyPressMsg) tea.Cmd {
	ov := m.overlay
	if m.closesHelp(msg) {
		m.closeOverlay()
		return nil
	}
	if key.Matches(msg, overlayKeys.Close) {
		if ov.input.Value() != "" {
			m.clearHelpFilter()
			return nil
		}
		m.closeOverlay()
		return nil
	}
	if ov.input.Value() == "" {
		if key.Matches(msg, overlayKeys.Choose) {
			return nil
		}
		if m.scrollHelpGrid(msg) {
			return nil
		}
		return m.editInput(msg)
	}
	if key.Matches(msg, overlayKeys.Choose) {
		return m.choose()
	}
	if ov.moveKey(msg, &m.keys) {
		return nil
	}
	return m.editInput(msg)
}

func (m *model) scrollHelpGrid(msg tea.KeyPressMsg) bool {
	ov := m.overlay
	if ov.editsText(msg) {
		return false
	}
	maxH, _ := m.helpMaxHeight()
	page := min(itemsPage, maxH)
	half := min(itemsHalf, max(maxH/2, 1))
	maxTop := m.layoutHelpGrid(m.overlayInner()).maxTop
	for _, k := range []*keyMap{&m.keys, &listKeys} {
		switch {
		case key.Matches(msg, k.Down):
			ov.helpTop++
		case key.Matches(msg, k.Up):
			ov.helpTop--
		case key.Matches(msg, k.PageDown):
			ov.helpTop += page
		case key.Matches(msg, k.PageUp):
			ov.helpTop -= page
		case key.Matches(msg, k.HalfDown):
			ov.helpTop += half
		case key.Matches(msg, k.HalfUp):
			ov.helpTop -= half
		case key.Matches(msg, k.Top):
			ov.helpTop = 0
		case key.Matches(msg, k.Bottom):
			ov.helpTop = maxTop
		default:
			continue
		}
		ov.helpTop = clamp(ov.helpTop, 0, maxTop)
		return true
	}
	return false
}
