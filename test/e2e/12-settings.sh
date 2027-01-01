#!/bin/sh
# Section 12: the settings, and the moved keys.
. "$(dirname "$0")/lib.sh"

step "layout, diff_signs, default_scope, file_list and file_list_width set the first view"
start "$repo" -config '{"layout": "split", "diff_signs": true, "default_scope": "branch",
	"file_list": "left", "file_list_width": 50}'
resize 220 20
wait_for "vs main" "Changes (6)" "| top to bottom"
text f
wait_line "4 -     return 1" "4 +     x := 2"
[ "$(column "Changes (6)")" -le 3 ] || fail "the file list is not on the left"
# A space is between the list and the line.
[ "$(column "│ a.go  +2 -1")" -eq 52 ] || fail "the file list is not 50 columns wide"
quit

step "default_scope can be the last turn, and markdown_view shows Markdown rendered"
private=$work/private
mkdir "$private"
cd "$private"
git init -q -b main
echo old > notes.md
git add . && git commit -qm first
printf -- '- item\n\n[site](https://example.com/y)\n' > notes.md
cd "$root"
cat > "$work/tools/browse" << END
#!/bin/sh
printf '<%s>' "\$@" > "$work/browsed"
END
chmod +x "$work/tools/browse"
start "$private" -config '{"default_scope": "last-turn", "markdown_view": "rendered",
	"url_opener": "browse -a \"My Browser\" --at={url} last"}'
resize 150 20
wait_for "no agent works here" # the last turn, but the agent works in $repo
text u
wait_for "Changes (1)" "• item"

step "url_opener keeps its quoted words and puts the URL at {url}"
click "https://example.com/y"
wait_for "opened link in browser"
poll "the opener gets other words" file_is "$work/browsed" "<-a><My Browser><--at=https://example.com/y><last>"

quit

# Each action has another key: a letter, a sign, a letter that is not
# ASCII, a named key, ctrl or alt. Some take the default key of another
# action. preview, list-wider and list-narrower are old names.
moved='{"focus_agent_after_send": false, "editor": "code -g {file}:{line}", "url_opener": "opener",
"review_prefix": "Please fix:", "keybindings": {
"down": ["x", "ctrl+down"], "up": ["alt+x"], "next-hunk": ["ctrl+n"], "prev-hunk": ["ctrl+p"],
"next-file": ["é"], "prev-file": ["É"], "collapse": ["{"], "expand": ["}"],
"page-up": ["ctrl+pageup"], "page-down": ["ctrl+pagedown"], "half-up": ["alt+up"], "half-down": ["alt+down"],
"top": ["ctrl+home"], "bottom": ["ctrl+end"], "focus": ["T"],
"scope-uncommitted": ["5"], "scope-branch": ["6"], "scope-last-turn": ["7"], "scope-commits": ["8"],
"base-pick": ["9"], "commit-pick": ["0"], "tab-changes": ["!"], "tab-all-files": ["@"], "tab-pr": ["#"],
"wrap": ["W"], "preview": ["M"], "split": ["\\"], "navigator-position": ["P"], "navigator-hide": ["Z"],
"list-wider": ["("], "list-narrower": [")"], "select": ["V"], "comment": ["C"], "edit": ["ctrl+e"],
"edit-diff": ["alt+d"], "delete": ["D"], "next-comment": ["pagedown"], "prev-comment": ["pageup"],
"comments": ["L"], "search": ["s"], "find": ["ctrl+l"], "goto-line": ["="], "keys": ["H"], "send": ["/"],
"copy": ["K"], "open-pr": ["O"], "refresh": ["R"], "switch-submodule": ["alt+r"], "quit": ["alt+q"], "quit-discard": ["ctrl+q"]}}'

step "the bottom line and the help show the keys of the settings"
start "$repo" -config "$moved"
resize 220 26
wait_for "Changes (5)" "H all keys  C comment  ctrl+n/ctrl+p next/prev change  é/É next/prev file  \\ side by side  alt+q quit"
text H
until_screen lists "x/alt+x move" "alt+↓/alt+↑ half page" "ctrl+Home/ctrl+End top/bottom" \
	"ctrl+n/ctrl+p next/prev change" "é/É next/prev file" "T switch pane" "{/} scroll sideways" "= go to line" \
	"!/@/# changes/files/PR" "5 uncommitted" "6 branch" "7 last turn" "8 commits" "9 pick base branch" "0 pick commits" \
	"V select lines" "C comment" "ctrl+e edit comment/open editor" "alt+d open diff in editor" "D delete comment" \
	"PageDown/PageUp next/prev comment" "s search files and code" "ctrl+l find in file" "M rendered markdown" \
	"\\ side by side" "W wrap lines" "P move list"
keys ctrl+end
until_screen lists "L list comments" "/ send to agent" "K copy comments" \
	"Z hide list" "(/) resize list" "O open PR in browser" "R refresh" "H all keys" "alt+q quit"
text Hide # a letter goes to the filter, also if it opens the help
wait_for "▶ Z  hide list"
keys escape escape
wait_gone "Keys & actions"
resize 220 24

