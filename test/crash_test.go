package test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/rednafi/rexdiff/test/crashos"
)

// The crash tests check that no crash loses what the user wrote. They build a
// rexdiff in which package crashos stands in for package os. It counts each
// step that touches a file, and it can stop rexdiff or break the disk at any
// of them. A test plays a story once to count the steps, and then again with
// the faults that fit each step. After each run, a normal rexdiff must have the
// comments, each one time.

// crashFiles are the files of rexdiff that write what the user wrote.
var crashFiles = []string{"internal/review/store.go", "internal/tui/resume.go", "internal/update/update.go"}

var (
	crashOld = sync.OnceValues(func() (string, error) { return buildCrash("0.1.0") })
	crashNew = sync.OnceValues(func() (string, error) { return buildCrash("0.2.0") })
)

func buildCrash(version string) (string, error) {
	dir := filepath.Join(buildDir, "crash-"+version)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	replace := map[string]string{}
	for _, name := range crashFiles {
		src, err := filepath.Abs(filepath.Join("..", name))
		if err != nil {
			return "", err
		}
		b, err := os.ReadFile(src)
		if err != nil {
			return "", err
		}
		orig := string(b)
		text := strings.Replace(orig, "\t\"os\"\n", "\tos \"github.com/rednafi/rexdiff/test/crashos\"\n", 1)
		if text == orig {
			return "", fmt.Errorf("crash overlay: %s does not import \"os\"", name)
		}
		replace[src] = filepath.Join(dir, filepath.Base(name))
		if err := os.WriteFile(replace[src], []byte(text), 0o644); err != nil {
			return "", err
		}
	}
	b, err := json.Marshal(map[string]any{"Replace": replace})
	if err != nil {
		return "", err
	}
	overlay := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(overlay, b, 0o644); err != nil {
		return "", err
	}
	// The race detector makes an update too slow for waitTime.
	//nolint:forbidigo // all tests share the build, so no test context fits
	return build(context.Background(), dir, version, "-race=false", "-overlay", overlay)
}

// built returns the binary from build. Run that file where you can: macOS
// checks each new file before it runs, which takes time.
func built(t *testing.T, build func() (string, error)) string {
	t.Helper()
	bin, err := build()
	if err != nil {
		t.Fatal(err)
	}
	return bin
}

// installed copies a binary to a place where an update can replace it. A hard
// link would be faster, but macOS sometimes kills a program that starts while
// another link to its file appears.
func installed(t *testing.T, bin string) string {
	t.Helper()
	b, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(t.TempDir(), "rexdiff")
	if err := os.WriteFile(name, b, 0o755); err != nil {
		t.Fatal(err)
	}
	return name
}

// crashRun is one run of a story.
type crashRun struct {
	t     *testing.T
	repo  string
	dir   string // CRASH_DIR
	bin   string
	env   []string
	fault string
	tm    *term
	must  []string // the comments that must come back
}

// A story is what a user does until rexdiff stops.
type story struct {
	name   string
	from   string            // the first step with a fault. Another story has those before.
	before func(r *crashRun) // runs without the fault
	act    func(r *crashRun)
}

var stories = []story{
	{name: "comment", act: func(r *crashRun) {
		r.start()
		r.comment("one")
		r.comment("two")
	}},
	{name: "reopen", before: func(r *crashRun) {
		a, b := start(r.t, r.repo, opts{}), start(r.t, r.repo, opts{})
		comment(a, "one")
		comment(b, "two")
		a.hangUp()
		b.hangUp()
		r.must = []string{"one", "two"}
	}, act: func(r *crashRun) {
		r.start()
	}},
	{name: "update", from: "create .rexdiff-update-", act: func(r *crashRun) {
		r.start()
		if !r.tm.shows("rexdiff v0.2.0 is out") {
			return
		}
		r.comment("one")
		r.tm.keys("U")
		// The old rexdiff shows the release in the place of the comments.
		r.tm.shows("1 unsent comment", "failed")
	}},
}

