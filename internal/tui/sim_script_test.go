package tui

// The language of the simulation. A script says what the user, the agent
// and the computer do, one step on each line. A failure prints its script, so
// you can paste it into simCases, in sim_cases_test.go.
//
// The user:
//
//	key ] j*3 c           press keys, one after the other, and j three times
//	text "why"            type text
//	paste "one\ntwo"      paste text
//	click "a.go"          click the first place that shows the text
//	click again           click the same place
//	click 10,4            click a column and a row
//	drag "one" "two"      drag from one text to another
//	drag 10,4 20,9
//	wheel 10,4 down       or up, left, right
//	resize 80x24
//	edit a.go "text\n"    write a file in the editor of the pane, and quit the editor
//	restart               close rexdiff and open it again
//	crash                 the same, but kill it
//
// The agent:
//
//	write a.go "text\n"   write a file
//	sh git commit -qam x  run a command in the repository
//	fs commit 7           do one of the random things in mutate
//	agent working         start a turn. idle ends it.
//	agent in "sp ace"     work in this directory
//	agent closes
//
// The computer:
//
//	pr "title"            gh knows a pull request with this title
//	git dies              break the git of rexdiff. See gitModes. ok repairs it.
//	rex fails             break its rex. See fakeRex. ok repairs it.
//	fault starts          until "fault ends", an error on the screen may take the
//	                      place of the truth. The git step does this too.
//	sleep 50ms            only the time moves
//	deliver 3             one of the waiting messages arrives
//	settle                all messages arrive, for 5 seconds
//	settle 120            the same, for 120 seconds

import (
	"cmp"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/rex"
	"github.com/rednafi/rexdiff/internal/testgit"
)

// steps splits a script. A line with several keys gives a step for each.
func steps(script string) []string {
	var out []string
	for line := range strings.SplitSeq(script, "\n") {
		line = strings.TrimSpace(line)
		keys, isKey := strings.CutPrefix(line, "key ")
		switch {
		case isKey:
			for k := range strings.FieldsSeq(keys) {
				k, times, _ := strings.Cut(k, "*")
				n, _ := strconv.Atoi(times)
				out = append(out, slices.Repeat([]string{"key " + k}, max(n, 1))...)
			}
		case line != "":
			out = append(out, line)
		}
	}
	return out
}

// do plays one step.
func (s *sim) do(line string) {
	kind, arg, _ := strings.Cut(line, " ")
	switch kind {
	case "key":
		s.update(tea.KeyPressMsg(parseKey(arg)))
	case "text":
		for _, r := range unquote(arg) {
			s.update(tea.KeyPressMsg(tea.Key{Code: r, Text: string(r)}))
		}
	case "paste":
		s.update(tea.PasteMsg{Content: unquote(arg)})
	case "click", "drag", "wheel":
		s.doMouse(kind, arg)
	case "resize":
		var size tea.WindowSizeMsg
		_, _ = fmt.Sscanf(arg, "%dx%d", &size.Width, &size.Height)
		s.update(size)
	case "restart":
		_ = s.m.saveUnsent()
		s.open()
	case "crash":
		s.open()
	case "write", "edit":
		if !exists(s.dir) {
			return
		}
		name, text, _ := strings.Cut(arg, " ")
		p := filepath.Join(s.dir, filepath.FromSlash(name))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte(unquote(text)), 0o644)
		if kind == "edit" {
			s.update(editorDoneMsg{path: name})
		}
	case "sh":
		cmd := exec.CommandContext(s.ctx, "sh", "-c", arg)
		cmd.Dir, cmd.Env = s.dir, s.userEnv
		if !exists(s.dir) {
			cmd.Dir = s.root
		}
		_ = cmd.Run()
	case "fs":
		op, n, _ := strings.Cut(arg, " ")
		seed, _ := strconv.Atoi(n)
		s.mutate(op, seed)
	case "agent":
		s.doAgent(arg)
	case "pr":
		s.tool("pr.json", fmt.Sprintf(`{"number": 7, "title": %q, "state": "OPEN", "url": "https://example.com/7",
			"body": "See [the docs](https://example.com/docs)."}`, unquote(arg)))
	case "git":
		s.breakGit(arg)
	case "rex":
		s.tool("rex.mode", arg)
	case "fault":
		s.faulty = arg == "starts"
	case "sleep":
		d, _ := time.ParseDuration(arg)
		time.Sleep(d)
	case "deliver":
		n, _ := strconv.Atoi(arg)
		s.deliverAny(n)
	case "settle":
		seconds, err := strconv.Atoi(arg)
		if err != nil {
			seconds = 5
		}
		s.settle(seconds)
	default:
		panic("no such step: " + line)
	}
}

