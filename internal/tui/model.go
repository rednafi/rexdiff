package tui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"image/color"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/proc"
	"github.com/rednafi/rexdiff/internal/render"
	"github.com/rednafi/rexdiff/internal/review"
	"github.com/rednafi/rexdiff/internal/rex"
	"github.com/rednafi/rexdiff/internal/termtext"
	"github.com/rednafi/rexdiff/internal/update"
	"github.com/rednafi/rexdiff/internal/vcs"
)

type tab int

const (
	tabChanges tab = iota
	tabAllFiles
	tabPR
)

const scopeCommits Scope = "commits"

// scopes is in the order that the header shows them.
var scopes = [...]Scope{ScopeUncommitted, ScopeBranch, ScopeLastTurn, scopeCommits}

func (s Scope) label() string { return strings.ReplaceAll(string(s), "-", " ") }

type mode int

const (
	modeNormal mode = iota
	modeComment
	modeOverlay
	modeFind
)

// String returns the name of the mode, for logging.
func (md mode) String() string {
	switch md {
	case modeNormal:
		return "normal"
	case modeComment:
		return "comment"
	case modeOverlay:
		return "overlay"
	case modeFind:
		return "find"
	}
	return "mode(" + strconv.Itoa(int(md)) + ")"
}

type pane struct {
	// lines is nil with a diff, which renders lazily. Read through line and count.
	lines []string
	rows  []render.Row // rows[i] is the source line that line(i) displays
	diff  *render.Diff // nil for Markdown or PR
	path  string       // "" if the pane takes no comments
	// srcRows are the rows of the source, and lastLine is the last source line
	// that each row shows. Both are only for rendered Markdown.
	srcRows  []render.Row
	lastLine []int
	cur      int
	top      int
	selStart int // the first row of the visual selection, or -1
	scrollX  int // in columns
	note     string
	renders  int // changes with the lines, so cached find results can tell
	// following keeps the cursor on screen. The mouse wheel clears it until
	// the user does something with the cursor. It stays false on the PR tab,
	// which has no cursor.
	following bool
	// hidden is the line that the user reads, if a fold hides it now. Another
	// scope can have that fold.
	hidden spot
}

func (p *pane) set(lines []string, rows []render.Row) {
	p.lines, p.rows, p.diff, p.srcRows = lines, rows, nil, nil
	p.renders++
	p.clamp()
}

func (p *pane) clamp() {
	p.cur = min(p.cur, p.last())
	p.top = min(p.top, p.last())
	if p.selStart >= len(p.rows) {
		p.selStart = -1
	}
}

func (p *pane) count() int {
	if p.diff != nil {
		return len(p.diff.Rows)
	}
	return len(p.lines)
}

func (p *pane) last() int { return max(p.count()-1, 0) }

func (p *pane) line(i int) string {
	if p.diff != nil {
		return p.diff.Line(i)
	}
	return p.lines[i]
}

func (p *pane) cont(i int) bool { return i > 0 && i < len(p.rows) && p.rows[i].Continued }

func (p *pane) lineStart(i int) int {
	for p.cont(i) {
		i--
	}
	return i
}

func (p *pane) lineEnd(i int) int {
	for p.cont(i + 1) {
		i++
	}
	return i
}

func (p *pane) reset() { p.cur, p.top, p.selStart, p.scrollX, p.hidden = 0, 0, -1, 0, spot{} }

func (p *pane) setDiff(d *render.Diff) {
	p.lines, p.rows, p.diff, p.srcRows = nil, d.Rows, d, nil
	p.renders++
	p.clamp()
}

func (p *pane) side(x int) (side render.Side, onGutter bool) {
	if p.diff == nil {
		return render.SideNew, false
	}
	return p.diff.SideAt(x)
}

type changedFile struct {
	vcs.File
	added, deleted int
	oldHash        uint64 // identifies the file's folds
}