func (r *crashRun) start() {
	r.t.Helper()
	r.tm = launch(r.t, r.repo, opts{bin: r.bin, args: []string{r.repo}, env: append(r.env, "CRASH_DIR="+r.dir)})
	r.tm.shows("Changes (2)")
}

// comment writes a comment and waits until it is on the disk. If the disk is
// broken, the screen must say so. The comment must reach the disk when the
// disk works again.
func (r *crashRun) comment(text string) {
	r.t.Helper()
	if r.tm.stopped() {
		return
	}
	r.tm.keys("]", "c")
	r.tm.typed(text)
	r.tm.keys("enter")
	if !r.tm.shows("💬 " + text) {
		return
	}
	switch r.fault {
	case crashos.Kill, crashos.Torn:
		// Only what is on the disk can come back.
	case crashos.Full:
		r.told(text, "no space left on device")
	case crashos.ReadOnly:
		r.told(text, "read-only file system")
	default:
		r.must = append(r.must, text)
	}
	poll(r.t, func() bool { return r.tm.stopped() || slices.Contains(saved(r.t, r.repo), text) },
		func() string {
			return fmt.Sprintf("the comment %q is not on the disk. The screen shows:\n%s", text, r.tm.screen())
		})
	if slices.Contains(saved(r.t, r.repo), text) && !slices.Contains(r.must, text) {
		r.must = append(r.must, text)
	}
}

// told waits until the comment is on the disk or the screen shows why not.
// Then it repairs the disk.
func (r *crashRun) told(text, why string) {
	r.t.Helper()
	poll(r.t, func() bool { return slices.Contains(saved(r.t, r.repo), text) || strings.Contains(r.tm.screen(), why) },
		func() string {
			return fmt.Sprintf("the comment %q is not saved, and the screen does not say so:\n%s", text, r.tm.screen())
		})
	if !slices.Contains(saved(r.t, r.repo), text) {
		_ = os.Remove(filepath.Join(r.dir, "fault"))
	}
}

func (tm *term) stopped() bool {
	select {
	case <-tm.done:
		return true
	default:
		return false
	}
}

// shows waits until the screen has one of texts. It returns false if rexdiff
// stops first.
func (tm *term) shows(texts ...string) bool {
	tm.t.Helper()
	shown := false
	poll(tm.t, func() bool { shown = hasAny(tm.screen(), texts...); return shown || tm.stopped() },
		func() string { return fmt.Sprintf("the screen shows none of %q. It shows:\n%s", texts, tm.screen()) })
	return shown
}

// saved returns the comments in the files that the next rexdiff takes.
func saved(t *testing.T, repo string) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(repo, ".git", "rexdiff", "unsent-*.json"))
	if err != nil {
		t.Fatal(err)
	}
	var texts []string
	for _, path := range paths {
		var s struct {
			Comments struct {
				Items []struct {
					Text string `json:"text"`
				} `json:"items"`
			} `json:"comments"`
		}
		b, err := os.ReadFile(path)
		if err != nil {
			continue // rexdiff has just replaced or removed it
		}
		if err := json.Unmarshal(b, &s); err != nil {
			t.Fatalf("%s has half a write: %v", path, err)
		}
		for _, c := range s.Comments.Items {
			texts = append(texts, c.Text)
		}
	}
	slices.Sort(texts)
	return texts
}

// unsent starts rexdiff and reads the list of comments, sorted by text.
func unsent(t *testing.T, repo string) []string {
	t.Helper()
	tm := start(t, repo, opts{})
	tm.waitFor("Changes (2)")
	tm.keys("l")
	s := tm.waitUntil(func(s string) bool { return hasAny(s, "Comments (", "no comments yet") }, "list the comments")
	var texts []string
	for _, l := range lines(s, "a.go:4 (removed)  ") {
		_, text, _ := strings.Cut(l, "a.go:4 (removed)  ")
		text, _, _ = strings.Cut(text, " ")
		texts = append(texts, text)
	}
	slices.Sort(texts)
	return texts
}

