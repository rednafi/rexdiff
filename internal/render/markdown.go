package render

import (
	"cmp"
	"fmt"
	"iter"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"charm.land/glamour/v2"
	"charm.land/glamour/v2/styles"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark/v2/ast"
	"github.com/yuin/goldmark/v2/parser"
	"github.com/yuin/goldmark/v2/util"

	"github.com/rednafi/rexdiff/internal/termtext"
)

// Limits on the Markdown that rexdiff renders. Glamour time and memory
// grow with markdownWork, and one slow render blocks the screen. A file
// past a file limit shows as its source diff. A block past a block limit
// shows as source. Glamour is very slow when the indent is wider than the
// pane, so maxMarkdownDepth limits nesting.
const (
	// MaxMarkdownWork is the total Markdown work budget for a file or PR.
	MaxMarkdownWork = 2 << 20

	maxMarkdownBytes      = 512 << 10
	maxMarkdownBlockBytes = 64 << 10
	maxMarkdownBlockWork  = 128 << 10
	maxMarkdownDepth      = 12
	maxLinkDefBytes       = 2 << 10
)

const (
	// NoteFileTooBig explains why a Markdown file fell back to source.
	NoteFileTooBig = "markdown too large to render"

	noteBlockTooBig  = "block too large to render · source below"
	noteBlockTooDeep = "block nested too deeply to render · source below"
	noteMargin       = "  "
)

var (
	mdDimStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color(ansiGray))
	mdAddedStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color(ansiGreen))
	mdDeletedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(ansiRed))
	mdNoteStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color(ansiYellow))
)

// MarkdownOptions controls how Markdown diffs and PR descriptions render.
type MarkdownOptions struct {
	Width  int
	Dark   bool
	SeeKey string
	Cache  *MarkdownCache
}

// MarkdownResult is a rendered Markdown file or diff.
type MarkdownResult struct {
	Lines    []string
	Rows     []Row
	SrcRows  []Row
	LastLine []int
}

// MarkdownCache keeps glamour renderers and rendered blocks between draws.
// The zero value is ready to use. A MarkdownCache is not safe for concurrent use.
type MarkdownCache struct {
	r     *glamour.TermRenderer
	style string
	wrap  int

	more    []*glamour.TermRenderer  // set up like r, one per extra goroutine
	blocks  map[string]markdownBlock // keyed by source
	pr      map[string][]string      // keyed by source
	nothing struct {
		src  string
		done bool
		is   bool
	}
	sources struct {
		src   string
		done  bool
		spans [][2]int
		srcs  []string
		work  int
	}
}

// renderer caches the last renderer, because creating one is slow. It
// returns nil on failure.
func (c *MarkdownCache) renderer(dark bool, wrap int) *glamour.TermRenderer {
	style := "dark"
	if !dark {
		style = "light"
	}
	if c == nil {
		r, _ := newMarkdownRenderer(style, wrap)
		return r
	}
	if c.r != nil && c.style == style && c.wrap == wrap {
		return c.r
	}
	r, err := newMarkdownRenderer(style, wrap)
	if err != nil {
		return nil
	}
	*c = MarkdownCache{r: r, style: style, wrap: wrap}
	return r
}

// blockSourcesOf caches blockSources for the last src.
func (c *MarkdownCache) blockSourcesOf(src string) (spans [][2]int, srcs []string, work int) {
	if c == nil {
		return blockSources(SplitLines(src))
	}
	s := &c.sources
	if !s.done || s.src != src {
		s.spans, s.srcs, s.work = blockSources(SplitLines(src))
		s.src, s.done = src, true
	}
	return s.spans, s.srcs, s.work
}

// hasMarkdownText returns false if src contains "<", because HTML can
// span or hide blocks. The caller must then render all of src.
func hasMarkdownText(blocks []markdownBlock, src string) bool {
	if strings.Contains(src, "<") && len(src) <= maxMarkdownBlockBytes {
		return false
	}
	for _, b := range blocks {
		if slices.ContainsFunc(b.lines, func(l string) bool { return !blankLine(l) }) {
			return true
		}
	}
	return false
}

