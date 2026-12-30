package tui

// Bubble Tea sends the terminal only the cells that changed. One wrong guess
// about the screen leaves old text on it, and no other test in this package
// can see that, because they read the frame and not the terminal. The tests
// here run the real program in a terminal emulator. After each step, the
// terminal must look as if it had drawn only the last frame.

import (
	"bytes"
	"fmt"
	"io"
	"math/rand/v2"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	vt "charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/proc"
	"github.com/rednafi/rexdiff/internal/testgit"
	"github.com/rednafi/rexdiff/internal/vcs"
)

// winch is the step in which rexdiff hears of the new size of the terminal.
// A terminal changes its size first, so steps can come in between.
const winch = "winch"

// TestScreen plays random steps.
func TestScreen(t *testing.T) {
	t.Parallel()
	//nolint:dupword // keys, not words
	keys := strings.Fields(`j j k down down up pgdown pgdown pgup home end f F ] [ tab left right
		1 2 3 u b G B l / ? : ctrl+f z p m w w v c a 漢 🙂 enter enter esc esc esc backspace < > |`)
	sizes := []string{"1x1", "20x5", "60x12", "80x24", "120x30", "120x40", "160x50"}
	for seed := range uint64(4) {
		t.Run(fmt.Sprintf("seed %d", seed), func(t *testing.T) {
			t.Parallel()
			r := rand.New(rand.NewPCG(seed, 0)) //nolint:gosec // a test needs a seed, not security
			var steps []string
			for range 60 {
				for range r.IntN(8) {
					steps = append(steps, keys[r.IntN(len(keys))])
				}
				steps = append(steps, sizes[r.IntN(len(sizes))])
				for range r.IntN(3) {
					steps = append(steps, keys[r.IntN(len(keys))])
				}
				steps = append(steps, winch)
			}
			playScreen(t, steps)
		})
	}
}

// TestScreenGrow makes the terminal taller while the code scrolls.
func TestScreenGrow(t *testing.T) {
	t.Parallel()
	//nolint:dupword // keys, not words
	steps := strings.Fields("120x30 winch f f : 1 5 0 enter pgdown pgdown")
	for range 25 {
		steps = append(steps, "down")
	}
	playScreen(t, append(steps, "120x40", "down", winch))
}

var screenRepo = testgit.NewFixture(func(tb testing.TB, dir string) {
	tb.Helper()
	testgit.InitRepo(tb, dir)
	var long strings.Builder
	for i := range 300 {
		fmt.Fprintf(&long, "line %d\n", i)
	}
	testgit.WriteFile(tb, dir, "a.go", "package a\n\nfunc A() int {\n\treturn 1\n}\n")
	testgit.WriteFile(tb, dir, "README.md", "# Title\n\n* one\n* 漢字 two\n\n```go\nx := 1\n```\n")
	testgit.WriteFile(tb, dir, "long.txt", long.String())
	testgit.Git(tb, dir, "add", ".")
	testgit.Git(tb, dir, "commit", "-qm", "first")
	testgit.WriteFile(tb, dir, "a.go", "package a\n\nfunc A() int {\n\tx := \"漢字🙂\"\n\treturn len(x)\n}\n")
	testgit.WriteFile(tb, dir, "README.md", "# Title\n\n* one\n* 漢字 three\n\n```go\nx := 2\n```\n")
	testgit.WriteFile(tb, dir, "long.txt", "first "+strings.Repeat("漢x ", 200)+"\n"+long.String()+"last\n")
})