func indexOfFile(files []changedFile, path string) int {
	return slices.IndexFunc(files, func(f changedFile) bool { return f.Path == path })
}

func (f changedFile) stat() string {
	switch {
	case errors.Is(f.Err, vcs.ErrBinary):
		return dimStyle.Render("binary")
	case errors.Is(f.Err, vcs.ErrDiffTooBig): // as in fileNote
		return dimStyle.Render("not shown")
	case errors.Is(f.Err, vcs.ErrTooBig):
		return dimStyle.Render("too large")
	case errors.Is(f.Err, vcs.ErrLost):
		return dimStyle.Render("lost")
	}
	return addedStyle.Render(fmt.Sprintf("+%d", f.added)) + " " +
		deletedStyle.Render(fmt.Sprintf("-%d", f.deleted))
}

type turnState struct {
	number  int
	app     string
	tree    string // the working tree at the start, or "" until the snapshot is ready
	running bool
	at      time.Time // when it started, or when it ended
}

type dragState struct {
	active                     bool
	moved                      bool
	gutter                     bool
	prefer                     render.Side
	startY, startX, endY, endX int
	link                       string // the URL under the initial press, or ""
	sep                        bool   // the drag resizes the file list
	overlayScroll              bool   // the drag moves an overlay scrollbar
	overlayScrollThumb         bool   // true when the drag started on the thumb itself
	overlayScrollStartY        int    // initial mouse Y on thumb press
	overlayScrollStartTop      int    // initial viewport top (helpTop or itemsLo) on thumb press
	overlayScrollOffset        int    // pointer offset within the scrollbar thumb for track clicks
}

// draft edits the comment with ID editID, if set. itemRow is the comment
// list row to return to, or -1.
type draft struct {
	review.Comment
	editID  int
	itemRow int
}

type changesTab struct {
	files     []changedFile
	tooMany   int // the changed file count if there are too many to show, else 0
	cur       int
	left      reading // the last file that went from the screen while the user read it
	navigator navigator
	pane      pane
}

type allFilesTab struct {
	entries              []vcs.Entry
	fileCount            int
	more                 int // how many entries the list leaves out, past maxListedFiles
	listing              listState
	listed               bool   // a read of the entries has finished, even if it failed
	listErr              string // of the last read, or ""
	jump                 *fileJump
	cur                  int
	navigator            navigator
	pane                 pane
	shownText, shownPath string
	shownErr             error
}

type prTab struct {
	pr        *vcs.PR
	err       string
	fetch     prFetch
	pane      pane
	place     *resumePane
	details   detailsState
	summaries map[int]summaryLine // by row
}

type agentState struct {
	app    string
	state  rex.State // "" if the agent reports no status
	since  time.Time
	cwd    string // "" if Rex does not know it
	hasCwd bool
	asking bool
}