func blankLine(l string) bool {
	return strings.TrimSpace(ansi.Strip(l)) == ""
}

// itemMark is before the text of each list item in the output of glamour.
// renderMarkdown takes it out. It has no width.
const itemMark = "\u2060"

func newMarkdownRenderer(style string, wrap int) (*glamour.TermRenderer, error) {
	st := *styles.DefaultStyles[style]
	for _, prefix := range []*string{
		&st.Item.BlockPrefix, &st.Enumeration.BlockPrefix, &st.Task.Ticked, &st.Task.Unticked,
	} {
		*prefix = itemMark + *prefix
	}
	return glamour.NewTermRenderer(
		glamour.WithStyles(st),
		glamour.WithWordWrap(wrap),
	)
}

const minParallelBlocks = 32

// markdownBlock is a rendered block.
type markdownBlock struct {
	lines []string
	// from is the source line of each line, counted from 0. All the lines of a
	// list item are from its first line, and all other lines from line 0.
	from []int
}

// renderBlocks caches only the blocks of the previous call.
func (c *MarkdownCache) renderBlocks(r *glamour.TermRenderer, srcs []string, wrap int) []markdownBlock {
	out := make([]markdownBlock, len(srcs))
	var todo []int
	for i, src := range srcs {
		if c != nil && c.r == r && r != nil {
			if b, ok := c.blocks[src]; ok {
				out[i] = b
				continue
			}
		}
		todo = append(todo, i)
	}
	workers := min(runtime.GOMAXPROCS(0), len(todo)/minParallelBlocks+1)
	if c == nil || r == nil || c.r != r {
		workers = 1
	}
	// Each goroutine needs its own renderer.
	rs := []*glamour.TermRenderer{r}
	if c != nil && workers > 1 {
		for len(c.more) < workers-1 {
			more, err := newMarkdownRenderer(c.style, c.wrap)
			if err != nil {
				break
			}
			c.more = append(c.more, more)
		}
		rs = append(rs, c.more[:min(len(c.more), workers-1)]...)
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for _, wr := range rs {
		wg.Go(func() {
			for k := int(next.Add(1)) - 1; k < len(todo); k = int(next.Add(1)) - 1 {
				out[todo[k]] = renderBlock(wr, srcs[todo[k]], wrap)
			}
		})
	}
	wg.Wait()
	if c != nil && r != nil && c.r == r {
		c.blocks = make(map[string]markdownBlock, len(srcs))
		for i, src := range srcs {
			c.blocks[src] = out[i]
		}
	}
	return out
}

// RenderableMarkdown reports whether src is small enough to render as Markdown.
func RenderableMarkdown(src string, cache *MarkdownCache) bool {
	if len(src) > maxMarkdownBytes {
		return false
	}
	_, _, work := cache.blockSourcesOf(src)
	return work <= MaxMarkdownWork
}

// RendersNothing reports whether src produces no visible Markdown text. It
// counts a src too large to render as having text, so the view still switches
// and shows the reason.
func RendersNothing(src string, opts MarkdownOptions) bool {
	if !RenderableMarkdown(src, opts.Cache) {
		return false
	}
	wrap := opts.Width - 2
	r := opts.Cache.renderer(opts.Dark, wrap)
	if opts.Cache != nil && r != nil && opts.Cache.r == r && opts.Cache.nothing.done && opts.Cache.nothing.src == src {
		return opts.Cache.nothing.is
	}
	_, srcs, _ := opts.Cache.blockSourcesOf(src)
	is := !hasMarkdownText(opts.Cache.renderBlocks(r, srcs, wrap), src)
	if is && len(src) <= maxMarkdownBlockBytes {
		lines := renderBlock(r, termtext.Plain(src), wrap).lines
		is = !slices.ContainsFunc(lines, func(l string) bool { return !blankLine(l) })
	}
	if opts.Cache != nil && r != nil && opts.Cache.r == r {
		opts.Cache.nothing.src, opts.Cache.nothing.done, opts.Cache.nothing.is = src, true, is
	}
	return is
}

// blockNote returns "" if the block can render. work is 0 if it cannot.
func blockNote(src string) (note string, work int) {
	if len(src) > maxMarkdownBlockBytes {
		return noteBlockTooBig, 0
	}
	work, depth := markdownWork(src)
	if depth > maxMarkdownDepth {
		return noteBlockTooDeep, 0
	}
	if work > maxMarkdownBlockWork {
		return noteBlockTooBig, 0
	}
	return "", work
}

func renderBlock(r *glamour.TermRenderer, src string, width int) markdownBlock {
	if note, _ := blockNote(src); note != "" {
		lines := sourceLines(note, src, width)
		return markdownBlock{lines: lines, from: make([]int, len(lines))}
	}
	return renderMarkdown(r, src)
}

// WrapLine splits a line that is wider than width, such as a row of a
// table. Each line on the screen is then one row of the pane, for the mouse
// and the scroll.
func WrapLine(l string, width int) []string {
	l = termtext.ExpandTabs(l)
	if ansi.StringWidth(l) <= width { // almost all, and Wrap is slow
		return []string{l}
	}
	return strings.Split(lipgloss.Wrap(l, max(width, 1), ""), "\n")
}

// WrapNote returns the lines of a dim note wrapped to w columns.
func WrapNote(note string, w int) []string {
	lines := strings.Split(WrapWords(note, w-len(noteMargin)), "\n")
	for i, l := range lines {
		lines[i] = noteMargin + mdDimStyle.Render(l)
	}
	return lines
}

// WrapWords wraps s to w columns without using [ansi.Wrap], which can let a
// line run past w at a hyphen.
func WrapWords(s string, w int) string {
	w = max(w, 1)
	var lines []string
	line := ""
	for word := range strings.FieldsSeq(s) {
		switch {
		case line == "":
			line = word
		case ansi.StringWidth(line)+1+ansi.StringWidth(word) <= w:
			line += " " + word
		default:
			lines = append(lines, line)
			line = word
		}
		if ansi.StringWidth(line) > w {
			// If the first character is wider than w, Hardwrap starts with an
			// empty line.
			parts := strings.Split(strings.TrimPrefix(ansi.Hardwrap(line, w, true), "\n"), "\n")
			lines = append(lines, parts[:len(parts)-1]...)
			line = parts[len(parts)-1]
		}
	}
	return strings.Join(append(lines, line), "\n")
}

func sourceLines(note, src string, width int) []string {
	room := max(width-len(noteMargin), 1)
	out := WrapNote(note, width)
	for l := range strings.SplitSeq(termtext.ExpandTabs(strings.TrimRight(src, "\n")), "\n") {
		for part := range strings.SplitSeq(ansi.Hardwrap(l, room, true), "\n") {
			out = append(out, noteMargin+part)
		}
	}
	return out
}

// markdownWork estimates glamour's work and returns the deepest nesting.
// Glamour time grows with the square of the depth. The output repeats a
// link definition at each reference.
func markdownWork(src string) (work, depth int) {
	var ds depthScanner
	for l := range strings.Lines(src) {
		n := ds.next(l)
		depth = max(depth, n)
		d := max(n, 1)
		work += len(l) * d * d
	}
	defs := linkDefs(strings.SplitSeq(src, "\n"), len(src))
	if len(defs) == 0 {
		return work, depth
	}
	size := make(map[string]int, len(defs))
	for label, lines := range defs {
		for _, l := range lines {
			size[label] += len(l)
		}
	}
	for _, m := range linkLabel.FindAllStringSubmatch(src, -1) {
		work += size[util.ToLinkReference([]byte(m[1]))]
	}
	return work, depth
}

// depthScanner counts how deeply each line of a Markdown block can nest.
// The count is never less than the real depth, so it is safe as a limit.
// It does not track when a list item ends, so it can only count too many.
type depthScanner struct {
	items []bool // items[c]: a list item's text starts at column c
	// fence opened the current code block, or is "" outside one.
	fence    string
	fenceCol int
}

func (ds *depthScanner) next(l string) int {
	depth, col := 0, 0
	gapStart := 0
	gap := func() {
		for c := gapStart + 1; c <= col && c < len(ds.items); c++ {
			if ds.items[c] {
				depth++
			}
		}
		gapStart = col
	}
	marker := func(i, width int) int {
		gap()
		depth++
		col += width
		if i < len(l) && l[i] == ' ' {
			i++
			col++
		}
		gapStart = col
		return i
	}
	inCode := ds.fence != ""
	i := 0
	for i < len(l) {
		if inCode && col >= ds.fenceCol {
			// The rest of the line is code, unless it closes the block.
			if strings.HasPrefix(strings.TrimLeft(l[i:], " \t"), ds.fence) {
				ds.fence = ""
			}
			col = ds.fenceCol
			gap()
			return depth
		}
		c := l[i]
		if c == ' ' || c == '\t' {
			col++
			if c == '\t' {
				col += termtext.TabWidth - 1
			}
			i++
			continue
		}
		if c == '>' {
			i = marker(i+1, 1)
			continue
		}
		if n := listMarker(l[i:]); n > 0 {
			// A list marker left of the fence ends the code block.
			inCode, ds.fence = false, ""
			i = marker(i+n, n)
			ds.addItem(col)
			continue
		}
		break
	}
	gap()
	if inCode && strings.TrimSpace(l[i:]) != "" {
		ds.fence = ""
	}
	if ds.fence == "" {
		ds.openFence(l[i:], col)
	}
	return depth
}

func (ds *depthScanner) addItem(col int) {
	if col >= len(ds.items) {
		ds.items = append(ds.items, make([]bool, col+1-len(ds.items))...)
	}
	ds.items[col] = true
}

// openFence treats a fence indented four or more columns past the nearest
// list item text as code, not a fence.
func (ds *depthScanner) openFence(rest string, col int) {
	t := strings.TrimLeft(rest, " \t")
	indent := col + len(rest) - len(t) // tabs inside the fence line are rare, so count them as one
	if !strings.HasPrefix(t, "```") && !strings.HasPrefix(t, "~~~") {
		return
	}
	if t[0] == '`' && strings.Contains(strings.TrimLeft(t, "`"), "`") {
		return // a backtick fence has no backtick in its info string
	}
	base := 0
	for c := min(indent, len(ds.items)-1); c > 0; c-- {
		if ds.items[c] {
			base = c
			break
		}
	}
	if indent-base >= 4 {
		return
	}
	n := len(t) - len(strings.TrimLeft(t, t[:1]))
	ds.fence, ds.fenceCol = t[:n], indent
}

func listMarker(s string) int {
	n := 0
	switch {
	case s == "":
		return 0
	case s[0] == '-' || s[0] == '*' || s[0] == '+':
		n = 1
	default:
		for n < len(s) && n < 9 && s[n] >= '0' && s[n] <= '9' {
			n++
		}
		if n == 0 || n == len(s) || s[n] != '.' && s[n] != ')' {
			return 0
		}
		n++
	}
	if n < len(s) && strings.IndexByte(" \t\r\n", s[n]) < 0 {
		return 0
	}
	return n
}

func renderMarkdown(r *glamour.TermRenderer, src string) markdownBlock {
	out := src
	if r != nil {
		if rendered, err := r.Render(src); err == nil {
			out = rendered
		}
	}
	b := markdownBlock{lines: strings.Split(strings.TrimRight(out, "\n"), "\n")}
	b.from = make([]int, len(b.lines))
	items := itemLines(src)
	if strings.Count(out, itemMark) != len(items) {
		items = nil // the source has the mark too, or HTML hides an item
	}
	marks := 0
	for i, l := range b.lines {
		marks += strings.Count(l, itemMark)
		if marks > 0 && items != nil {
			b.from[i] = items[marks-1]
		}
		b.lines[i] = strings.ReplaceAll(l, itemMark, "")
	}
	return b
}

// itemLines returns the line where each list item starts, counted from 0.
func itemLines(src string) []int {
	var lines []int
	// Fresh parser per call so renderBlocks goroutines never share state.
	_ = ast.Walk(parser.New().Parse([]byte(src)), func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering && n.Kind() == ast.KindListItem {
			lines = append(lines, strings.Count(src[:n.Pos()], "\n"))
		}
		return ast.WalkContinue, nil
	})
	return lines
}

