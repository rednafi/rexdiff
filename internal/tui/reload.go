package tui

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"maps"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/rednafi/rexdiff/internal/render"
	"github.com/rednafi/rexdiff/internal/vcs"
)

// requestReload reloads even if the trees are the same. The watcher did
// not cause it, so the next check resets the watcher.
func (m *model) requestReload() {
	l := &m.reloads
	l.want, l.force, l.stale = true, true, l.running
	m.watchReset = true
}

func (m *model) requestReloadIfChanged() {
	m.reloads.want = true
	m.watchReset = true
}

type reloadState struct {
	gen     int
	running bool
	want    bool
	force   bool // show the changes even if the trees are the same
	stale   bool // the view changed during reload gen
	pending bool
	start   time.Time // of the last reload
	at      time.Time
	retry   retryTimer
	err     error  // from the last reload, or nil
	skipped string // why the last snapshot has not all the changes, or ""
}

// reloadTimeout stops a reload if git hangs.
const reloadTimeout = time.Minute

func (m *model) startReload() tea.Cmd {
	l := &m.reloads
	if !l.want || l.running || m.mode == modeComment {
		return nil
	}
	l.gen++
	l.running = true
	l.want = false
	l.stale = false
	l.start = time.Now()
	m.reloads.pending = false // the reload sees each change until now
	in := m.reloadInput(l.force)
	l.force = false
	return m.timed(reloadTimeout, "reload", func(ctx context.Context) tea.Msg { return in.run(ctx) })
}

func (m *model) reloadInput(force bool) reloadInput {
	in := reloadInput{
		repo: m.repo, gen: m.reloads.gen, scope: m.scope,
		base: m.base, oldest: m.oldest, newest: m.newest, force: force, shownTrees: m.shownTrees,
		submodulesKey: firstKey(m.keys.SwitchSubmodule),
		isEmpty:       len(m.changes.files) == 0 && m.changes.tooMany == 0,
		prevFiles:     make(map[string]changedFile, len(m.changes.files)),
	}
	// The first commit can come after the start, and git can fail at the start.
	in.readBase = m.scope == ScopeBranch && !m.baseFromFlag && (m.base == "" || m.base == "HEAD")
	for _, f := range m.changes.files {
		in.prevFiles[f.Path] = f
	}
	switch {
	case m.scope == scopeCommits && m.newest == "":
		in.note = "no commits picked: press " + firstKey(m.keys.CommitPick) +
			" to pick one or a range"
	case m.scope == ScopeLastTurn && m.turn == nil:
		in.note = m.turnWaitNote()
	case m.scope == ScopeLastTurn:
		in.turnTree = m.turn.tree
	}
	return in
}

type reloadInput struct {
	repo                       *vcs.Repo
	gen                        int
	scope                      Scope
	base, oldest, newest, note string
	submodulesKey              string
	readBase                   bool
	turnTree, shownTrees       string
	isEmpty                    bool // the last reload found no changes
	force                      bool
	prevFiles                  map[string]changedFile
}

type changesMsg struct {
	gen       int
	trees     string // the two trees, as "from..to"
	unchanged bool
	files     []changedFile
	bases     bases // empty if the reload did not read them
	skipped   string
	note      string
	tooMany   int
	err       error
	start     time.Time
	elapsed   time.Duration
}

func (in reloadInput) run(ctx context.Context) changesMsg {
	msg := changesMsg{gen: in.gen, note: in.note, start: time.Now()}
	if in.readBase {
		if msg.bases, msg.err = readBases(ctx, in.repo); msg.err == nil {
			in.base = msg.bases.picked
		}
	}
	if msg.note == "" && msg.err == nil {
		oldTree, newTree, skipped, err := in.trees(ctx)
		msg.trees = oldTree + ".." + newTree
		msg.skipped = skipped
		msg.err = err
		msg.unchanged = err == nil && msg.trees == in.shownTrees && !in.isEmpty && !in.force
		if err == nil && !msg.unchanged {
			msg.files, msg.err = in.changes(ctx, oldTree, newTree)
			if msg.err == nil && len(msg.files) == 0 {
				msg.note = in.emptyNote(ctx, skipped)
			}
		}
		if e, ok := errors.AsType[*vcs.TooManyFilesError](msg.err); ok {
			msg.note = fmt.Sprintf("%d files changed — too many to show", e.Count)
			msg.tooMany = e.Count
			msg.err = nil
		}
	}
	msg.elapsed = time.Since(msg.start)
	return msg
}