step "the moved keys move, and the default ones do not"
text j
keys down
text x
wait_cursor "# Title"
keys ctrl+down
wait_cursor "2  2"
keys alt+x
wait_cursor "# Title"
keys ctrl+n
wait_cursor "Some text."
text f
keys ctrl+n
wait_for "ctrl+n next file"
keys ctrl+n
until_screen header a.go
keys ctrl+p ctrl+p
wait_header README.md
text é
wait_header a.go
text É
wait_header README.md

step "the moved keys of the tabs, the scopes, the pages and the search"
text s
text long
wait_for "preview · long.txt"
keys enter
wait_header long.txt
text @
wait_for "Files (5)"
for name in a.go b.go long.txt; do
	text é
	wait_header "$name"
done
keys ctrl+end
wait_cursor last
keys ctrl+home
wait_cursor first
keys alt+down
wait_cursor "line 11"
keys alt+up
wait_cursor first
keys ctrl+pagedown
wait_cursor "line 22"
keys ctrl+pageup
wait_cursor first
text =30
keys enter
wait_cursor "line 30"
keys ctrl+l
text "line 7"
keys enter
wait_cursor "line 7"
keys escape
wait_gone "find line 7"
text "#"
wait_for "Add b #7" "x/alt+x move" "O open PR in browser"
rm -f "$work/opened"
text O
poll "O does not open the pull request" file_is "$work/opened" "https://github.com/o/r/pull/7"
# The messages name the moved keys too.
text 6
wait_for "press ! for the changes"
text !
wait_for "Changes (5)"
text 6
wait_for "vs main" "Changes (6)"
text 7
wait_gone "Changes (6)"
text 8
wait_for "commits · 1 over main" "x/alt+x move · V select"
keys enter
wait_for "Changes (1)" "A b.go"
text 9
wait_for "base branch for the branch scope"
keys escape
wait_gone "base branch for the branch scope"
text 0
wait_for "commits · 1 over main"
keys escape
wait_gone "commits · 1 over main"
text 5
wait_for "Changes (5)"

step "the moved keys of the view"
open_file README.md
text T
text W
wait_for "wrap off"
text W
wait_for "wrap on"
text "{"
wait_for "press W to turn off wrap and scroll sideways"
text M
wait_for "• one"
text M
wait_for "# Title"
text "\\"
wait_for "\\ top to bottom"
text "\\"
wait_for "\\ side by side"
x0=$(column "│ Changes (5)")
text "("
until_screen eval '[ "$(column "│ Changes (5)")" -lt "$x0" ]'
text ")"
until_screen eval '[ "$(column "│ Changes (5)")" -eq "$x0" ]'
text Z
wait_gone "Changes (5)"
text P
wait_for "press Z to show the file list"
text Z
wait_for "Changes (5)"
text P
wait_gone "│ Changes (5)" # the list is at the bottom
text PPP
wait_for "│ Changes (5)"
text T
text x
wait_header a.go
text C
wait_for "press T to go to the code"
text T
text x
wait_cursor "package a"
noticed write_file "$repo/fresh.txt" fresh
text R
wait_for "Changes (6)" "fresh.txt"
rm "$repo/fresh.txt"
wait_for "Changes (5)"

step "the moved keys of the comments, the boxes and the editors"
text C
text one
keys enter
wait_for "💬 one"
text xV
wait_for "x/alt+x extend"
text x
text C
text two
keys enter
wait_for "💬 two" "●2"
text x
keys pageup
wait_cursor "2  2"
keys pageup
wait_cursor "package a"
keys pagedown
wait_cursor "2  2"
keys ctrl+e
text " more"
keys enter
wait_for "💬 two more"
text L
wait_for "Comments (2)" "/ send 2 · esc close · K copy · ctrl+e edit · D delete"
text x
wait_cursor "two more"
text D
wait_for "Comments (1)"
text L
wait_gone "Comments (1)"
rm -f "$work/clip"
text K
wait_for "copied 1 comment"
poll "K does not copy" file_has "$work/clip" "Please fix:" "one"
rm -f "$work/edited"
keys ctrl+e
poll "ctrl+e does not open the editor" file_has "$work/edited" "-g $repo/a.go:"
keys alt+d
poll "alt+d does not open the diff" file_has "$work/edited" "--diff "

step "the moved keys send the review and quit"
text C
text three
keys enter
wait_for "💬 three"
keys alt+q
wait_for "1 unsent comment will be lost" "esc cancel · ctrl+q quit · / send 1 · K copy"
text /
wait_for "sent 1 comment to agent"
poll "the agent does not get the review with its prefix" file_has "$work/agent.in" "Please fix:" "three"
keys alt+q
poll "alt+q does not quit" stopped

