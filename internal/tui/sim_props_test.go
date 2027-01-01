package tui

// The properties: what a user always expects, whatever happens. A normal test
// plays one script and expects one screen. A property holds after each step of
// each script, so TestSim can check it on random ones. It compares the screen
// before and after the step with the files, with git, and with what the user
// typed. It must not ask the code that it checks.
//
// To add one, write a function that returns "" or what the user sees, and add
// it to the list. Then run many seeds: a random script finds each exception
// that you did not think of.

import (
	"encoding/json/v2"
	"fmt"
	"hash/fnv"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/render"
	"github.com/rednafi/rexdiff/internal/review"
	"github.com/rednafi/rexdiff/internal/termtext"
	"github.com/rednafi/rexdiff/internal/vcs"
)

// broken returns "" if the property holds, or else what the user sees.
type property struct {
	name   string
	broken func(*step) string
}

var properties = []property{
	// A change of the files or of the view keeps the cursor and the selection
	// on the same code.
	{"place-kept", placeKept},
	// The first frame is right. The next message does not scroll it.
	{"frame-final", frameFinal},
	// Enter in a list or in go to line puts the cursor on what it names.
	{"jump-lands", jumpLands},
	// Each comment on the file that shows is below its line.
	{"comment-shows", commentShows},
	// A comment is stale if its code changed, and only then.
	{"stale-true", staleTrue},
	// A comment stays on its code when the file changes.
	{"comment-follows", commentFollows},
	// Each text that the user typed is in rexdiff, the agent or the clipboard.
	{"text-kept", textKept},
	// The review names files that exist from where the agent works.
	{"review-names-file", reviewNamesFile},
	// When all is quiet, the list is what git has, or the screen says why not.
	{"list-true", listTrue},
	{"turn-true", turnTrue},
	// No key waits for a minute, and the changes load.
	{"keys-arrive", keysArrive},
	// The screen says so for as long as git fails.
	{"error-stays", errorStays},
	// rexdiff changes no file of the user, and makes no deleted directory again.
	{"files-kept", filesKept},
	// The file search knows each file that was there when it opened.
	{"search-complete", searchComplete},
	// A filter puts the cursor on the best match.
	{"best-match", bestMatch},
	// Blanks around a pasted query hide no match.
	{"paste-finds", pasteFinds},
	// A click on a screen row acts on what that row shows.
	{"rows-match", rowsMatch},
	// A clicked row stays under the mouse, so a second click hits it too.
	{"clicked-row-stays", clickedRowStays},
	// A click on a link opens it.
	{"link-opens", linkOpens},
	// A drag over code copies the source, not the screen.
	{"copy-is-source", copyIsSource},
	// While the user types, the box is on the screen.
	{"input-shows", inputShows},
	// Sideways scroll stops at the end of the longest line.
	{"code-shows", codeShows},
	// A key that the bottom line names works.
	{"hints-work", hintsWork},
	// The help names each key.
	{"help-complete", helpComplete},
	// Esc in a box leads back to where the box was opened.
	{"esc-leads-back", escLeadsBack},
	// The comment box stays on the file of its comment.
	{"box-on-its-file", boxOnItsFile},
}

// A step has the screen before and after it.
type step struct {
	*sim
	kind, arg      string
	seconds        int    // of a settle
	wrong          string // how the list differs from git after a settle
	gitErr         error
	before, after  look
	copied, opened string // what the fake tools got
	sent           string
	openedFrom     *look // the screen before the box that showed until this step opened
}

// A look is what the user sees and has at one moment.
type look struct {
	frame    string
	rows     []string // the frame without styles
	caret    *tea.Cursor
	tab      tab
	mode     mode
	scope    Scope
	path     string
	text     [2]string // of the shown file, by side
	row      int       // of the cursor
	line     [2]int    // the lines on the cursor row, by side, or 0
	from     [2]int    // the same where the selection starts
	onFold   bool
	rendered bool
	inList   bool        // the file list has the focus
	box      overlayKind // or -1
	query    string
	item     string
	goal     jump   // where Enter in the box leads
	typed    string // in the comment box
	edits    bool   // the box has a comment that exists
	comments map[int]review.Comment
	message  string
	busy     bool // keys wait for git
}

