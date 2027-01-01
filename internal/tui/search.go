package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/rednafi/rexdiff/internal/render"
	"github.com/rednafi/rexdiff/internal/vcs"
)

// Time limits for a code search. After grepBudget, the search shows the
// lines found so far, with a "+" for more. A search with no match yet
// continues until its first match or grepTimeout.
const (
	grepBudget  = 80 * time.Millisecond
	grepTimeout = 2 * time.Second
)

const maxGrepLines = 200

type searchState struct {
	grep      bool // true in code mode
	paths     []string
	files     []string
	fileTotal int // all matching files, listed or not
	// findingFiles is true if files has the matches of an older query.
	findingFiles bool
	hits         []vcs.Match
	hitsMore     bool // git found more matches than hits holds
	err          string
	preview      *preview
	previewY     int
}

// setSearchItems keeps the cursor on its match if the user moved it there, and
// shows the preview of the match under it.
func (m *model) setSearchItems() {
	ov := m.overlay
	s, prev := &ov.search, ov.curItem()
	var items []overlayItem
	switch {
	case !s.grep:
		for _, p := range s.files {
			items = append(items, overlayItem{label: p, id: p})
		}
		if s.fileTotal > len(s.files) {
			items = append(items, overlayItem{label: "… more"})
		}
	case s.err != "":
		// The overlay shows the error instead of a list.
	default:
		for i, h := range s.hits {
			if i == 0 || h.Path != s.hits[i-1].Path {
				items = append(items, overlayItem{label: h.Path, isHeader: true})
			}
			items = append(items, overlayItem{
				label: h.Text,
				id:    h.Path,
				line:  h.Line,
			})
		}
		if s.hitsMore {
			items = append(items, overlayItem{label: "… more"})
		}
	}
	ov.setItems(items)
	ov.cur = max(slices.IndexFunc(items, func(it overlayItem) bool { return it.id != "" }), 0)
	if ov.moved && prev != nil {
		ov.cur = max(slices.IndexFunc(items, func(it overlayItem) bool {
			return it.id == prev.id && it.line == prev.line
		}), ov.cur)
	}
	m.refreshPreview()
}

func (ov *overlay) chips() (string, []span[uiAction]) {
	s := &ov.search
	files, code := fmt.Sprintf("files %d", s.fileTotal), "code"
	if s.err == "" {
		code = fmt.Sprintf("code %d", len(s.hits))
		if s.hitsMore {
			code += "+"
		}
	}
	setGrep := func(grep bool) uiAction {
		return func(m *model) tea.Cmd {
			m.setSearchGrep(grep)
			return nil
		}
	}
	filesStyle, codeStyle := accentStyle.Underline(true), dimStyle
	if s.grep {
		filesStyle, codeStyle = codeStyle, filesStyle
	}
	var l spanLine[uiAction]
	l.add(filesStyle.Render(files), setGrep(false), true)
	l.add(dimStyle.Render(" │ "), nil, false)
	l.add(codeStyle.Render(code), setGrep(true), true)
	return l.b.String(), l.spans
}

func (m *model) setSearchGrep(grep bool) {
	ov := m.overlay
	if ov.search.grep == grep {
		return
	}
	ov.search.grep, ov.moved = grep, false
	m.setSearchItems()
}

func (m *model) openSearch() {
	ov := newOverlay(overlaySearch, "")
	ov.input.Placeholder = "Search files and code…"
	ov.search.paths = searchPaths(m.allFiles.entries)
	m.openOverlay(ov)
	m.allFiles.listing.want = true // there can be new files
	m.refreshSearch()              // an empty query needs no command
}

func searchPaths(es []vcs.Entry) []string {
	var paths []string
	for _, e := range es {
		if !e.Ignored {
			paths = append(paths, e.Path)
		}
	}
	return paths
}

// maxSyncPaths is the most paths that the file search does on the UI
// goroutine. With more, a fuzzy search holds up the screen. So it runs in
// a command.
const maxSyncPaths = 20_000

type fileSearchMsg struct {
	gen   int // the search. Results of older searches are stale.
	files []string
	total int
}

func (m *model) findFiles() tea.Cmd {
	s, q := &m.overlay.search, m.overlay.input.Value()
	m.fileGen++
	if q == "" || len(s.paths) <= maxSyncPaths {
		s.files, s.fileTotal = fuzzyFiles(s.paths, m.recent, q, maxFileMatches)
		s.findingFiles = false
		return nil
	}
	s.findingFiles = true
	paths, recent, gen := s.paths, slices.Clone(m.recent), m.fileGen
	return func() tea.Msg {
		files, total := fuzzyFiles(paths, recent, q, maxFileMatches)
		return fileSearchMsg{gen: gen, files: files, total: total}
	}
}