// randomPart is what CreateTemp adds to a name.
var randomPart = regexp.MustCompile(`\d{5,}`)

func TestCrash(t *testing.T) {
	t.Parallel()
	slots := make(chan struct{}, 4) // more updates at once are too slow for waitTime
	latest := release(t, "v0.2.0", built(t, crashNew), false)
	for _, s := range stories {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			steps := playCrash(t, s, latest, "")
			from := slices.IndexFunc(steps, func(step string) bool { return strings.HasPrefix(step, s.from) })
			if from < 0 {
				t.Fatalf("no step %q in %q", s.from, steps)
			}
			for i, step := range steps {
				if i < from {
					continue
				}
				op, path, _ := strings.Cut(randomPart.ReplaceAllString(step, "*"), " ")
				var faults []string
				switch op {
				case "read", "open":
					// Nothing changes on the disk.
				case "mkdir":
					faults = []string{crashos.Full, crashos.Kill}
				case "create":
					faults = []string{crashos.Full, crashos.HangUp, crashos.Panic}
				case "write":
					faults = []string{crashos.Full, crashos.Torn}
				default: // needs no space
					faults = []string{crashos.ReadOnly, crashos.HangUp, crashos.Kill}
				}
				for _, fault := range faults {
					t.Run(fmt.Sprintf("%s at %d %s %s", fault, i+1, op, path), func(t *testing.T) {
						t.Parallel()
						slots <- struct{}{}
						defer func() { <-slots }()
						playCrash(t, s, latest, fmt.Sprintf("%d %s", i+1, fault))
					})
				}
			}
		})
	}
}