func (s *sim) doMouse(kind, arg string) {
	from, rest, ok := s.place(arg)
	if !ok {
		s.mouse = nowhere
		return
	}
	mouse := tea.Mouse{X: from.X, Y: from.Y, Button: tea.MouseLeft}
	switch kind {
	case "click":
		s.mouse = from
		s.update(tea.MouseClickMsg(mouse))
		s.update(tea.MouseReleaseMsg(mouse))
	case "drag":
		to, _, ok := s.place(rest)
		if !ok {
			return
		}
		s.update(tea.MouseClickMsg(mouse))
		mouse.X, mouse.Y = to.X, to.Y
		s.update(tea.MouseMotionMsg(mouse))
		s.update(tea.MouseReleaseMsg(mouse))
	case "wheel":
		mouse.Button = map[string]tea.MouseButton{
			"down": tea.MouseWheelDown, "up": tea.MouseWheelUp,
			"left": tea.MouseWheelLeft, "right": tea.MouseWheelRight,
		}[rest]
		s.update(tea.MouseWheelMsg(mouse))
	}
}

var nowhere = tea.Position{X: -1, Y: -1}

// place reads a place on the screen from the start of arg: a text, a column
// and a row, or the place of the last click.
func (s *sim) place(arg string) (at tea.Position, rest string, ok bool) {
	quoted, err := strconv.QuotedPrefix(arg)
	if err != nil {
		word, rest, _ := strings.Cut(arg, " ")
		if word == "again" {
			return s.mouse, rest, s.mouse != nowhere
		}
		_, err := fmt.Sscanf(word, "%d,%d", &at.X, &at.Y)
		return at, rest, err == nil
	}
	text, rest := unquote(quoted), strings.TrimSpace(arg[len(quoted):])
	for y, row := range s.now.rows {
		if before, _, ok := strings.Cut(row, text); ok {
			return tea.Position{X: ansi.StringWidth(before), Y: y}, rest, true
		}
	}
	s.missing = append(s.missing, text)
	return at, rest, false
}

func (s *sim) doAgent(arg string) {
	if arg == "closes" {
		s.update(eventMsg(rex.Event{Kind: rex.EventClosed, Block: "block:pi"}))
		return
	}
	if dir, ok := strings.CutPrefix(arg, "in "); ok {
		s.agentDir = filepath.Join(s.dir, unquote(dir))
		s.writeAgent("idle")
		return
	}
	tree, _ := s.tree() // "" if git cannot tell
	if s.turnRuns && tree != s.turnFrom {
		s.lastTurn = s.turnFrom
	}
	s.turnRuns, s.turnFrom = arg == "working", tree
	s.writeAgent(arg)
	s.update(eventMsg(rex.Event{
		Kind: rex.EventStatus, Block: "block:pi", Status: rex.Status{App: "pi", State: rex.State(arg), At: time.Now()},
	}))
}

// unquote returns "" for a text that is not quoted.
func unquote(s string) string {
	text, _ := strconv.Unquote(s)
	return text
}

func parseKey(s string) tea.Key {
	named := map[string]rune{
		"enter": tea.KeyEnter, "esc": tea.KeyEscape, "tab": tea.KeyTab,
		"backspace": tea.KeyBackspace, "left": tea.KeyLeft, "right": tea.KeyRight,
		"up": tea.KeyUp, "down": tea.KeyDown, "home": tea.KeyHome, "end": tea.KeyEnd,
		"pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown, "space": tea.KeySpace,
		"delete": tea.KeyDelete,
	}
	var k tea.Key
	parts := strings.Split(s, "+")
	for _, p := range parts[:len(parts)-1] {
		switch p {
		case "ctrl":
			k.Mod |= tea.ModCtrl
		case "shift":
			k.Mod |= tea.ModShift
		case "alt":
			k.Mod |= tea.ModAlt
		}
	}
	last := parts[len(parts)-1]
	if last == "" { // the key "+"
		last = "+"
	}
	if c, ok := named[last]; ok {
		k.Code = c
		if c == tea.KeySpace && k.Mod == 0 {
			k.Text = " "
		}
		return k
	}
	r, _ := utf8.DecodeRuneInString(last)
	k.Code = r
	switch k.Mod {
	case 0:
		k.Text = last
	case tea.ModShift:
		k.Text = strings.ToUpper(last)
	}
	return k
}