const skippedNote = "some changes do not show: "

func (in reloadInput) emptyNote(ctx context.Context, skipped string) string {
	if skipped != "" {
		return skippedNote + skipped
	}
	if in.scope == ScopeUncommitted || in.scope == ScopeBranch {
		// The diff leaves out the files in submodules.
		if subs, err := in.repo.ChangedSubmodules(ctx); err == nil && len(subs) > 0 {
			names := strings.Join(subs, ", ")
			if in.submodulesKey == "" {
				return "no changes here, only in " + names
			}
			return "no changes here, press " + in.submodulesKey + " for the changes in " + names
		}
		// In a conflict of binary files, the file on disk is the one in HEAD.
		if paths, err := in.repo.Conflicts(ctx); err == nil && len(paths) > 0 {
			return "no changes, but git has a conflict in " + strings.Join(paths, ", ")
		}
	}
	return "no changes"
}

// bases has the base that the user picked in this or an earlier run, or else
// the default one.
type bases struct{ picked, byDefault string }

func readBases(ctx context.Context, repo *vcs.Repo) (bases, error) {
	def, err := repo.DefaultBase(ctx)
	if err != nil {
		return bases{}, fmt.Errorf("base branch: %w", err)
	}
	if saved := repo.SavedBase(ctx); saved != "" {
		if _, err := repo.ResolveRev(ctx, saved); err == nil {
			return bases{saved, def}, nil
		}
	}
	return bases{def, def}, nil
}

// trees returns the two trees to compare. skipped is as for
// [vcs.Repo.Snapshot].
func (in reloadInput) trees(ctx context.Context) (oldTree, newTree, skipped string, err error) {
	switch in.scope {
	case scopeCommits:
		if oldTree, err = in.repo.ParentTree(ctx, in.oldest); err != nil {
			return "", "", "", err
		}
		newTree, err = in.repo.Tree(ctx, in.newest)
		return oldTree, newTree, "", err
	case ScopeLastTurn:
		oldTree = in.turnTree
	case ScopeBranch:
		oldTree, err = in.repo.MergeBaseTree(ctx, in.base)
	default:
		oldTree, err = in.repo.Tree(ctx, "HEAD")
	}
	if err != nil {
		return "", "", "", err
	}
	newTree, skipped, err = in.repo.Snapshot(ctx)
	return oldTree, newTree, skipped, err
}

func (in reloadInput) changes(ctx context.Context, oldTree, newTree string) ([]changedFile, error) {
	files, err := in.repo.Diff(ctx, oldTree, newTree)
	if err != nil {
		return nil, err
	}
	out := make([]changedFile, len(files))
	var count []int
	for i, f := range files {
		c := &out[i]
		if p, ok := in.prevFiles[f.Path]; ok && p.OldText == f.OldText && p.NewText == f.NewText {
			*c = p
		} else if f.Err == nil {
			count = append(count, i)
		}
		c.File = f
	}
	// Each goroutine writes only its own elements of out, so no lock is
	// necessary.
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), len(count)) {
		wg.Go(func() {
			for k := int(next.Add(1)) - 1; k < len(count); k = int(next.Add(1)) - 1 {
				c := &out[count[k]]
				c.added, c.deleted = render.CountLines(c.OldText, c.NewText)
				c.oldHash = textHash(c.OldText)
			}
		})
	}
	wg.Wait()
	return out, nil
}

func textHash(s string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(s))
	return h.Sum64()
}

