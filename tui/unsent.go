package tui

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	tea "charm.land/bubbletea/v2"

	"github.com/rednafi/rexdiff/diff"
)

// unsentState is what the user has written and not sent.
type unsentState struct {
	Comments diff.Comments `json:"comments"`
	// Draft is the text that up brings back in an empty comment box. Typing
	// means that the box was still open.
	Draft  string `json:"draft"`
	Typing bool   `json:"typing"`
}

// unsentFiles keeps the unsentState on disk, so that it survives a crash.
// Each rexdiff has its own file and holds a lock on it. The system drops the
// lock when that rexdiff ends, and the next one takes the file.
type unsentFiles struct {
	own   lockedFile // the zero value if there is nothing to save
	saved []byte     // what own holds
	taken []lockedFile
	err   string // why the last save failed
}

type lockedFile struct {
	path string
	*os.File
}

// lock reports false if another rexdiff holds the lock. A file system
// without locks gives other errors, and then nobody holds it.
func lock(f *os.File) bool {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	return !errors.Is(err, syscall.EWOULDBLOCK)
}

func (l lockedFile) remove() error {
	if err := os.Remove(l.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return l.Close()
}

// keepUnsent saves after each change, but only on a tick while the user
// types.
func (m *model) keepUnsent(msg tea.Msg) {
	if _, ok := msg.(tickMsg); !ok && m.mode == modeComment {
		return
	}
	was := m.unsent.err
	if err := m.saveUnsent(); err != nil && m.unsent.err != was {
		m.log.Warn("save of the unsent comments failed", "err", err)
	}
}

func (m *model) saveUnsent() error {
	s := unsentState{Comments: m.comments, Draft: m.canceled}
	if text := m.typedText(); text != "" {
		s.Draft, s.Typing = text, true
	}
	err := m.unsent.save(m.repo.StateDir(), &s)
	m.unsent.err = ""
	if err != nil {
		m.unsent.err = "save of the comments failed: " + fileError(err)
	}
	return err
}

func (u *unsentFiles) save(dir string, s *unsentState) error {
	if s.Comments.Len() == 0 && s.Draft == "" {
		if u.own.File != nil {
			if err := u.own.remove(); err != nil {
				return err
			}
			u.own, u.saved = lockedFile{}, nil
		}
		return u.removeTaken()
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	// The user can delete the directory, for example with the repository.
	if _, err := os.Stat(u.own.path); err != nil || !bytes.Equal(b, u.saved) {
		if err := u.write(dir, b); err != nil {
			return err
		}
	}
	return u.removeTaken()
}

// write replaces the file as a whole. The new file has its lock before it has
// its name, so that no other rexdiff can take it.
func (u *unsentFiles) write(dir string, b []byte) error {
	// MkdirAll would make a repository again that the user deleted.
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	f, err := os.CreateTemp(dir, "unsent-*.tmp")
	if err != nil {
		return err
	}
	lock(f)
	path := u.own.path
	if path == "" {
		path = strings.TrimSuffix(f.Name(), ".tmp") + ".json"
	}
	_, err = f.Write(b)
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		return errors.Join(err, f.Close(), os.Remove(f.Name()))
	}
	if u.own.File != nil {
		_ = u.own.Close()
	}
	u.own, u.saved = lockedFile{path, f}, b
	return nil
}

// removeTaken runs after a save, because the saved file then has all that the
// taken files hold.
func (u *unsentFiles) removeTaken() error {
	for len(u.taken) > 0 {
		if err := u.taken[0].remove(); err != nil {
			return err
		}
		u.taken = u.taken[1:]
	}
	return nil
}

// close leaves the file to the next rexdiff.
func (u *unsentFiles) close() {
	for _, l := range append(u.taken, u.own) {
		if l.File != nil {
			_ = l.Close()
		}
	}
	*u = unsentFiles{}
}

// take reads the file at path. It returns nil if another rexdiff has it.
func (u *unsentFiles) take(path string) (*unsentState, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	free := lock(f)
	// Since the open, its rexdiff can have replaced or removed the file.
	opened, _ := f.Stat()
	now, _ := os.Stat(path)
	if !free || !os.SameFile(opened, now) {
		return nil, f.Close()
	}
	var s unsentState
	if err := json.UnmarshalRead(f, &s); err != nil {
		_ = f.Close()
		return nil, err
	}
	u.taken = append(u.taken, lockedFile{path, f})
	return &s, nil
}

func unsentPaths(stateDir string) ([]string, error) {
	return filepath.Glob(filepath.Join(globQuote(stateDir), "unsent-*.json"))
}

// HasUnsent reports whether the state directory of a repository has comments
// that the user has not sent.
func HasUnsent(stateDir string) bool {
	paths, _ := unsentPaths(stateDir) // the pattern is valid
	return len(paths) > 0
}

// restoreUnsent takes the comments of each rexdiff that ended with some.
func (m *model) restoreUnsent() {
	paths, err := unsentPaths(m.repo.StateDir())
	if err != nil {
		m.log.Warn("restore of the unsent comments failed", "err", err)
		return
	}
	n, typing := 0, false
	var drafts []string
	for _, path := range paths {
		s, err := m.unsent.take(path)
		if err != nil {
			// Keep the file, because it can still have readable text.
			m.log.Warn("restore of the unsent comments failed", "path", path, "err", err)
			m.notice = "restore of the comments in " + path + " failed: " + fileError(err)
			continue
		}
		if s == nil {
			continue
		}
		// A crash between a save and removeTaken leaves two files with the
		// same text.
		for _, c := range s.Comments.All() {
			if !m.comments.Has(c) {
				m.comments.Add(*c)
				n++
			}
		}
		if s.Draft != "" && !slices.Contains(drafts, s.Draft) {
			drafts = append(drafts, s.Draft)
		}
		typing = typing || s.Typing
	}
	m.canceled = strings.Join(drafts, "\n\n")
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

// fileError leaves out the name of a temporary file, which tells nothing.
func fileError(err error) string {
	if errno, ok := errors.AsType[syscall.Errno](err); ok {
		return errno.Error()
	}
	return err.Error()
}

var globMeta = strings.NewReplacer(`\`, `\\`, "*", `\*`, "?", `\?`, "[", `\[`)

func globQuote(path string) string { return globMeta.Replace(path) }