func (m *model) onFileSearch(msg fileSearchMsg) {
	ov := m.overlay
	if ov == nil || ov.kind != overlaySearch || msg.gen != m.fileGen {
		return
	}
	s := &ov.search
	s.files, s.fileTotal, s.findingFiles = msg.files, msg.total, false
	if !s.grep {
		m.setSearchItems()
	}
}

// refreshSearch keeps the old code matches until the new search finishes.
// A blank query clears them.
func (m *model) refreshSearch() (query string, cmd tea.Cmd) {
	ov := m.overlay
	s, q := &ov.search, ov.input.Value()
	cmd = m.findFiles()
	s.err = ""
	m.stopGrep()
	if strings.TrimSpace(q) == "" {
		s.hits, s.hitsMore = nil, false
	}
	m.setSearchItems()
	return q, cmd
}

func (m *model) startGrep() tea.Cmd {
	q, files := m.refreshSearch()
	// A blank query would match nearly every line.
	if strings.TrimSpace(q) == "" {
		return files
	}
	repo, gen := m.repo, m.grepGen
	grep, stop := m.stoppable(grepTimeout, "code search", func(ctx context.Context) tea.Msg {
		hits, more, err := repo.Grep(ctx, q, maxGrepLines, grepBudget)
		return grepMsg{gen: gen, hits: hits, more: more, err: err}
	})
	m.grepStop = stop
	return tea.Batch(files, grep)
}

type codeMatch struct {
	path  string
	line  int
	text  string // the start of the line, trimmed
	query string
}

// openMatch goes to a match in the files on disk. The changes can be older,
// so that the line has other code there. Then it reloads them first.
func (m *model) openMatch(c codeMatch) {
	i := indexOfFile(m.changes.files, c.path)
	if i < 0 {
		m.goToMatch(c)
		return
	}
	lines := render.SplitLines(m.changes.files[i].NewText)
	switch {
	case c.line <= len(lines) && strings.HasPrefix(strings.TrimSpace(lines[c.line-1]), c.text):
		m.goToMatch(c)
	case m.scope == scopeCommits: // only the Files tab shows the file on disk
		m.jumpToFile(c.path, render.SideNew, c.line)
		m.showMatch(c.query, 0)
	default:
		m.waitingMatch = &c
		m.requestReloadIfChanged()
		m.flash("refreshing")
	}
}

func (m *model) goToMatch(c codeMatch) {
	m.jumpTo(c.path, render.SideNew, c.line)
	m.showMatch(c.query, 0)
}

// openWaitingMatch goes to the match that waits for a reload. Its line can have
// moved since the search.
func (m *model) openWaitingMatch() {
	c := m.waitingMatch
	if c == nil || m.reloads.running || m.reloads.want {
		return
	}
	m.waitingMatch = nil
	if i := indexOfFile(m.changes.files, c.path); i >= 0 {
		c.line = nearestLine(render.SplitLines(m.changes.files[i].NewText), c.line, c.text)
	}
	m.goToMatch(*c)
}

// nearestLine returns the number of the line nearest to line that starts with
// text, or line if there is none.
func nearestLine(lines []string, line int, text string) int {
	best := -1
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), text) && (best < 0 || abs(i+1-line) < abs(best-line)) {
			best = i + 1
		}
	}
	if best < 0 {
		return line
	}
	return best
}

func (m *model) addRecent(path string) {
	rest := slices.DeleteFunc(m.recent, func(p string) bool { return p == path })
	m.recent = slices.Concat([]string{path}, rest[:min(len(rest), maxFileMatches-1)])
}

func (m *model) stopGrep() {
	m.grepGen++
	if m.grepStop != nil {
		m.grepStop(errSuperseded)
		m.grepStop = nil
	}
}

func (m *model) onGrep(msg grepMsg) {
	ov := m.overlay
	if ov == nil || ov.kind != overlaySearch || msg.gen != m.grepGen {
		return
	}
	m.grepStop = nil
	s := &ov.search
	s.hits, s.hitsMore, s.err = msg.hits, msg.more, ""
	if msg.err != nil {
		s.hits, s.hitsMore, s.err = nil, false, msg.err.Error()
	}
	if s.grep {
		m.setSearchItems()
	}
}