// changeMark takes the place of the first column of a changed block.
const changeMark = "▎"

// MarkdownDiff renders newText as Markdown with change bars from rows (or nil
// if nothing changed). Each rendered line maps to the first source line of its
// block or list item, and LastLine has the last one, so a comment covers all of it.
func MarkdownDiff(oldText, newText string, rows []Row, opts MarkdownOptions) MarkdownResult {
	lines, oldLines := SplitLines(newText), SplitLines(oldText)
	if rows == nil {
		for n := range lines {
			rows = append(rows, Row{Kind: KindEqual, New: n + 1})
		}
	}
	ix := newRowIndex(rows)
	wrap := opts.Width - 2
	r := opts.Cache.renderer(opts.Dark, wrap)
	var out []string
	var outRows []Row
	var lastLine []int
	add := func(l string, row Row, last int) {
		out, outRows, lastLine = append(out, l), append(outRows, row), append(lastLine, last)
	}
	removed := func(lo, hi int) {
		if first, last, n := ix.removedLines(oldLines, lo, hi); n > 0 {
			// The marker is a deleted row, so ] and [ stop at it.
			unit := "lines"
			if n == 1 {
				unit = "line"
			}
			text := fmt.Sprintf(" − %d %s removed", n, unit)
			add(mdDeletedStyle.Render(changeMark)+mdDimStyle.Render(text), Row{Kind: KindDeleted, Old: first}, last)
			add("", Row{Kind: KindEqual, Old: first, Continued: true}, last)
		}
	}
	spans, srcs, _ := opts.Cache.blockSourcesOf(newText)
	blocks := opts.Cache.renderBlocks(r, srcs, wrap)
	prevRows := 0
	for k, span := range spans {
		first, last := span[0], span[1]
		removed(prevRows, first)
		prevRows = last
		block, from := blocks[k].lines, blocks[k].from
		for len(block) > 0 && blankLine(block[0]) {
			block, from = block[1:], from[1:]
		}
		for len(block) > 0 && blankLine(block[len(block)-1]) {
			block = block[:len(block)-1]
		}
		bar, n := ix.changeBar(first, last)
		switch {
		case len(block) > 0:
		case n == 1:
			from = []int{0}
			block = []string{mdDimStyle.Render("  ⚠ 1 changed line doesn't render · " + opts.SeeKey + " to see")}
		case n > 1:
			from = []int{0}
			block = []string{mdDimStyle.Render(fmt.Sprintf(
				"  ⚠ %d changed lines don't render · %s to see", n, opts.SeeKey))}
		default:
			continue
		}
		// The lines of a changed block are changed rows, so ] and [ stop
		// at the block.
		kind := KindEqual
		if bar != "" {
			kind = KindChanged
		}
		lastOf := make([]int, len(block)) // an item ends before the next one
		for i := range slices.Backward(block) {
			switch {
			case i == len(block)-1:
				lastOf[i] = last
			case from[i+1] > from[i]:
				lastOf[i] = first + from[i+1] - 1
			default:
				lastOf[i] = lastOf[i+1]
			}
		}
		for i, l := range block {
			if bar != "" {
				l = bar + ansi.TruncateLeft(l, 1, "")
			}
			isSameItem := i > 0 && from[i] == from[i-1]
			for j, part := range WrapLine(l, opts.Width) {
				add(part, Row{Kind: kind, New: first + from[i], Continued: isSameItem || j > 0}, lastOf[i])
			}
		}
		add("", Row{Kind: KindEqual, New: outRows[len(outRows)-1].New, Continued: true}, last)
	}
	removed(prevRows, len(lines)+1)
	return MarkdownResult{Lines: out, Rows: outRows, SrcRows: rows, LastLine: lastLine}
}

