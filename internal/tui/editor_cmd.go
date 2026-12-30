package tui

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

// editorCommand is a command that opens a file or a diff.
type editorCommand struct {
	Script  string // for sh -c
	Program string
	Window  bool // the editor opens its own window, not in the terminal
}

// editorSources holds the places that can name the editor, in the order that
// editorCommandFor tries them.
type editorSources struct {
	Template string // from the settings
	Visual   string
	Editor   string
	Git      string // core.editor
	// DiffTemplate is from the settings. Only diffCommandFor uses it, before
	// the others.
	DiffTemplate string
}

func (s editorSources) fromEnv() (string, error) {
	e := cmp.Or(strings.TrimSpace(s.Visual), strings.TrimSpace(s.Editor), strings.TrimSpace(s.Git))
	if e == "" {
		return "", errors.New(`no editor: set "editor" in rexdiff.lua, $EDITOR, or git's core.editor`)
	}
	return e, nil
}

// editorCommandFor returns the command that opens file at line. The error
// messages are for the user.
func editorCommandFor(s editorSources, file string, line int) (editorCommand, error) {
	var c editorCommand
	if s.Template != "" {
		c = fromEditorTemplate(s.Template, line, editorPathArg{"{file}", file})
	} else {
		e, err := s.fromEnv()
		if err != nil {
			return editorCommand{}, err
		}
		c = fromEditor(e, file, line)
	}
	return c, c.check()
}

// diffCommandFor returns the command that opens the diff of two files, with
// the cursor at line of newFile if the editor can do that. Without a
// DiffTemplate, it uses the diff mode of the editor in s.
func diffCommandFor(s editorSources, oldFile, newFile string, line int) (editorCommand, error) {
	if s.DiffTemplate != "" {
		c := fromEditorTemplate(s.DiffTemplate, line, editorPathArg{"{old}", oldFile}, editorPathArg{"{new}", newFile})
		return c, c.check()
	}
	e := s.Template
	if e != "" {
		// The other words of the template open one file at a line.
		e = shellQuote(editorProgram(e))
	} else {
		var err error
		if e, err = s.fromEnv(); err != nil {
			return editorCommand{}, err
		}
	}
	c := editorCommand{Program: editorProgram(e), Window: editorDialectOf(e).window}
	if err := c.check(); err != nil {
		return editorCommand{}, err
	}
	files := shellQuote(oldFile) + " " + shellQuote(newFile)
	switch editorDialectOf(e).diff {
	case editorDiffFlag:
		c.Script = e + " --diff " + files
	case editorDiffWord:
		c.Script = e + " diff " + files
	case editorDiffVim:
		c.Script = e + " -d " + files + " -c 'wincmd w | " + strconv.Itoa(line) + "'"
	default:
		return editorCommand{}, fmt.Errorf(`cannot open a diff in %s: set "diff_editor" in rexdiff.lua`, filepath.Base(c.Program))
	}
	return c, nil
}

func (c editorCommand) check() error {
	if c.Program == "" {
		return errors.New("the editor command names no program")
	}
	return nil
}

type editorPathArg struct{ placeholder, path string }

// fromEditorTemplate adds the paths at the end if the template names none. It
// quotes a path for the quotes around its placeholder, because in "…" or
// '…' the quotes of shellQuote are literal, and sh then runs a $(…) in the
// name.
func fromEditorTemplate(template string, line int, paths ...editorPathArg) editorCommand {
	var b strings.Builder
	var open byte // the open quote, or 0
	named := false
	for i := 0; i < len(template); i++ {
		c, rest := template[i], template[i:]
		p := slices.IndexFunc(paths, func(p editorPathArg) bool { return strings.HasPrefix(rest, p.placeholder) })
		switch {
		case p >= 0:
			b.WriteString(quoteIn(open, paths[p].path))
			i += len(paths[p].placeholder) - 1
			named = true
		case strings.HasPrefix(rest, "{line}"):
			b.WriteString(strconv.Itoa(line))
			i += len("{line}") - 1
		case c == '\\' && open != '\'' && i+1 < len(template):
			b.WriteString(template[i : i+2])
			i++
		default:
			b.WriteByte(c)
			switch {
			case open == 0 && (c == '\'' || c == '"'):
				open = c
			case open == c:
				open = 0
			}
		}
	}
	if !named {
		for _, p := range paths {
			b.WriteString(" " + shellQuote(p.path))
		}
	}
	return editorCommand{Script: b.String(), Program: editorProgram(template), Window: editorDialectOf(template).window}
}

