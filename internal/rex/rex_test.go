package rex_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"github.com/rednafi/rexdiff/internal/proc"
	"github.com/rednafi/rexdiff/internal/rex"
	"github.com/rednafi/rexdiff/internal/testgit"
)

func client(t *testing.T, body string) (*rex.Client, string) {
	t.Helper()
	dir := t.TempDir()
	testgit.Script(t, dir, "rex", body)
	env := []string{
		"PATH=/usr/bin:/bin",
		"REX_SESSION=S",
		"REX_BLOCK=block:self",
		"REX_BIN_DIR=" + dir,
	}
	c, ok := rex.New(env)
	if !ok || c.Block() != "block:self" {
		t.Fatalf("New(%q) = %+v, want the block block:self", env, c)
	}
	return c, dir
}

func fakeRex(t *testing.T) (*rex.Client, string) {
	t.Helper()
	script := `printf "%s\n" "$*" >> "${0%/*}/calls"
case "$*" in
"api call -s S session.list_blocks {}")
  echo '{"blocks":[
    {"block_id":"block:self","label":"rexdiff","window_id":"w1",
     "creator_name":"com.superlogical.terminal"},
    {"block_id":"block:pi","label":"agent","window_id":"w1",
     "creator_name":"com.superlogical.terminal"},
    {"block_id":"block:web","label":"","window_id":"w1",
     "creator_name":"com.superlogical.browser"},
    {"block_id":"block:sh","label":"shell","window_id":"w2",
     "creator_name":"com.superlogical.terminal"},
    {"block_id":"block:cc","label":"claude-code","window_id":"w2",
     "creator_name":"com.superlogical.terminal"},
    {"block_id":"block:stopped","label":"was an agent","window_id":"w2",
     "creator_name":"com.superlogical.terminal"}]}' ;;
"session inspect S --json")
  echo '{"windows":[
    {"window_id":"w1","label":"main"},
    {"window_id":"w2","label":"side"}]}' ;;
"block call -s S -b block:pi program_status")
  echo '{"records":[
    {"id":"sub","state":"idle","app":"sub"},
    {"state":"blocked","kind":"permission","app":"pi","effective_app":"pi",
     "owner":{"pid":7,"name":"node"}}]}' ;;
"block call -s S -b block:cc program_status")
  echo '{"records":[{"state":"working","app":"claude-code","owner":{"pid":7,"name":"node"}}]}' ;;
"block call -s S -b block:stopped program_status")
  echo '{"records":[{"state":"idle","app":"codex","owner":{"pid":7,"name":"codex"}}]}' ;;
"block call -s S -b block:closed program_status")
  echo 'Error: block target "block:closed" not found' >&2; exit 3 ;;
"block call -s S -b block:sh program_status")
  echo '{"records":[]}' ;;
"block call -s S -b block:cc process")
  echo '{"foreground":{"pid":7,"name":"node","cwd":"file:///my%20repo"}}' ;;
"block call -s S -b "*" process")
  echo '{"foreground":{"pid":7,"name":"node","cwd":"file:///repo"}}' ;;
"block inspect agent -s S --json")
  echo '{"block":{"block_id":"block:pi"}}' ;;
"block inspect nosuch -s S --json")
  echo 'Error: no block matches nosuch
more detail' >&2; exit 1 ;;
"events -s S --json")
  cat "${0%/*}/events" ;;
*) ;;
esac
`
	return client(t, script)
}

