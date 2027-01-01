package test

import (
	"cmp"
	"encoding/json/v2"
	"regexp"
	"strings"
	"testing"
)

// actionNames lists every keybindings action. alias is a former name, or "".
var actionNames = []struct{ name, alias string }{
	{"down", ""},
	{"up", ""},
	{"next-hunk", ""},
	{"prev-hunk", ""},
	{"next-file", ""},
	{"prev-file", ""},
	{"collapse", ""},
	{"expand", ""},
	{"page-up", ""},
	{"page-down", ""},
	{"half-up", ""},
	{"half-down", ""},
	{"top", ""},
	{"bottom", ""},
	{"focus", ""},
	{"scope-uncommitted", ""},
	{"scope-branch", ""},
	{"scope-last-turn", ""},
	{"scope-commits", ""},
	{"base-pick", ""},
	{"commit-pick", ""},
	{"switch-submodule", ""},
	{"tab-changes", ""},
	{"tab-all-files", ""},
	{"tab-pr", ""},
	{"wrap", ""},
	{"rendered", "preview"},
	{"split", ""},
	{"navigator-position", ""},
	{"navigator-hide", ""},
	{"navigator-grow", "list-wider"},
	{"navigator-shrink", "list-narrower"},
	{"select", ""},
	{"comment", ""},
	{"edit", ""},
	{"edit-diff", ""},
	{"delete", ""},
	{"next-comment", ""},
	{"prev-comment", ""},
	{"comments", ""},
	{"search", ""},
	{"find", ""},
	{"goto-line", ""},
	{"keys", ""},
	{"send", ""},
	{"copy", ""},
	{"open-pr", ""},
	{"refresh", ""},
	{"quit", ""},
	{"quit-discard", ""},
}

// actionKeys leaves out U, which is always the update key.
const actionKeys = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTVWXYZ"

func TestConfigNames(t *testing.T) {
	t.Parallel()
	keyOf := map[string]string{}
	for i, a := range actionNames {
		keyOf[a.name] = actionKeys[i : i+1]
	}
	k := func(names ...string) string {
		keys := make([]string, len(names))
		for i, n := range names {
			keys[i] = keyOf[n]
		}
		return strings.Join(keys, "/")
	}
	help := [][2]string{
		{k("down", "up"), "move"},
		{k("half-down", "half-up"), "half page"},
		{k("top", "bottom"), "top/bottom"},
		{k("next-hunk", "prev-hunk"), "next/prev change"},
		{k("next-file", "prev-file"), "next/prev file"},
		{k("focus"), "switch pane"},
		{k("collapse", "expand"), "scroll sideways"},
		{k("goto-line"), "go to line"},
		{k("tab-changes", "tab-all-files", "tab-pr"), "changes/files/PR"},
		{k("scope-uncommitted"), "uncommitted"},
		{k("scope-branch"), "branch"},
		{k("scope-last-turn"), "last turn"},
		{k("scope-commits"), "commits"},
		{k("base-pick"), "pick base branch"},
		{k("commit-pick"), "pick commits"},
		{k("switch-submodule"), "switch submodule"},
		{k("select"), "select lines"},
		{k("comment"), "comment"},
		{k("edit"), "edit comment/open editor"},
		{k("edit-diff"), "open diff in editor"},
		{k("delete"), "delete comment"},
		{k("next-comment", "prev-comment"), "next/prev comment"},
		{k("comments"), "list comments"},
		{k("send"), "send to agent"},
		{k("copy"), "copy comments"},
		{k("search"), "search files and code"},
		{k("find"), "find in file"},
		{k("rendered"), "rendered markdown"},
		{k("split"), "side by side"},
		{k("wrap"), "wrap lines"},
		{k("navigator-position"), "move list"},
		{k("navigator-hide"), "hide list"},
		{k("navigator-grow", "navigator-shrink"), "resize list"},
		{k("open-pr"), "open PR in browser"},
		{k("refresh"), "refresh"},
		{k("keys"), "all keys"},
		{k("quit"), "quit"},
	}
	var res []*regexp.Regexp
	for _, h := range help {
		res = append(res, regexp.MustCompile(`(^|\s)`+regexp.QuoteMeta(h[0])+` +`+regexp.QuoteMeta(h[1])))
	}
	for _, names := range []string{"names", "aliases"} {
		t.Run(names, func(t *testing.T) {
			t.Parallel()
			kb := map[string][]string{}
			for _, a := range actionNames {
				name := a.name
				if names == "aliases" {
					name = cmp.Or(a.alias, a.name)
				}
				kb[name] = []string{keyOf[a.name]}
			}
			b, err := json.Marshal(map[string]any{
				"keybindings": kb, "file_list": "left", "file_list_width": 50, "url_opener": "opener {url}",
			})
			if err != nil {
				t.Fatal(err)
			}
			tm := start(t, newRepo(t), opts{width: 220, args: []string{"-config", string(b)}})
			s := tm.waitFor("Changes (2)")
			if c := column(s, "Changes (2)"); c < 0 || c > 5 {
				t.Errorf("the file list starts at column %d, want it at the left", c)
			}
			if ls := lines(s, "M a.go"); len(ls) == 0 || column(ls[0], "│") < 48 || column(ls[0], "│") > 52 {
				t.Errorf("the file list rows %q, want a width of 50", ls)
			}
			tm.waitFor(keyOf["tab-changes"]+" Changes", keyOf["tab-all-files"]+" Files", keyOf["tab-pr"]+" PR")
			tm.keys(keyOf["keys"])
			tm.waitUntil(func(s string) bool {
				for _, re := range res {
					if !re.MatchString(s) {
						return false
					}
				}
				return true
			}, "show the keys of the config in the help")
		})
	}
}

// TestNewKeysYield binds the keys that a later version took for new actions.
// The settings still work, and the help names only the keys that are left.
func TestNewKeysYield(t *testing.T) {
	t.Parallel()
	tm := start(t, newRepo(t), opts{args: []string{
		"-config", `{"keybindings": {"comment": ["E"], "half-down": ["end"]}}`,
	}})
	tm.waitFor("a.go  +2 -1")
	tm.keys("?")
	s := tm.waitFor("all keys", "edit comment/open editor")
	if hasAny(s, "open diff in editor", "home/end") {
		t.Errorf("the help shows a key that the settings gave to another action:\n%s", s)
	}
	if !regexp.MustCompile(`Home +top `).MatchString(s) {
		t.Errorf("the help does not name Home alone:\n%s", s)
	}
	tm.keys("?")
	tm.keys("]", "E")
	tm.typed("from E")
	tm.waitCursorAfter("from E")

	tm = start(t, newRepo(t), opts{args: []string{"-config", `{"keybindings": {"comment": ["home"]}}`}})
	tm.keys("?")
	tm.waitUntil(regexp.MustCompile(`End +bottom `).MatchString, "name End alone in the help")
}

// With ctrl or alt, a terminal does not send Shift as the settings name it.
func TestShiftedKeys(t *testing.T) {
	t.Parallel()
	for name, sent := range map[string]string{
		"alt+E":  "\x1bE",
		"ctrl+E": "\x1b[101;6u",
		"alt+?":  "\x1b[47:63;4u",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tm := start(t, newRepo(t), opts{args: []string{
				"-config", `{"keybindings": {"goto-line": ["` + name + `"]}}`,
			}})
			tm.waitFor("Changes (2)")
			tm.keys(sent)
			tm.waitFor("go to line")
		})
	}
}
