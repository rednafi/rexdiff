package tui

import (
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
	if len(e.keys) == 1 {
		return e.keys[0].text
	}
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

// helpFilterItems returns one filterable item per bound keyAction, each with
// its own single key and single-action description so filtering never surfaces
// paired labels that run a different command.
func (m *model) helpFilterItems() []overlayItem {
	keys := m.keys
	if m.splitShown() {
		keys.Split.SetHelp(keys.Split.Help().Key, "top to bottom")
	}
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
		desc := helpActionDesc(a.name, b.Help().Desc)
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
	"collapse":         "fold",
	"expand":           "unfold fold",
	"navigator-grow":   "resize",
	"navigator-shrink": "resize",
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

func helpActionDesc(name, fallback string) string {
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
		return "scroll left"
	case "tab-changes":
		return "changes"
	case "next-comment":
		return "next comment"
	case "navigator-grow":
		return "widen list"
	}
	return fallback
}

func helpGroupOf(name string) string {
	switch name {
	case "down", "up", "page-up", "page-down", "half-up", "half-down",
		"top", "bottom", "next-hunk", "prev-hunk", "next-file", "prev-file",
		"focus", "collapse", "expand", "goto-line":
		return "Navigate"
	case "tab-changes", "tab-all-files", "tab-pr", "scope-uncommitted",
		"scope-branch", "scope-last-turn", "scope-commits", "base-pick",
		"commit-pick", "switch-submodule":
		return "Compare"
	case "select", "comment", "edit", "edit-diff", "delete",
		"next-comment", "prev-comment", "comments", "send", "copy":
		return "Review"
	case "search", "find", "rendered", "split", "wrap",
		"navigator-position", "navigator-hide", "navigator-grow", "navigator-shrink":
		return "View"
	}
	return "Other"
}

func actionByName(name string) *keyAction {
	for i := range keyActions {
		if keyActions[i].name == name {
			return &keyActions[i]
		}
	}
	return nil
}

// helpGroups builds the 5 categorized reference groups for the empty-query
// floating help panel, honoring rebound and yielded keys. Each paired key
// keeps its own action so clicking either key runs that exact command.
func (m *model) helpGroups() []helpGroup {
	keys := m.keys
	if m.splitShown() {
		keys.Split.SetHelp(keys.Split.Help().Key, "top to bottom")
	}
	type partSpec struct {
		binding *key.Binding
		action  string
	}
	type rowSpec struct {
		parts []partSpec
	}
	single := func(b *key.Binding, name string) rowSpec {
		return rowSpec{parts: []partSpec{{b, name}}}
	}
	pair := func(b1 *key.Binding, n1 string, b2 *key.Binding, n2 string) rowSpec {
		return rowSpec{parts: []partSpec{{b1, n1}, {b2, n2}}}
	}
	triple := func(b1 *key.Binding, n1 string, b2 *key.Binding, n2 string, b3 *key.Binding, n3 string) rowSpec {
		return rowSpec{parts: []partSpec{{b1, n1}, {b2, n2}, {b3, n3}}}
	}
	build := func(title string, specs []rowSpec) helpGroup {
		g := helpGroup{title: title}
		for _, s := range specs {
			var bound []partSpec
			desc := ""
			for _, p := range s.parts {
				if len(p.binding.Keys()) == 0 {
					continue
				}
				if desc == "" {
					desc = p.binding.Help().Desc
				}
				bound = append(bound, p)
			}
			if len(bound) == 0 || desc == "" {
				continue
			}
			// Prefer the binding's canonical short labels (e.g. pgup/pgdn,
			// ctrl+d/u, home/end) when none of the keys is "/" and the
			// combined help key has one part per bound action.
			var labels []string
			if len(bound) > 1 && !slices.ContainsFunc(bound, func(p partSpec) bool { return firstKey(*p.binding) == "/" }) {
				if raw := strings.Split(bound[0].binding.Help().Key, "/"); len(raw) == len(bound) {
					labels = raw
				}
			}
			var parts []helpKeyPart
			for i, p := range bound {
				k := firstKey(*p.binding)
				if i < len(labels) && labels[i] != "" {
					k = labels[i]
				}
				if k == "" {
					continue
				}
				var act *keyAction
				if !quits(p.action) {
					act = actionByName(p.action)
				}
				parts = append(parts, helpKeyPart{text: k, action: act})
			}
			if len(parts) == 0 {
				continue
			}
			g.entries = append(g.entries, helpEntry{keys: parts, desc: desc})
		}
		return g
	}
	raw := []helpGroup{
		build("Navigate", []rowSpec{
			pair(&keys.Down, "down", &keys.Up, "up"),
			pair(&keys.PageUp, "page-up", &keys.PageDown, "page-down"),
			pair(&keys.HalfDown, "half-down", &keys.HalfUp, "half-up"),
			pair(&keys.Top, "top", &keys.Bottom, "bottom"),
			pair(&keys.NextHunk, "next-hunk", &keys.PrevHunk, "prev-hunk"),
			pair(&keys.NextFile, "next-file", &keys.PrevFile, "prev-file"),
			single(&keys.Focus, "focus"),
			pair(&keys.Collapse, "collapse", &keys.Expand, "expand"),
			single(&keys.GotoLine, "goto-line"),
		}),
		build("Compare", []rowSpec{
			triple(&keys.TabChanges, "tab-changes", &keys.TabAllFiles, "tab-all-files", &keys.TabPR, "tab-pr"),
			single(&keys.ScopeUncommitted, "scope-uncommitted"),
			single(&keys.ScopeBranch, "scope-branch"),
			single(&keys.ScopeLastTurn, "scope-last-turn"),
			single(&keys.ScopeCommits, "scope-commits"),
			single(&keys.BasePick, "base-pick"),
			single(&keys.CommitPick, "commit-pick"),
			single(&keys.SwitchSubmodule, "switch-submodule"),
		}),
		build("Review", []rowSpec{
			single(&keys.Select, "select"),
			single(&keys.Comment, "comment"),
			single(&keys.Edit, "edit"),
			single(&keys.EditDiff, "edit-diff"),
			single(&keys.Delete, "delete"),
			pair(&keys.NextComment, "next-comment", &keys.PrevComment, "prev-comment"),
			single(&keys.Comments, "comments"),
			single(&keys.Send, "send"),
			single(&keys.Copy, "copy"),
		}),
		build("View", []rowSpec{
			single(&keys.Search, "search"),
			single(&keys.Find, "find"),
			single(&keys.Rendered, "rendered"),
			single(&keys.Split, "split"),
			single(&keys.Wrap, "wrap"),
			single(&keys.NavigatorPosition, "navigator-position"),
			single(&keys.NavigatorHide, "navigator-hide"),
			pair(&keys.NavigatorGrow, "navigator-grow", &keys.NavigatorShrink, "navigator-shrink"),
		}),
		build("Other", []rowSpec{
			single(&keys.OpenPR, "open-pr"),
			single(&keys.Refresh, "refresh"),
			single(&keys.Update, "update"),
			single(&keys.Keys, "keys"),
			single(&keys.Quit, "quit"),
		}),
	}
	return slices.DeleteFunc(raw, func(g helpGroup) bool { return len(g.entries) == 0 })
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
	// Choose the largest column count in {3, 2, 1} whose aligned columns fit
	// horizontally within inner.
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

	// Stack bands of up to nCols groups from top to bottom.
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
	cmd := a.handle(m)
	if !a.keepView {
		m.scrollToCursor()
	}
	return cmd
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
	maxTop := m.layoutHelpGrid(max(m.overlayWidth()-4, 1)).maxTop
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
