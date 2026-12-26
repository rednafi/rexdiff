package tui

// Regression tests in the language of sim_script_test.go. A case plays its
// script and checks one property. To add one, paste the script that TestSim
// prints, and give it the name of the behavior.

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

var simCases = []struct{ name, property, script string }{
	{"a line above the cursor appears", "place-kept", `
		settle
		key ] j
		write a.go "package a\n\n// new\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
		settle`},
	{"a line above the selection appears", "place-kept", `
		settle
		key ] v j
		write a.go "package a\n\n// new\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
		settle`},
	{"a line above the cursor appears in Files", "place-kept", `
		key 2
		settle
		click "a.go"
		key : 4 enter
		write a.go "package a\n\n// new\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
		settle`},
	{"split and back at the top", "place-kept", `
		write a.go "package b\n\nfunc A() int {\n\treturn 1\n}\n"
		resize 200x50
		settle
		key |*2`},
	{"the new side goes away in split view", "place-kept", `
		resize 200x40
		settle
		key ] |
		write a.go "package a\n\n// new\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
		settle
		sh rm a.go
		settle`},
	{"the file of an unchanged line goes away", "place-kept", `
		settle
		click "a.go"
		write a.go "package a\n\n// new\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
		settle
		key tab : 5 enter
		sh rm a.go
		settle`},
	{"a second click in a scrolled list", "clicked-row-stays", `
		resize 90x16
		sh for i in 1 2 3 4 5 6 7 8 9; do git branch b$i; done
		settle
		key B
		settle
		key down*8
		click "b5"`},
	{"a filter after the cursor moved", "best-match", `
		sh for i in 1 2 3 4 5 6 7 8 9; do git branch b$i; done
		settle
		key B
		settle
		key down*3
		text "b"`},
	{"a comment on a removed line in split view", "comment-shows", `
		resize 200x50
		settle
		key ] c
		text "why"
		key enter |`},
	{"a comment on a removed line in rendered Markdown", "comment-shows", `
		write README.md "# Title\n\n* one\n* three\n"
		settle
		click "README.md"
		key tab ] c
		text "why"
		key enter m`},
	{"a comment in the branch, then the uncommitted changes", "stale-true", `
		key b
		settle
		click "b.go"
		key tab ] c
		text "why"
		key enter u
		settle`},
	{"a comment, then the change is undone", "stale-true", `
		settle
		key ] j c
		text "why"
		key enter
		sh git reset -q --hard
		settle`},
	{"a comment, then a commit", "stale-true", `
		settle
		key ] j c
		text "why"
		key enter
		sh git commit -qam two
		settle`},
	{"a comment of more than 100 lines", "text-kept", `
		settle
		key ] c
		paste "` + strings.Repeat(`line\n`, 110) + `"
		key shift+enter`},
	{"close with an open comment box", "text-kept", `
		settle
		key ] c
		text "why"
		restart
		settle`},
	{"kill after a restore", "text-kept", `
		settle
		key ] c
		text "why"
		key enter
		settle
		restart
		settle
		crash
		settle`},
	{"an edit that clears a comment", "text-kept", `
		settle
		key ] c
		text "a"
		key enter
		settle
		key e backspace enter`},
	{"a long title in a narrow PR tab", "rows-match", `
		sh git remote add origin https://github.com/o/r.git
		pr "a title that is much longer than a narrow pane can show on one line"
		resize 50x24
		key 3 r
		settle`},
	{"a wider list, then a narrow pane", "rows-match", `
		settle
		key <
		click "bin.dat"
		resize 60x20`},
	{"a new file in the search", "search-complete", `
		key /
		settle
		key esc
		write new.go "x\n"
		settle
		key /
		settle`},
	{"the help in a narrow pane", "help-complete", `
		resize 80x60
		settle
		key ?`},
	{"a pasted line in find", "paste-finds", `
		settle
		key ctrl+f
		paste "x := 2\n"`},
	{"a pasted path in the search", "paste-finds", `
		settle
		key /
		settle
		paste "a.go\n"`},
	{"git gc removes the objects of the diff", "list-true", `
		settle
		sh git gc -q --prune=now
		write a.go "new\n"
		settle 60`},
	{"a file that rexdiff cannot read", "error-stays", `
		settle
		write b.go "new\n"
		sh chmod 0 b.go
		settle`},
	{"git fails for some minutes", "error-stays", `
		settle
		git fails
		write a.go "new\n"
		settle 100`},
	{"git fails while rexdiff starts", "list-true", `
		git fails
		restart
		settle
		git ok
		key b
		settle 60`},
	{"the snapshot of a new turn fails", "turn-true", `
		settle
		agent working
		settle
		write one.txt "1\n"
		settle
		agent idle
		settle
		git fails add
		agent working
		settle
		git ok
		write two.txt "2\n"
		settle
		agent idle
		key t
		settle 60`},
	{"a restart after the start of a turn", "turn-true", `
		settle
		agent working
		settle
		write one.txt "1\n"
		settle
		agent idle
		settle
		agent working
		settle
		restart
		settle
		write two.txt "2\n"
		settle
		agent idle
		key t
		settle`},
	{"an agent in a subdirectory", "review-names-file", `
		agent in "sp ace"
		restart
		settle
		key ] c
		text "why"
		key enter s
		settle`},
	{"scroll to the right without an end", "code-shows", `
		settle
		click "a.go"
		key right*8`},
	{"scroll to the right, then shorter lines", "code-shows", `
		write a.go "` + strings.Repeat("wide ", 40) + `\n"
		settle
		click "a.go"
		key right*8
		write a.go "short\n"
		settle
		key down`},
	{"a click on a link in code", "link-opens", `
		write a.go "// see http://example.com/a\n"
		settle
		click "http"`},
	{"a drag over a fold", "copy-is-source", `
		write long.txt "ONE\n` + quotedLines(1, 300) + `last\n"
		settle
		click "long.txt"
		drag "line 3" "line 297"`},
	{"a second comment below a tall comment", "input-shows", `
		resize 100x20
		settle
		key ] c
		paste "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n13\n14\n15\n16\n17\n18"
		key enter c`},
	{"a jump to a comment on a commit", "jump-lands", `
		sh git commit -qam two
		write a.go "new\nnew\nnew\nnew\nnew\n"
		settle
		key G
		settle
		key enter
		settle
		key ] c
		text "why"
		key enter u
		settle
		key l enter
		settle`},
	{"a code search in Files after an edit", "jump-lands", `
		key 2
		settle
		write a.go "package z\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
		key / tab
		text "package z"
		settle
		key enter
		settle`},
	{"a code search while a commit shows", "jump-lands", `
		sh git commit -qam two
		write a.go "// new\n// new\npackage a\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
		key G
		settle
		key enter
		settle
		key / tab
		text "x := 2"
		settle
		key enter
		settle`},
	{"the comment key in the file list", "hints-work", `
		settle
		key tab c`},
	{"the change key in Files", "hints-work", `
		key 2
		settle
		key ]`},
	{"find from the file list", "esc-leads-back", `
		settle
		key tab ctrl+f esc`},
	{"a close after somebody deletes the repository", "files-kept", `
		settle
		key ] c
		text "why"
		key enter
		sh rm -rf ../repo
		restart`},
	{"a turn that ends before its snapshot is ready", "turn-true", `
		settle
		agent working
		settle
		write one.txt "1\n"
		settle
		agent idle
		settle
		agent working
		write two.txt "2\n"
		agent idle
		settle
		key t
		settle`},
	{"a turn that starts before the changes of the last one are known", "turn-true", `
		settle
		agent working
		settle
		write one.txt "1\n"
		settle
		agent idle
		settle
		agent working
		settle
		write two.txt "2\n"
		agent idle
		agent working
		settle
		key t
		settle`},
}