func (s *sim) look() look {
	m, p := s.m, s.m.curPane()
	v := m.View()
	l := look{
		frame: v.Content, rows: strings.Split(ansi.Strip(v.Content), "\n"), caret: v.Cursor,
		tab: m.tab, mode: m.mode, scope: m.scope, path: p.path,
		text: [2]string{m.contentFor(p.path, render.SideOld), m.contentFor(p.path, render.SideNew)},
		row:  p.cur, line: linesAt(p, p.cur), from: linesAt(p, p.selStart),
		onFold: m.cursorOnFold(), rendered: p.srcRows != nil, inList: m.navigatorFocused,
		box: -1, comments: map[int]review.Comment{}, message: m.flashText,
		busy: len(m.held) > 0 || m.waiting() || m.allFiles.jump != nil,
	}
	for _, c := range m.comments.All() {
		l.comments[c.ID] = *c
	}
	switch m.mode {
	case modeComment:
		l.typed, l.edits = m.commentInput.Value(), m.draft.editID != 0
	case modeFind:
		l.query = m.find.input.Value()
	case modeOverlay:
		l.box, l.query = m.overlay.kind, m.overlay.input.Value()
		if it := m.overlay.curItem(); it != nil {
			l.item, l.goal = it.label, s.goal(it)
		}
		if n, ok := parseLineNum(l.query); ok && l.box == overlayGotoLine {
			l.goal = jump{path: p.path, side: render.SideNew, line: n}
		}
	}
	return l
}

func linesAt(p *pane, row int) [2]int {
	if row < 0 || row >= len(p.rows) {
		return [2]int{}
	}
	return [2]int{p.rows[row].Line(render.SideOld), p.rows[row].Line(render.SideNew)}
}

// lineOf returns "" if text has no line n.
func lineOf(text string, n int) string {
	if ls := render.SplitLines(text); n >= 1 && n <= len(ls) {
		return ls[n-1]
	}
	return ""
}

// judge checks the properties of the sim after a step.
func (s *sim) judge(line string, before look) error {
	st := &step{
		sim: s, before: before, after: s.now,
		copied: s.took("clipboard"), opened: s.took("opened"), sent: pasted(s.took("agent.got")),
	}
	st.kind, st.arg, _ = strings.Cut(line, " ")
	if st.kind == "settle" {
		st.seconds, _ = strconv.Atoi(st.arg)
		if !exists(filepath.Join(s.dir, "many")) || st.seconds >= 60 { // it takes git long to read them
			st.wrong, st.gitErr = s.compare()
		}
	}
	s.given += st.copied + st.sent
	st.openedFrom = s.opener
	s.noteOpener(st)
	if before.box != overlaySearch && s.now.box == overlaySearch {
		s.findable = s.allFiles()
	}
	for _, p := range properties {
		if why := p.broken(st); why != "" {
			return fmt.Errorf("%s: %s", p.name, why)
		}
	}
	if st.kind == "settle" {
		s.saved = s.now.typed
	}
	if st.kind == "settle" && st.wrong == "" && st.gitErr == nil {
		s.said = false
	}
	s.gone, s.strayed = !exists(s.dir), false
	return nil
}

