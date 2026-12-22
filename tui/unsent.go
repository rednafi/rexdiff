package tui

import (
	"encoding/json/v2"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/rednafi/rexdiff/diff"
)

// unsentState is what the user has written and not sent.
type unsentState struct {
	Comments *diff.Comments `json:"comments"`
	// Draft is the text that up brings back in an empty comment box. Typing
	// means that the box was still open.
	Draft  string `json:"draft"`
	Typing bool   `json:"typing"`
}

// saveUnsent keeps the comments for the next rexdiff in this worktree. The
// key that toggles rexdiff closes its pane, and so does Rex when it stops.
// Neither asks about unsent comments, as the quit key does.
func (m *model) saveUnsent() error {
	s := unsentState{Comments: &m.comments, Draft: m.canceled}
	if m.mode == modeComment && strings.TrimSpace(m.commentInput.Value()) != "" {
		s.Draft, s.Typing = m.commentInput.Value(), true
	}
	if m.comments.Len() == 0 && s.Draft == "" {
		return nil
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	dir := m.repo.StateDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// Two panes can close at the same time, so each has its own file.
	f, err := os.CreateTemp(dir, "unsent-*.tmp")
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err = errors.Join(err, f.Close()); err != nil {
		return errors.Join(err, os.Remove(f.Name()))
	}
	return os.Rename(f.Name(), strings.TrimSuffix(f.Name(), ".tmp")+".json")
}

// restoreUnsent takes the comments of each saveUnsent since the last start.
func (m *model) restoreUnsent() {
	paths, err := filepath.Glob(filepath.Join(globQuote(m.repo.StateDir()), "unsent-*.json"))
	if err != nil {
		m.log.Warn("restore of the unsent comments failed", "err", err)
		return
	}
	n, typing := 0, false
	for _, path := range paths {
		s := unsentState{Comments: new(diff.Comments)}
		b, err := os.ReadFile(path)
		if err == nil {
			err = json.Unmarshal(b, &s)
		}
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) { // another rexdiff took it
				m.flash("restore of the comments failed: " + err.Error())
			}
			continue
		}
		// Only one rexdiff can remove the file, and that one has the comments.
		if err := os.Remove(path); err != nil {
			m.log.Warn("unsent comments not taken", "path", path, "err", err)
			continue
		}
		for _, c := range s.Comments.All() {
			m.comments.Add(*c)
			n++
		}
		if s.Draft != "" {
			m.canceled, typing = s.Draft, typing || s.Typing
		}
	}
	switch {
	case n > 0:
		text := "restored " + plural(n, "unsent comment")
		if typing {
			text += ". ↑ in an empty comment box brings back the text you typed"
		}
		m.flash(text)
	case typing:
		m.flash("↑ in an empty comment box brings back the text you typed")
	}
}

var globMeta = strings.NewReplacer(`\`, `\\`, "*", `\*`, "?", `\?`, "[", `\[`)

func globQuote(path string) string { return globMeta.Replace(path) }
