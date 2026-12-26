package tui

import (
	"context"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/rednafi/rexdiff/internal/termtext"
)

type repoPickedMsg string

// PickRepo shows the paths in repos under title and returns the one that
// the user picks. ok is false if the user closes the list.
func PickRepo(ctx context.Context, env []string, title string, repos []string) (repo string, ok bool, err error) {
	ov := newOverlay(overlayRepos, title)
	items := make([]overlayItem, len(repos))
	for i, r := range repos {
		items[i] = overlayItem{label: r, id: r}
	}
	ov.setItems(items)
	p := &repoPicker{}
	p.m.openOverlay(ov)
	_, err = tea.NewProgram(p, tea.WithContext(ctx), tea.WithEnvironment(env)).Run()
	return p.picked, p.picked != "", err
}

// repoPicker shows the list before there is a repository. The methods for
// an overlay use only the size, the background and the overlay of m, so the
// other fields stay empty.
type repoPicker struct {
	m      model
	picked string
}

func (p *repoPicker) Init() tea.Cmd { return tea.RequestBackgroundColor }

func (p *repoPicker) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case repoPickedMsg:
		p.picked = string(msg)
		return p, tea.Quit
	case tea.WindowSizeMsg:
		p.m.w, p.m.h, p.m.sized = msg.Width, msg.Height, true
	case tea.BackgroundColorMsg:
		p.m.bg = msg.Color
	case tea.KeyPressMsg:
		if key.Matches(msg, overlayKeys.Close) || msg.String() == "ctrl+c" {
			return p, tea.Quit
		}
		cmd = p.m.updateOverlay(msg)
	case tea.PasteMsg:
		cmd = p.m.onPaste(msg.Content)
	case tea.MouseClickMsg:
		cmd = p.m.onClick(msg.Mouse())
	case tea.MouseWheelMsg:
		p.m.onWheel(msg.Mouse())
	}
	return p, cmd
}

func (p *repoPicker) View() tea.View {
	v := tea.NewView("")
	v.AltScreen = true
	if !p.m.sized {
		return v
	}
	v.Content, v.Cursor = p.m.withOverlay("")
	v.MouseMode = tea.MouseModeCellMotion
	v.ProgramStatus = idleStatus("picking a repository")
	return v
}

// ShowError shows err until the user closes it. In Rex, the pane closes
// when rexdiff stops, so the user cannot read an error on stderr.
func ShowError(ctx context.Context, env []string, err error) {
	s := &errorScreen{text: "rexdiff: " + termtext.Quote(err.Error())}
	_, _ = tea.NewProgram(s, tea.WithContext(ctx), tea.WithEnvironment(env)).Run() // the caller reports err too
}

type errorScreen struct {
	text string
	w    int
}

func (s *errorScreen) Init() tea.Cmd { return nil }

func (s *errorScreen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.w = msg.Width
	case tea.KeyPressMsg:
		switch msg.String() {
		case "esc", "q", "ctrl+c":
			return s, tea.Quit
		}
	}
	return s, nil
}

func (s *errorScreen) View() tea.View {
	v := tea.NewView("")
	v.AltScreen = true
	if s.w == 0 {
		return v
	}
	v.Content = deletedStyle.Render(wrapWords(s.text, s.w)) + "\n\n" + dimStyle.Render("esc close")
	v.ProgramStatus = idleStatus("stopped by an error")
	return v
}