type model struct {
	// ctx comes from Run. The model keeps it for git and Rex calls,
	// because the tea.Model methods do not take a context.
	ctx  context.Context //nolint:containedctx // see above
	repo *vcs.Repo
	// repoName is "" if the user did not pick the repository.
	repoName      string
	hasSubmodules bool
	rex           *rex.Client // nil outside Rex
	log           *slog.Logger
	env           []string

	cfg    config
	keys   keyMap
	notice string

	installer   *update.Installer // nil if rexdiff cannot update itself
	release     *update.Release
	updatePhase updatePhase
	resumePath  string
	switchRepo  string // absolute path of the submodule/repo chosen via R
	switchName  string // header label for switchRepo

	// The terminal size. Until the terminal reports it, w and h are a
	// guess and sized is false.
	w, h   int
	sized  bool
	bg, fg color.Color
	red    color.Color // the terminal's ANSI red, or nil
	green  color.Color // the terminal's ANSI green, or nil
	ticks  int

	// watch is nil before the first check and after a failed check. The
	// next check then makes a new watcher.
	watch      *vcs.Watcher
	watching   bool
	watchStart time.Time // of the last check
	// watchReset makes the next check call [vcs.Watcher.Reset] first. The
	// call is in the check command, because Reset waits for a check in
	// progress.
	watchReset      bool
	watchedDirs     []string
	watchedFile     string
	watchRetry      retryTimer
	allFilesPending bool
	reloads         reloadState
	shownTrees      string
	shownScope      Scope
	changesLoaded   bool
	held            []tea.Msg
	// The state from before a restart, until the first loads restore it.
	resumeChanges, resumeFiles *resumeState
	turnChecking               bool
	turnCheckAgain             bool // a file changed during the check

	tab           tab
	scope         Scope
	expandedFolds map[string]*expandedFolds
	base          string
	defaultBase   string
	baseFromFlag  bool
	oldest        string
	newest        string

	// turn is the latest turn that changed a file. pendingTurn runs now and
	// has not changed a file yet. Both can be nil.
	turn, pendingTurn *turnState
	turns             int // the number of the latest turn
	// shownTurn is the number of turn, or of the turn that forgetTurn left out.
	shownTurn int
	// turnUnknown is true if rexdiff has no files from the start of the last
	// turn, for example because the turn started too near a file write.
	turnUnknown bool
	turnSaves   *turnSaver
	tracker     rex.TurnTracker
	// agentsSampled is true after the first agent listing. State changes
	// before then can be wrong, so the tracker gets no states until then.
	agentsSampled bool
	sampleRetry   retryTimer
	// agentsGen counts reconnections to Rex and closed blocks. An agent list
	// with an older generation can have agents that are gone.
	agentsGen   int
	agentInRepo *bool // nil until known
	agentWaits  bool  // no agent works, and one waits for the user
	ownsDir     map[string]bool
	ownsAsking  map[string]bool
	ownsErr     string // already logged

	changes  changesTab
	allFiles allFilesTab
	readErr  string // already logged
	pr       prTab

	split             bool
	wrap              bool
	rendered          bool
	navigatorPosition position
	navigatorHidden   bool
	navigatorFocused  bool
	// crossStep is 1 or -1 after ] or [ went past the last change. The
	// next press in that direction jumps to crossPath. Otherwise it is 0.
	crossStep int
	crossPath string
	// navigatorWidthSet is in columns, or 0 for the default share.
	navigatorWidthSet int
	navigatorPct      int
	cache             render.Cache
	colorsTicking     bool

	comments review.Comments
	// pickedComment is the ID of the comment that the user last edited or
	// jumped to, or 0 after a new one.
	pickedComment int
	commentFiles  map[string]fileCopy
	commentInput  textarea.Model
	draft         *draft
	mode          mode
	overlay       *overlay
	recent        []string
	waitingMatch  *codeMatch // opens after the next reload, or nil
	grepStop      context.CancelCauseFunc
	grepGen       int
	fileGen       int
	find          findState
	findSides     sideLines
	markdown      render.MarkdownCache
	drag          dragState
	click         clickState
	shifted       clickState // the last click that closed or moved a list

	// commentBoxLine is the line of the main pane where the comment box
	// starts, or -1 if it is not shown. mainLines sets it.
	commentBoxLine int

	canceled  []string // the comment texts that Esc or a delete dropped, the last one at the end
	unsent    *review.Store
	unsentErr string

	// editorStarts is true until a terminal editor has its pane, or has
	// ended if it runs over rexdiff.
	editorStarts bool

	flashText  string
	flashUntil time.Time
	flashMoved time.Time // when flashText last changed, which moves the hints beside it
	hintClick  hintClick

	agents   map[string]*agentState
	sends    int
	lastSent string
	beside   string // the agent block in the pane beside rexdiff
}

