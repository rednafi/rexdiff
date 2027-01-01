package tui

import (
	"slices"
	"strings"

	"github.com/rednafi/rexdiff/internal/vcs"
)

type navigator struct {
	entries   []treeEntry
	rows      []treeRow
	cur       int
	top       int
	following bool // as in pane
	expandAll bool
	// toggled holds the directories that the user switched away from
	// expandAll.
	toggled map[string]bool
}

// build keeps the cursor on the same directory or file. If that row is
// gone, it moves to the file with index cur, then to the nearest file that
// stays, then to the first file.
func (t *navigator) build(es []treeEntry, expandAll bool, cur int) {
	near := t.near()
	var dir, path string
	if t.cur >= 0 && t.cur < len(t.rows) {
		if r := t.rows[t.cur]; r.File < 0 {
			dir = r.Dir
		} else {
			path = t.entries[r.File].Path
		}
	}
	t.entries, t.expandAll = es, expandAll
	t.rows = buildTree(es, t.toggled, expandAll)
	t.cur = slices.IndexFunc(t.rows, func(r treeRow) bool {
		if r.File < 0 {
			return dir != "" && r.Dir == dir
		}
		return path != "" && es[r.File].Path == path
	})
	if t.cur < 0 {
		t.cur = t.rowOf(cur)
	}
	if t.cur < 0 {
		t.cur = t.firstOf(near)
	}
	if t.cur < 0 {
		t.cur = nextFile(t.rows, -1, 1)
	}
	t.cur = max(t.cur, 0)
}

// near returns the paths of the files after the cursor, then the ones before
// it, nearest first.
func (t *navigator) near() []string {
	if t.cur < 0 || t.cur >= len(t.rows) {
		return nil
	}
	var paths []string
	for _, d := range []int{1, -1} {
		for r := nextFile(t.rows, t.cur, d); r >= 0; r = nextFile(t.rows, r, d) {
			paths = append(paths, t.entries[t.rows[r].File].Path)
		}
	}
	return paths
}

// firstOf returns the row of the first of paths that has one, or -1.
func (t *navigator) firstOf(paths []string) int {
	rows := make(map[string]int, len(t.rows))
	for i, r := range t.rows {
		if r.File >= 0 {
			rows[t.entries[r.File].Path] = i
		}
	}
	for _, p := range paths {
		if i, ok := rows[p]; ok {
			return i
		}
	}
	return -1
}

func (t *navigator) scrollToCursor(h int) {
	h = max(h, 1)
	if t.following {
		t.top = keepInView(t.top, t.cur, h)
	}
	t.top = t.start(h)
}

// keepInView needs h of at least 1.
func keepInView(top, cur, h int) int { return min(cur, max(top, cur-h+1)) }

func clampTop(top, n, h int) int { return max(min(top, n-h), 0) }

func (t *navigator) start(h int) int {
	return clampTop(t.top, len(t.rows), max(h, 1))
}

// curFile returns -1 if the cursor is on a directory.
func (t *navigator) curFile() int {
	if t.cur >= len(t.rows) {
		return -1
	}
	return t.rows[t.cur].File
}

func (t *navigator) fileOr(cur int) int {
	if i := t.curFile(); i >= 0 {
		return i
	}
	return max(cur, 0)
}

func (t *navigator) curDir() (treeRow, bool) {
	if t.cur >= len(t.rows) || t.rows[t.cur].File >= 0 {
		return treeRow{}, false
	}
	return t.rows[t.cur], true
}

func (t *navigator) rowOf(i int) int {
	if i < 0 {
		return -1
	}
	return slices.IndexFunc(t.rows, func(r treeRow) bool { return r.File == i })
}

// steps returns the rows that the keys for the next file go through. A
// closed directory must not hide a changed file from them. In the Files tab,
// the directories start closed, so the keys stay in the open ones.
func (t *navigator) steps() []treeRow {
	if t.expandAll {
		return buildTree(t.entries, nil, true)
	}
	return t.rows
}

// hasFiles reports whether steps has a file, without the tree, because each frame
// asks.
func (t *navigator) hasFiles() bool {
	return t.expandAll && len(t.entries) > 0 || nextFile(t.rows, -1, 1) >= 0
}

func nextFile(rows []treeRow, from, d int) int {
	for r := from + d; r >= 0 && r < len(rows); r += d {
		if rows[r].File >= 0 {
			return r
		}
	}
	return -1
}

func (t *navigator) setExpanded(dir string, expanded bool) bool {
	// A toggled directory is in the opposite state to expandAll.
	toggled := t.expandAll != expanded
	if t.toggled[dir] == toggled {
		return false
	}
	if toggled {
		if t.toggled == nil {
			t.toggled = map[string]bool{}
		}
		t.toggled[dir] = true
	} else {
		delete(t.toggled, dir)
	}
	return true
}

func (t *navigator) reveal(path string) bool {
	changed := false
	for dir, _, ok := strings.CutLast(path, "/"); ok; dir, _, ok = strings.CutLast(dir, "/") {
		changed = t.setExpanded(dir, true) || changed
	}
	return changed
}

func (m *model) curNavigator() *navigator {
	switch m.tab {
	case tabChanges:
		return &m.changes.navigator
	case tabAllFiles:
		return &m.allFiles.navigator
	}
	return nil
}

