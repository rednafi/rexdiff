package tui

// The simulation.
//
// Most bugs of rexdiff need a story that nobody thinks of: the agent writes a
// file while git is slow, and you have a comment box open. So this test does
// not play stories that a person wrote. It makes random ones, thousands of
// steps in a minute, and checks after each step what a user always expects,
// such as "the cursor stays on its code".
//
// The model of rexdiff, git and the files are real. There is no terminal: the
// test sends the keys to the model and reads the screen that it returns. rex,
// gh, the clipboard, the browser and the editors are small scripts. The clock
// is fake (testing/synctest), so an hour takes no time.
//
// A story is a script with one step on each line:
//
//	settle                 // let rexdiff work for 5 seconds
//	key ] c                // the user goes to a change and opens a comment
//	text "why"
//	write a.go "new\n"     // the agent changes the file
//
// A seed is a number that decides all that is random. The same seed gives the
// same story, so each failure comes back. When a story fails, the test leaves
// out steps for as long as it still fails, and prints the short script.
//
// # Run it
//
//	go test ./tui                                            // a few seeds and all the cases
//	SIM_BASE=1000 SIM_SEEDS=100 SIM_STEPS=300 go test -timeout 0 -run 'TestSim$' ./tui
//	SIM_SEED=1042 SIM_STEPS=300 go test -run 'TestSim$' ./tui // one of them again
//	SIM_SEEDS=5 go test -timeout 0 -run TestFaults ./tui     // random work while git or the disk fails
//
// Use the same SIM_STEPS to play a seed again.
//
// # Add a case
//
// Paste the script that a failure prints into simCases, in sim_cases_test.go:
//
//	{"a line above the cursor appears", `
//		settle
//		key ] j
//		write a.go "// new\npackage a\n"
//		settle`},
//
// There is nothing to assert, because the properties are checked after each
// step. If they do not see your bug, add a property.
//
// # The files
//
//   - sim_test.go:        this text, and the engine
//   - sim_script_test.go: all the steps that a script can have
//   - sim_random_test.go: how a seed becomes a script
//   - sim_props_test.go:  the properties, that is, what a user always expects
//   - sim_cases_test.go:  scripts for bugs that must not come back
//   - sim_faults_test.go: scripts in which git, rex or the disk fails

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/dlclark/regexp2/v2"

	"github.com/rednafi/rexdiff/internal/proc"
	"github.com/rednafi/rexdiff/internal/rex"
	"github.com/rednafi/rexdiff/internal/testgit"
	"github.com/rednafi/rexdiff/internal/vcs"
)

func TestMain(m *testing.M) {
	// regexp2 runs one clock goroutine for the whole process. Start it
	// here, so that no synctest bubble owns it.
	re := regexp2.MustCompile("x", regexp2.None)
	re.MatchTimeout = 24 * time.Hour
	_, _ = re.MatchString("x")
	testgit.Main(m)
}

func envInt(name string, def int) int {
	if n, err := strconv.Atoi(os.Getenv(name)); err == nil {
		return n
	}
	return def
}

// TestSim plays one random script for each seed.
func TestSim(t *testing.T) {
	t.Parallel()
	first, n := envInt("SIM_BASE", 1), envInt("SIM_SEEDS", 4)
	if seed := envInt("SIM_SEED", -1); seed >= 0 {
		first, n = seed, 1
	}
	for seed := first; seed < first+n; seed++ {
		t.Run(strconv.Itoa(seed), func(t *testing.T) {
			t.Parallel()
			playToEnd(t, randomSteps(uint64(seed), envInt("SIM_STEPS", 200))) //nolint:gosec // a seed
		})
	}
}

// playToEnd plays a script and then the end of each run. If that fails, it
// looks for a short script that fails in the same way.
func playToEnd(t *testing.T, script []string) {
	t.Helper()
	run := func(script []string) (played []string, err error) {
		err = simRun(t, func(s *sim) error {
			defer func() { played = s.played }()
			if err := s.play(script); err != nil {
				return err
			}
			return s.finish()
		})
		return played, err
	}
	played, err := run(script)
	if err == nil {
		return
	}
	t.Logf("it fails, and now the test looks for a short script: %v", err)
	script = shrink(script[:min(len(played), len(script))], err, run)
	if short, shortErr := run(script); shortErr != nil {
		played, err = short, shortErr
	}
	t.Fatalf("%v\nThe script, for simCases:\n%s", err, indent(played))
}

