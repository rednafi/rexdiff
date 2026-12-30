package tui

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/rednafi/rexdiff/internal/update"
)

// TestClickUpdate checks that only a click on the offer of a new version starts
// the update, and not one on a message in its place.
func TestClickUpdate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		other func(*model) // what else the last lines show
		above int          // the click is so many lines above the last one
		want  updatePhase
	}{
		{"the offer", func(*model) {}, 0, updateRunning},
		{"a message", func(m *model) { m.flash("no more files") }, 0, updateIdle},
		{"an error of git", func(m *model) { m.reloads.err = errors.New("fatal") }, 0, updateIdle},
		{"a notice", func(m *model) { m.notice = "the settings moved" }, 1, updateIdle},
		{"the offer below a notice", func(m *model) { m.notice = "the settings moved" }, 0, updateRunning},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			simScene(t, func(t *testing.T, s *sim) {
				t.Helper()
				s.m.release = &update.Release{Tag: "v99.0.0"}
				tt.other(s.m)
				s.m.onClick(tea.Mouse{X: 3, Y: s.h - 1 - tt.above, Button: tea.MouseLeft}) // its command would download
				if s.m.updatePhase != tt.want {
					t.Errorf("the update phase is %d, want %d. The screen shows:\n%s", s.m.updatePhase, tt.want, s.screen())
				}
			})
		})
	}
}