func quotedLines(first, end int) string {
	return strings.ReplaceAll(numbered(first, end), "\n", `\n`)
}

func TestSimCases(t *testing.T) {
	t.Parallel()
	for _, c := range simCases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			checkKnown(t, "case "+c.name, simRun(t, func(s *sim) error {
				s.only = c.property
				err := s.play(steps(c.script))
				if len(s.missing) > 0 {
					s.t.Errorf("no screen shows %q", s.missing)
				}
				return err
			}))
		})
	}
}

// checkKnown fails the test if err is a new problem, or if a known problem is
// gone.
func checkKnown(t *testing.T, name string, err error) {
	t.Helper()
	switch problem := known[name]; {
	case err == nil && problem != "":
		t.Errorf("this passes now. If %s is fixed, remove %q from known, in sim_known_test.go", problem, name)
	case err != nil && problem == "":
		t.Error(err)
	case err != nil:
		t.Logf("%s is still there: %v", problem, err)
	}
}

// TestFastTyping types some keys at once, and then again with a wait after
// each. Both must end on the same screen, or a key went to the wrong place.
func TestFastTyping(t *testing.T) {
	t.Parallel()
	for _, keys := range []string{
		"B d", "B f enter", "G enter", "/ a enter", "/ tab x enter", "2 : 3 enter", "b ] ] c", "t j",
	} {
		t.Run(keys, func(t *testing.T) {
			t.Parallel()
			screen := func(wait string) (rows string) {
				script := "settle\nkey " + strings.ReplaceAll(keys, " ", wait+"\nkey ") + "\nsettle 10"
				if err := simRun(t, func(s *sim) error {
					err := s.play(steps(script))
					rows = strings.Join(s.now.rows, "\n")
					if s.quit {
						rows = "rexdiff quits"
					}
					return err
				}); err != nil {
					t.Fatal(err)
				}
				return rows
			}
			var err error
			if slow, fast := screen("\nsettle"), screen(""); slow != fast {
				err = fmt.Errorf("typed slowly, it shows\n%s\ntyped fast, it shows\n%s", slow, fast)
			}
			checkKnown(t, "fast "+keys, err)
		})
	}
}

// TestSimKeys checks that the simulated keys match the key names.
func TestSimKeys(t *testing.T) {
	t.Parallel()
	for _, k := range allKeys() {
		if got := parseKey(k).String(); got != k {
			t.Errorf("parseKey(%q).String() = %q", k, got)
		}
	}
}

// TestSettingsKeys binds a key with alt and shift, and sends it as a terminal
// does.
func TestSettingsKeys(t *testing.T) {
	t.Parallel()
	checkKnown(t, "settings keys", simRun(t, func(s *sim) error {
		s.config = `{"keybindings": {"wrap": ["alt+E"]}}`
		s.open()
		s.do("settle")
		var d uv.EventDecoder
		_, event := d.Decode([]byte("\x1bE"))
		was := s.m.wrap
		s.update(tea.KeyPressMsg(event.(uv.KeyPressEvent)))
		if s.m.wrap == was {
			return errors.New("dead: the settings accept alt+E for wrap, and it does nothing")
		}
		return nil
	}))
}