func indent(script []string) string { return "\t\t" + strings.Join(script, "\n\t\t") }

// shrink leaves out steps while the same kind of error stays. It starts with
// half of the steps at a time, ends with one, and gives up after two minutes.
func shrink(script []string, want error, run func([]string) ([]string, error)) []string {
	kind := errKind(want)
	end := time.Now().Add(2 * time.Minute)
	for chunk := len(script) / 2; chunk >= 1 && time.Now().Before(end); {
		removed := false
		for i := 0; i+chunk <= len(script) && time.Now().Before(end); {
			try := slices.Concat(script[:i], script[i+chunk:])
			if _, err := run(try); err != nil && errKind(err) == kind {
				script, removed = try, true
				continue
			}
			i += chunk
		}
		if !removed {
			chunk /= 2
		}
	}
	return script
}

// errKind returns the name of the property, which is before the first colon.
func errKind(err error) string {
	kind, _, _ := strings.Cut(err.Error(), ":")
	return kind
}

// TestSimSame runs a seed twice. A difference means that a failure of TestSim
// does not always come back.
func TestSimSame(t *testing.T) {
	t.Parallel()
	var frames [2][]string
	for i := range frames {
		err := simRun(t, func(s *sim) error {
			for _, line := range randomSteps(uint64(envInt("SIM_SEED", 1)), 100) { //nolint:gosec // a seed
				if err := s.play([]string{line}); err != nil {
					return err
				}
				frames[i] = append(frames[i], "after "+line+":\n"+strings.Join(s.now.rows, "\n"))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for i := range min(len(frames[0]), len(frames[1])) {
		if a, b := frames[0][i], frames[1][i]; a != b {
			t.Fatalf("step %d differs\nfirst run, %s\nsecond run, %s", i, a, b)
		}
	}
}

// simRepo has commits on a branch, edits, a binary file and odd names.
var simRepo = testgit.NewFixture(func(tb testing.TB, dir string) {
	tb.Helper()
	simGit(tb, dir, "init", "-q", "-b", "main")
	testgit.WriteFile(tb, dir, "a.go", "package a\n\nfunc A() int {\n\treturn 1\n}\n")
	testgit.WriteFile(tb, dir, "README.md", "# Title\n\n* one\n* two\n\n```go\nx := 1\n```\n")
	testgit.WriteFile(tb, dir, "long.txt", numbered(0, 300))
	simGit(tb, dir, "add", ".")
	simGit(tb, dir, "commit", "-qm", "first")
	simGit(tb, dir, "checkout", "-qb", "feat")
	testgit.WriteFile(tb, dir, "b.go", "package a\n\nvar B = \"漢字🙂\"\n")
	testgit.WriteFile(tb, dir, "sp ace/ü\u0301.txt", "x\n")
	simGit(tb, dir, "add", ".")
	simGit(tb, dir, "commit", "-qm", "add b")
	testgit.WriteFile(tb, dir, "a.go", "package a\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n")
	testgit.WriteFile(tb, dir, "bin.dat", "\x00\x01\x02binary")
	testgit.WriteFile(tb, dir, "long.txt", "first\n"+numbered(1, 300)+"last\n")
})

// numbered returns the lines from line first to line end-1.
func numbered(first, end int) string {
	var b strings.Builder
	for i := first; i < end; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	return b.String()
}

// fixedDates make commit IDs and their ages the same in each run. git
// reads its own clock for "1 second ago", and the fake clock cannot change it.
var fixedDates = []string{"GIT_AUTHOR_DATE=2001-01-01T00:00:00Z", "GIT_COMMITTER_DATE=2001-01-01T00:00:00Z"}

func simGit(tb testing.TB, dir string, args ...string) {
	tb.Helper()
	cmd := exec.CommandContext(tb.Context(), "git", args...)
	cmd.Dir, cmd.Env = dir, append(testgit.ToolEnv(tb), fixedDates...)
	if out, err := cmd.CombinedOutput(); err != nil {
		tb.Fatalf("git %v: %v: %s", args, err, out)
	}
}

// simRun plays f in a new repository, with a new rexdiff.
func simRun(t *testing.T, f func(*sim) error) error {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &sim{
		root: root, dir: filepath.Join(root, "repo"), tools: filepath.Join(root, "tools"),
		queues: map[string][]tea.Msg{},
		w:      120, h: 40,
	}
	for _, dir := range []string{s.tools, filepath.Join(root, "tmp"), filepath.Join(root, "objects")} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	simRepo.Copy(t, s.dir)
	own := append([]string{"HOME=" + root, "TERM=xterm-256color", "TMPDIR=" + filepath.Join(root, "tmp")}, fixedDates...)
	s.userEnv = append(testgit.ToolEnv(t), own...)
	s.env = append(testgit.ToolEnv(t, s.tools), own...)
	s.env = append(s.env, "REX_SESSION=S", "REX_BLOCK=block:self", "REX_BIN_DIR="+s.tools)
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := proc.WithCancel(t.Context(), "test")
		s.t, s.ctx = t, ctx
		s.installTools()
		defer func() {
			cancel(nil)
			_ = exec.Command("chmod", "-R", "u+rwX", root).Run() //nolint:noctx // TempDir must be able to remove all
			// Let the ticks and the git commands in flight finish.
			time.Sleep(time.Hour)
			synctest.Wait()
			if s.repo != nil {
				_ = s.repo.Close() // removes its temporary index
			}
		}()
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("panic: %v\n%s", r, debug.Stack())
			}
		}()
		// git reads a file again if it is as new as the index. Old files keep
		// the real time out of the run.
		s.do("sh find . -exec touch -t 200101010000 {} +")
		s.open()
		err = f(s)
	})
	return err
}