func newModel(ctx context.Context, env []string, o Options, cfg config) model {
	ta := textarea.New()
	ta.ShowLineNumbers = false
	ta.Prompt = "│ "
	ta.MaxHeight = 0           // no limit on the lines
	ta.SetVirtualCursor(false) // View puts the terminal's cursor there
	ta.KeyMap.InsertNewline.SetKeys(defaultKeys().InsertNewline.Keys()...)
	ta.KeyMap.Paste.SetEnabled(false) // as in newInput
	ta.KeyMap.CopySelection.SetEnabled(false)

	m := model{
		ctx:          ctx,
		repo:         o.Repo,
		repoName:     o.RepoName,
		rex:          o.Rex,
		log:          o.Log,
		env:          env,
		notice:       o.Notice,
		installer:    o.Installer,
		w:            120,
		h:            40,
		base:         o.Base,
		baseFromFlag: o.Base != "",
		wrap:         o.Wrap,
		commentInput: ta,
		agents:       map[string]*agentState{},
		turnSaves:    &turnSaver{},
		unsent:       review.NewStore(o.Repo.StateDir()),
	}
	if m.log == nil {
		m.log = slog.New(slog.DiscardHandler)
	}
	gitCtx, done := proc.WithTimeout(ctx, gitTimeout, "startup")
	defer done(nil)
	if b, err := readBases(gitCtx, o.Repo); err != nil {
		m.log.Warn("base read failed", "err", err) // the branch scope reads it again
	} else {
		// The flag wins over the saved base.
		m.base, m.defaultBase = cmp.Or(m.base, b.picked), b.byDefault
	}
	if tree, ended := o.Repo.SavedTurn(gitCtx); tree != "" {
		m.turn = &turnState{tree: tree, running: !ended}
	}
	if o.Rex != nil && o.Agent != "" {
		// If Rex does not know the agent, the picker starts with none selected.
		ctx, cancel := proc.WithTimeout(ctx, rexTimeout, "rex resolve")
		m.beside, _ = o.Rex.ResolveBlock(ctx, o.Agent)
		cancel(nil)
	}
	m.changes.pane.selStart, m.allFiles.pane.selStart, m.pr.pane.selStart = -1, -1, -1
	m.commentBoxLine = -1
	m.followCursor()
	m.cfg = cfg
	m.keys = defaultKeys()
	m.keys.applyConfig(cfg.Keybindings)
	m.navigatorPosition, m.navigatorWidthSet, m.navigatorPct = cfg.FileList, cfg.FileListWidth, navigatorStackPct
	m.rendered = cfg.MarkdownView == markdownViewRendered
	m.split = cmp.Or(o.Layout, cfg.Layout) == LayoutSplit
	m.scope = cmp.Or(o.Scope, cfg.DefaultScope)
	return m
}

type (
	tickMsg struct{}

	// reloadDueMsg ends the pause after a reload. A change seen during the
	// pause then does not wait for the next tick.
	reloadDueMsg struct{}

	agentsMsg struct {
		agents []rex.Agent
		owns   map[string]bool
		err    error
		send   bool // the list is for sending a review, not for updating states
		gen    int
	}
	sentMsg struct {
		agent rex.Agent
		sent  map[int]string
		err   error
	}
	grepMsg struct {
		gen  int
		hits []vcs.Match
		more bool
		err  error
	}
	prMsg struct {
		gen int
		pr  *vcs.PR
		err error
	}
	prBranchMsg struct {
		gen    int
		branch string
		err    error
	}
	eventMsg      rex.Event
	editorPaneMsg struct {
		path, script string
		err          error
	}
	cwdMsg struct {
		block, cwd string
		owns       bool
		hasOwns    bool
		err        error
	}
	ownsMsg struct {
		dir string
		in  bool
		err error
	}
	editorDoneMsg struct {
		path string
		err  error
	}
	detachedMsg struct {
		what string
		err  error
	}
	releaseMsg struct {
		release update.Release
	}
	updatedMsg struct {
		err error
	}
)