// blockSources returns 1-based line spans. Each source includes the link
// definitions it uses, so its reference links resolve. It stops when work
// exceeds MaxMarkdownWork.
func blockSources(lines []string) (spans [][2]int, srcs []string, work int) {
	defs := linkDefs(slices.Values(lines), maxLinkDefBytes)
	matter := frontMatter(lines)
	for first, last := range markdownBlocks(lines) {
		src := strings.Join(lines[first-1:last], "\n")
		if last == matter {
			// Markdown would show it as a rule and a heading.
			src = "```yaml\n" + strings.Join(lines[first:last-1], "\n") + "\n```"
		}
		if note, _ := blockNote(src); note == "" {
			if used := usedDefs(src, defs, maxMarkdownBlockBytes-len(src)); len(used) > 0 {
				with := src + "\n\n" + strings.Join(used, "\n")
				if note, _ := blockNote(with); note == "" {
					src = with
				}
			}
		}
		src = termtext.Plain(src)
		_, w := blockNote(src)
		work += w
		spans = append(spans, [2]int{first, last})
		srcs = append(srcs, src)
		if work > MaxMarkdownWork {
			break
		}
	}
	return spans, srcs, work
}

func linkDefs(lines iter.Seq[string], maxLen int) map[string][]string {
	defs := map[string][]string{}
	for l := range lines {
		if len(l) > maxLen {
			continue
		}
		if m := linkDef.FindStringSubmatch(l); m != nil {
			label := util.ToLinkReference([]byte(m[1]))
			defs[label] = append(defs[label], l)
		}
	}
	return defs
}