step "End and E give way to another action"
start "$repo" -config '{"keybindings": {"comment": ["E"], "half-down": ["end"]}}'
resize 220 24
wait_for "Changes (5)" "E comment"
text "?"
until_screen lists "End/ctrl+u half page" "e edit comment/open editor"
lacks "open diff in editor" || fail "the help still has edit-diff"
text "?"
wait_gone "half page"
text fff
wait_header long.txt
resize 220 12
wait_frame
keys end
wait_cursor "line 3"
keys home
wait_cursor "@@"
text jE
wait_for "enter save"
keys escape
wait_gone "enter save"
quit

step "a key with ctrl or alt and Shift works, and an action keeps its default key with a new one"
hire second "$repo" claude
start "$repo" -config '{"focus_agent_after_send": false, "keybindings": {"goto-line": ["alt+E", "ctrl+E"],
	"focus": ["tab", "T"], "comment": ["home"], "down": ["ctrl+down"], "up": ["ctrl+up"]}}'
resize 220 24
wait_for "Changes (5)" "send → 2 agents"
for key in alt+shift+e ctrl+shift+e; do
	keys "$key"
	wait_for "go to line"
	keys escape
	wait_gone "go to line"
done
for key in tab T; do
	keys tab
	wait_for "tab go to the code"
	case $key in T) text T ;; *) keys tab ;; esac
	wait_gone "tab go to the code"
done

step "the help keeps End if another action takes Home"
text "?"
until_screen lists "End bottom" "Home comment"
text "?"
wait_gone "pick commits"
keys end
wait_cursor "- two"

step "the moved keys move in the list of agents too"
keys home
text note
keys enter
wait_for "💬 note"
text s
wait_for "send to which agent?" "▶ 1  agent"
keys ctrl+down
wait_for "▶ 2  second"
keys ctrl+up
wait_for "▶ 1  agent"
keys escape
wait_gone "send to which agent?"
discard
dismiss "$hired"

# wrong JSON MESSAGE
wrong() {
	got=$("$bin" -check -config "$1" 2>&1) && fail "$1 is accepted"
	[ "$got" = "rexdiff: config: $2" ] || fail "$1 gives: $got"
}

# test/testdata/script/cli.txt has the other wrong values.

step "each kind of wrong setting has its own message"
wrong '[]' 'expected a table of settings'
wrong '{"theme": "dark"}' 'unknown key "theme"'
wrong '{"layout": 1}' 'invalid value for layout: expected text, not a number'
wrong '{"default_scope": "commits"}' 'invalid value for default_scope: expected one of uncommitted, branch, last-turn, not "commits"'
wrong '{"markdown_view": "html"}' 'invalid value for markdown_view: expected one of source, rendered, not "html"'
wrong '{"file_list": "middle"}' 'invalid value for file_list: expected one of right, bottom, left, top, not "middle"'
wrong '{"file_list_width": "40"}' 'invalid value for file_list_width: expected a whole number, not text'
wrong '{"file_list_width": 40.5}' 'invalid value for file_list_width: expected a whole number, not 40.5'
wrong '{"diff_signs": "yes"}' 'invalid value for diff_signs: expected true or false, not text'
wrong '{"focus_agent_after_send": 0}' 'invalid value for focus_agent_after_send: expected true or false, not a number'
wrong '{"editor": "code {path}"}' 'invalid value for editor: expected a command with only {file} and {line}, not "code {path}"'
wrong '{"diff_editor": " "}' 'invalid value for diff_editor: expected a command with only {old}, {new} and {line}, not " "'
wrong '{"url_opener": "open {url"}' 'invalid value for url_opener: expected a command with only {url}, not "open {url"'
wrong '{"review_prefix": ""}' 'invalid value for review_prefix: expected text, not ""'
wrong '{"github_host": "https://ghe.corp"}' 'invalid value for github_host: expected a bare hostname, not "https://ghe.corp"'
wrong '{"gitlab_host": ""}' 'invalid value for gitlab_host: expected a bare hostname, not ""'
wrong '{"azure_devops_host": "az.corp:8443"}' 'invalid value for azure_devops_host: expected a bare hostname, not "az.corp:8443"'
wrong '{"keybindings": ["x"]}' 'invalid value for keybindings: expected a table, not a list'
wrong '{"keybindings": {"send": "S"}}' 'invalid value for keybindings.send: expected a list of keys, not text'
wrong '{"keybindings": {"send": {}}}' 'invalid value for keybindings.send: expected a list of keys, not a table' # {} in Lua
wrong '{"keybindings": {"send": false}}' 'invalid value for keybindings.send: expected a list of keys, not a boolean'
wrong '{"keybindings": {"update": ["x"]}}' 'unknown key "keybindings.update"'
for key in space f1 shift+a ctrl+alt+a ctrl+ xy; do
	wrong "{\"keybindings\": {\"send\": [\"$key\"]}}" "invalid value for keybindings.send: expected a list of keys, \
each a character or a named key (left, right, up, down, pageup, pagedown, home, end, tab), alone or after ctrl+ or alt+, not \"$key\""
done
# pgup is another name of pageup.
wrong '{"keybindings": {"send": ["pgup"]}}' 'invalid value for keybindings: "pageup" is bound to both "page-up" and "send"'