// A sim is one rexdiff, with the user, the agent and the computer around it.
type sim struct {
	t        *testing.T
	ctx      context.Context //nolint:containedctx // the sim steps the model, as Bubble Tea does
	m        *model
	repo     *vcs.Repo
	stop     context.CancelCauseFunc // ends the commands of m
	root     string                  // has the next two, and more
	dir      string                  // the repository
	tools    string                  // the fake tools
	env      []string                // of rexdiff
	userEnv  []string                // of the user, the agent and the checks. No step breaks its git.
	config   string                  // the settings
	w, h     int
	mu       sync.Mutex
	queues   map[string][]tea.Msg // by the goroutine that sends them, in order
	next     int                  // the number of the next goroutine
	first    int                  // the first goroutine of m. Older ones sent to a rexdiff that is gone.
	panicked []string
	quit     bool
	played   []string // the steps until now

	now      look // the screen after the last step
	said     bool // the screen admitted a problem since the list was last right
	mouse    tea.Position
	missing  []string // texts to click that no screen showed
	gitMode  string
	faulty   bool              // a step broke something, and no step repaired it
	files    map[string]uint64 // the user's files before the last settle
	gone     bool              // the repository was deleted before the last step
	strayed  bool              // another file showed since the last step
	given    string            // all that the agent and the clipboard got
	saved    string            // the text in the comment box at the last settle. A kill can lose the last second.
	jump     jump              // the last one, until it is checked
	findable []string          // in the repository when the search opened
	opener   *look             // refer to noteOpener
	agentDir string
	turnRuns bool
	turnFrom string // the tree at the start of this turn
	lastTurn string // the tree at the start of the last turn that changed a file
}

// open starts rexdiff. If git cannot open the repository, or finds only one
// around it, rexdiff keeps the one that it knows.
func (s *sim) open() {
	if s.m != nil {
		s.m.unsent.Close() // or the next rexdiff does not get the comments
	}
	if s.stop != nil {
		s.stop(errClosed)
	}
	ctx, stop := proc.WithCancel(s.ctx, "rexdiff")
	s.stop = stop
	s.first = s.next
	if repo, err := vcs.Open(ctx, s.env, s.dir); err == nil && repo.Root() == s.dir {
		s.repo = repo
	}
	client, _ := rex.New(s.env)
	cfg, err := parseConfig(s.config)
	if err != nil {
		s.t.Fatal(err)
	}
	m := startModel(ctx, s.env, Options{Repo: s.repo, Rex: client}, cfg)
	s.m = &m
	s.spawn(m.Init())
	s.update(tea.WindowSizeMsg{Width: s.w, Height: s.h})
	synctest.Wait()
	s.now = s.look()
}

