// Package editor builds the sh commands that open a file at a line, or a
// diff, in the user's editor.
package editor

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

// Command is a command that opens a file or a diff.
type Command struct {
	Script  string // for sh -c
	Program string
	Window  bool // the editor opens its own window, not in the terminal
}

// Sources holds the places that can name the editor, in the order that
// [CommandFor] tries them.
type Sources struct {
	Template string // from the settings
	Visual   string
	Editor   string
	Git      string // core.editor
	// DiffTemplate is from the settings. Only [DiffCommandFor] uses it, before
	// the others.
	DiffTemplate string
}

func (s Sources) fromEnv() (string, error) {
	e := cmp.Or(strings.TrimSpace(s.Visual), strings.TrimSpace(s.Editor), strings.TrimSpace(s.Git))
	if e == "" {
		return "", errors.New(`no editor: set "editor" in rexdiff.lua, $EDITOR, or git's core.editor`)
	}
	return e, nil
}

// CommandFor returns the command that opens file at line. The error
// messages are for the user.
func CommandFor(s Sources, file string, line int) (Command, error) {
	var c Command
	if s.Template != "" {
		c = fromTemplate(s.Template, line, pathArg{"{file}", file})
	} else {
		e, err := s.fromEnv()
		if err != nil {
			return Command{}, err
		}
		c = fromEditor(e, file, line)
	}
	return c, c.check()
}

// DiffCommandFor returns the command that opens the diff of two files, with
// the cursor at line of newFile if the editor can do that. Without a
// DiffTemplate, it uses the diff mode of the editor in s.
func DiffCommandFor(s Sources, oldFile, newFile string, line int) (Command, error) {
	if s.DiffTemplate != "" {
		c := fromTemplate(s.DiffTemplate, line, pathArg{"{old}", oldFile}, pathArg{"{new}", newFile})
		return c, c.check()
	}
	e := s.Template
	if e != "" {
		// The other words of the template open one file at a line.
		e = shellQuote(program(e))
	} else {
		var err error
		if e, err = s.fromEnv(); err != nil {
			return Command{}, err
		}
	}
	c := Command{Program: program(e), Window: dialectOf(e).window}
	if err := c.check(); err != nil {
		return Command{}, err
	}
	files := shellQuote(oldFile) + " " + shellQuote(newFile)
	switch dialectOf(e).diff {
	case diffFlag:
		c.Script = e + " --diff " + files
	case diffWord:
		c.Script = e + " diff " + files
	case diffVim:
		c.Script = e + " -d " + files + " -c 'wincmd w | " + strconv.Itoa(line) + "'"
	default:
		return Command{}, fmt.Errorf(`cannot open a diff in %s: set "diff_editor" in rexdiff.lua`, filepath.Base(c.Program))
	}
	return c, nil
}

func (c Command) check() error {
	if c.Program == "" {
		return errors.New("the editor command names no program")
	}
	return nil
}

type pathArg struct{ placeholder, path string }

// fromTemplate adds the paths at the end if the template names none. It
// quotes a path for the quotes around its placeholder, because in "…" or
// '…' the quotes of shellQuote are literal, and sh then runs a $(…) in the
// name.
func fromTemplate(template string, line int, paths ...pathArg) Command {
	var b strings.Builder
	var open byte // the open quote, or 0
	named := false
	for i := 0; i < len(template); i++ {
		c, rest := template[i], template[i:]
		p := slices.IndexFunc(paths, func(p pathArg) bool { return strings.HasPrefix(rest, p.placeholder) })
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
	return Command{Script: b.String(), Program: program(template), Window: dialectOf(template).window}
}

func fromEditor(command, file string, line int) Command {
	d := dialectOf(command)
	n, f := strconv.Itoa(line), shellQuote(file)
	at := shellQuote(file + ":" + n)
	var args string
	switch d.line {
	case argNone:
		args = f
	case argPlus:
		args = "+" + n + " " + f
	case argSuffix:
		args = at
	case argGoto:
		args = "-g " + at
	case argFlag:
		args = "--line " + n + " " + f
	}
	return Command{Script: command + " " + args, Program: program(command), Window: d.window}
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

type lineArg int

const (
	argNone   lineArg = iota // file
	argPlus                  // +42 file
	argSuffix                // file:42
	argGoto                  // -g file:42
	argFlag                  // --line 42 file
)

type diffMode int

const (
	diffNone diffMode = iota
	diffFlag          // --diff old new
	diffWord          // diff old new
	diffVim           // -d old new
)

type dialect struct {
	line   lineArg
	window bool
	diff   diffMode
}

var dialects = knownDialects()

func knownDialects() map[string]dialect {
	d := map[string]dialect{}
	add := func(dl dialect, names ...string) {
		for _, n := range names {
			d[n] = dl
		}
	}
	add(dialect{line: argPlus, diff: diffVim}, "vi", "vim", "nvim", "lvim")
	add(dialect{line: argPlus}, "vis", "joe", "nano", "micro", "kak")
	// Emacs may or may not open a window. Both work in a pane.
	add(dialect{line: argPlus}, "emacs", "emacsclient")
	add(dialect{line: argSuffix}, "hx", "helix", "fresh")
	add(dialect{line: argPlus, window: true, diff: diffVim}, "mvim", "gvim")
	add(dialect{line: argPlus, window: true}, "bbedit", "gedit")
	add(dialect{line: argGoto, window: true, diff: diffFlag},
		"code", "code-insiders", "codium", "vscodium", "cursor", "windsurf", "positron")
	add(dialect{line: argSuffix, window: true, diff: diffFlag}, "zed", "zeditor", "zedit")
	add(dialect{line: argSuffix, window: true}, "subl", "sublime_text")
	add(dialect{line: argFlag, window: true, diff: diffWord}, "idea", "pycharm", "webstorm", "goland",
		"clion", "phpstorm", "rubymine", "rider", "datagrip", "rustrover", "dataspell")
	add(dialect{line: argFlag, window: true}, "mate", "kate", "fleet")
	add(dialect{line: argNone, window: true}, "open", "xdg-open")
	if runtime.GOOS == "darwin" {
		add(dialect{line: argFlag, window: true}, "xed") // the Xcode command-line launcher
	}
	return d
}

func dialectOf(command string) dialect {
	d := dialect{line: argPlus}
	if known, ok := dialects[filepath.Base(program(command))]; ok {
		d = known
	}
	words := strings.Fields(command)
	if slices.Contains(words, "--wait") || slices.Contains(words, "--block") {
		d.window = true
	}
	return d
}

func program(command string) string {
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