// pasted returns the text of the paste events in the calls that the agent got.
func pasted(calls string) string {
	var text strings.Builder
	for call := range strings.Lines(calls) {
		var args struct {
			Event struct {
				Payload struct {
					Text string `json:"text"`
				} `json:"payload"`
			} `json:"event"`
		}
		_, params, _ := strings.Cut(call, " block.event ")
		if json.Unmarshal([]byte(params), &args) == nil {
			text.WriteString(args.Event.Payload.Text)
		}
	}
	return text.String()
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// byUser is false for a step that is only time, messages and files.
func (st *step) byUser() bool {
	return !slices.Contains([]string{"deliver", "sleep", "settle", "fs", "write", "sh", "agent", "git", "rex", "pr", "fault"}, st.kind)
}

// small is true if the screen has no room for what the property looks at.
func (st *step) small() bool { return st.w < 40 || st.h < 16 }

func placeKept(st *step) string {
	b, a := &st.before, &st.after
	view := st.kind == "resize" || st.kind == "key" && slices.Contains([]string{"w", "|", "z", "p", "<", ">"}, st.arg)
	same := b.tab == a.tab && b.scope == a.scope && b.path == a.path && b.mode == a.mode && b.rendered == a.rendered
	if st.byUser() && !view || !same || st.strayed || b.busy || a.path == "" {
		return ""
	}
	if view && b.row == 0 && a.row > 0 && b.line == [2]int{} {
		return fmt.Sprintf("the cursor was on the first row and is now on row %d", a.row+1)
	}
	if code := st.left(b.line, a.line); code != "" && !a.onFold {
		return fmt.Sprintf("the cursor was on %q and is now on %q", code, lineOf(a.text[1], a.line[1]))
	}
	if code := st.left(b.from, a.from); code != "" {
		return fmt.Sprintf("the selection started on %q and now starts on %q", code, lineOf(a.text[1], a.from[1]))
	}
	return ""
}

func frameFinal(st *step) string {
	st.m.scrollToCursor()
	if next := st.m.View().Content; next != st.after.frame {
		return "the next message scrolls the screen to\n" + ansi.Strip(next)
	}
	return ""
}

// left returns the code of the row at the lines from, if the row at the lines
// to has other code, and the pane still shows the code. It ignores code that
// is on several lines, because then nobody can say where it went.
func (st *step) left(from, to [2]int) string {
	b, a, code := &st.before, &st.after, ""
	for side := range from {
		c := lineOf(b.text[side], from[side])
		if from[side] > 0 && to[side] > 0 && c == lineOf(a.text[side], to[side]) {
			return ""
		}
		if render.Side(side) == render.SideOld && from[render.SideNew] > 0 && a.text[render.SideNew] != "" {
			continue // after an edit of the line, the cursor goes to its new code
		}
		at := onlyLine(a.text[side], c)
		if onlyLine(b.text[side], c) > 0 && at > 0 && st.m.curPane().rowOf(render.Side(side), at) >= 0 {
			code = c
		}
	}
	return code
}

// onlyLine returns the number of the one line that is code, or 0.
func onlyLine(text, code string) int {
	at := 0
	for i, l := range render.SplitLines(text) {
		if l == code && strings.TrimSpace(code) != "" {
			if at > 0 {
				return 0
			}
			at = i + 1
		}
	}
	return at
}

// A jump is a place that the user picked in a list. It has the line or its
// code. Without both, only the file counts.
type jump struct {
	landed bool // the pane showed the file at once
	path   string
	side   render.Side
	line   int
	code   string
	rev    string
}

func (s *sim) goal(it *overlayItem) jump {
	switch s.m.overlay.kind {
	case overlaySearch:
		j := jump{path: it.id, side: render.SideNew}
		if it.line > 0 {
			_, j.code, _ = strings.Cut(it.label, ": ")
		}
		return j
	case overlayComments:
		if c := s.m.comments.Find(it.comment); c != nil && !c.Stale {
			return jump{path: c.Path, side: renderSide(c.Side), line: c.Start, rev: c.Anchor.Rev}
		}
	}
	return jump{}
}

func jumpLands(st *step) string {
	j := st.jump
	switch {
	case st.kind == "key" && st.arg == "enter" && !st.before.busy && st.after.mode == modeNormal:
		st.jump = st.before.goal
		st.jump.landed = st.after.path == st.jump.path
		return ""
	case st.kind == "deliver" || st.kind == "sleep":
		return ""
	}
	st.jump = jump{}
	a := &st.after
	if st.kind != "settle" || j.path == "" || a.busy || a.rendered || st.before.message != "" {
		return ""
	}
	last := len(render.SplitLines(a.text[j.side]))
	code := lineOf(a.text[j.side], a.line[j.side])
	switch {
	case a.path != j.path && j.landed && !st.lists(a.tab, j.path):
		// The jump was right, and then a reload took the file out of the
		// list. The next file shows, as for a file that the user reads.
	case a.path != j.path:
		return fmt.Sprintf("the jump was to %s, and the pane shows %q", j.path, a.path)
	case j.rev != "" && j.rev != st.m.diffRev():
		return fmt.Sprintf("the jump was to %s in %s, and the pane shows another diff", j.path, j.rev)
	case j.line > 0 && a.line[j.side] != min(j.line, last), !strings.Contains(code, strings.TrimSpace(j.code)):
		return fmt.Sprintf("the jump was to %s:%d %q, and the cursor is on line %d %q", j.path, j.line, j.code, a.line[j.side], code)
	}
	return ""
}

// lists reports whether the file list of a tab has path.
func (st *step) lists(t tab, path string) bool {
	if t == tabAllFiles {
		return slices.ContainsFunc(st.m.allFiles.entries, func(e vcs.Entry) bool { return e.Path == path })
	}
	return indexOfFile(st.m.changes.files, path) >= 0
}

func commentShows(st *step) string {
	m, p := st.m, st.m.curPane()
	if len(st.after.comments) == 0 || p.path == "" || m.mode != modeNormal || st.after.busy {
		return ""
	}
	top := p.top
	p.top = 0
	_, _, shown := m.mainLines(1<<20, nil) // the whole pane
	p.top = top
	for _, c := range m.comments.All() {
		here := c.Anchor == m.curAnchor() && c.Path == p.path && p.rowOf(renderSide(c.Side), c.End) >= 0
		if here && !slices.Contains(shown, c) {
			return fmt.Sprintf("the pane shows %s but not its comment %q", c.Location(), c.Text)
		}
	}
	return ""
}

func staleTrue(st *step) string {
	if st.kind != "settle" || st.after.busy || st.after.mode == modeComment {
		return "" // the files stay as they are until the comment box closes
	}
	for _, c := range st.m.comments.All() {
		onScreen := st.after.box == overlayComments || slices.Contains(st.m.commentsOn(st.m.tab, st.after.path), c)
		if !onScreen {
			continue // rexdiff looks at the file when the comment shows
		}
		b, err := readAsGit(filepath.Join(st.dir, c.Path))
		if err != nil || c.Side == review.SideOld || c.Anchor.Rev != "" {
			continue // the old side depends on the scope, and a commit does not change
		}
		now := *c
		now.Follow(string(b))
		stale, changed := c.Stale, now.Stale
		if stale && !changed {
			return c.Location() + " is stale, but its code did not change"
		}
		// A binary file has no lines.
		if !stale && changed && !strings.Contains(string(b), "\x00") {
			return c.Location() + " is not stale, but its code changed"
		}
	}
	return ""
}

func commentFollows(st *step) string {
	b, a := &st.before, &st.after
	if b.path != a.path || b.tab != a.tab || b.scope != a.scope || b.busy || a.busy {
		return ""
	}
	for id, was := range b.comments {
		now, ok := a.comments[id]
		if !ok || was.Path != a.path || was.Anchor.Rev != "" || was.Stale || was.Start != was.End {
			continue // nobody can say where a part of the lines belongs
		}
		code := lineOf(b.text[was.Side], was.Start)
		at := onlyLine(a.text[was.Side], code)
		if onlyLine(b.text[was.Side], code) > 0 && at > 0 && now.Start != at {
			return fmt.Sprintf("the comment %q was on %q, which is now line %d, and the comment is on line %d", was.Text, code, at, now.Start)
		}
	}
	return ""
}

// readAsGit returns the target of a symbolic link, not the file behind it.
func readAsGit(path string) ([]byte, error) {
	if target, err := os.Readlink(path); err == nil {
		return []byte(target), nil
	}
	return os.ReadFile(path)
}

func textKept(st *step) string {
	b, a := &st.before, &st.after
	if !exists(st.dir) {
		return "" // the comments are in the repository, and somebody deleted it
	}
	for id, c := range b.comments {
		if now, ok := a.comments[id]; (!ok || now.Text != c.Text) && b.mode != modeComment && st.arg != "Q" && !st.has(c.Text) {
			return fmt.Sprintf("the comment %q is gone", c.Text)
		}
	}
	if b.mode != modeComment || st.kind == "crash" && b.typed != st.saved {
		return ""
	}
	if a.mode != modeComment {
		switch blank := strings.TrimSpace(b.typed) == ""; {
		case !blank && !st.has(b.typed):
			return fmt.Sprintf("the comment box closed and %q is gone", b.typed)
		case blank && b.edits && st.arg == "enter" && a.message == b.message && len(a.comments) == len(b.comments):
			return "Enter closed the empty box, the comment has its old text, and nothing says so"
		}
		return ""
	}
	switch lines := strings.Count(b.typed, "\n"); {
	case st.kind == "key" && st.arg == "shift+enter" && a.typed == b.typed && !b.busy:
		return fmt.Sprintf("a new line after line %d does nothing", lines+1)
	case st.kind == "paste":
		want := lines + strings.Count(unixLines(unquote(st.arg)), "\n")
		if got := strings.Count(a.typed, "\n"); got < want {
			return fmt.Sprintf("the text has %d lines after the paste, and the box kept %d", want+1, got+1)
		}
	}
	return ""
}

// has reports whether each line of text is in a comment, in the text that ↑
// brings back, in the agent or on the clipboard. The review leaves out the
// characters that termtext removes.
func (st *step) has(text string) bool {
	places := append([]string{st.given}, st.m.canceled...)
	for _, c := range st.after.comments {
		places = append(places, c.Text)
	}
	all := termtext.Plain(strings.Join(places, "\n"))
	for l := range strings.SplitSeq(termtext.Plain(text), "\n") {
		if !strings.Contains(all, strings.TrimSpace(l)) {
			return false
		}
	}
	return true
}

func reviewNamesFile(st *step) string {
	for id, c := range st.before.comments {
		file := filepath.Join(st.dir, c.Path)
		rel, _ := filepath.Rel(st.agentDir, file)
		if _, ok := st.after.comments[id]; ok || st.sent == "" || !exists(file) {
			continue
		}
		names := []string{rel, file}
		if exists(file + ".moved") { // from the rename op, and git reset brought file back
			names = append(names, rel+".moved", file+".moved")
		}
		if !slices.ContainsFunc(names, func(n string) bool { return strings.Contains(st.sent, termtext.Quote(n)+":") }) {
			return fmt.Sprintf("an agent in %s got a review without %q: %s", st.agentDir, rel, st.sent)
		}
	}
	return ""
}

func listTrue(st *step) string {
	if st.m.scope == ScopeLastTurn {
		return ""
	}
	return st.notSaid()
}

func turnTrue(st *step) string {
	// rexdiff can miss the start of a turn, for example while git fails. The
	// screen then says so in place of a list.
	if st.m.scope != ScopeLastTurn || len(st.m.changes.files) == 0 && st.admits() {
		return ""
	}
	return st.notSaid()
}

// notSaid returns the error of the list. For a minute, or while a fault
// lasts, an error on the screen excuses it.
func (st *step) notSaid() string {
	if st.said && (st.faulty || st.seconds < 60) {
		return ""
	}
	return st.wrong
}

func keysArrive(st *step) string {
	switch {
	case st.seconds < 60 || st.faulty:
		return ""
	case len(st.m.held) > 0:
		return fmt.Sprintf("%d keys or clicks still wait", len(st.m.held))
	case !st.m.changesLoaded:
		return "the changes do not load"
	}
	return ""
}

func errorStays(st *step) string {
	switch {
	case st.kind != "settle" || st.m.tab != tabChanges || st.m.mode != modeNormal || st.small() || st.admits():
		return ""
	case st.gitErr != nil:
		return fmt.Sprintf("git cannot read the repository, and the screen does not say so: %v", st.gitErr)
	case st.wrong != "" && st.said:
		return "the error is gone from the screen, but " + st.wrong
	}
	return ""
}

// compare says how the list differs from git. err is not nil if git itself
// cannot tell.
func (s *sim) compare() (wrong string, err error) {
	m := s.m
	if m.tab != tabChanges || m.mode == modeComment || m.changes.tooMany > 0 || s.now.busy {
		return "", nil
	}
	want, err := s.changed()
	if err != nil || want == nil {
		return "", err
	}
	var got []string
	for _, f := range m.changes.files {
		got = append(got, f.Path)
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		return fmt.Sprintf("%s lists %q, and git has %q. The screen says %q", m.scope, got, want, s.now.message+m.changes.pane.note), nil
	}
	for _, f := range m.changes.files {
		full := filepath.Join(s.dir, f.Path)
		info, err := os.Lstat(full)
		if err != nil || !info.Mode().IsRegular() || f.Err != nil || f.Status == vcs.StatusDeleted {
			continue // git can ignore a file since the start of the turn, and then it is deleted
		}
		if b, err := os.ReadFile(full); err == nil && string(b) != f.NewText {
			return fmt.Sprintf("%s has %q, and the pane has %q", f.Path, truncate(string(b), 60), truncate(f.NewText, 60)), nil
		}
	}
	return "", nil
}

// changed lists the files that differ in the scope that shows, as git sees
// it. It returns nil if there is nothing to compare with.
func (s *sim) changed() ([]string, error) {
	if s.m.scope == scopeCommits || s.m.scope == ScopeLastTurn && s.lastTurn == "" && !s.turnRuns {
		return nil, nil
	}
	from := "HEAD"
	now, err := s.tree()
	if err != nil {
		return nil, err
	}
	switch s.m.scope {
	case ScopeBranch:
		base := "main"
		if saved, err := s.git("cat-file", "blob", "refs/worktree/rexdiff/base-pick"); err == nil {
			base = strings.TrimSpace(saved)
		}
		if from, err = s.git("merge-base", base, "HEAD"); err != nil {
			return nil, err
		}
	case ScopeLastTurn:
		if from = s.lastTurn; s.turnRuns && now != s.turnFrom {
			from = s.turnFrom
		}
		if from == "" {
			return nil, nil
		}
	}
	out, err := s.git("diff", "--name-only", "-z", "--find-renames", strings.TrimSpace(from), now)
	paths := slices.DeleteFunc(strings.Split(out, "\x00"), func(p string) bool { return p == "" })
	slices.Sort(paths)
	return paths, err
}

// problem matches what the screen says when the list can be wrong.
var problem = regexp.MustCompile("failed|do not show|git is slow")

func (s *sim) admits() bool {
	note := s.m.changes.pane.note
	return problem.MatchString(s.m.View().Content) || s.m.tab == tabChanges && note != "" && note != "no changes"
}

func filesKept(st *step) string {
	if st.gone && exists(st.dir) && (st.kind == "settle" || st.kind == "restart" || st.kind == "crash") {
		return "rexdiff makes the deleted repository again"
	}
	if st.kind != "settle" {
		return ""
	}
	files := st.userFiles()
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if st.files[name] != files[name] {
			return "rexdiff writes to " + name
		}
	}
	if len(files) < len(st.files) {
		return "rexdiff deletes a file"
	}
	return ""
}