func TestAgents(t *testing.T) {
	t.Parallel()
	c, _ := fakeRex(t)
	agents, err := c.Agents(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := []rex.Agent{
		{
			Block:  "block:pi",
			Name:   "agent",
			Window: "main",
			Cwd:    "/repo",
			Status: rex.Status{App: "pi", State: rex.StateBlocked},
		},
		{
			Block:  "block:cc",
			Name:   "claude-code",
			Window: "side",
			Cwd:    "/my repo",
			Status: rex.Status{App: "claude-code", State: rex.StateWorking},
		},
	}
	if !slices.Equal(agents, want) {
		t.Errorf("Agents = \n%+v\nwant:\n%+v", agents, want)
	}
}

// TestAgentsCheckFails checks that an agent does not go missing because Rex
// failed once. A caller could take the other one for the only one.
func TestAgentsCheckFails(t *testing.T) {
	t.Parallel()
	c, _ := client(t, `case "$*" in
"api call -s S session.list_blocks {}")
  echo '{"blocks":[
    {"block_id":"block:pi","label":"agent","creator_name":"com.superlogical.terminal"},
    {"block_id":"block:cc","label":"cc","creator_name":"com.superlogical.terminal"},
    {"block_id":"block:closed","label":"gone","creator_name":"com.superlogical.terminal"}]}' ;;
"block call -s S -b block:pi program_status")
  echo 'Error: connection reset' >&2; exit 1 ;;
"block call -s S -b block:closed "*)
  echo 'Error: block target "block:closed" not found' >&2; exit 3 ;;
*program_status) echo '{"records":[{"state":"idle","app":"cc","owner":{"pid":7,"name":"node"}}]}' ;;
*process) echo '{"foreground":{"pid":7,"name":"node","cwd":"/repo"}}' ;;
esac
`)
	agents, err := c.Agents(t.Context())
	if !errors.Is(err, rex.ErrAgentCheck) || !strings.Contains(err.Error(), "connection reset") {
		t.Errorf("Agents: err = %v, want ErrAgentCheck with rex's message", err)
	}
	if len(agents) != 1 || agents[0].Block != "block:cc" {
		t.Errorf("Agents = %+v, want the agent that answered too", agents)
	}
}

// A program that stopped or a block that closed returns ErrAgentClosed.
func TestSendReviewErrors(t *testing.T) {
	t.Parallel()
	c, _ := fakeRex(t)
	ctx := t.Context()
	for _, block := range []string{"block:stopped", "block:closed", "block:sh"} {
		if err := c.SendReview(ctx, block, "hi\n"); !errors.Is(err, rex.ErrAgentClosed) {
			t.Errorf("SendReview(%s) = %v, want ErrAgentClosed", block, err)
		}
	}
	if err := c.SendReview(ctx, "block:pi", "hi\n"); !errors.Is(err, rex.ErrAgentBlocked) {
		t.Errorf("SendReview(block:pi) = %v, want ErrAgentBlocked", err)
	}
}

func TestCommands(t *testing.T) {
	t.Parallel()
	c, dir := fakeRex(t)
	ctx := t.Context()
	if id, err := c.ResolveBlock(ctx, "agent"); err != nil || id != "block:pi" {
		t.Errorf("ResolveBlock(agent) = %q, %v, want block:pi, nil", id, err)
	}
	if id, _ := c.ResolveBlock(ctx, "block:x"); id != "block:x" {
		t.Errorf("ResolveBlock(block:x) = %q, want block:x", id)
	}
	_, err := c.ResolveBlock(ctx, "nosuch")
	if err == nil || err.Error() != "no block matches nosuch" {
		t.Errorf("ResolveBlock(nosuch): err = %v, want %q",
			err, "no block matches nosuch")
	}
	if err := c.SendReview(ctx, "block:cc", "a\n\tb"); err != nil {
		t.Fatal(err)
	}
	if err := c.Focus(ctx, "block:cc"); err != nil {
		t.Fatal(err)
	}
	if err := c.Split(ctx, "/repo", rex.DirectionBelow, "sh", "-c", "vi x"); err != nil {
		t.Fatal(err)
	}
	if err := c.Float(ctx, "/repo", "sh", "-c", "vi x"); err != nil {
		t.Fatal(err)
	}
	if err := c.SetLabel(ctx, "block:self", "rex\"diff"); err != nil {
		t.Fatal(err)
	}

	b, err := os.ReadFile(filepath.Join(dir, "calls"))
	if err != nil {
		t.Fatal(err)
	}
	calls := string(b)
	for _, want := range []string{
		`api call -s S block.event {"block_id":"block:cc",` +
			`"event":{"type":"paste","payload":{"text":"a\n\tb"}}}`,
		`api call -s S session.focus_block {"block_id":"block:cc"}`,
		`split -s S -b block:self --cwd /repo --split below -- sh -c vi x`,
		`api call -s S session.new_layer {"bounds":[0.1,0.1,0.8,0.8],"focus":true,` +
			`"layout":{"block":{"flavor":"com.superlogical.terminal.shell","label":"editor",` +
			`"options":{"command":["sh","-c","vi x"],"cwd":"/repo"}}}}`,
		`api call -s S session.set_block_label {"block_id":"block:self","label":"rex\"diff"}`,
	} {
		if !strings.Contains(calls, want) {
			t.Errorf("calls = \n%s\nwant a call:\n%s", calls, want)
		}
	}
}

func blockEvent(block, name, payload string) string {
	return `{"type":"session_event","payload":{"session_id":"S",` +
		`"event":{"type":"block_event","payload":{"block_id":"` + block +
		`","name":"` + name + `","payload":` + payload + `}}}}`
}

func TestEvents(t *testing.T) {
	t.Parallel()
	// synctest fakes the clock, so the test does not wait for rex to restart.
	synctest.Test(t, func(t *testing.T) {
		c, dir := fakeRex(t)
		events := strings.Join([]string{
			blockEvent("block:pi", "program_status_changed", `{"id":"",`+
				`"record":{"state":"working","kind":"","app":"x","effective_app":"pi",`+
				`"updated_at":"2026-10-25T21:11:03.5Z"},`+
				`"reason":"report"}`),
			blockEvent("block:pi", "program_status_changed",
				`{"id":"sub","record":{"state":"idle"}}`),
			`not json`,
			blockEvent("block:sh", "program_status_changed",
				`{"id":"","record":{"state":"working"}}`),
			// Removing a sub-agent status is not reported.
			blockEvent("block:pi", "program_status_removed",
				`{"ids":["sub"],"reason":"clear"}`),
			blockEvent("block:pi", "program_status_removed",
				`{"ids":[""],"reason":"clear"}`),
			`{"type":"session_event","payload":{"event":{"type":"block_closed",` +
				`"payload":{"block_id":"block:pi"}}}}`,
		}, "\n")
		testgit.WriteFile(t, dir, "events", events+"\n")

		at := time.Date(2026, 10, 25, 21, 11, 3, 5e8, time.UTC)
		once := []rex.Event{
			{Kind: rex.EventStatus, Block: "block:pi", Status: rex.Status{App: "pi", State: rex.StateWorking, At: at}},
			{Kind: rex.EventStatus, Block: "block:sh"}, // a program without a name is no agent
			{Kind: rex.EventStatus, Block: "block:pi"},
			{Kind: rex.EventClosed, Block: "block:pi"},
		}
		want := slices.Concat(once, []rex.Event{{Kind: rex.EventReconnect}}, once)
		ctx, cancel := proc.WithCancel(t.Context(), "test")
		defer cancel(nil)
		errAll := errors.New("the test has all the events")
		var got []rex.Event
		err := c.Events(ctx, func(e rex.Event) {
			if got = append(got, e); len(got) == len(want) {
				cancel(errAll)
			}
		})
		if !errors.Is(err, errAll) {
			t.Errorf("Events = %v, want the cause %v", err, errAll)
		}
		if !slices.Equal(got, want) {
			t.Errorf("events = \n%+v\nwant:\n%+v", got, want)
		}
	})
}

func TestNew(t *testing.T) {
	t.Parallel()
	for _, env := range [][]string{nil, {"REX_SESSION=S", "REX_SESSION="}} {
		if c, ok := rex.New(env); c != nil || ok {
			t.Errorf("New(%q) outside Rex = %+v, %t, want nil, false", env, c, ok)
		}
	}
}

// Rex 0.1.0-preview.23 and later set REX_BLOCK but not REX_SESSION, and rex
// takes the block ID for -s.
func TestNewWithoutSession(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	testgit.Script(t, dir, "rex", `printf "%s\n" "$*" >> "${0%/*}/calls"
echo '{"blocks":[]}'`)
	env := []string{"PATH=/usr/bin:/bin", "REX_BLOCK=block:self", "REX_BIN_DIR=" + dir}
	c, ok := rex.New(env)
	if !ok || c.Block() != "block:self" {
		t.Fatalf("New(%q) = %+v, %t, want a client for block:self", env, c, ok)
	}
	if _, err := c.Agents(t.Context()); err != nil {
		t.Fatalf("Agents: %v", err)
	}
	calls, err := os.ReadFile(filepath.Join(dir, "calls"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "api call -s block:self session.list_blocks {}\n"; !strings.Contains(string(calls), want) {
		t.Errorf("rex calls = %q, want %q among them", calls, want)
	}
}

func TestConfigPath(t *testing.T) {
	t.Parallel()
	tests := []struct {
		env  []string
		want string
	}{
		{[]string{"HOME=/h", "XDG_CONFIG_HOME=/x", "REX_CONFIG=/r.lua"}, "/r.lua"},
		{[]string{"HOME=/h", "XDG_CONFIG_HOME=/x"}, "/x/rex/init.lua"},
		{[]string{"HOME=/h", "XDG_CONFIG_HOME="}, "/h/.config/rex/init.lua"},
	}
	for _, tt := range tests {
		if got := rex.ConfigPath(tt.env); got != tt.want {
			t.Errorf("ConfigPath(%q) = %q, want %q", tt.env, got, tt.want)
		}
	}
}

func TestReloadConfigOutsideRex(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" {
		t.Skip("the Rex server app is on macOS")
	}
	// Outside Rex, as under brew, REX_BIN_DIR is not set and PATH has no rex.
	home := t.TempDir()
	env := []string{"HOME=" + home, "REX_BIN_DIR=", "PATH=" + t.TempDir()}
	dir := filepath.Join(home, "Library", "Application Support", "com.superlogical.rex", "RexServer", "Versions", "Current", "Rex Server.app", "Contents", "MacOS")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(home, "log")
	testgit.Script(t, dir, "rex", "echo \"$*\" > '"+log+"'\n")
	if err := rex.ReloadConfig(t.Context(), env); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "config reload\n" {
		t.Errorf("the app rex ran with %q, want config reload", b)
	}
}

func TestErrorKeepsCause(t *testing.T) {
	t.Parallel()
	c, _ := client(t, "echo 'Error: no Rex server' >&2\nexit 3\n")
	err := c.SetLabel(t.Context(), "block:pi", "x")
	ee, ok := errors.AsType[*exec.ExitError](err)
	want := "no Rex server"
	if err == nil || err.Error() != want || !ok || ee.ExitCode() != 3 {
		t.Errorf("SetLabel error = %v, exit error %v, want %q wrapping exit 3",
			err, ee, want)
	}
}

func TestMissingRexError(t *testing.T) {
	t.Parallel()
	env := []string{"PATH=" + t.TempDir(), "REX_SESSION=S", "REX_BLOCK=block:self", "HOME=" + t.TempDir()}
	c, ok := rex.New(env)
	if !ok {
		t.Fatal("New = false")
	}
	err := c.SetLabel(t.Context(), "block:pi", "x")
	want := "rex is not installed"
	if err == nil || err.Error() != want || !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("SetLabel without rex = %v, want %q wrapping ErrNotFound", err, want)
	}
}

// TestSendReviewLong uses a text that Rex refuses in one message.
func TestSendReviewLong(t *testing.T) {
	t.Parallel()
	// Each paste call saves its last argument, the JSON, to a file.
	c, dir := client(t, `d="${0%/*}"
case "$*" in
*"program_status")
  echo '{"records":[{"state":"idle","app":"pi","owner":{"pid":7,"name":"node"}}]}' ;;
*"process")
  echo '{"foreground":{"pid":7,"name":"node","cwd":"file:///repo"}}' ;;
*"block.event"*)
  n=$(ls "$d" | grep -c '^call')
  for last; do :; done
  printf '%s' "$last" > "$d/call$n" ;;
esac
`)
	// Rex escapes <, & and > as 6 bytes each.
	text := strings.Repeat("<&>\n", 12_500) + strings.Repeat("日本é\u2028\x01\"\\\t\n", 5000) + "日本"
	if err := c.SendReview(t.Context(), "block:pi", text); err != nil {
		t.Fatal(err)
	}
	var parts []string
	for i := 0; ; i++ {
		b, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("call%d", i)))
		if errors.Is(err, os.ErrNotExist) {
			if i < 2 {
				t.Fatalf("SendReview made %d paste calls, want several", i)
			}
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		var args struct {
			Event struct {
				Payload struct {
					Text string `json:"text"`
				} `json:"payload"`
			} `json:"event"`
		}
		if err := json.Unmarshal(b, &args); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
		// Rex encodes the text again, escaping HTML characters.
		encoded, _ := json.Marshal(args.Event.Payload.Text, jsontext.EscapeForHTML(true), jsontext.EscapeForJS(true))
		if n := len(encoded); n > 60_000 {
			t.Errorf("call %d holds %d bytes once encoded, want at most 60,000", i, n)
		}
		parts = append(parts, args.Event.Payload.Text)
	}
	for i, p := range parts[:len(parts)-1] {
		if !utf8.ValidString(p) || !strings.HasSuffix(p, "\n") {
			t.Errorf("part %d ends with %q, want whole characters and a newline", i, p[max(0, len(p)-8):])
		}
	}
	if got := strings.Join(parts, ""); got != text {
		t.Errorf("the pasted parts join to %d bytes that differ from the %d of the text",
			len(got), len(text))
	}
}

func TestSendReviewPartFails(t *testing.T) {
	t.Parallel()
	c, _ := client(t, `d="${0%/*}"
case "$*" in
*"program_status")
  echo '{"records":[{"state":"idle","app":"pi","owner":{"pid":7,"name":"node"}}]}' ;;
*"process")
  echo '{"foreground":{"pid":7,"name":"node","cwd":"file:///repo"}}' ;;
*"block.event"*)
  echo >> "$d/calls"
  if [ "$(wc -l < "$d/calls")" -ge 2 ]; then echo "Error: block closed" >&2; exit 1; fi ;;
esac
`)
	err := c.SendReview(t.Context(), "block:pi", strings.Repeat("x", 200_000))
	if pe, ok := errors.AsType[*rex.PasteError](err); !ok || pe.Pasted != 1 || pe.Parts < 3 {
		t.Fatalf("SendReview: err = %v, want a PasteError after 1 part of several", err)
	}
	if !strings.Contains(err.Error(), "block closed") {
		t.Errorf("SendReview: err = %q, want rex's message in it", err)
	}
}