var requestColors = []tea.Cmd{
	tea.RequestBackgroundColor,
	tea.RequestForegroundColor,
	requestPalette,
}

const colorsTick = 16 * time.Millisecond

type colorsMsg struct{}

func (m *model) awaitColors() tea.Cmd {
	if m.colorsTicking || !m.cache.Highlighting() {
		return nil
	}
	m.colorsTicking = true
	return tea.Tick(colorsTick, func(time.Time) tea.Msg { return colorsMsg{} })
}

const tickInterval = time.Second

func tick() tea.Cmd {
	return tea.Tick(tickInterval, func(time.Time) tea.Msg { return tickMsg{} })
}

// Init starts the ticks, the watcher and the first loads.
func (m *model) Init() tea.Cmd {
	cmds := []tea.Cmd{tick(), m.requestPR(true), m.watchChanges(), m.startReload(), m.startFiles(), m.checkSubmodules()}
	m.renderPR()
	cmds = append(cmds, requestColors...)
	if m.rex != nil {
		cmds = append(cmds, m.fetchAgents(agentsMsg{}))
	}
	if m.installer != nil {
		cmds = append(cmds, m.fetchRelease())
	}
	return tea.Batch(cmds...)
}

const flashTimeout = 4 * time.Second

// flash quotes s, because s can come from Rex or git.
func (m *model) flash(s string) {
	m.setFlash(termtext.Quote(s))
	m.flashUntil = time.Now().Add(flashTimeout)
}

func (m *model) setFlash(text string) {
	if text != m.flashText {
		m.flashText, m.flashMoved = text, time.Now()
	}
}

const gitTimeout = 5 * time.Second

// gitContext is for a short git call in Update. End it with done(nil).
func (m *model) gitContext(what string) (ctx context.Context, done context.CancelCauseFunc) {
	return proc.WithTimeout(m.ctx, gitTimeout, what)
}

// timed returns a command that runs fn with a time limit.
func (m *model) timed(d time.Duration, what string, fn func(context.Context) tea.Msg) tea.Cmd {
	ctx := m.ctx
	return func() tea.Msg {
		ctx, cancel := proc.WithTimeout(ctx, d, what)
		defer cancel(nil)
		return fn(ctx)
	}
}

// stoppable is like timed, but stop ends fn early. Give stop the reason.
func (m *model) stoppable(d time.Duration, what string, fn func(context.Context) tea.Msg) (cmd tea.Cmd, stop context.CancelCauseFunc) {
	ctx, stop := proc.WithTimeout(m.ctx, d, what)
	return func() tea.Msg {
		defer stop(nil)
		return fn(ctx)
	}, stop
}

// The reasons to stop a command early.
var (
	errSuperseded = errors.New("replaced by a newer request")
	errClosed     = errors.New("list closed")
)

// Update handles a message. After a self-update, it restarts when no work
// can be lost.
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	if m.holdInput(msg) {
		m.held = append(m.held, msg)
	} else {
		cmd = m.handleMsg(msg)
	}
	cmd = tea.Batch(cmd, m.releaseInput(), m.startReload(), m.startFiles())
	m.keepUnsent(msg)
	// The colors only draw the screen again, so they are not pending work.
	colors := m.awaitColors()
	if m.updatePhase == updateDone {
		// The new process runs its own ticks and watcher checks. They are
		// not pending work.
		hasPending := cmd != nil
		switch msg.(type) {
		case tickMsg, watchedMsg, reloadDueMsg:
			hasPending = false
		}
		if m.restartIfUpdated(hasPending) {
			return m, tea.Quit
		}
	}
	return m, tea.Batch(cmd, colors)
}

// scopeLoads reports whether the changes in the model are not those of the
// scope in the header.
func (m *model) scopeLoads() bool { return m.shownScope != m.scope }

func (m *model) waiting() bool {
	if m.waitingMatch != nil {
		return true
	}
	switch m.tab {
	case tabChanges:
		return m.scopeLoads()
	case tabAllFiles:
		return !m.allFiles.listed
	}
	return false
}