// play does each step, and then checks the screen and the properties.
func (s *sim) play(script []string) error {
	for _, line := range script {
		before := s.now
		s.played = append(s.played, line)
		s.do(line)
		synctest.Wait() // so that a run does not depend on the speed of git
		if s.quit {
			return nil
		}
		s.now = s.look()
		if err := cmp.Or(s.check(), s.judge(line, before)); err != nil {
			return fmt.Errorf("%w\nafter: %s", err, line)
		}
	}
	return nil
}

// lastWork ends each run. No key comes after its last changes, so only the
// watcher can see them.
const lastWork = `
	git ok
	rex ok
	fs readable 0
	key esc*3 1 u
	settle
	write zz.txt "late\n"
	sh rm -rf a.go
	settle 60`

// finish checks that rexdiff still works at the end of a run, and that q
// quits.
func (s *sim) finish() error {
	if err := s.play(steps(lastWork)); err != nil {
		return err
	}
	if s.quit {
		return errors.New("quits early: rexdiff ends before the user presses q")
	}
	// With unsent comments, q asks first, and Q in that prompt quits.
	if err := s.play(steps("key esc*3 q\nsettle\nkey Q\nsettle")); err != nil {
		return err
	}
	if !s.quit {
		return errors.New("does not quit: q and Q do nothing")
	}
	return nil
}

// settle delivers all messages for some seconds, with no input.
func (s *sim) settle(seconds int) {
	s.files = s.userFiles()
	s.deliverAll()
	for range seconds {
		time.Sleep(time.Second)
		s.deliverAll()
		s.said = s.said || s.admits()
	}
}

func (s *sim) deliverAll() {
	for more := true; more && !s.quit; {
		more = s.deliverAny(0)
	}
}

// spawn runs cmd in a goroutine, as Bubble Tea does. Only the main
// goroutine calls it, so the IDs are the same in each run.
func (s *sim) spawn(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	id := queueID(s.next)
	s.next++
	go s.exec(id, id, cmd)
}

func queueID(n int) string { return fmt.Sprintf("%08d", n) }

var cmdType = reflect.TypeFor[tea.Cmd]()

// exec runs cmd and queues its message under queue. A batch gives each
// command an ID under path, so a race between goroutines cannot change
// the IDs.
func (s *sim) exec(queue, path string, cmd tea.Cmd) {
	defer func() {
		if r := recover(); r != nil {
			s.mu.Lock()
			s.panicked = append(s.panicked, fmt.Sprintf("%v\n%s", r, debug.Stack()))
			s.mu.Unlock()
		}
	}()
	msg := cmd()
	time.Sleep(s.lateness(msg))
	switch v := msg.(type) {
	case nil:
		return
	case tea.BatchMsg:
		for i, c := range v {
			if c != nil {
				id := fmt.Sprintf("%s.%d", path, i)
				go s.exec(id, id, c)
			}
		}
		return
	}
	// tea.Sequence returns an unexported slice of commands. Its messages
	// stay in order in one queue.
	if rv := reflect.ValueOf(msg); rv.Kind() == reflect.Slice && rv.Type().Elem() == cmdType {
		for i := range rv.Len() {
			s.exec(queue, fmt.Sprintf("%s.s%d", path, i), rv.Index(i).Interface().(tea.Cmd))
		}
		return
	}
	s.mu.Lock()
	s.queues[queue] = append(s.queues[queue], msg)
	s.mu.Unlock()
}

// lateness is how late a message comes from a program that is slow or hangs.
// The fake clock stands still while a program runs, so a hang is a failure
// that comes at the time limit.
func (s *sim) lateness(msg tea.Msg) time.Duration {
	switch msg.(type) {
	case changesMsg, filesMsg, watchedMsg, turnStartMsg, turnCheckMsg:
		return map[string]time.Duration{"slow": 20 * time.Second, "hangs": reloadTimeout}[s.gitMode]
	}
	return 0
}