// onChanges keeps the shown files after a failure. The error replaces
// them only if no files show.
func (m *model) onChanges(msg changesMsg) {
	l := &m.reloads
	if msg.gen != l.gen {
		return
	}
	l.running = false
	if l.stale || m.mode == modeComment {
		l.want, l.stale = true, false
		return
	}
	// The first load is uncached, so its duration tells nothing about
	// later reloads. After a failure, the retry delay applies instead.
	m.reloads.at = time.Time{}
	if m.changesLoaded && msg.err == nil {
		m.reloads.at = msg.start.Add(min(reloadPauseFactor*msg.elapsed, maxReloadPause))
	}
	m.changesLoaded = true
	m.retry(msg.err)
	if msg.err == nil && m.allFiles.listErr != "" {
		m.allFiles.listing.want = true // git works again
	}
	l.skipped = msg.skipped
	if msg.bases != (bases{}) {
		m.base, m.defaultBase = msg.bases.picked, msg.bases.byDefault
	}
	note, err := msg.note, msg.err
	if err == nil && note == "" && msg.unchanged {
		return
	}
	if err != nil && len(m.changes.files) > 0 && m.shownScope == m.scope {
		return // changesNote shows the error
	}
	if err != nil {
		note = err.Error()
	}
	isNewScope := m.shownScope != m.scope
	m.shownScope = m.scope
	// After a note without an error, a reload of the same trees does nothing.
	m.shownTrees = msg.trees
	if err != nil {
		m.shownTrees = ""
	}
	m.changes.pane.note, m.changes.tooMany = note, msg.tooMany
	m.showChanges(msg.files, isNewScope)
}

// showChanges keeps the user on the same code. If its file is not in files, it
// shows another one and remembers the place, so that the user gets it back
// after a look at another scope, or when files has it again.
func (m *model) showChanges(files []changedFile, isNewScope bool) {
	was, left := m.readingNow(), m.changes.left
	if left.instead != was.file.Path {
		left = reading{} // the user went to another file
	}
	comesBack := (isNewScope || left.instead == "") && left.indexIn(files) >= 0
	if comesBack {
		was, left = left, reading{}
	}
	cur := was.indexIn(files)
	if cur < 0 && left.file.Path == "" && (isNewScope || len(files) == 0) {
		left = was
	}
	if comesBack || cur < 0 && isNewScope {
		m.changes.navigator.cur = -1 // go to cur or the first file, not to the nearest one
	}
	m.changes.files, m.changes.cur = files, cur
	m.followRenames()
	m.followComments(m.comments.All())
	m.buildBothNavigators()
	f := m.curChangedFile()
	left.instead = ""
	if f != nil {
		left.instead = f.Path
	}
	m.changes.left = left
	p := &m.changes.pane
	if f == nil || m.changes.cur != cur {
		if m.tab == tabChanges {
			m.drag = dragState{} // it was on the file that is gone
		}
		p.reset()
		m.renderChanges()
		return
	}
	p.rows, p.cur, p.top = was.rows, was.cur, was.top
	moved := [2][]int{
		render.SideOld: render.MovedLines(was.file.OldText, f.OldText),
		render.SideNew: render.MovedLines(was.file.NewText, f.NewText),
	}
	m.keepPlace(p, moved, m.renderChanges)
}

// slowGit is how long git can run before the screen says so.
const slowGit = 5 * time.Second

// changesNote says why the changes on the screen can be old or incomplete. It
// returns "" if they are right, or if the pane has the reason.
func (m *model) changesNote() string {
	l := &m.reloads
	isSlow := l.running && time.Since(l.start) > slowGit || m.watching && time.Since(m.watchStart) > slowGit
	switch {
	case len(m.changes.files) == 0 && !isSlow:
		return ""
	case l.err != nil:
		return "refresh failed: " + l.err.Error()
	case isSlow:
		return "git is slow, the changes can be old"
	case l.skipped != "":
		return skippedNote + l.skipped
	}
	return ""
}

func (m *model) reloadAllFiles() {
	m.allFilesPending = false
	m.allFiles.listing.want = true
	m.reloadShownFile()
}

type listState struct {
	gen     int
	running bool
	want    bool
}

// maxListedFiles exists because the file list tree takes time in
// proportion to the entries.
const maxListedFiles = 200_000

type filesMsg struct {
	gen     int
	entries []vcs.Entry
	more    int
	err     error
}