// holdInput keeps the input that needs what still loads. The user can always
// leave: ctrl+c drops what waits, and so does a key that closes a list. Other keys
// stay in order, because they can be the text of a comment.
func (m *model) holdInput(msg tea.Msg) bool {
	switch msg := msg.(type) {
	case tea.PasteMsg:
	case tea.KeyPressMsg:
		k := settingKey(msg)
		closesList := m.overlay != nil && m.listLoads() && (key.Matches(k, overlayKeys.Close) ||
			m.overlay.kind == overlayCommits && key.Matches(k, m.keys.CommitPick))
		if closesList || m.isCtrlC(k) && m.mode != modeComment {
			m.held = nil
			return false
		}
	case tea.MouseClickMsg:
		return m.clickWaits(msg.Mouse())
	case tea.MouseMotionMsg, tea.MouseReleaseMsg: // with their click
		return len(m.held) > 0 && m.overlay == nil
	default:
		return false
	}
	return len(m.held) > 0 || m.mustWait(msg)
}

// mustWait reports whether msg needs what still loads: the files of the tab,
// or the rows of a list.
func (m *model) mustWait(msg tea.Msg) bool {
	k, ok := msg.(tea.KeyPressMsg)
	if ok && m.overlay != nil && m.overlay.needsRows(k, &m.keys) && m.listLoads() {
		return true
	}
	if !m.waiting() || m.overlay != nil && m.overlay.kind == overlayQuit {
		return false
	}
	return !ok || m.mode != modeNormal || !m.isQuit(settingKey(k)) && !key.Matches(settingKey(k), m.keys.QuitDiscard,
		m.keys.TabChanges, m.keys.TabAllFiles, m.keys.TabPR)
}

func (m *model) releaseInput() tea.Cmd {
	var cmds []tea.Cmd
	for len(m.held) > 0 && !m.mustWait(m.held[0]) {
		msg := m.held[0]
		m.held = m.held[1:]
		cmds = append(cmds, m.handleMsg(msg))
	}
	return tea.Batch(cmds...)
}