func (m *model) buildChangesNavigator() {
	es := make([]treeEntry, len(m.changes.files))
	for i, f := range m.changes.files {
		es[i] = treeEntry{Path: f.Path, Changed: true}
	}
	t := &m.changes.navigator
	t.build(es, true, m.changes.cur)
	m.changes.cur = t.fileOr(m.changes.cur)
}

func (m *model) buildAllFilesNavigator() {
	changed := make(map[string]bool, len(m.changes.files))
	for _, f := range m.changes.files {
		changed[f.Path] = true
	}
	es := make([]treeEntry, len(m.allFiles.entries))
	m.allFiles.fileCount = 0
	for i, e := range m.allFiles.entries {
		p, isDir := strings.CutSuffix(e.Path, "/")
		es[i] = treeEntry{Path: p, Changed: changed[p], Ignored: e.Ignored, Dir: isDir}
		if !isDir {
			m.allFiles.fileCount++
		}
	}
	t := &m.allFiles.navigator
	t.build(es, false, m.allFiles.cur)
	cur := t.fileOr(m.allFiles.cur)
	if cur >= len(es) || es[cur].Dir {
		cur = slices.IndexFunc(es, func(e treeEntry) bool { return !e.Dir })
	}
	if cur < 0 {
		cur = len(es) // there are only directories
	}
	m.allFiles.cur = cur
}

func (m *model) buildNavigator() {
	switch m.tab {
	case tabChanges:
		m.buildChangesNavigator()
	case tabAllFiles:
		m.buildAllFilesNavigator()
	}
}

// withUnlisted adds the files in the expanded directories that git lists as
// one path. It keeps the file shown when its directory closes.
func withUnlisted(repo *vcs.Repo, es []vcs.Entry, expanded map[string]bool, shown string) []vcs.Entry {
	// The loop also visits the entries it appends, so that expanded
	// directories nested inside others are read too.
	for i := 0; i < len(es); i++ {
		if dir, ok := expandedUnlistedDir(es[i], expanded); ok {
			es = append(es, repo.IgnoredDir(dir)...)
		}
	}
	isShown := func(e vcs.Entry) bool { return e.Path == shown }
	if dir, _, ok := strings.CutLast(shown, "/"); ok && !slices.ContainsFunc(es, isShown) {
		beside := repo.IgnoredDir(dir)
		if i := slices.IndexFunc(beside, isShown); i >= 0 {
			es = append(es, beside[i])
		}
	}
	slices.SortStableFunc(es, func(a, b vcs.Entry) int { return strings.Compare(a.Path, b.Path) })
	return es
}

func (m *model) includedPaths() (dirs []string, file string) {
	if m.tab != tabAllFiles {
		return nil, ""
	}
	for _, e := range m.allFiles.entries {
		if dir, ok := expandedUnlistedDir(e, m.allFiles.navigator.toggled); ok {
			dirs = append(dirs, dir)
		}
	}
	if e := m.curEntry(); e != nil && !strings.HasSuffix(e.Path, "/") {
		file = e.Path
	}
	return dirs, file
}

func expandedUnlistedDir(e vcs.Entry, expanded map[string]bool) (string, bool) {
	dir, isDir := strings.CutSuffix(e.Path, "/")
	return dir, isDir && expanded[dir]
}

func (m *model) cursorOnDir() bool {
	if t := m.curNavigator(); m.listFocused() {
		_, ok := t.curDir()
		return ok
	}
	return false
}

// setDirExpanded reads the contents of a directory that git lists as one
// path.
func (m *model) setDirExpanded(expanded bool) {
	t := m.curNavigator()
	r, ok := t.curDir()
	if !ok || !t.setExpanded(r.Dir, expanded) {
		return
	}
	isDir := func(e treeEntry) bool { return e.Dir && e.Path == r.Dir }
	if expanded && slices.ContainsFunc(t.entries, isDir) {
		m.allFiles.listing.want = true
	}
	m.buildNavigator()
}

func (m *model) stepNavigatorRow(d int) {
	t := m.curNavigator()
	if t == nil || len(t.rows) == 0 {
		return
	}
	t.cur = clamp(t.cur+d, 0, len(t.rows)-1)
	if i := t.curFile(); i >= 0 && i != m.curFileIndex() {
		m.setCurFile(i)
	}
}

func (m *model) stepFile(d int) {
	t := m.curNavigator()
	if t == nil {
		m.flash("no file list here")
		return
	}
	if len(t.rows) == 0 {
		m.flash("no files here")
		return
	}
	cur := treeRow{File: m.curFileIndex()}
	if m.listFocused() {
		cur = t.rows[t.cur]
	}
	rows := t.steps()
	from := slices.IndexFunc(rows, func(r treeRow) bool { return r.File == cur.File && r.Dir == cur.Dir })
	if from < 0 { // the file is in a closed directory of the Files tab
		from = t.cur
	}
	r := nextFile(rows, from, d)
	if r < 0 {
		m.flash("no more files")
		return
	}
	i := rows[r].File
	m.revealFile(t.entries[i].Path)
	m.setCurFile(i)
}

func (m *model) clickNavigatorRow(r int) {
	t := m.curNavigator()
	if t == nil || r < 0 || r >= len(t.rows) {
		return
	}
	t.cur = r
	if dir, ok := t.curDir(); ok {
		m.setDirExpanded(!dir.Expanded)
		return
	}
	if i := t.rows[r].File; i != m.curFileIndex() {
		m.setCurFile(i)
	}
}

func (m *model) revealFile(path string) {
	if t := m.curNavigator(); t != nil && t.reveal(path) {
		m.buildNavigator()
	}
}
