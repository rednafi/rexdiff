package tui

// Regression tests in the language of sim_script_test.go. A case plays its
// script and checks one property. To add one, paste the script that TestSim
// prints, and give it the name of the behavior.

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

var simCases = []struct{ name, script string }{
	{"the file of an open comment box goes away in Files", `
		key 2
		settle
		click "a.go"
		key tab : 4 enter
		key / esc
		sh rm a.go
		key c
		text "why"
		settle
		key enter
		settle`},
	{"a line above the cursor appears", `
		settle
		key ] j
		write a.go "package a\n\n// new\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
		settle`},
	{"a line above the selection appears", `
		settle
		key ] v j
		write a.go "package a\n\n// new\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
		settle`},
	{"lines above a removed line appear", `
		settle
		key ]
		write a.go "package a\n\n// new\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
		settle`},
	{"a line above the selection appears in split view", `
		resize 200x50
		settle
		key | ] v j
		write a.go "package a\n\n// new\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
		settle`},
	{"a line above the cursor appears in Files", `
		key 2
		settle
		click "a.go"
		key : 4 enter
		write a.go "package a\n\n// new\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
		settle`},
	{"split and back at the top", `
		write a.go "package b\n\nfunc A() int {\n\treturn 1\n}\n"
		resize 200x50
		settle
		key |*2`},
	{"the new side goes away in split view", `
		resize 200x40
		settle
		key ] |
		write a.go "package a\n\n// new\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
		settle
		sh rm a.go
		settle`},
	{"the file of an unchanged line goes away", `
		settle
		click "a.go"
		write a.go "package a\n\n// new\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
		settle
		key tab : 5 enter
		sh rm a.go
		settle`},
	{"a second click in a scrolled list", `
		resize 90x16
		sh for i in 1 2 3 4 5 6 7 8 9; do git branch b$i; done
		settle
		key B
		settle
		key down*8
		click "b5"`},
	{"a filter after the cursor moved", `
		sh for i in 1 2 3 4 5 6 7 8 9; do git branch b$i; done
		settle
		key B
		settle
		key down*3
		text "b"`},
	{"a comment on a removed line in split view", `
		resize 200x50
		settle
		key ] c
		text "why"
		key enter |`},
	{"a comment on a removed line in rendered Markdown", `
		write README.md "# Title\n\n* one\n* three\n"
		settle
		click "README.md"
		key tab ] c
		text "why"
		key enter m`},
	{"a comment in the branch, then the uncommitted changes", `
		key b
		settle
		click "b.go"
		key tab ] c
		text "why"
		key enter u
		settle`},
	{"a comment, then the change is undone", `
		settle
		key ] j c
		text "why"
		key enter
		sh git reset -q --hard
		settle`},
	{"a comment, then a commit", `
		settle
		key ] j c
		text "why"
		key enter
		sh git commit -qam two
		settle`},
	{"a line above a comment appears", `
		settle
		key ] j c
		text "why"
		key enter
		write a.go "// new\n// new\npackage a\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
		settle`},
	{"a comment of more than 100 lines", `
		settle
		key ] c
		paste "` + strings.Repeat(`line\n`, 110) + `"
		key shift+enter`},
	{"close with an open comment box", `
		settle
		key ] c
		text "why"
		restart
		settle`},
	{"kill while the user types", `
		settle
		key ] c
		text "why"
		settle
		crash
		settle`},
	{"kill after a restore", `
		settle
		key ] c
		text "why"
		key enter
		settle
		restart
		settle
		crash
		settle`},
	{"an edit that clears a comment", `
		settle
		key ] c
		text "a"
		key enter
		settle
		key e backspace enter`},
	{"a long title in a narrow PR tab", `
		sh git remote add origin https://github.com/o/r.git
		pr "a title that is much longer than a narrow pane can show on one line"
		resize 50x24
		key 3 r
		settle`},
	{"a wider list, then a narrow pane", `
		settle
		key <
		click "bin.dat"
		resize 60x20`},
	{"a new file in the search", `
		key /
		settle
		key esc
		write new.go "x\n"
		settle
		key /
		settle`},
	{"the help in a narrow pane", `
		resize 80x60
		settle
		key ?`},
	{"a pasted line in find", `
		settle
		key ctrl+f
		paste "x := 2\n"`},
	{"a pasted path in the search", `
		settle
		key /
		settle
		paste "a.go\n"`},
	{"git gc removes the objects of the diff", `
		settle
		sh git gc -q --prune=now
		write a.go "new\n"
		settle 60`},
	{"a file that rexdiff cannot read", `
		settle
		write b.go "new\n"
		sh chmod 0 b.go
		settle`},
	{"git fails for some minutes", `
		settle
		git fails
		write a.go "new\n"
		settle 100`},
	{"git fails while rexdiff starts", `
		git fails
		restart
		settle
		git ok
		key b
		settle 60`},
	{"the snapshot of a new turn fails", `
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
	{"a restart after the start of a turn", `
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
	{"an agent in a subdirectory", `
		agent in "sp ace"
		restart
		settle
		key ] c
		text "why"
		key enter s
		settle`},
	{"scroll to the right without an end", `
		settle
		click "a.go"
		key right*8`},
	{"scroll to the right, then shorter lines", `
		write a.go "` + strings.Repeat("wide ", 40) + `\n"
		settle
		click "a.go"
		key right*8
		write a.go "short\n"
		settle
		key down`},
	{"a click on a link in code", `
		write a.go "// see http://example.com/a\n"
		settle
		click "http"`},
	{"a drag over a fold", `
		write long.txt "ONE\n` + quotedLines(1, 300) + `last\n"
		settle
		click "long.txt"
		drag "line 3" "line 297"`},
	{"a second comment below a tall comment", `
		resize 100x20
		settle
		key ] c
		paste "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n13\n14\n15\n16\n17\n18"
		key enter c`},
	{"a file gets the same text again, and git could write its index", `
		sh git add -A; git commit -qm all
		settle
		write a.go "package a\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
		settle`},
	{"a jump to a comment on a commit", `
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
	{"a code search in Files after an edit", `
		key 2
		settle
		write a.go "package z\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
		key / tab
		text "package z"
		settle
		key enter
		settle`},
	{"a file goes right after r showed it", `
		settle
		write fresh.txt "x\n"
		key r
		deliver 0
		deliver 0
		deliver 0
		sh rm fresh.txt
		settle`},
	{"a code search while a commit shows", `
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
	{"the comment key in the file list", `
		settle
		key tab c`},
	{"the change key in Files", `
		key 2
		settle
		key ]`},
	{"find from the file list", `
		settle
		key tab ctrl+f esc`},
	{"a close after somebody deletes the repository", `
		settle
		key ] c
		text "why"
		key enter
		sh rm -rf ../repo
		restart`},
	{"a turn that ends before its snapshot is ready", `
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
	{"a turn that starts before the changes of the last one are known", `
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
			if err := simRun(t, func(s *sim) error {
				err := s.play(steps(c.script))
				if len(s.missing) > 0 {
					s.t.Errorf("no screen shows %q", s.missing)
				}
				return err
			}); err != nil {
				t.Error(err)
			}
		})
	}
}

