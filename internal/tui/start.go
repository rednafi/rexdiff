package tui

import (
	"context"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/rednafi/rexdiff/internal/render"
	"github.com/rednafi/rexdiff/internal/termtext"
)

// Pick shows the paths in repos under title and returns the one that the
// user picks. It fails when the user closes the list, which ends [Run].
type Pick func(title string, repos []string) (string, error)

// startScreen is the program until the review starts. It shows that rexdiff
// opens the repository, the list of repositories, or an error.
//
// The methods for an overlay use only the size, the background and the
// overlay of m, so the other fields of m stay empty.
type startScreen struct {
	m       model
	opening string        // what the user picked, or ""
	picked  chan<- string // nil without a list
	held    []tea.Msg     // what the user types before the list or the review
	err     error
	inRex   bool
}

type (
	pickMsg struct {
		title  string
		repos  []string
		picked chan<- string // has room for one
	}
	repoPickedMsg string
	startedMsg    struct{ m *model }
	startErrMsg   struct{ err error }
)

func newPick(ctx context.Context, program *tea.Program) Pick {
	return func(title string, repos []string) (string, error) {
		picked := make(chan string, 1)
		program.Send(pickMsg{title: title, repos: repos, picked: picked})
		select {
		case repo := <-picked:
			return repo, nil
		case <-ctx.Done():
			return "", context.Cause(ctx)
		}
	}
}

func (s *startScreen) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, tea.RequestWindowSize)
}

func (s *startScreen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case startedMsg:
		m := msg.m
		m.w, m.h, m.sized, m.bg = s.m.w, s.m.h, s.m.sized, s.m.bg
		return m, tea.Batch(m.Init(), s.releaseTo(m))
	case startErrMsg:
		s.err = msg.err
		if !s.inRex {
			return s, tea.Quit
		}
	case pickMsg:
		s.picked = msg.picked
		s.m.openOverlay(newRepoList(msg.title, msg.repos))
		return s, s.releaseTo(s)
	case repoPickedMsg:
		if s.picked != nil { // a third click picks again
			s.opening = string(msg)
			s.m.closeOverlay()
			s.picked <- s.opening
			s.picked = nil
		}
	case tea.WindowSizeMsg:
		s.m.w, s.m.h, s.m.sized = msg.Width, msg.Height, true
	case tea.BackgroundColorMsg:
		s.m.bg = msg.Color
	case tea.KeyPressMsg:
		if s.closes(msg) {
			return s, tea.Quit
		}
		if s.m.overlay == nil {
			s.held = append(s.held, msg)
			return s, nil
		}
		cmd := s.m.updateOverlay(msg)
		if cmd != nil && key.Matches(msg, overlayKeys.Choose) {
			return s.Update(cmd()) // now, so that the next key is not for this list
		}
		return s, cmd
	case tea.PasteMsg:
		if s.m.overlay != nil {
			return s, s.m.onPaste(msg.Content)
		}
		s.held = append(s.held, msg)
	case tea.MouseClickMsg:
		if s.m.overlay != nil {
			return s, s.m.onClick(msg.Mouse())
		}
	case tea.MouseMotionMsg:
		if s.m.overlay != nil {
			s.m.onDrag(msg.Mouse())
		}
	case tea.MouseReleaseMsg:
		if s.m.overlay != nil {
			return s, s.m.onMouseUp(msg.Mouse())
		}
	case tea.MouseWheelMsg:
		if s.m.overlay != nil {
			s.m.onWheel(msg.Mouse())
		}
	}
	return s, nil
}

func newRepoList(title string, repos []string) *overlay {
	ov := newOverlay(overlayRepos, title)
	ov.input.Placeholder = "filter repositories…"
	items := make([]overlayItem, len(repos))
	for i, r := range repos {
		items[i] = overlayItem{label: r, id: r}
	}
	ov.setItems(items)
	return ov
}

// closes reports whether k ends rexdiff. In the list, q is text.
func (s *startScreen) closes(k tea.KeyPressMsg) bool {
	return key.Matches(k, overlayKeys.Close) || k.String() == "ctrl+c" ||
		s.err != nil && k.String() == "q"
}

// releaseTo gives the held input to m, which can be s with the list.
func (s *startScreen) releaseTo(m tea.Model) tea.Cmd {
	held := s.held
	s.held = nil
	var cmds []tea.Cmd
	for _, msg := range held {
		_, cmd := m.Update(msg)
		cmds = append(cmds, cmd)
	}
	return tea.Batch(cmds...)
}

func (s *startScreen) View() tea.View {
	v := tea.NewView("")
	v.AltScreen = true
	if !s.m.sized {
		return v
	}
	switch {
	case s.err != nil:
		text := render.WrapWords("rexdiff: "+termtext.Quote(s.err.Error()), s.m.w)
		v.Content = deletedStyle.Render(text) + "\n\n" + dimStyle.Render("esc close")
		v.ProgramStatus = idleStatus("stopped by an error")
	case s.m.overlay != nil:
		v.Content, v.Cursor = s.m.withOverlay("")
		v.MouseMode = tea.MouseModeCellMotion
		v.ProgramStatus = idleStatus("picking a repository")
	default:
		what := "the repository"
		if s.opening != "" {
			what = termtext.Quote(s.opening)
		}
		v.Content = dimStyle.Render(render.WrapWords("opening "+what+"…", s.m.w))
		v.ProgramStatus = idleStatus("opening " + what)
	}
	return v
}

// ShowError shows err in Rex until the user closes it. There, the pane
// closes when rexdiff stops, so the user cannot read an error on stderr.
func ShowError(ctx context.Context, env []string, err error) {
	s := &startScreen{err: err, inRex: true}
	_, _ = newProgram(ctx, env, s).Run() // the caller reports err too
}

// newProgram leaves the signals to the caller, which cancels ctx. If Bubble
// Tea took them too, the exit code would depend on which one is first.
func newProgram(ctx context.Context, env []string, m tea.Model) *tea.Program {
	return tea.NewProgram(m, tea.WithContext(ctx), tea.WithEnvironment(env), tea.WithoutSignalHandler())
}
