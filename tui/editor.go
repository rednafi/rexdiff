package tui

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/rednafi/rexdiff/diff"
	"github.com/rednafi/rexdiff/internal/editor"
	"github.com/rednafi/rexdiff/internal/proc"
	"github.com/rednafi/rexdiff/rex"
	"github.com/rednafi/rexdiff/vcs"
)

func (m *model) launchEditor(path string, line int) tea.Cmd {
	abs := filepath.Join(m.repo.Root(), path)
	ed, err := editor.CommandFor(m.editorSources(), abs, m.diskLine(path, line))
	if err != nil {
		m.flash("editor failed: " + err.Error())
		return nil
	}
	// Saving in the editor would create the file again, so do not open a
	// file that no longer exists.
	if why := notFile(m.repo.Root(), path); why != "" {
		m.flash(path + " " + why)
		return nil
	}
	return m.runEditor(path, ed)
}

// diskLine returns the place of a shown line in the file on disk, which is
// not the same version in the commits scope.
func (m *model) diskLine(path string, line int) int {
	shown := m.contentFor(path, diff.SideNew)
	disk, err := m.repo.ReadFile(path)
	if err != nil || disk == shown {
		return line
	}
	allLines := diff.Options{Expanded: func(diff.Fold) bool { return true }}
	rows := diff.Render(path, shown, disk, allLines).Rows
	i := slices.IndexFunc(rows, func(r diff.Row) bool { return r.Old == line })
	if i < 0 {
		return line
	}
	return nearestNewLine(rows, i)
}

const isSubmodule = "is a submodule"

// notFile says why path is not a file to open, or "".
func notFile(root, path string) string {
	abs := filepath.Join(root, path)
	info, err := os.Lstat(abs)
	if err != nil {
		return "is gone"
	}
	if info.IsDir() { // git lists no other directories
		return isSubmodule
	}
	switch info, err := os.Stat(abs); {
	case err != nil:
		return "is a broken link"
	case !info.Mode().IsRegular():
		return "is not a file"
	}
	return ""
}

func (m *model) editorSources() editor.Sources {
	s := editor.Sources{
		Template:     m.cfg.Editor,
		Visual:       proc.Getenv(m.env, "VISUAL"),
		Editor:       proc.Getenv(m.env, "EDITOR"),
		DiffTemplate: m.cfg.DiffEditor,
	}
	if s.Template == "" {
		ctx, done := m.gitContext("git editor")
		s.Git = m.repo.GitEditor(ctx)
		done(nil)
	}
	return s
}

// onEditDiff opens the diff of the current file in the editor.
func (m *model) onEditDiff() tea.Cmd {
	f := m.curChangedFile()
	switch {
	case m.tab != tabChanges || f == nil:
		m.flash("no diff here to open")
		return nil
	case f.Err != nil:
		m.flash("no diff to open: " + f.Err.Error())
		return nil
	}
	p := m.curPane()
	ed, err := m.diffCommand(f.File, nearestNewLine(p.rows, p.cur))
	if err != nil {
		m.flash("editor failed: " + err.Error())
		return nil
	}
	return m.runEditor(f.Path, ed)
}

// diffCommand puts the sides of f that are not in the working tree in the
// temporary directory. The system cleans that up: the editor can outlive
// rexdiff, and can read the files late.
func (m *model) diffCommand(f vcs.File, line int) (ed editor.Command, err error) {
	dir, err := os.MkdirTemp(proc.Getenv(m.env, "TMPDIR"), "rexdiff-diff-*")
	if err != nil {
		return editor.Command{}, err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(dir)
		}
	}()
	oldFile, err := writeSide(dir, "old", cmp.Or(f.OldPath, f.Path), f.OldText)
	if err != nil {
		return editor.Command{}, err
	}
	newFile := filepath.Join(m.repo.Root(), f.Path)
	// The commits scope does not show the working tree. A deleted file, a
	// link and a submodule have no file to edit.
	if info, statErr := os.Lstat(newFile); m.shownScope == scopeCommits || statErr != nil || !info.Mode().IsRegular() {
		if newFile, err = writeSide(dir, "new", f.Path, f.NewText); err != nil {
			return editor.Command{}, err
		}
	}
	return editor.DiffCommandFor(m.editorSources(), oldFile, newFile, line)
}

// writeSide keeps the file name, which tells the editor the language. The
// file is read-only, because nothing reads an edit to it.
func writeSide(dir, side, path, text string) (string, error) {
	file := filepath.Join(dir, side, filepath.Base(path))
	if err := os.Mkdir(filepath.Dir(file), 0o700); err != nil {
		return "", err
	}
	return file, os.WriteFile(file, []byte(text), 0o400)
}