func (m *model) handleMsg(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case changesMsg:
		m.onChanges(msg)
		m.restoreChanges()
		m.openWaitingMatch()
		if wait := time.Until(m.reloads.at); wait > 0 {
			cmd = tea.Tick(wait, func(time.Time) tea.Msg { return reloadDueMsg{} })
		}
	case reloadDueMsg:
		m.reloadIfDue()
	case filesMsg:
		cmd = m.onFiles(msg)
	case fileSearchMsg:
		m.onFileSearch(msg)
	case turnStartMsg:
		cmd = m.onTurnStart(msg)
	case turnCheckMsg:
		cmd = m.onTurnCheck(msg)
	case tea.WindowSizeMsg:
		m.click, m.drag = clickState{}, dragState{}
		m.w, m.h, m.sized = msg.Width, msg.Height, true
		m.rerender()
		cmd = redraw
	case tea.FocusMsg:
		m.requestReloadIfChanged()
	case tickMsg:
		cmd = tea.Batch(tick(), m.onTick())
		if m.inCommentsOverlay() {
			m.setCommentItems(m.overlay) // a comment can be stale now
		}
	case colorsMsg:
		m.colorsTicking = false
	case watchedMsg:
		cmd = m.onWatched(msg)
	case tea.BackgroundColorMsg:
		if !sameColor(m.bg, msg.Color) {
			m.bg = msg.Color
			m.rerender()
		}
	case tea.ForegroundColorMsg:
		if !sameColor(m.fg, msg.Color) {
			m.fg = msg.Color
			m.rerender()
		}
	case uv.UnknownOscEvent:
		m.onPalette(string(msg))
	case agentsMsg:
		cmd = m.onAgents(msg)
	case sentMsg:
		cmd = m.onSent(msg)
	case eventMsg:
		cmd = m.onEvent(rex.Event(msg))
	case prMsg:
		cmd = m.onPR(msg)
	case prBranchMsg:
		cmd = m.onPRBranch(msg)
	case grepMsg:
		m.onGrep(msg)
	case branchesMsg:
		m.onBranches(msg)
	case commitsMsg:
		m.onCommits(msg)
	case submodulesMsg:
		m.onSubmodules(msg)
	case hasSubmodulesMsg:
		m.hasSubmodules = msg.has
		if msg.has && m.repoName == "" && msg.name != "" {
			m.repoName = msg.name
		}
	case releaseMsg:
		m.release = &msg.release
	case updatedMsg:
		m.onUpdated(msg)
	case editorDoneMsg:
		m.onEditorDone(msg)
	case detachedMsg:
		m.flash(msg.what + " failed: " + msg.err.Error())
	case cwdMsg:
		cmd = m.onCwd(msg)
	case ownsMsg:
		cmd = m.onOwns(msg)
	case editorPaneMsg:
		cmd = m.onEditorPane(msg)
	case editCommentMsg:
		if m.inCommentsOverlay() {
			cmd = m.editListedComment(msg.id)
		}
	case tea.MouseClickMsg:
		cmd = m.onClick(msg.Mouse())
		if m.drag.sep {
			return cmd
		}
	case tea.MouseMotionMsg:
		m.onDrag(msg.Mouse())
	case tea.MouseReleaseMsg:
		cmd = m.onMouseUp(msg.Mouse()) // the comment box it opens can be off screen
	case tea.MouseWheelMsg:
		m.onWheel(msg.Mouse())
	case tea.PasteMsg:
		m.followCursor()
		cmd = m.onPaste(msg.Content)
	case tea.KeyPressMsg:
		if msg.Text == softHyphen {
			return nil
		}
		m.click = clickState{}
		cmd = m.onKey(msg)
	}
	m.scrollToCursor()
	return cmd
}

// redraw clears the screen after a resize. Bubble Tea limits a scroll to the
// old height, so a scroll during the resize can leave that limit, and the
// next frame would scroll inside it.
var redraw = tea.Sequence(tea.Raw(ansi.SaveCursor+ansi.SetTopBottomMargins(0, 0)+ansi.RestoreCursor), tea.ClearScreen)

func (m *model) followCursor() {
	m.changes.pane.following, m.allFiles.pane.following = true, true
	m.changes.navigator.following, m.allFiles.navigator.following = true, true
}

func (m *model) onKey(msg tea.KeyPressMsg) tea.Cmd {
	m.log.Debug("key", "key", m.loggedKey(msg), "mode", m.mode, "scope", m.scope)
	msg = layoutKey(msg, m.typing())
	if m.mode != modeComment { // the comment box has keys such as alt+shift+f
		msg = settingKey(msg)
	}
	// Keys other than ], [ or Esc cancel a pending jump to another file.
	// Keys in the quit prompt do not.
	inQuit := m.overlay != nil && m.overlay.kind == overlayQuit
	step := key.Matches(msg, m.keys.NextHunk, m.keys.PrevHunk)
	if !inQuit && !step && msg.Code != tea.KeyEscape {
		m.crossStep = 0
	}
	switch m.mode {
	case modeComment:
		m.followCursor()
		return m.updateComment(msg)
	case modeOverlay:
		return m.updateOverlay(msg)
	case modeFind:
		m.followCursor()
		return m.updateFind(msg)
	}
	return m.updateNormal(msg)
}

// typing is true if a key with text types it into an input.
func (m *model) typing() bool {
	return m.mode == modeComment || m.mode == modeFind ||
		m.mode == modeOverlay && m.overlay != nil && m.overlay.hasInput()
}