// playScreen runs rexdiff with a fake clock. A step is a key, winch, or a new
// size of the terminal, such as 80x24.
func playScreen(t *testing.T, steps []string) {
	t.Helper()
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "repo")
	screenRepo.Copy(t, dir)
	for _, name := range []string{"pbcopy", "wl-copy", "xclip", "xsel"} {
		testgit.Script(t, tmp, name, "cat > /dev/null\n") // not the clipboard of the user
	}
	env := append(testgit.ToolEnv(t, tmp), "HOME="+tmp, "TERM=xterm-256color", "COLORTERM=truecolor", "CLICOLOR_FORCE=1")
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := proc.WithCancel(t.Context(), "test")
		repo, err := vcs.Open(ctx, env, dir)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := parseConfig("")
		if err != nil {
			t.Fatal(err)
		}
		m := startModel(ctx, env, Options{Repo: repo}, cfg)
		scr := &screen{model: &m, emu: newTerminal(120, 40)}
		in, closeIn := bufferReader(scr.emu)
		p := tea.NewProgram(scr, tea.WithContext(ctx), tea.WithInput(in), tea.WithOutput(scr),
			tea.WithEnvironment(env), tea.WithWindowSize(120, 40), tea.WithoutSignalHandler())
		done := make(chan struct{})
		go func() { defer close(done); _, _ = p.Run() }()
		defer func() {
			p.Kill()
			closeIn()
			_ = scr.emu.InputPipe().(io.Closer).Close()
			<-done
			cancel(nil)
			time.Sleep(time.Hour) // let the ticks and git commands in flight finish
			_ = repo.Close()
		}()

		time.Sleep(2 * time.Second) // rexdiff loads the changes
		for i, step := range steps {
			var w, h int
			_, notSize := fmt.Sscanf(step, "%dx%d", &w, &h)
			switch {
			case step == winch:
				p.Send(tea.WindowSizeMsg{Width: scr.emu.Width(), Height: scr.emu.Height()})
			case notSize == nil:
				scr.resize(w, h)
			default:
				p.Send(tea.KeyPressMsg(parseKey(step)))
			}
			time.Sleep(50 * time.Millisecond) // a few ticks of the renderer
			synctest.Wait()
			if diff := scr.diff(); diff != "" {
				// An external git process can finish after the sleep and update
				// last before the next tick of the renderer writes it.
				time.Sleep(50 * time.Millisecond)
				synctest.Wait()
				if diff = scr.diff(); diff != "" {
					t.Fatalf("after %q, the terminal does not show the frame:\n%s", steps[max(0, i-30):i+1], diff)
				}
			}
		}
	})
}

// screen is rexdiff in a terminal emulator.
type screen struct {
	*model
	last atomic.Pointer[frame] // the last frame that rexdiff drew

	mu  sync.Mutex // guards emu
	emu *vt.Emulator
}

type frame struct {
	content string
	w, h    int
}

func (s *screen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	_, cmd := s.model.Update(msg)
	return s, cmd
}

func (s *screen) View() tea.View {
	v := s.model.View()
	s.last.Store(&frame{v.Content, s.w, s.h})
	return v
}

// Write ends each line with \r\n, as a terminal device does.
func (s *screen) Write(b []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.emu.Write(bytes.ReplaceAll(b, []byte("\n"), []byte("\r\n")))
	return len(b), err
}

func (s *screen) resize(w, h int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.emu.Resize(w, h)
}

// diff compares the terminal with one that draws only the last frame. It
// returns "" if they look the same.
func (s *screen) diff() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.last.Load()
	if f.w != s.emu.Width() || f.h != s.emu.Height() {
		return "" // rexdiff does not know the new size yet
	}
	whole := newTerminal(f.w, f.h)
	_, _ = whole.WriteString(ansi.SetModeUnicodeCore + ansi.ResetModeAutoWrap)
	for y, row := range strings.Split(f.content, "\n") {
		_, _ = whole.WriteString(ansi.CursorPosition(1, y+1) + row)
	}
	for y := range f.h {
		for x := range f.w {
			if got, want := s.emu.CellAt(x, y), whole.CellAt(x, y); !looksSame(got, want) {
				return fmt.Sprintf("row %d column %d: got %q %q, want %q %q\ngot:\n%s\nwant:\n%s", y, x,
					got.Content, got.Style.String(), want.Content, want.Style.String(), s.emu, whole)
			}
		}
	}
	return ""
}

// newTerminal returns an emulator that reports synchronized output and
// grapheme widths, as Rex does. Without them, Bubble Tea draws in another way.
func newTerminal(w, h int) *vt.Emulator {
	emu := vt.NewEmulator(w, h)
	_, _ = emu.WriteString(ansi.ResetModeSynchronizedOutput + ansi.ResetModeUnicodeCore)
	return emu
}

// bufferReader decouples an emulator's unbuffered response pipe from Bubble
// Tea's reader so Emulator.Write cannot deadlock waiting for the renderer.
func bufferReader(src io.Reader) (io.Reader, func()) {
	pr, pw := io.Pipe()
	ch := make(chan []byte, 64)
	go func() {
		defer close(ch)
		buf := make([]byte, 4096)
		for {
			n, err := src.Read(buf)
			if n > 0 {
				ch <- bytes.Clone(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()
	go func() {
		defer func() { _ = pw.Close() }()
		closed := false
		for b := range ch {
			if !closed {
				if _, err := pw.Write(b); err != nil {
					closed = true
				}
			}
		}
	}()
	return pr, func() { _ = pr.Close() }
}

// looksSame ignores the text color and the bold font of a space.
func looksSame(a, b *uv.Cell) bool {
	x, y := a.Style, b.Style
	if a.Content == " " {
		x.Fg, y.Fg = nil, nil
		const font = uv.AttrBold | uv.AttrFaint | uv.AttrItalic
		x.Attrs, y.Attrs = x.Attrs&^font, y.Attrs&^font
	}
	return a.Content == b.Content && a.Link.URL == b.Link.URL && x.Equal(&y)
}