// playCrash plays s with a fault, checks the comments, and returns the steps.
func playCrash(t *testing.T, s story, latest, fault string) []string {
	t.Helper()
	r := &crashRun{t: t, repo: newRepo(t), dir: t.TempDir(), bin: built(t, crashOld)}
	r.env = []string{"TMPDIR=" + r.dir}
	if s.name == "update" {
		r.bin = installed(t, r.bin)
		r.env = append(r.env, "REXDIFF_LATEST_URL="+latest)
	}
	if s.before != nil {
		s.before(r)
	}
	_, r.fault, _ = strings.Cut(fault, " ")
	write(t, filepath.Join(r.dir, "fault"), fault)
	s.act(r)
	r.tm.hangUp()

	got := unsent(t, r.repo)
	lost := slices.DeleteFunc(slices.Clone(r.must), func(c string) bool { return slices.Contains(got, c) })
	if len(lost) > 0 || len(slices.Compact(slices.Clone(got))) != len(got) {
		left, _ := filepath.Glob(filepath.Join(r.repo, ".git", "rexdiff", "*"))
		t.Errorf("the next rexdiff has the comments %q, want each of %q one time. Files left: %q", got, r.must, left)
	}
	if out, err := exec.CommandContext(t.Context(), r.bin, "-version").CombinedOutput(); err != nil {
		t.Errorf("the installed rexdiff does not run: %v\n%s", err, out)
	}
	b, err := os.ReadFile(filepath.Join(r.dir, "steps"))
	if err != nil {
		t.Fatalf("%v. rexdiff ends with %v and shows:\n%s", err, r.tm.wait(), r.tm.screen())
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

// TestCrashRestoreRace starts two rexdiffs at once on a saved comment. The
// first waits after each number of steps while the second starts.
func TestCrashRestoreRace(t *testing.T) {
	t.Parallel()
	_, alone, dir := startGated(t, nil)
	alone.waitFor("Changes (2)", "💬 one")
	for allowed := range crashSteps(t, dir) {
		t.Run(fmt.Sprintf("after %d steps", allowed), func(t *testing.T) {
			t.Parallel()
			repo, a, dir := startGated(t, &allowed)
			poll(t, func() bool { return crashSteps(t, dir) > allowed },
				func() string { return "rexdiff does not reach its next step" })
			b := start(t, repo, opts{})
			b.waitFor("Changes (2)")
			if err := os.Remove(filepath.Join(dir, "gate")); err != nil {
				t.Fatal(err)
			}
			a.waitFor("Changes (2)")
			if n := strings.Count(a.screen()+b.screen(), "💬 one"); n != 1 {
				t.Errorf("%d rexdiffs show the comment, want 1", n)
			}
			a.hangUp()
			b.hangUp()
			if got := unsent(t, repo); !slices.Equal(got, []string{"one"}) {
				t.Errorf("the next rexdiff has the comments %q, want one", got)
			}
		})
	}
}

// startGated starts rexdiff on a repository with a saved comment. If allowed
// is not nil, rexdiff waits after that number of steps. dir is its CRASH_DIR.
func startGated(t *testing.T, allowed *int) (repo string, tm *term, dir string) {
	t.Helper()
	repo, dir = newRepo(t), t.TempDir()
	tm = start(t, repo, opts{})
	comment(tm, "one")
	tm.hangUp()
	if allowed != nil {
		write(t, filepath.Join(dir, "gate"), strconv.Itoa(*allowed))
	}
	tm = launch(t, repo, opts{bin: built(t, crashOld), args: []string{repo}, env: []string{"CRASH_DIR=" + dir}})
	return repo, tm, dir
}

// crashSteps returns the number of steps so far.
func crashSteps(t *testing.T, dir string) int {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "steps"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return strings.Count(string(b), "\n")
}

// crashActions is a day with rexdiff. After each action, want has the
// comments that are not sent, not copied and not deleted.
var crashActions = []struct {
	name string
	do   func(tm *term)
	want []string
}{
	{"comment", func(tm *term) { comment(tm, "one") }, []string{"one"}},
	{"comment again", func(tm *term) { comment(tm, "two") }, []string{"one", "two"}},
	{"edit", func(tm *term) {
		tm.keys("l")
		tm.waitFor("Comments (2)")
		tm.keys("e")
		tm.waitFor("enter save")
		tm.keys("X", "enter")
		tm.waitFor("Comments (2)", "  oneX")
	}, []string{"oneX", "two"}},
	{"delete", func(tm *term) {
		tm.keys("d")
		tm.waitFor("Comments (1)")
		tm.keys("esc")
		tm.waitGone("Comments (1)")
	}, []string{"two"}},
	{"send", func(tm *term) {
		tm.keys("s")
		tm.waitFor("sent 1 comment")
	}, nil},
	{"comment after send", func(tm *term) { comment(tm, "three") }, []string{"three"}},
	{"copy", func(tm *term) {
		tm.keys("y")
		tm.waitFor("copied 1 comment")
	}, nil},
}

// TestCrashAction stops rexdiff after each action.
func TestCrashAction(t *testing.T) {
	t.Parallel()
	for last, a := range crashActions {
		for _, sig := range []syscall.Signal{syscall.SIGHUP, syscall.SIGKILL} {
			t.Run(fmt.Sprintf("%v after %s", sig, a.name), func(t *testing.T) {
				t.Parallel()
				repo := newRepo(t)
				tm := start(t, repo, opts{rex: newRex(t, repo), path: clipboard(t), env: clipEnv})
				tm.waitFor("send → 1 agent")
				for _, a := range crashActions[:last+1] {
					a.do(tm)
				}
				if sig == syscall.SIGKILL {
					poll(t, func() bool { return slices.Equal(saved(t, repo), a.want) }, func() string {
						return fmt.Sprintf("the disk has the comments %q, want %q", saved(t, repo), a.want)
					})
				}
				if err := tm.proc.Signal(sig); err != nil {
					t.Fatal(err)
				}
				_ = tm.exited()
				if got := unsent(t, repo); !slices.Equal(got, a.want) {
					t.Errorf("the next rexdiff has the comments %q, want %q", got, a.want)
				}
			})
		}
	}
}