// usedDefs returns nil if the lines exceed limit bytes. Bracket text that
// is not a link only adds an unused definition.
func usedDefs(src string, defs map[string][]string, limit int) []string {
	if len(defs) == 0 {
		return nil
	}
	var out []string
	size := 0
	seen := map[string]bool{}
	for _, m := range linkLabel.FindAllStringSubmatch(src, -1) {
		label := util.ToLinkReference([]byte(m[1]))
		if seen[label] {
			continue
		}
		seen[label] = true
		for _, l := range defs[label] {
			if size += len(l) + 1; size > limit {
				return nil
			}
			out = append(out, l)
		}
	}
	return out
}

var (
	// linkDef does not match a footnote, such as "[^1]: text".
	linkDef   = regexp.MustCompile(`^\s{0,3}\[([^\]^][^\]]*)\]:`)
	linkLabel = regexp.MustCompile(`\[((?:[^\[\]\\]|\\.)+)\]`)
)

// rowIndex avoids a full scan, unless the keys ever decrease.
type rowIndex struct {
	rows     []Row
	key      []int  // the new line of row i, or the last one before a deleted row
	at       []int  // the last new line before row i
	deleted  []bool // row i follows deleted rows
	monotone bool
}

func newRowIndex(rows []Row) *rowIndex {
	ix := &rowIndex{
		rows: rows, key: make([]int, len(rows)), at: make([]int, len(rows)),
		deleted: make([]bool, len(rows)), monotone: true,
	}
	at, del, key := 0, false, 0
	for i, r := range rows {
		ix.at[i], ix.deleted[i] = at, del
		switch {
		case r.Continued:
		case r.Kind == KindDeleted:
			key, del = at, true
		default:
			key, del, at = r.New, false, r.New
		}
		if i > 0 && key < ix.key[i-1] {
			ix.monotone = false
		}
		ix.key[i] = key
	}
	return ix
}