func fromEditor(command, file string, line int) editorCommand {
	d := editorDialectOf(command)
	n, f := strconv.Itoa(line), shellQuote(file)
	at := shellQuote(file + ":" + n)
	var args string
	switch d.line {
	case editorArgNone:
		args = f
	case editorArgPlus:
		args = "+" + n + " " + f
	case editorArgSuffix:
		args = at
	case editorArgGoto:
		args = "-g " + at
	case editorArgFlag:
		args = "--line " + n + " " + f
	}
	return editorCommand{Script: command + " " + args, Program: editorProgram(command), Window: d.window}
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// quoteIn quotes s for sh inside the quote open, or outside quotes if open
// is 0.
func quoteIn(open byte, s string) string {
	switch open {
	case '\'':
		return strings.ReplaceAll(s, "'", `'\''`)
	case '"':
		return inDoubleQuotes.Replace(s)
	}
	return shellQuote(s)
}

// In "…", a backslash makes only these characters literal.
var inDoubleQuotes = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`, "`", "\\`")

type editorLineArg int

const (
	editorArgNone   editorLineArg = iota // file
	editorArgPlus                        // +42 file
	editorArgSuffix                      // file:42
	editorArgGoto                        // -g file:42
	editorArgFlag                        // --line 42 file
)

type editorDiffMode int

const (
	editorDiffNone editorDiffMode = iota
	editorDiffFlag                // --diff old new
	editorDiffWord                // diff old new
	editorDiffVim                 // -d old new
)

type editorDialect struct {
	line   editorLineArg
	window bool
	diff   editorDiffMode
}

var editorDialects = knownEditorDialects()

func knownEditorDialects() map[string]editorDialect {
	d := map[string]editorDialect{}
	add := func(dl editorDialect, names ...string) {
		for _, n := range names {
			d[n] = dl
		}
	}
	add(editorDialect{line: editorArgPlus, diff: editorDiffVim}, "vi", "vim", "nvim", "lvim")
	add(editorDialect{line: editorArgPlus}, "vis", "joe", "nano", "micro", "kak")
	// Emacs may or may not open a window. Both work in a pane.
	add(editorDialect{line: editorArgPlus}, "emacs", "emacsclient")
	add(editorDialect{line: editorArgSuffix}, "hx", "helix", "fresh")
	add(editorDialect{line: editorArgPlus, window: true, diff: editorDiffVim}, "mvim", "gvim")
	add(editorDialect{line: editorArgPlus, window: true}, "bbedit", "gedit")
	add(editorDialect{line: editorArgGoto, window: true, diff: editorDiffFlag},
		"code", "code-insiders", "codium", "vscodium", "cursor", "windsurf", "positron")
	add(editorDialect{line: editorArgSuffix, window: true, diff: editorDiffFlag}, "zed", "zeditor", "zedit")
	add(editorDialect{line: editorArgSuffix, window: true}, "subl", "sublime_text")
	add(editorDialect{line: editorArgFlag, window: true, diff: editorDiffWord}, "idea", "pycharm", "webstorm", "goland",
		"clion", "phpstorm", "rubymine", "rider", "datagrip", "rustrover", "dataspell")
	add(editorDialect{line: editorArgFlag, window: true}, "mate", "kate", "fleet")
	add(editorDialect{line: editorArgNone, window: true}, "open", "xdg-open")
	if runtime.GOOS == "darwin" {
		add(editorDialect{line: editorArgFlag, window: true}, "xed") // the Xcode command-line launcher
	}
	return d
}

func editorDialectOf(command string) editorDialect {
	d := editorDialect{line: editorArgPlus}
	if known, ok := editorDialects[filepath.Base(editorProgram(command))]; ok {
		d = known
	}
	words := strings.Fields(command)
	if slices.Contains(words, "--wait") || slices.Contains(words, "--block") {
		d.window = true
	}
	return d
}

func editorProgram(command string) string {
	command = strings.TrimSpace(command)
	for _, q := range []string{`"`, "'"} {
		if rest, ok := strings.CutPrefix(command, q); ok {
			word, _, _ := strings.Cut(rest, q)
			return word
		}
	}
	word, _, _ := strings.Cut(command, " ")
	return word
}
