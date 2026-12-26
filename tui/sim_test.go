package tui

// A deterministic simulation of rexdiff. It runs the real model with the real
// git, but without a terminal and on a fake clock (testing/synctest), so an
// hour passes in no time. A seed picks what the user, the agent and the
// computer do, and in which order messages arrive. The same seed gives the
// same run, so each failure comes back.
//
// This file is the engine. The other parts:
//   - sim_script_test.go: the language of the steps
//   - sim_random_test.go: random steps, for TestSim
//   - sim_props_test.go:  what must be true after each step
//   - sim_cases_test.go:  short scripts, one for each bug that must not return
//   - sim_faults_test.go: git, rex and the disk fail, and must recover
//   - sim_known_test.go:  the problems that are open now
//
// Replay a seed: SIM_SEED=123 go test -run 'TestSim$' ./tui
// More seeds:    SIM_BASE=1000 SIM_SEEDS=500 go test -timeout 0 -run 'TestSim$' ./tui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"io/fs"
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

	"github.com/rednafi/rexdiff/internal/testgit"
	"github.com/rednafi/rexdiff/internal/xctx"
	"github.com/rednafi/rexdiff/rex"
	"github.com/rednafi/rexdiff/vcs"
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

func TestSim(t *testing.T) {
	t.Parallel()
	first, n := envInt("SIM_BASE", 1), envInt("SIM_SEEDS", 4)
	if seed := envInt("SIM_SEED", -1); seed >= 0 {
		first, n = seed, 1
	}
	for seed := first; seed < first+n; seed++ {
		t.Run(strconv.Itoa(seed), func(t *testing.T) {
			t.Parallel()
			script := randomSteps(uint64(seed), envInt("SIM_STEPS", 200)) //nolint:gosec // a seed
			played := 0
			run := func(script []string) error {
				return simRun(t, func(s *sim) error {
					defer func() { played = min(s.played, len(script)) }()
					if err := s.play(script); err != nil {
						return err
					}
					return s.finish()
				})
			}
			err := run(script)
			if err == nil {
				return
			}
			t.Logf("seed %d fails: %v", seed, err)
			if os.Getenv("SIM_NOSHRINK") == "" {
				script = shrink(script[:played], err, run)
				err = run(script)
			}
			t.Fatalf("seed %d: %v\nThe smallest script that fails, for simCases:\n%s", seed, err, indent(script))
		})
	}
}

func indent(script []string) string { return "\t\t" + strings.Join(script, "\n\t\t") }

// shrink drops steps for two minutes, while the same kind of error stays.
func shrink(script []string, want error, run func([]string) error) []string {
	kind := errKind(want)
	end := time.Now().Add(2 * time.Minute)
	for chunk := len(script) / 2; chunk >= 1 && time.Now().Before(end); {
		removed := false
		for i := 0; i+chunk <= len(script) && time.Now().Before(end); {
			try := slices.Concat(script[:i], script[i+chunk:])
			if err := run(try); err != nil && errKind(err) == kind {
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

func errKind(err error) string {
	kind, _, _ := strings.Cut(err.Error(), ":")
	return kind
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
		only:   os.Getenv("SIM_PROP"), w: 120, h: 40,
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
		ctx, cancel := xctx.WithCancel(t.Context(), "test")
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
	played   int // steps

	only     string // the one property to check. "" checks all that are not in known.
	now      look   // the screen after the last step
	said     bool   // the screen admitted a problem since the list was last right
	mouse    tea.Position
	missing  []string // texts to click that no screen showed
	gitMode  string
	faulty   bool              // a step broke something, and no step repaired it
	files    map[string]uint64 // the user's files before the last settle
	gone     bool              // the repository was deleted before the last step
	given    string            // all that the agent and the clipboard got
	jump     jump              // the last one, until it is checked
	findable []string          // in the repository when the search opened
	opener   look              // the screen before the box that shows opened
	agentDir string
	turnRuns bool
	turnFrom string // the tree at the start of this turn
	lastTurn string // the tree at the start of the last turn that changed a file
}

// open starts rexdiff. If git cannot open the repository, rexdiff keeps the
// one that it knows.
func (s *sim) open() {
	if s.m != nil {
		s.m.unsent.close() // or the next rexdiff does not get the comments
	}
	if s.stop != nil {
		s.stop(errClosed)
	}
	ctx, stop := xctx.WithCancel(s.ctx, "rexdiff")
	s.stop = stop
	s.first = s.next
	if repo, err := vcs.Open(ctx, s.env, s.dir); err == nil {
		s.repo = repo
	}
	client, _ := rex.New(s.env)
	cfg, err := parseConfig(s.config)
	if err != nil {
		s.t.Fatal(err)
	}
	m := startModel(ctx, Options{Repo: s.repo, Rex: client, Env: s.env}, cfg)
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
		s.played++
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

// finish ends a run. With no more input, the held keys must go, and the list
// must match git. Then q must quit.
func (s *sim) finish() error {
	s.readable()
	// Only the watcher can see the last change, because no key follows it.
	if err := s.play(steps(`
		git ok
		rex ok
		key esc*3 1 u
		settle
		write zz.txt "late\n"
		sh rm -rf a.go
		settle 60`)); err != nil {
		return err
	}
	switch {
	case s.quit:
		return errors.New("quit: rexdiff quits early")
	case len(s.m.held) > 0:
		return fmt.Errorf("stuck: %d input messages are still held", len(s.m.held))
	case !s.m.changesLoaded:
		return errors.New("stuck: the changes do not load")
	}
	if wrong, err := s.compare(); wrong != "" || err != nil {
		return errors.Join(errors.New("stale: "+wrong), err)
	}
	// With unsent comments, q asks first, and Q in that prompt quits.
	if err := s.play(steps("key esc*3 q\nsettle\nkey Q\nsettle")); err != nil {
		return err
	}
	if !s.quit {
		return errors.New("no quit: q does not quit")
	}
	return nil
}

// settle delivers all messages for some seconds, with no input.
func (s *sim) settle(seconds int) {
	s.files = s.userFiles()
	for range seconds {
		s.deliverAll()
		s.said = s.said || s.admits()
		time.Sleep(time.Second)
	}
	s.deliverAll()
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

// readable undoes chmod 0, so that the oracle can read each file. It
// touches each file that it changes, so that the watcher can see it.
func (s *sim) readable() {
	//nolint:gosec // the test owns the directory
	_ = filepath.WalkDir(s.dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.Type()&fs.ModeSymlink != 0 {
			return nil //nolint:nilerr // skip what cannot be read
		}
		if info, err := d.Info(); err == nil && info.Mode().Perm()&0o400 == 0 {
			mode := fs.FileMode(0o644)
			if d.IsDir() {
				mode = 0o755
			}
			_ = os.Chmod(p, mode)
			now := time.Now()
			_ = os.Chtimes(p, now, now)
		}
		return nil
	})
}