// userFiles returns a hash of each file that rexdiff must not touch.
func (s *sim) userFiles() map[string]uint64 {
	// The rest is what the test and rexdiff themselves write, and a directory
	// of 3000 files.
	skip := []string{
		"tools", "tmp", "objects", "index", "repo/many",
		"repo/.git/objects", "repo/.git/rexdiff", "repo/.git/refs/worktree",
	}
	files := map[string]uint64{}
	_ = fs.WalkDir(os.DirFS(s.root), ".", func(name string, d fs.DirEntry, err error) error {
		switch {
		case slices.Contains(skip, name) && d != nil && d.IsDir():
			return fs.SkipDir
		case err != nil || d.IsDir() || slices.Contains(skip, name):
			return nil //nolint:nilerr // skip what cannot be read
		}
		b, _ := os.ReadFile(filepath.Join(s.root, name))
		h := fnv.New64a()
		_, _ = h.Write(b)
		files[name] = h.Sum64()
		return nil
	})
	return files
}

func searchComplete(st *step) string {
	if st.kind != "settle" || st.after.box != overlaySearch || st.admits() {
		return ""
	}
	now := st.allFiles() // a file can be gone or ignored since then
	for _, path := range st.findable {
		if slices.Contains(now, path) && exists(filepath.Join(st.dir, path)) && !slices.Contains(st.m.overlay.search.paths, path) {
			return fmt.Sprintf("the search does not know the file %q", path)
		}
	}
	return ""
}