// first returns 0 if the keys are not monotone.
func (ix *rowIndex) first(line int) int {
	if !ix.monotone {
		return 0
	}
	i, _ := slices.BinarySearch(ix.key, line)
	return i
}

// removedLines finds the non-blank deleted lines after new lines lo to
// hi-1. It returns the first and the last of these old lines, and their
// number. Deleted lines just before an added or changed line are a change
// to it, not a removal.
func (ix *rowIndex) removedLines(oldLines []string, lo, hi int) (first, last, n int) {
	s := ix.first(lo)
	at := 0
	if s < len(ix.rows) {
		at = ix.at[s]
	}
	var run []int
	endRun := func() {
		if len(run) > 0 {
			first, last = cmp.Or(first, run[0]), run[len(run)-1]
			n += len(run)
		}
	}
	for _, r := range ix.rows[s:] {
		switch {
		case r.Continued:
		case r.Kind == KindDeleted:
			if at >= lo && at < hi && r.Old <= len(oldLines) && strings.TrimSpace(oldLines[r.Old-1]) != "" {
				run = append(run, r.Old)
			}
		default:
			if r.Kind == KindEqual {
				endRun()
			}
			run, at = nil, r.New
			if ix.monotone && at >= hi {
				return first, last, n
			}
		}
	}
	endRun()
	return first, last, n
}

