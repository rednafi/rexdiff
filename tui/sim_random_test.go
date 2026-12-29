package tui

// Random steps for TestSim. Random keys alone seldom get far, so some steps
// are a scene: a short script to a state with more to break, such as a tall
// comment or a list that scrolls. The steps after it are random again.

import (
	"fmt"
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// scenes start from any state, so each opens the tab and the scope that it
// needs.
var scenes = []string{
	// Comments on a changed line, on a removed line, on a selection, in a file.
	`resize 200x60
	key esc*2 1 u
	settle
	key ] c
	text "on a change"
	key enter |`,
	`key esc*2 1 b
	settle
	key ] j c
	text "in the branch"
	key enter u
	settle`,
	`key esc*2 1 u
	settle
	key ] v j*2 c
	text "three lines"
	key enter
	settle`,
	`key esc*2 2
	settle
	key j c
	text "in a file"
	key enter
	settle`,
	`key c
	paste "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight"
	key enter c`,
	`sh git commit -qam scene
	key esc*2 G
	settle
	key enter
	settle
	key ] c
	text "on a commit"
	key enter u
	settle`,
	// The agent works above the cursor, commits, and has turns.
	`write a.go "package a\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
	key esc*2 1 u
	settle
	click "a.go"
	key tab ] j
	write a.go "package a\n\n// new\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
	settle`,
	"sh git commit -qam scene\nsettle",
	"sh git reset -q --hard\nsettle",
	`agent working
	settle
	write turn.go "package turn\n"
	settle
	agent idle
	settle
	key esc*2 t
	settle`,
	"key s\nsettle", "key y", "restart\nsettle", "crash\nsettle",
	// Lists that are longer than their box, and jumps from them.
	`sh for i in 1 2 3 4 5 6 7 8 9; do git branch old-$i; done
	resize 90x16
	key esc*2 B
	settle
	key down*6
	text "old"`,
	`key esc*2 /
	settle
	text "a"
	key down
	text "g"
	settle`,
	`key esc*2 /
	settle
	key tab
	text "return"
	settle
	key down enter
	settle`,
	"key esc*2 1 b\nsettle\nkey :\ntext \"3\"\nkey enter",
	"key esc*2 2\nsettle\nkey :\ntext \"250\"\nkey enter",
	"key esc*2 l down enter\nsettle",
	"key esc*2 ctrl+f\npaste \"return\\n\"\nkey enter",
	// Views.
	`write README.md "# Title\n\n* one\n* three\n"
	key esc*2 1 u
	settle
	click "README.md"
	key tab ] c
	text "why"
	key enter m`,
	"resize 220x50\nkey | |", "resize 60x20", "resize 180x50", "key ?", "key tab", "key w right*3",
	`write link.go "// see http://example.com/a\n"
	key esc*2 1 u
	settle
	click "link.go"
	click "http"`,
	`sh git remote add origin https://github.com/o/r.git
	pr "a title that is much longer than a narrow pane can show on one line, so it must wrap"
	resize 60x24
	key esc*2 3 r
	settle`,
	"settle", "settle",
}

// hostile is text that is hard to draw.
var hostile = []string{
	"a", "Z", " ", "\t", "é", "e\u0301", "漢", "字", "🙂", "👩‍👩‍👧", "🇫🇮",
	"\u200b", "\u202e", "\u00ad", "ﷺ", "\x1b[31m", "\x1b]52;c;aGk=\a",
	"\x1b]8;;http://x\x1b\\", "\r", "\x00", "\x7f", "\xff", "\xe2\x82",
	"\\", "$(id)", "%s", "\n", "\r\n",
}

func hostileText(r *rand.Rand, n int) string {
	var b strings.Builder
	for range n {
		if r.IntN(3) == 0 {
			b.WriteString(hostile[r.IntN(len(hostile))])
		} else {
			b.WriteByte("abcdefghijklmnopqrstuvwxyz"[r.IntN(26)])
		}
	}
	return b.String()
}

func allKeys() []string {
	set := map[string]bool{}
	for _, a := range keyActions {
		if strings.HasPrefix(a.name, "quit") {
			continue // finish tests quit
		}
		for _, k := range a.keys {
			set[k] = true
		}
	}
	for _, k := range []string{
		"enter", "esc", "tab", "shift+tab", "backspace", "left", "right", "up", "down",
		"home", "end", "pgup", "pgdown", "shift+enter", "space", "ctrl+a", "ctrl+e",
		"0", "1", "5", "9", "G", "g", "n", "N", "/", "?", ":",
	} {
		set[k] = true
	}
	return slices.Sorted(maps.Keys(set))
}

func randomSteps(seed uint64, n int) []string {
	r := rand.New(rand.NewPCG(seed, 0x5eed)) //nolint:gosec // a test needs a seed, not security
	pick := func(of ...string) string { return of[r.IntN(len(of))] }
	place := func() string { return fmt.Sprintf("%d,%d", r.IntN(220), r.IntN(70)) }
	keys := allKeys()
	var out []string
	for len(out) < n {
		switch p := r.IntN(100); {
		case p < 8:
			out = append(out, steps(pick(scenes...))...)
		case p < 45:
			out = append(out, "key "+pick(keys...))
		case p < 50:
			out = append(out, "text "+strconv.Quote(strings.Map(notQuit, hostileText(r, 1+r.IntN(4)))))
		case p < 52:
			out = append(out, "paste "+strconv.Quote(hostileText(r, r.IntN(200))))
		case p < 55:
			out = append(out, "click "+place())
		case p < 57:
			out = append(out, "drag "+place()+" "+place())
		case p < 59:
			out = append(out, "wheel "+place()+" "+pick("down", "up", "left", "right"))
		case p < 61:
			out = append(out, "resize "+pick("1x1", "2x3", "10x5", "40x12", "80x24", "120x40", "200x60"))
		case p < 71:
			out = append(out, "sleep "+pick("1ms", "50ms", "300ms", "1s", "5s", "1m0s"))
		case p < 92:
			out = append(out, fmt.Sprintf("deliver %d", r.IntN(100)))
		default:
			out = append(out, fmt.Sprintf("fs %s %d", pick(fsOps...), r.IntN(10_000)))
		}
	}
	return out
}

// notQuit drops the keys that quit. A held q can quit later, and the run
// tests quit at its end.
func notQuit(r rune) rune {
	if r == 'q' || r == 'Q' {
		return -1
	}
	return r
}

var fsOps = []string{
	"write", "write", "write", "append", "delete", "add", "commit", "branch", "checkout-main", "stash",
	"rename", "binary", "huge-line", "hostile-name", "conflict", "detach", "symlink", "chmod",
	"to-dir", "many", "unmany", "lock", "unlock", "ignore", "exec-bit", "reset", "amend",
}

// mutate changes the repository while rexdiff runs. It ignores git
// errors, because a lock can be held.
func (s *sim) mutate(op string, n int) {
	if !exists(s.dir) {
		return // a fault took the repository away
	}
	r := rand.New(rand.NewPCG(uint64(n), 7)) //nolint:gosec // a test needs a seed, not security
	names := []string{"a.go", "b.go", "README.md", "long.txt", "new.txt", "d/e/f.go", "bin.dat"}
	name := names[r.IntN(len(names))]
	p := filepath.Join(s.dir, filepath.FromSlash(name))
	git := func(args ...string) {
		cmd := exec.CommandContext(s.ctx, "git", args...)
		cmd.Dir, cmd.Env = s.dir, s.userEnv
		_ = cmd.Run()
	}
	switch op {
	case "write":
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		var b strings.Builder
		for range 1 + r.IntN(40) {
			b.WriteString(hostileText(r, r.IntN(30)) + "\n")
		}
		_ = os.WriteFile(p, []byte(b.String()), 0o644)
	case "append":
		f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
		if err == nil {
			_, _ = f.WriteString(hostileText(r, 20) + "\n")
			_ = f.Close()
		}
	case "delete":
		_ = os.Remove(p)
	case "add":
		git("add", "-A")
	case "commit":
		git("commit", "-qam", hostileText(r, 10))
	case "branch":
		git("checkout", "-qb", fmt.Sprintf("b%d", n))
	case "checkout-main":
		git("checkout", "-q", "main")
	case "stash":
		git("stash", "-q")
	case "rename":
		_ = os.Rename(p, p+".moved")
	case "binary":
		_ = os.WriteFile(p, []byte{0, 1, 2, 0xff, 0}, 0o644)
	case "huge-line":
		_ = os.WriteFile(p, []byte(strings.Repeat("漢x", 20000)+"\n"), 0o644)
	case "conflict":
		// Leave a merge with a conflict in a.go.
		br := fmt.Sprintf("c%d", n)
		git("checkout", "-qb", br)
		_ = os.WriteFile(filepath.Join(s.dir, "a.go"), []byte("theirs "+br+"\n"), 0o644)
		git("commit", "-qam", "theirs")
		git("checkout", "-q", "-")
		_ = os.WriteFile(filepath.Join(s.dir, "a.go"), []byte("ours "+br+"\n"), 0o644)
		git("commit", "-qam", "ours")
		git("merge", "-q", br)
	case "detach":
		git("checkout", "-q", "--detach", "HEAD~1")
	case "symlink":
		links := map[string]string{"link.go": "a.go", "dangling": "nowhere", "loop": "loop", "dirlink": "."}
		keys := []string{"link.go", "dangling", "loop", "dirlink"}
		k := keys[r.IntN(len(keys))]
		_ = os.Symlink(links[k], filepath.Join(s.dir, k))
	case "chmod":
		// git does not have to read a file again that has only a new mode. A
		// directory without a mode hides files that rexdiff knows and git not.
		if os.WriteFile(p, []byte("secret\n"), 0o644) == nil {
			_ = os.Chmod(p, 0)
		}
	case "to-dir":
		_ = os.RemoveAll(p)
		_ = os.MkdirAll(p, 0o755)
		_ = os.WriteFile(filepath.Join(p, "inner.txt"), []byte("x\n"), 0o644)
	case "many":
		d := filepath.Join(s.dir, "many")
		_ = os.MkdirAll(d, 0o755)
		for i := range 3000 {
			_ = os.WriteFile(filepath.Join(d, strconv.Itoa(i)), []byte("x\n"), 0o644)
		}
	case "unmany":
		_ = os.RemoveAll(filepath.Join(s.dir, "many"))
	case "lock":
		_ = os.WriteFile(filepath.Join(s.dir, ".git", "index.lock"), nil, 0o644)
	case "unlock":
		_ = os.Remove(filepath.Join(s.dir, ".git", "index.lock"))
	case "ignore":
		pats := []string{"*.txt\n", "*.go\n", "d/\n", "*\n", "!a.go\n"}
		_ = os.WriteFile(filepath.Join(s.dir, ".gitignore"), []byte(pats[r.IntN(len(pats))]), 0o644)
	case "readable":
		s.readable()
	case "exec-bit":
		_ = os.Chmod(p, 0o755)
	case "reset":
		git("reset", "-q", "--hard", "HEAD~1")
	case "amend":
		git("commit", "-q", "--amend", "-m", hostileText(r, 8))
	case "hostile-name":
		bad := []string{
			"new\nline.txt", "tab\tname.go", "\x1b[31mred.txt", "-dash.txt", "a b/c d.txt", "🙂.md", "\u202etxt.exe",
			"*.txt", "[ab].go", "?.md", ":(top)x", ":!x", "\\back.txt",
		}
		q := filepath.Join(s.dir, bad[r.IntN(len(bad))])
		_ = os.MkdirAll(filepath.Dir(q), 0o755)
		_ = os.WriteFile(q, []byte("x\n"), 0o644)
	}
}

// readable undoes each chmod 0, so that git can read all the files at the end
// of a run. It touches the files, so that the watcher can see them.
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