// loggedKey hides typed text from the debug log.
func (m *model) loggedKey(msg tea.KeyPressMsg) string {
	if m.typing() && msg.Text != "" {
		return "text"
	}
	return msg.String()
}

func (m *model) onPaste(text string) tea.Cmd {
	text = termtext.Plain(unixLines(text))
	// A copied line often has its line break or indent around it.
	query := tea.PasteMsg{Content: strings.TrimSpace(text)}
	var cmd tea.Cmd
	switch {
	case m.mode == modeComment:
		// The text area scrolls its view to the cursor only in Update.
		m.commentInput, cmd = m.commentInput.Update(tea.PasteMsg{Content: text})
	case m.overlay != nil && m.overlay.kind == overlayGotoLine:
		if n, ok := pastedLine(text); ok {
			m.overlay.input.SetValue(n)
		}
	case m.overlay != nil && m.overlay.hasInput():
		cmd = m.editInput(query)
	case m.mode == modeFind:
		cmd = m.editFind(query)
	}
	return cmd
}

// softHyphen would garble an input: Rex draws it one column wide, but its
// width counts as 0.
const softHyphen = "\u00ad"

// unixLines exists because terminals often paste \r\n, which the inputs
// read as two line breaks.
var unixLinesReplacer = strings.NewReplacer("\r\n", "\n", "\r", "\n", softHyphen, "")

func unixLines(s string) string {
	return unixLinesReplacer.Replace(s)
}

func (m *model) curPane() *pane {
	switch m.tab {
	case tabAllFiles:
		return &m.allFiles.pane
	case tabPR:
		return &m.pr.pane
	}
	return &m.changes.pane
}

func sameColor(a, b color.Color) bool {
	if a == nil || b == nil {
		return a == b
	}
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	return ar == br && ag == bg && ab == bb
}

func clamp(v, lo, hi int) int { return min(max(v, lo), hi) }

// keepUnsent saves after each change, but only on a tick while the user
// types.
func (m *model) keepUnsent(msg tea.Msg) {
	if _, ok := msg.(tickMsg); !ok && m.mode == modeComment {
		return
	}
	was := m.unsentErr
	if err := m.saveUnsent(); err != nil && m.unsentErr != was {
		m.log.Warn("save of the unsent comments failed", "err", err)
	}
}

func (m *model) unsentState() review.State {
	drafts, typed := m.canceled, m.typedText()
	if typed != "" {
		drafts = append(slices.Clone(drafts), typed)
	}
	return review.State{Comments: m.comments, Drafts: drafts, Typing: typed != ""}
}

func (m *model) saveUnsent() error {
	s := m.unsentState()
	err := m.unsent.Save(&s)
	m.unsentErr = ""
	if err != nil {
		m.unsentErr = "save of the comments failed: " + fileError(err)
	}
	return err
}

// restoreUnsent takes the comments of each rexdiff that ended with some.
func (m *model) restoreUnsent() {
	loaded, errs := m.unsent.Load()
	for _, fe := range errs {
		// Keep the file, because it can still have readable text.
		m.log.Warn("restore of the unsent comments failed", "path", fe.Path, "err", fe.Err)
		m.notice = "restore of the comments in " + fe.Path + " failed: " + fileError(fe.Err)
	}
	n := 0
	for _, c := range loaded.Comments.All() {
		if !m.comments.Has(c) {
			m.comments.Add(*c)
			n++
		}
	}
	m.canceled = loaded.Drafts
	switch {
	case n > 0:
		text := "restored " + plural(n, "unsent comment")
		if loaded.Typing {
			text += ". ↑ in an empty comment box brings back the text you typed"
		}
		m.flash(text)
	case loaded.Typing:
		m.flash("↑ in an empty comment box brings back the text you typed")
	}
}

// fileError leaves out the name of a temporary file, which tells nothing.
func fileError(err error) string {
	if errno, ok := errors.AsType[syscall.Errno](err); ok {
		return errno.Error()
	}
	return err.Error()
}