func (m *model) startFiles() tea.Cmd {
	l := &m.allFiles.listing
	if !l.want || l.running || m.mode == modeComment {
		return nil
	}
	l.gen++
	l.running, l.want = true, false
	repo, gen := m.repo, l.gen
	expanded := maps.Clone(m.allFiles.navigator.toggled)
	var shown string
	if e := m.curEntry(); e != nil {
		shown = e.Path
	}
	return m.timed(reloadTimeout, "file list", func(ctx context.Context) tea.Msg {
		es, err := repo.Files(ctx)
		if err != nil {
			return filesMsg{gen: gen, err: err}
		}
		es = withUnlisted(repo, es, expanded, shown)
		more := max(len(es)-maxListedFiles, 0)
		return filesMsg{gen: gen, entries: es[:len(es)-more], more: more}
	})
}

type fileJump struct {
	path string
	side render.Side
	line int
}

func (m *model) onFiles(msg filesMsg) tea.Cmd {
	l, af := &m.allFiles.listing, &m.allFiles
	if msg.gen != l.gen {
		return nil
	}
	if m.mode == modeComment { // the file under the box must stay, so list again later
		l.running, l.want = false, true
		return nil
	}
	l.running, af.listed = false, true
	jump := af.jump
	af.jump = nil
	af.listErr = ""
	if msg.err != nil {
		af.listErr = "file list failed: " + msg.err.Error()
		m.flash(af.listErr)
		return nil
	}
	var cur string
	if e := m.curEntry(); e != nil {
		cur = e.Path
	}
	s := m.resumeFiles
	if s != nil {
		cur = s.FilePath
		af.navigator.cur = -1 // put the list cursor on the current file
	}
	af.entries, af.more = msg.entries, msg.more
	if af.entries == nil {
		af.entries = []vcs.Entry{} // read, though empty
	}
	af.cur = slices.IndexFunc(af.entries, func(e vcs.Entry) bool { return e.Path == cur })
	m.buildAllFilesNavigator()
	if e := m.curEntry(); e == nil || e.Path != cur {
		if m.tab == tabAllFiles {
			m.drag = dragState{}
		}
		af.pane.reset()
	}
	m.reloadShownFile()
	if s != nil {
		m.resumeFiles = nil
		af.pane.restore(s.Viewer)
	}
	if jump != nil {
		m.jumpToFile(jump.path, jump.side, jump.line)
	}
	if ov := m.overlay; ov != nil && ov.kind == overlaySearch {
		ov.search.paths = searchPaths(af.entries)
		cmd := m.findFiles()
		if !ov.search.grep {
			m.setSearchItems()
		}
		return cmd
	}
	return nil
}

func (m *model) buildBothNavigators() {
	m.buildChangesNavigator()
	if m.allFiles.entries != nil {
		m.buildAllFilesNavigator()
	}
}

// colorTicks is in one-second ticks.
const colorTicks = 3

const (
	// The next reload starts reloadPauseFactor times the last duration
	// after the last start. Reloads thus use at most 1/reloadPauseFactor
	// of the time.
	reloadPauseFactor = 20
	maxReloadPause    = 5 * time.Second
	minRetryDelay     = time.Second
	maxRetryDelay     = time.Minute
)

type retryTimer struct {
	at   time.Time
	wait time.Duration
}

func (r *retryTimer) fail(now time.Time) {
	w := max(r.wait, minRetryDelay)
	r.at, r.wait = now.Add(w), min(2*w, maxRetryDelay)
}

func (r *retryTimer) due(now time.Time) bool {
	return !r.at.IsZero() && !now.Before(r.at)
}

func (m *model) retry(err error) {
	m.reloads.err = err
	if err == nil {
		m.reloads.retry = retryTimer{}
		return
	}
	m.reloads.retry.fail(time.Now())
	m.reloads.pending = true
}

type watchedMsg struct {
	w    *vcs.Watcher
	ch   vcs.Change
	err  error
	took time.Duration
	dirs []string
	file string
}