// TestFastTyping types some keys at once, and then again with a wait before
// each. Both must end on the same screen, or a key went to the wrong place.
func TestFastTyping(t *testing.T) {
	t.Parallel()
	const (
		loaded = "settle"
		edited = "settle\nwrite a.go \"// new\\npackage a\\n\\nvar x = 1\\n\"" // the changes are still those of before
	)
	for _, tt := range []struct{ before, keys string }{
		{loaded, "B d"},
		{loaded, "B f enter"},
		{loaded, "G enter"},
		{loaded, "/ a enter"},
		{loaded, "/ tab x enter"},
		{loaded, "2 : 3 enter"},
		{loaded, "b ] ] c"},
		{loaded, "t j"},
		{loaded, "B down z esc"},
		{loaded, "b j 3 1"},
		{oldList, "l enter 3"},
		{oldList, "l enter / a enter"},
		{edited, "/ tab v a r enter 3"},
	} {
		t.Run(tt.keys, func(t *testing.T) {
			t.Parallel()
			screen := func(wait string) (rows string) {
				script := tt.before + wait + "\nkey " + strings.ReplaceAll(tt.keys, " ", wait+"\nkey ") + "\nsettle 10"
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
			if slow, fast := screen("\nsettle"), screen(""); slow != fast {
				t.Errorf("typed slowly, it shows\n%s\ntyped fast, it shows\n%s", slow, fast)
			}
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

// TestSettingsKeys binds alt with each capital letter, and sends it as a
// terminal does.
func TestSettingsKeys(t *testing.T) {
	t.Parallel()
	var names []string
	for letter := 'A'; letter <= 'Z'; letter++ {
		names = append(names, "alt+"+string(letter))
	}
	if err := simRun(t, func(s *sim) error {
		s.config = `{"keybindings": {"wrap": ["` + strings.Join(names, `", "`) + `"]}}`
		s.open()
		s.do("settle")
		for _, name := range names {
			var d uv.EventDecoder
			_, event := d.Decode([]byte("\x1b" + strings.TrimPrefix(name, "alt+")))
			was := s.m.wrap
			s.update(tea.KeyPressMsg(event.(uv.KeyPressEvent)))
			if s.m.wrap == was {
				s.t.Errorf("the settings accept %s for wrap, and it does nothing", name)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// kittyKey decodes a key as a terminal sends it with the kitty keyboard
// protocol: code:shifted:base;modifiers u.
func kittyKey(t *testing.T, seq string) tea.KeyPressMsg {
	t.Helper()
	var d uv.EventDecoder
	_, event := d.Decode([]byte("\x1b[" + seq + "u"))
	press, ok := event.(uv.KeyPressEvent)
	if !ok {
		t.Fatalf("%q decodes to %T", seq, event)
	}
	return tea.KeyPressMsg(press)
}

// TestLayoutKeys presses keys of a Ukrainian layout, which the terminal
// names by the US layout too.
func TestLayoutKeys(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		seq    string
		typing bool
		want   string
	}{
		{"1094::119", false, "w"},        // ц
		{"1094:1062:119;2", false, "W"},  // shift+ц
		{"1073:1041:44;2", false, "<"},   // shift+б, on the comma key
		{"1094::119;5", false, "ctrl+w"}, // ctrl+ц
		{"1094::119;5", true, "ctrl+w"},  // ctrl+ц in an input
		{"1094::119", true, "ц"},         // typed into an input
		{"97::113", false, "a"},          // a on the q key of AZERTY
		{"1094::119;1;1094", false, "w"}, // with the associated text
		{"1094::119;1;1094", true, "ц"},  // typed, with the associated text
	} {
		got := settingKey(layoutKey(kittyKey(t, c.seq), c.typing)).String()
		if got != c.want {
			t.Errorf("%s (typing %v) is %q, want %q", c.seq, c.typing, got, c.want)
		}
	}
	// The whole way, from the terminal to the action.
	if err := simRun(t, func(s *sim) error {
		s.open()
		s.do("settle")
		was := s.m.wrap
		s.update(kittyKey(t, "1094::119"))
		if s.m.wrap == was {
			s.t.Error("ц on a Ukrainian layout does not wrap, as w does")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