func (m *model) runEditor(path string, ed editor.Command) tea.Cmd {
	if _, err := proc.LookPath(m.env, ed.Program); err != nil {
		m.flash(proc.NotInstalled(ed.Program).Error())
		return nil
	}
	m.log.Debug("editor", "command", ed.Script, "window", ed.Window)
	if ed.Window {
		return m.runEditorWindow(path, ed.Script)
	}
	if m.editorStarts {
		m.flash("an editor starts")
		return nil
	}
	m.editorStarts = true
	if m.rex == nil {
		return m.runEditorHere(path, ed.Script)
	}
	c, root, placement := m.rex, m.repo.Root(), m.cfg.EditorPlacement
	// Rex starts a pane with the PATH of the login shell, which can lack
	// the editor.
	argv := []string{"env", "PATH=" + proc.Getenv(m.env, "PATH"), "sh", "-c", ed.Script}
	return m.timed(rexTimeout, "editor pane", func(ctx context.Context) tea.Msg {
		var err error
		switch placement {
		case editorPlacementFloat:
			err = c.Float(ctx, root, argv...)
		case editorPlacementDown:
			err = c.Split(ctx, root, rex.DirectionBelow, argv...)
		default:
			err = c.Split(ctx, root, rex.DirectionRight, argv...)
		}
		return editorPaneMsg{path: path, script: ed.Script, err: err}
	})
}

func (m *model) onEditorPane(msg editorPaneMsg) tea.Cmd {
	if msg.err == nil {
		m.editorStarts = false
		m.flash("opened " + msg.path)
		return nil
	}
	m.log.Debug("editor pane failed", "err", msg.err)
	return m.runEditorHere(msg.path, msg.script)
}

func (m *model) runEditorHere(path, script string) tea.Cmd {
	return tea.ExecProcess(command(m.ctx, m.env, "sh", "-c", script), func(err error) tea.Msg {
		return editorDoneMsg{path: path, err: err}
	})
}

func (m *model) runEditorWindow(path, script string) tea.Cmd {
	wait, err := detach(m.ctx, m.env, "editor", "sh", "-c", script)
	if err != nil {
		m.flash("editor failed: " + err.Error())
		return nil
	}
	m.flash("opened " + path)
	return wait
}

func detach(ctx context.Context, env []string, what, name string, args ...string) (tea.Cmd, error) {
	cmd := command(ctx, env, name, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return func() tea.Msg {
		err := cmd.Wait()
		if err == nil || errors.Is(err, exec.ErrWaitDelay) {
			return nil
		}
		if last := proc.LastLine(stderr.String()); last != "" {
			err = fmt.Errorf("%s: %w", last, err)
		}
		return detachedMsg{what: what, err: err}
	}, nil
}

// onEditorDone always renders again. An editor that exits with an error
// can still save the file.
func (m *model) onEditorDone(msg editorDoneMsg) {
	m.editorStarts = false
	exit, isExit := errors.AsType[*exec.ExitError](msg.err)
	switch {
	case msg.err == nil:
		m.flash("edited " + msg.path)
	case isExit:
		m.flash("editor stopped: " + exit.Error())
	default:
		m.flash("editor failed: " + msg.err.Error())
	}
	m.rerender()
}

// urlOpenerCmd runs the opener without a shell.
func urlOpenerCmd(ctx context.Context, env []string, cfg config, url string) (tea.Cmd, error) {
	url = strings.TrimSpace(url)
	if !isWebURL(url) {
		return nil, errors.New("unsupported link scheme")
	}
	name, args := "xdg-open", []string{url}
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	if cfg.URLOpener != "" {
		w := openerArgs(cfg.URLOpener, url)
		name, args = w[0], w[1:]
	}
	if _, err := proc.LookPath(env, name); err != nil {
		return nil, proc.NotInstalled(name)
	}
	return detach(ctx, env, "open", name, args...)
}

// isWebURL rejects control characters and bidi marks, because these can
// hide part of the URL.
func isWebURL(url string) bool {
	lower := strings.ToLower(url)
	web := len(url) > len("http://") && strings.HasPrefix(lower, "http://") ||
		len(url) > len("https://") && strings.HasPrefix(lower, "https://")
	return web && !strings.ContainsFunc(url, func(r rune) bool {
		return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)
	})
}

func openerArgs(spec, url string) []string {
	var args []string
	for _, w := range splitWords(spec) {
		args = append(args, strings.ReplaceAll(w, "{url}", url))
	}
	if !strings.Contains(spec, "{url}") {
		args = append(args, url)
	}
	return args
}

func splitWords(command string) []string {
	var words []string
	var quote rune
	inWord := false
	for _, r := range command {
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			words[len(words)-1] += string(r)
		case unicode.IsSpace(r):
			inWord = false
		default:
			if !inWord {
				words, inWord = append(words, ""), true
			}
			if r == '"' || r == '\'' {
				quote = r
			} else {
				words[len(words)-1] += string(r)
			}
		}
	}
	return words
}

// command drops the cancel of ctx so that the program keeps running when
// rexdiff exits. Killing an editor can lose the user's edits.
func command(ctx context.Context, env []string, name string, args ...string) *exec.Cmd {
	return proc.Command(context.WithoutCancel(ctx), env, name, args...)
}