// markdownBlocks yields 1-based line spans. A blank line outside a code
// fence ends a block, unless the next line is indented.
func markdownBlocks(lines []string) iter.Seq2[int, int] {
	return func(yield func(int, int) bool) {
		first, last, fence := 0, 0, ""
		matter := frontMatter(lines)
		if matter > 0 && !yield(1, matter) {
			return
		}
		for i, l := range lines {
			if i < matter {
				continue
			}
			if fence == "" {
				if strings.TrimSpace(l) == "" {
					continue
				}
				if first > 0 && last < i && !strings.HasPrefix(l, " ") && !strings.HasPrefix(l, "\t") {
					if !yield(first, last) {
						return
					}
					first = 0
				}
			}
			switch t := strings.TrimLeft(l, " "); {
			case fence != "":
				// A longer run closes the fence too, but not one with text
				// after it.
				if rest, ok := strings.CutPrefix(t, fence); ok && strings.Trim(rest, fence[:1]+" \t") == "" {
					fence = ""
				}
			case strings.HasPrefix(t, "```"), strings.HasPrefix(t, "~~~"):
				fence = t[:len(t)-len(strings.TrimLeft(t, t[:1]))]
			}
			if first == 0 {
				first = i + 1
			}
			last = i + 1
		}
		if first > 0 {
			yield(first, last)
		}
	}
}

// frontMatter returns the last line of the YAML block at the start of a
// file, or 0 if there is none.
func frontMatter(lines []string) int {
	if len(lines) < 2 || lines[0] != "---" || blankLine(lines[1]) {
		return 0
	}
	for i, l := range lines[1:] {
		if l == "---" {
			return i + 2
		}
	}
	return 0
}

// changeBar returns "" if the rows do not change lines first to last. n
// counts the added or changed new lines, or else the deleted lines.
func (ix *rowIndex) changeBar(first, last int) (bar string, n int) {
	s := ix.first(first)
	added, changed, deleted := 0, false, false
	gone := 0
	at := 0
	if s < len(ix.rows) {
		at, deleted = ix.at[s], ix.deleted[s]
	}
	for _, r := range ix.rows[s:] {
		if r.Continued {
			continue
		}
		if r.Kind == KindDeleted {
			deleted = true
			if at >= first && at < last {
				changed = true
				gone++
			}
			continue
		}
		if r.New >= first && r.New <= last && r.Kind != KindEqual {
			added++
			changed = changed || deleted || r.Kind == KindChanged
		}
		deleted, at = false, r.New
		if at >= last {
			break
		}
	}
	n = cmp.Or(added, gone)
	switch {
	case changed:
		return mdNoteStyle.Render(changeMark), n
	case added > 0:
		return mdAddedStyle.Render(changeMark), n
	}
	return "", 0
}