// allFiles lists the files that git tracks or does not ignore.
func (s *sim) allFiles() []string {
	if _, err := s.tree(); err != nil {
		return nil
	}
	out, _ := s.git("ls-files", "-z") // tree has added each file to this index
	return strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
}

func bestMatch(st *step) string {
	b, a := &st.before, &st.after
	if a.box < 0 || a.box != b.box || a.query == b.query || a.query == "" || len(st.m.overlay.shown) == 0 {
		return ""
	}
	best := 0
	for !st.m.overlay.canHaveCursor(best) && best < len(st.m.overlay.shown)-1 {
		best++
	}
	if st.m.overlay.cur == best || st.m.overlay.curItem() == nil {
		return ""
	}
	return fmt.Sprintf("the query %q matches %q best, but the cursor is on %q",
		a.query, st.m.overlay.items[st.m.overlay.shown[best]].label, a.item)
}

func pasteFinds(st *step) string {
	q, m := st.after.query, st.m
	t := strings.TrimSpace(q)
	if st.kind != "paste" || t == q || t == "" {
		return ""
	}
	hidden := false
	switch {
	case m.mode == modeFind:
		hidden = len(m.findHits(q)) == 0 && len(m.findHits(t)) > 0
	case st.after.box == overlaySearch && !m.overlay.search.grep:
		hidden = len(m.overlay.shown) == 0 && slices.ContainsFunc(m.overlay.search.paths,
			func(path string) bool { return strings.Contains(path, t) })
	}
	if !hidden {
		return ""
	}
	return fmt.Sprintf("the query %q finds nothing, but %q does", q, t)
}