// fakeRex knows one agent, block:pi. It keeps what the agent gets in the
// file agent.got. A mode can name one method: "fails block.event".
const fakeRex = `cd "${0%/*}"
read -r mode only < rex.mode
[ -z "$only" ] || case " $* " in *" $only "*) ;; *) mode=ok ;; esac
case "$mode" in
fails | hangs) echo "injected" >&2; exit 1 ;;
garbage) echo '{"blocks": [{"block_id": 7'; exit 0 ;;
empty) echo '{}'; exit 0 ;;
esac
case "$*" in
*session.list_blocks*) printf '{"blocks":['; cat block.json; echo ']}' ;;
*program_status) cat status.json ;;
*process) cat process.json ;;
*block.event*) printf '%s\n' "$*" >> agent.got ;;
*) echo '{}' ;;
esac
`

// gitModes are the ways to break git, as the body of a script. $git is the
// real one. A mode can name one git command: "dies add".
var gitModes = map[string]string{
	"fails":          `echo "fatal: injected" >&2; exit 128`,
	"hangs":          `echo "fatal: injected" >&2; exit 128`, // refer to lateness
	"slow":           `exec "$git" "$@"`,
	"dies":           `kill -9 $$`,
	"cut":            `"$git" "$@" | head -c 50; kill -9 $$`,
	"full":           `ulimit -f 0; trap '' XFSZ; exec "$git" "$@"`, // the disk is full
	"dies-with-lock": `[ -z "$GIT_INDEX_FILE" ] || : > "$GIT_INDEX_FILE.lock"; kill -9 $$`,
}

func (s *sim) breakGit(arg string) {
	mode, only, _ := strings.Cut(arg, " ")
	s.faulty, s.gitMode = mode != "ok", mode
	bin := filepath.Join(s.tools, "git")
	_ = os.Remove(bin)
	if mode == "ok" {
		return // the next git on PATH is the real one
	}
	body, ok := gitModes[mode]
	if !ok {
		panic("no such git mode: " + arg)
	}
	real, err := exec.LookPath("git")
	if err != nil {
		s.t.Fatal(err)
	}
	testgit.Script(s.t, s.tools, "git", fmt.Sprintf(
		"git='%s'\ncase \"$1\" in %s) ;; *) exec \"$git\" \"$@\" ;; esac\n%s\n", real, cmp.Or(only, "*"), body))
}

// installTools puts a fake first on PATH for each tool that a key can start.
// So no test reaches your clipboard, browser, editor or forge.
func (s *sim) installTools() {
	for _, name := range []string{"pbcopy", "wl-copy", "xclip", "xsel"} {
		testgit.Script(s.t, s.tools, name, `cat > "${0%/*}/clipboard"`+"\n")
	}
	for _, name := range []string{"open", "xdg-open"} {
		testgit.Script(s.t, s.tools, name, `echo "$1" > "${0%/*}/opened"`+"\n")
	}
	for _, name := range []string{"vi", "vim", "nvim", "code", "glab", "az"} {
		testgit.Script(s.t, s.tools, name, "exit 1\n")
	}
	testgit.Script(s.t, s.tools, "gh", `cat "${0%/*}/pr.json"`+"\n")
	testgit.Script(s.t, s.tools, "rex", fakeRex)
	s.tool("rex.mode", "ok")
	s.agentDir = s.dir
	s.writeAgent("idle")
}

// writeAgent uses the output of a real rex, recorded for the tests in test/.
func (s *sim) writeAgent(state string) {
	for _, name := range []string{"block.json", "status.json", "process.json"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "test", "testdata", "rex", name))
		if err != nil {
			s.t.Fatal(err)
		}
		s.tool(name, strings.NewReplacer("{{ID}}", "block:pi", "{{LABEL}}", "agent", "{{CWD}}", s.agentDir,
			"{{STATE}}", state, "{{APP}}", "pi", "{{AT}}", time.Now().Format(time.RFC3339)).Replace(string(b)))
	}
}

// tool writes a file that the fake tools read.
func (s *sim) tool(name, text string) { testgit.WriteFile(s.t, s.tools, name, text+"\n") }

// took returns what the fake tools wrote to the file name since the last
// call.
func (s *sim) took(name string) string {
	p := filepath.Join(s.tools, name)
	b, _ := os.ReadFile(p)
	_ = os.Remove(p)
	return string(b)
}
