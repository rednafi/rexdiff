package review

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// State is what the user has written and not sent.
type State struct {
	Comments Comments `json:"comments"`
	// Drafts are the texts that up brings back in an empty comment box, the last
	// one first. Typing means that the box was still open.
	Drafts []string `json:"drafts"`
	Typing bool     `json:"typing"`
}

// FileError is a per-file failure returned by [Store.Load].
type FileError struct {
	Path string
	Err  error
}

// Store keeps [State] on disk so it survives a crash. Each rexdiff has its own
// file and holds a flock on it. The system drops the lock when that rexdiff
// ends, and the next one takes the file.
type Store struct {
	dir   string
	own   lockedFile // the zero value if there is nothing to save
	saved []byte     // what own holds
	taken []lockedFile
}

type lockedFile struct {
	path string
	*os.File
}

// NewStore returns a Store rooted at stateDir.
func NewStore(stateDir string) *Store {
	return &Store{dir: stateDir}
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

// Save writes s to disk, or removes the store's files if s is empty.
func (st *Store) Save(s *State) error {
	if s.Comments.Len() == 0 && len(s.Drafts) == 0 {
		if st.own.File != nil {
			if err := st.own.remove(); err != nil {
				return fmt.Errorf("remove %s: %w", st.own.path, err)
			}
			st.own, st.saved = lockedFile{}, nil
		}
		return st.removeTaken()
	}
	b, err := json.Marshal(s, jsontext.AllowInvalidUTF8(true)) // as in Comments.MarshalJSON
	if err != nil {
		return fmt.Errorf("marshal unsent state: %w", err)
	}
	// The user can delete the directory, for example with the repository.
	if _, err := os.Stat(st.own.path); err != nil || !bytes.Equal(b, st.saved) {
		if err := st.write(b); err != nil {
			return fmt.Errorf("write %s: %w", st.dir, err)
		}
	}
	return st.removeTaken()
}

// write replaces the file as a whole. The new file has its lock before it has
// its name, so that no other rexdiff can take it.
func (st *Store) write(b []byte) error {
	// MkdirAll would make a repository again that the user deleted.
	if err := os.Mkdir(st.dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	f, err := os.CreateTemp(st.dir, "unsent-*.tmp")
	if err != nil {
		return err
	}
	lock(f)
	p := st.own.path
	if p == "" {
		p = strings.TrimSuffix(f.Name(), ".tmp") + ".json"
	}
	_, err = f.Write(b)
	if err == nil {
		err = os.Rename(f.Name(), p)
	}
	if err != nil {
		return errors.Join(err, f.Close(), os.Remove(f.Name()))
	}
	if st.own.File != nil {
		_ = st.own.Close()
	}
	st.own, st.saved = lockedFile{p, f}, b
	return nil
}

// removeTaken runs after a save, because the saved file then has all that the
// taken files hold.
func (st *Store) removeTaken() error {
	for len(st.taken) > 0 {
		if err := st.taken[0].remove(); err != nil {
			return fmt.Errorf("remove %s: %w", st.taken[0].path, err)
		}
		st.taken = st.taken[1:]
	}
	return nil
}

// Close releases all file locks, leaving the files for the next rexdiff.
func (st *Store) Close() {
	for _, l := range append(st.taken, st.own) {
		if l.File != nil {
			_ = l.Close()
		}
	}
	dir := st.dir
	*st = Store{dir: dir}
}

// take reads the file at path. It returns nil if another rexdiff has it.
func (st *Store) take(p string) (*State, error) {
	f, err := os.OpenFile(p, os.O_RDWR, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	free := lock(f)
	// Since the open, its rexdiff can have replaced or removed the file.
	opened, _ := f.Stat()
	now, _ := os.Stat(p)
	if !free || !os.SameFile(opened, now) {
		return nil, f.Close()
	}
	var s struct {
		State
		Draft string `json:"draft"` // all the texts as one, from v0.12.0 or before
	}
	if err := json.UnmarshalRead(f, &s); err != nil {
		_ = f.Close()
		return nil, err
	}
	if s.Draft != "" {
		s.Drafts = append(s.Drafts, s.Draft)
	}
	st.taken = append(st.taken, lockedFile{p, f})
	return &s.State, nil
}

// Load takes and merges all unlocked unsent-*.json files in the store's directory.
func (st *Store) Load() (State, []FileError) {
	paths, err := unsentPaths(st.dir)
	if err != nil {
		return State{}, []FileError{{Path: st.dir, Err: fmt.Errorf("glob %s: %w", st.dir, err)}}
	}
	var merged State
	var errs []FileError
	for _, p := range paths {
		s, err := st.take(p)
		if err != nil {
			errs = append(errs, FileError{Path: p, Err: err})
			continue
		}
		if s == nil {
			continue
		}
		// A crash between a save and removeTaken leaves two files with the
		// same text.
		for _, c := range s.Comments.All() {
			if !merged.Comments.Has(c) {
				merged.Comments.Add(*c)
			}
		}
		for _, d := range s.Drafts {
			if !slices.Contains(merged.Drafts, d) {
				merged.Drafts = append(merged.Drafts, d)
			}
		}
		merged.Typing = merged.Typing || s.Typing
	}
	return merged, errs
}

func unsentPaths(stateDir string) ([]string, error) {
	names, err := fs.Glob(os.DirFS(stateDir), "unsent-*.json")
	if err != nil {
		return nil, err
	}
	paths := make([]string, len(names))
	for i, name := range names {
		paths[i] = filepath.Join(stateDir, name)
	}
	return paths, nil
}

// HasUnsent reports whether the state directory of a repository has comments
// that the user has not sent.
func HasUnsent(stateDir string) bool {
	paths, _ := unsentPaths(stateDir) // the pattern is valid
	return len(paths) > 0
}
