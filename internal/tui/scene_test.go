package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// A scene is a script of the simulation whose end needs more than the properties can
// check. sim_script_test.go explains the scripts.

// simScene runs fn on a loaded rexdiff in the clock of the simulation.
func simScene(t *testing.T, fn func(t *testing.T, s *sim)) {
	t.Helper()
	if err := simRun(t, func(s *sim) error {
		if err := s.play(steps("resize 200x20\nsettle")); err != nil {
			return err
		}
		fn(s.t, s)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func (s *sim) code(row int) string {
	return strings.TrimSpace(ansi.Strip(s.m.curPane().line(row)))
}

func (s *sim) screen() string { return ansi.Strip(s.m.View().Content) }

// playScene plays a script, and returns the screen after it.
func playScene(t *testing.T, s *sim, script string) string {
	t.Helper()
	if err := s.play(steps(script)); err != nil {
		t.Fatal(err)
	}
	return s.screen()
}
