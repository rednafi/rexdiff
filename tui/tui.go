// Package tui implements the terminal UI of rexdiff.
package tui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/rednafi/rexdiff/internal/xctx"
	"github.com/rednafi/rexdiff/rex"
	"github.com/rednafi/rexdiff/update"
	"github.com/rednafi/rexdiff/vcs"
)

// appName is also the label that rexdiff gives its own Rex block.
const appName = "rexdiff"

// Options configure Run.
type Options struct {
	Repo *vcs.Repo // not nil
	// RepoName shows in the header. It is "" if the user did not pick the
	// repository.
	RepoName string
	Rex      *rex.Client // nil outside Rex
	// Config holds the settings as JSON from rexdiff.lua. Empty means
	// the defaults.
	Config string
	// Layout and Scope override the settings if not empty.
	Layout Layout
	Scope  Scope
	Agent  string // the block ID or label of the agent to select first
	Wrap   bool
	Base   string       // empty means the default branch
	Log    *slog.Logger // nil disables logging
	Notice string       // shows in the footer until rexdiff quits
	// Installer is nil if rexdiff cannot update itself.
	Installer *update.Installer
	// Resume is the state file that Run returned before an update. Run
	// removes it after it reads it.
	Resume string
	// Env replaces the process environment for the editor, URL opener,
	// clipboard tool and terminal detection.
	Env []string
}

// ValidateFlags checks the -layout and -scope values. An empty value is
// valid.
func ValidateFlags(layout Layout, scope Scope) error {
	if layout != "" {
		if err := validateChoice("-layout", layout, layouts); err != nil {
			return err
		}
	}
	if scope != "" {
		return validateChoice("-scope", scope, configScopes)
	}
	return nil
}

// ValidateConfig checks text, the settings as a JSON object.
func ValidateConfig(text string) error {
	_, err := parseConfig(text)
	return err
}

// Run shows that rexdiff opens a repository while open runs, and then runs
// the UI until the user quits or ctx is done. In Rex, an error of open stays
// on the screen until the user closes it. Layout and Scope in the options must
// be valid.
//
// After an update, Run returns the state file for [Options.Resume]. It then
// leaves the alternate screen on and the cursor hidden. If the restart fails,
// the caller must restore both.
func Run(ctx context.Context, env []string, open func(context.Context, Pick) (Options, error)) (resume string, err error) {
	ctx, cancel := xctx.WithCancel(ctx, "rexdiff")
	defer cancel(errQuit)

	client, inRex := rex.New(env)
	screen := &startScreen{inRex: inRex}
	program := newProgram(ctx, env, screen)
	var m *model // nil until open returns
	var wg sync.WaitGroup
	wg.Go(func() {
		var err error
		if m, err = openModel(ctx, open, newPick(ctx, program)); err != nil {
			program.Send(startErrMsg{err})
			return
		}
		program.Send(startedMsg{m})
	})
	if inRex {
		wg.Go(func() { setLabel(ctx, client) })
		wg.Go(func() {
			// Events returns only when ctx is done, and then returns its
			// cause, so the error can be ignored.
			_ = client.Events(ctx, func(e rex.Event) { program.Send(eventMsg(e)) })
		})
	}
	_, err = program.Run() // after a panic, it returns no model
	cancel(errQuit)
	wg.Wait()
	if m == nil {
		return "", cmp.Or(err, screen.err)
	}
	if saveErr := m.saveUnsent(); saveErr != nil {
		m.log.Error("save of the unsent comments failed", "err", saveErr)
		err = errors.Join(err, fmt.Errorf("save of the unsent comments: %w", saveErr))
	}
	m.unsent.close()
	if err != nil {
		return "", err
	}
	if m.resumePath != "" {
		// Keep the last frame on screen until the new rexdiff draws,
		// so that the shell does not appear during the restart.
		fmt.Print("\x1b[?1049h\x1b[?25l\x1b[H" + m.View().Content)
	}
	return m.resumePath, nil
}

func openModel(ctx context.Context, open func(context.Context, Pick) (Options, error), pick Pick) (*model, error) {
	o, err := open(ctx, pick)
	if err != nil {
		return nil, err
	}
	cfg, err := parseConfig(o.Config)
	if err != nil {
		return nil, err
	}
	m := startModel(ctx, o, cfg)
	return &m, nil
}

// setLabel labels the pane of rexdiff. The Rex action gives a new pane
// another label, and so knows a rexdiff that starts.
func setLabel(ctx context.Context, c *rex.Client) {
	ctx, cancel := xctx.WithTimeout(ctx, rexTimeout, "rex label")
	defer cancel(nil)
	_ = c.SetLabel(ctx, c.Block(), appName) // rexdiff works without it
}

var errQuit = errors.New("quit")

// startModel only requests the load, so that the first frame does not
// wait for git.
func startModel(ctx context.Context, o Options, cfg config) model {
	m := newModel(ctx, o, cfg)
	if o.Resume != "" {
		if saved, err := loadResume(o.Resume); err != nil {
			m.flash("restore after the update failed: " + err.Error())
		} else {
			m.restoreSettings(saved)
		}
	}
	m.restoreUnsent()
	_ = m.saveUnsent() // the screen shows the error
	m.requestReload()
	m.changes.pane.note = "loading changes…"
	return m
}
