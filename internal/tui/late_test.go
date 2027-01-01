package tui

import (
	"strings"
	"testing"
)

// TestOldAnswers delivers an answer after the news that made it wrong.
func TestOldAnswers(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, script, want string }{
		{"the agents from before one closed", `
			restart
			rex fails
			agent closes
			settle 1`, "no agent"},
		{"the agents from before a turn", `
			restart
			sleep 2s
			agent working
			settle
			key t
			settle`, "the last turn started before rexdiff could snapshot it"},
		{"the changes of the scope before", `
			key r
			key b
			deliver 0`, "loading changes…"},
		{"the branch from before a checkout", `
			sh git remote add origin https://github.com/o/r.git
			pr "one"
			key 3
			settle 50
			sh git checkout -q -f main
			sleep 1s
			deliver 0
			deliver 0
			sh git checkout -q feat
			sleep 1s
			deliver 0
			deliver 1
			deliver 1
			deliver 0`, "one #7"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			simScene(t, func(t *testing.T, s *sim) {
				t.Helper()
				if got := playScene(t, s, tt.script); !strings.Contains(got, tt.want) {
					t.Errorf("the screen does not show %q:\n%s", tt.want, got)
				}
			})
		})
	}
}

// oldList has a comment on b.go, which has no changes, and a list of the files from
// when b.go was away.
const oldList = `
	settle
	key 2
	settle
	click "b.go"
	key tab : 3 enter c
	text "why"
	key enter
	settle
	sh mv b.go ../b.go
	settle
	key 1
	settle
	sh mv ../b.go b.go
	settle
`

// TestJumpWaitsForNews goes to a place in a file that changed a moment ago, so
// that the lists and the changes of rexdiff are old.
func TestJumpWaitsForNews(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, script, code string }{
		{"a comment on a file that comes back", oldList + "key l enter", `var B = "漢字🙂"`},
		{"a comment on a file that now has only a new mode", `
			sh echo >> b.go
			settle
			click "b.go"
			key tab : 3 enter c
			text "why"
			key enter
			sh git checkout -q b.go && chmod +x b.go
			settle
			key l enter`, `var B = "漢字🙂"`},
		{"a match that moves again after the search", `
			write a.go "// new\n\npackage a\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
			key / tab
			paste "return x"
			deliver 0
			deliver 0
			deliver 0
			write a.go "// new\n// new\n\n\n\npackage a\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
			key enter`, "return x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			simScene(t, func(t *testing.T, s *sim) {
				t.Helper()
				got := playScene(t, s, tt.script+"\nsettle")
				if code := s.code(s.m.curPane().cur); !strings.HasSuffix(code, tt.code) {
					t.Errorf("the cursor is on %q, want %q. The screen shows:\n%s", code, tt.code, got)
				}
			})
		})
	}
}

// TestEditFromListWaits edits a comment from the list. The edit waits until the file
// shows. If a send takes the comment away before that, no other one must open.
func TestEditFromListWaits(t *testing.T) {
	t.Parallel()
	for script, want := range map[string]string{
		"key l e": "✎ b.go:3",
		`
			key S
			deliver 0
			key ] c
			text "other"
			key enter l end e`: "Comments (1)",
	} {
		simScene(t, func(t *testing.T, s *sim) {
			t.Helper()
			if got := playScene(t, s, oldList+script+"\nsettle"); !strings.Contains(got, want) {
				t.Errorf("after %s, the screen does not show %q:\n%s", script, want, got)
			}
		})
	}
}

// TestReloadWaitsForBox opens a comment box while a reload runs. The lines must not move
// under the box, or the comment goes to other code than the user saw.
func TestReloadWaitsForBox(t *testing.T) {
	t.Parallel()
	simScene(t, func(t *testing.T, s *sim) {
		t.Helper()
		got := playScene(t, s, `
			key ]
			write a.go "// new\n// new\npackage a\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n"
			key r c
			text "why"
			settle`)
		if strings.Contains(got, "// new") || !strings.Contains(got, "│ why") {
			t.Errorf("with an open box, want the lines of before. The screen shows:\n%s", got)
		}
		if got := playScene(t, s, "key enter\nsettle"); !strings.Contains(got, "// new") || !strings.Contains(got, "💬 why") {
			t.Errorf("after the comment, want the new lines. The screen shows:\n%s", got)
		}
	})
}