func rowsMatch(st *step) string {
	m := st.m
	if m.overlay != nil || st.small() || m.emptyNote() != "" {
		return ""
	}
	lines, rowAt, _ := m.mainLines(m.shownMainHeight(), m.shownHits())
	for i, row := range rowAt {
		y := m.mainY() + i
		if row < 0 || y >= bodyY+m.shownBodyHeight() { // the key list can take the whole body
			continue
		}
		want := strings.TrimSpace(ansi.Truncate(ansi.Strip(lines[i]), m.mainWidth(), ""))
		got := strings.TrimSpace(ansi.Cut(st.after.rows[y], m.mainX(), m.mainX()+m.mainWidth()))
		if !strings.HasPrefix(got, want) {
			return fmt.Sprintf("screen row %d shows %q, but a click there acts on %q", y, got, want)
		}
	}
	return ""
}

func clickedRowStays(st *step) string {
	b, a, m := &st.before, &st.after, st.m
	x, y := st.mouse.X, st.mouse.Y
	if st.kind != "click" || b.busy || st.small() || b.box != a.box || b.mode != a.mode || b.tab != a.tab || y < 0 || y >= len(b.rows) {
		return ""
	}
	from, to := 0, 0
	switch {
	case m.overlay != nil:
		var box string
		var boxY, itemsY int
		box, from, boxY, itemsY = m.overlayBox()
		to = from + ansi.StringWidth(strings.SplitN(box, "\n", 2)[0])
		ov := m.overlay
		// Only list rows stay put under clicks; hint bars, search chips, and scrollbars act.
		idx := y - boxY - itemsY
		innerX, inner := x-(from+2), to-from-4
		onScrollbar := ov.scrollCol >= 0 && innerX >= ov.scrollCol && innerX < inner
		if idx < ov.itemsLo || idx >= min(len(ov.shown), ov.itemsHi) || onScrollbar {
			return ""
		}
	case m.inNavigator(x, y) && y > m.navigatorY():
		from = m.navigatorX()
		to = from + m.navigatorWidth()
	}
	if x < from || x >= to {
		return ""
	}
	was, is := rowText(ansi.Cut(b.rows[y], from, to)), rowText(ansi.Cut(a.rows[y], from, to))
	if was == is {
		return ""
	}
	return fmt.Sprintf("the click was on %q, and now %q is under the mouse", was, is)
}