// deliverAny gives the model the next message of one goroutine. n picks
// the goroutine.
func (s *sim) deliverAny(n int) bool {
	// Let the commands of the last message finish, so the set of queues
	// is the same in each run.
	synctest.Wait()
	s.mu.Lock()
	var ids []string
	for id := range s.queues {
		if id >= queueID(s.first) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		s.mu.Unlock()
		return false
	}
	slices.Sort(ids)
	id := ids[n%len(ids)]
	msg := s.queues[id][0]
	s.queues[id] = s.queues[id][1:]
	if len(s.queues[id]) == 0 {
		delete(s.queues, id)
	}
	s.mu.Unlock()
	s.update(msg)
	return true
}

func (s *sim) update(msg tea.Msg) {
	switch msg := msg.(type) {
	case tea.QuitMsg:
		s.quit = true
		return
	case tea.WindowSizeMsg:
		s.w, s.h = msg.Width, msg.Height
	}
	if t := reflect.TypeOf(msg); t.PkgPath() == "charm.land/bubbletea/v2" && !ast.IsExported(t.Name()) {
		return // only the real program handles these, such as exec
	}
	_, cmd := s.m.Update(msg)
	s.strayed = s.strayed || s.m.curPane().path != s.now.path
	s.spawn(cmd)
}

// allowedEsc matches SGR styles and OSC 8 links.
var allowedEsc = regexp.MustCompile(`\x1b\[[0-9;:]*m|\x1b\]8;[^\x07\x1b]*(?:\x07|\x1b\\)`)

// check fails if a frame does not fit the terminal or can break it.
func (s *sim) check() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.panicked) > 0 {
		return errors.New("panic in a command: " + s.panicked[0])
	}
	if s.w <= 0 || s.h <= 0 {
		return nil
	}
	lines := strings.Split(s.now.frame, "\n")
	if len(lines) > s.h {
		return fmt.Errorf("too tall: the view has %d lines on a %dx%d screen", len(lines), s.w, s.h)
	}
	for i, l := range lines {
		if w := ansi.StringWidth(l); w > s.w {
			return fmt.Errorf("too wide: line %d is %d cells on a %dx%d screen: %q", i, w, s.w, s.h, ansi.Strip(l))
		}
		rest := allowedEsc.ReplaceAllString(l, "")
		if i := strings.IndexFunc(rest, func(r rune) bool { return r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) }); i >= 0 {
			return fmt.Errorf("control: line %d has a raw control or escape character %q: %q", i, rest[i], rest)
		}
	}
	return nil
}

// git runs the real git for a check. It writes to its own index and its own
// objects, so it does not change the repository.
func (s *sim) git(args ...string) (string, error) {
	cmd := exec.CommandContext(s.ctx, "git", args...)
	cmd.Dir = s.dir
	cmd.Env = append(slices.Clone(s.userEnv), "GIT_INDEX_FILE="+filepath.Join(s.root, "index"),
		"GIT_OBJECT_DIRECTORY="+filepath.Join(s.root, "objects"),
		"GIT_ALTERNATE_OBJECT_DIRECTORIES="+filepath.Join(s.dir, ".git", "objects"),
		"GIT_CEILING_DIRECTORIES="+s.root)
	out, err := cmd.Output()
	if ee, ok := errors.AsType[*exec.ExitError](err); ok {
		err = fmt.Errorf("git %v: %w: %s", args, err, ee.Stderr)
	}
	return string(out), err
}

// tree returns the git tree of the files as they are now. It starts from the
// index of the repository, which keeps the tracked files that a .gitignore
// pattern matches.
func (s *sim) tree() (string, error) {
	index := filepath.Join(s.root, "index")
	_ = os.Remove(index)
	if b, err := os.ReadFile(filepath.Join(s.dir, ".git", "index")); err == nil {
		if err := os.WriteFile(index, b, 0o644); err != nil {
			return "", err
		}
	}
	if _, err := s.git("add", "-A"); err != nil {
		return "", err
	}
	tree, err := s.git("write-tree")
	return strings.TrimSpace(tree), err
}