// watchChanges starts a check, unless one is in progress or a failed
// check waits for its retry. The check makes a watcher if there is none.
func (m *model) watchChanges() tea.Cmd {
	now := time.Now()
	if m.watching || now.Before(m.watchRetry.at) {
		return nil
	}
	m.watching, m.watchStart = true, now
	w, repo, reset, base := m.watch, m.repo, m.watchReset, m.base
	m.watchReset = false
	dirs, file := m.includedPaths()
	paths := dirs
	if file != "" {
		paths = append(slices.Clip(dirs), file)
	}
	return m.timed(reloadTimeout, "watch", func(ctx context.Context) tea.Msg {
		if w == nil {
			// This lists the files, which can take seconds in a large
			// repository.
			var err error
			if w, err = repo.Watch(ctx); err != nil {
				return watchedMsg{err: err, took: time.Since(now)}
			}
		}
		w.Include(paths)
		w.SetBase(base)
		if reset {
			w.Reset()
		}
		ch, err := w.Changed(ctx)
		return watchedMsg{w: w, ch: ch, err: err, took: time.Since(now), dirs: dirs, file: file}
	})
}

func (m *model) onWatched(msg watchedMsg) tea.Cmd {
	m.watching = false
	m.log.Debug("watch", "took", msg.took, "files", msg.ch.Files, "refs", msg.ch.Refs)
	if msg.err != nil {
		m.log.Warn("watch failed", "err", msg.err)
		m.watch = nil
		m.watchRetry.fail(time.Now())
		// Any file can have changed. The PR has its own polling, so a
		// failed check does not report the refs.
		return m.onChange(vcs.Change{Files: true})
	}
	m.watch, m.watchRetry = msg.w, retryTimer{}
	// The watcher misses writes to a path before Include adds it. So when
	// the watched paths change, read them again.
	sameDirs := slices.Equal(msg.dirs, m.watchedDirs)
	if !sameDirs || msg.file != m.watchedFile {
		switch {
		case m.tab != tabAllFiles || m.mode == modeComment:
			m.allFilesPending = true
		case sameDirs && len(msg.dirs) == 0:
			m.reloadShownFile()
		default:
			m.reloadAllFiles()
		}
	}
	m.watchedDirs, m.watchedFile = msg.dirs, msg.file
	return m.onChange(msg.ch)
}

func (m *model) onTick() tea.Cmd {
	m.ticks++
	// No file changes when git can read the skipped files again.
	if m.reloads.skipped != "" && time.Since(m.reloads.start) > maxRetryDelay {
		m.reloads.pending = true
	}
	check := m.watchChanges()
	if check == nil {
		m.reloadIfDue() // a pause or a retry can end without a check
	}
	cmds := []tea.Cmd{check}
	now := time.Now()
	if m.flashText != "" && now.After(m.flashUntil) {
		m.setFlash("")
	}
	if m.rex != nil && !m.agentsSampled && m.sampleRetry.due(now) {
		m.sampleRetry.at = time.Time{}
		cmds = append(cmds, m.fetchAgents(agentsMsg{}))
	}
	if m.tab == tabPR && time.Since(m.pr.fetch.polled) >= prInterval {
		cmds = append(cmds, m.requestPR(false))
	}
	if m.ticks%colorTicks == 0 {
		cmds = append(cmds, requestColors...)
	}
	return tea.Batch(cmds...)
}

func (m *model) onChange(ch vcs.Change) tea.Cmd {
	var cmds []tea.Cmd
	if t := m.pendingTurn; ch.Files && t != nil && t.tree != "" {
		cmds = append(cmds, m.checkTurn(t))
	}
	m.reloads.pending = m.reloads.pending || ch.Files || ch.Refs
	m.allFilesPending = m.allFilesPending || ch.Files || ch.Dirs
	m.reloadIfDue()
	if ch.Refs {
		cmds = append(cmds, m.reloadPR())
	}
	return tea.Batch(cmds...)
}

func (m *model) reloadIfDue() {
	if m.mode == modeComment {
		return
	}
	now := time.Now()
	// The Files tab marks the directories with changes.
	if m.tab != tabPR && m.reloads.pending && !m.reloads.running &&
		!now.Before(m.reloads.at) && !now.Before(m.reloads.retry.at) {
		m.reloads.want = true
	}
	searching := m.overlay != nil && m.overlay.kind == overlaySearch
	if (m.tab == tabAllFiles || searching) && m.allFilesPending {
		m.reloadAllFiles()
	}
}