var blanks = regexp.MustCompile(`\s+`)

// rowText drops the marks around the text of a row in a list.
func rowText(row string) string {
	return strings.Trim(blanks.ReplaceAllString(row, " "), " │▎┃▶▸▾")
}

func linkOpens(st *step) string {
	b := &st.before
	x, y := st.mouse.X, st.mouse.Y
	if st.kind != "click" || b.mode != modeNormal || b.busy || y < 0 || y >= len(b.rows) || x < 0 || st.opened != "" {
		return ""
	}
	left, right := ansi.Truncate(b.rows[y], x, ""), ansi.TruncateLeft(b.rows[y], x, "")
	word := left[strings.LastIndexByte(left, ' ')+1:] + right
	if !strings.HasPrefix(word, "http://") {
		return ""
	}
	return fmt.Sprintf("the click was on %q and nothing opened", strings.TrimSpace(b.rows[y]))
}

func copyIsSource(st *step) string {
	b := &st.before
	if st.kind != "drag" && st.kind != "click" || b.tab == tabPR || b.rendered || b.text == [2]string{} {
		return ""
	}
	src := string([]rune(b.text[0] + "\n" + b.text[1] + "\n" + b.path)) // bytes that are not UTF-8 become U+FFFD
	for l := range strings.SplitSeq(st.copied, "\n") {
		if !strings.Contains(src, l) {
			return fmt.Sprintf("the clipboard has %q, which is not in the file", l)
		}
	}
	return ""
}

func inputShows(st *step) string {
	m, a := st.m, &st.after
	typing := a.mode == modeComment || a.mode == modeFind || a.box >= 0 && m.overlay.hasInput()
	if !typing || st.kind != "key" && st.kind != "text" && st.kind != "paste" || a.busy || st.small() || a.caret != nil {
		return ""
	}
	return "the user types, but the box is not on the screen"
}

func codeShows(st *step) string {
	p := st.m.curPane()
	if p.scrollX == 0 || p.diff == nil || !st.byUser() {
		return ""
	}
	const tabWidth = 8
	widest := 0
	for _, text := range st.after.text {
		for l := range strings.Lines(text) {
			widest = max(widest, ansi.StringWidth(l)+tabWidth*strings.Count(l, "\t"))
		}
	}
	if p.scrollX < widest+scrollStep {
		return ""
	}
	return fmt.Sprintf("the pane is %d columns to the right, and the longest line has %d", p.scrollX, widest)
}

// hintsWork reads the bottom line, such as " c comment  ]/[ next/prev change".
func hintsWork(st *step) string {
	b, a := &st.before, &st.after
	if st.kind != "key" || b.mode != modeNormal || b.busy || st.small() {
		return ""
	}
	named := false
	for hint := range strings.SplitSeq(b.rows[len(b.rows)-1], "  ") {
		keys, _, _ := strings.Cut(strings.TrimSpace(hint), " ")
		named = named || slices.Contains(strings.Split(keys, "/"), st.arg)
	}
	if !named || !strings.Contains(a.message, "press ") || a.message == b.message {
		return ""
	}
	return fmt.Sprintf("the bottom line names the key %s, but it only says %q", st.arg, a.message)
}

func helpComplete(st *step) string {
	m := st.m
	if m.overlay == nil || m.overlay.kind != overlayHelp || m.overlay.input.Value() != "" || st.h < 60 || st.w < 50 {
		return ""
	}
	second := map[string]bool{} // "j/k move" also names k
	for _, a := range keyActions {
		mod, keys := cutModifier(a.helpKey)
		for _, k := range strings.Split(keys, "/")[1:] {
			second[mod+k] = true
		}
	}
	for _, a := range keyActions {
		inPrompt := a.name == "quit-discard" // the question before quitting names it
		help := a.help
		if a.name == "split" && m.splitShown() {
			help = "top to bottom"
		}
		if a.name == "navigator-hide" && m.navigatorHidden {
			help = "show list"
		}
		if a.name != "" && !inPrompt && !second[a.helpKey] && !strings.Contains(ansi.Strip(st.after.frame), help) {
			return fmt.Sprintf("at %d columns, the help does not show %q", st.w, a.helpKey+" "+help)
		}
	}
	return ""
}

// noteOpener keeps the screen from which the user opened the box that shows. It
// is nil if nobody can say where Esc leads.
func (s *sim) noteOpener(st *step) {
	b, a := &st.before, &st.after
	isBox := func(l *look) bool { return l.mode == modeOverlay || l.mode == modeFind }
	wentToMatch := a.mode == modeFind && st.kind == "key" && slices.Contains([]string{"enter", "shift+enter", "up", "down", "ctrl+n", "ctrl+p"}, st.arg)
	switch {
	case isBox(a) && b.mode == a.mode && b.box == a.box && !wentToMatch:
		// The same box is still open.
	case isBox(a) && !isBox(b) && !b.busy && st.kind == "key":
		s.opener = b
	default: // also if the key waited, and other keys ran before it
		s.opener = nil
	}
}

func escLeadsBack(st *step) string {
	b, a, from := &st.before, &st.after, st.openedFrom
	if st.kind != "key" || st.arg != "esc" || b.busy || from == nil || a.mode != modeNormal {
		return ""
	}
	place := func(l *look) string {
		return fmt.Sprintf("tab %d, %s, focus on the file list: %v", l.tab+1, l.scope, l.inList)
	}
	if was, is := place(from), place(a); was != is {
		return fmt.Sprintf("the box was opened in %s. Now: %s", was, is)
	}
	return ""
}

func boxOnItsFile(st *step) string {
	m := st.m
	if m.mode == modeComment && m.curPane().path != m.draft.Path {
		return fmt.Sprintf("the box for %s is open on %q", m.draft.Path, m.curPane().path)
	}
	return ""
}
