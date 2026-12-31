#!/bin/sh
# Section 12: the help, the bottom line, and an answer for each key.
. "$(dirname "$0")/lib.sh"

# answers KEY TEXT presses KEY and waits for TEXT. It does not check the
# whole frame, so many keys take little time. A message stays for some
# seconds, so give two keys in a row two different texts.
answers() {
	case $1 in
	? | [A-Z]) text "$1" ;;
	*) keys "$1" ;;
	esac
	shift
	end=$(($(date +%s) + wait_seconds))
	until capture && shows "$@"; do
		[ "$(date +%s)" -lt "$end" ] || fail "the key does not answer: $*"
	done
}

# bottom TEXT checks the start of the last line of the screen.
bottom() {
	line=$(printf '%s\n' "$screen" | tail -n 1)
	case $line in " $1"*) ;; *) return 1 ;; esac
}
wait_bottom() { until_screen bottom "$1"; }

keyrepo=$work/keyrepo
mkdir -p "$keyrepo"
cd "$keyrepo"
git init -q -b main
numbered line 1 60 > long.txt
printf 'package a\n\nvar A = 1\n' > a.go
git add . && git commit -qm first
git checkout -qb feat
echo two > two.txt
git add . && git commit -qm "add two"
echo three > three.txt
git add . && git commit -qm "add three"
git remote add origin https://github.com/o/r.git
cp -R "$keyrepo" "$work/clean"
printf 'package a\n\nvar A = 2\n' > a.go
{ numbered line 1 59; echo last; } > long.txt
cd "$root"

step "? lists each key with what it does, also on a narrow pane"
start "$keyrepo" -config "$config"
resize 150 30
wait_for "Changes (2)" "a.go  +1 -1"
text "?"
all_keys() {
	lists "j/k move" "ctrl+d/u half page" "home/end top/bottom" "]/[ next/prev change" \
		"f/F next/prev file" "tab switch pane" "←/→ scroll sideways" ": go to line" \
		"1/2/3 changes/files/PR" "u uncommitted" "b branch" "t last turn" "g commits" \
		"B pick base branch" "G pick commits" "v select lines" "c comment" "e edit comment/open editor" \
		"E open diff in editor" "d delete comment" "n/N next/prev comment" "l list comments" \
		"s send to agent" "y copy comments" "/ search files and code" "ctrl+f find in file" \
		"m rendered markdown" "| side by side" "w wrap lines" "p move list" "z hide list" \
		"</> resize list" "o open PR in browser" "r refresh" "? all keys" "q quit"
}
until_screen all_keys
resize 80 30
until_screen lists "j/k move" "1/2/3 changes/files/PR" "v select lines" "/ search files and code"
keys end
until_screen lists "o open PR in browser" "r refresh" "? all keys" "q quit"
resize 150 30

step "the help stays open over the tabs, and the comment box shows its keys, until a second ?"
# Floating help filters and runs actions, and toggles closed with a second ?.
text "all files"
wait_for "▶ 2  all files"
keys enter
wait_for "Files (4)"
text 1
wait_for "Changes (2)"
text "?"
wait_for "Keys & actions" "pick commits"
text "?"
wait_gone "Keys & actions"
text "]c"
wait_bottom "✎ a.go:3 (removed)  enter save  shift+enter new line  esc cancel"
keys escape
wait_bottom "? all keys  c comment  ]/["

step "the help does not cover the cursor line"
text 2
wait_for "Files (4)"
text f
wait_header long.txt
goto '$' last
click "? all keys"
wait_for "Keys & actions" "pick commits"
keys escape
wait_gone "Keys & actions"
wait_cursor last
text 1f
wait_for "Changes (2)"
wait_header long.txt
goto '$' last

step "the bottom line shows the keys of a selection"
text v
wait_bottom "? all keys  c comment  j/k extend  esc clear"
answers "]" "esc clears the selection first"
answers U "no new version to install"
answers e "esc clears the selection first"
keys escape
until_screen lacks "esc clear  " "j/k extend"

step "the bottom line shows a jump to another file, and Esc cancels it"
text "[["
wait_for "[ prev file"
keys escape
wait_gone "[ prev file"
wait_header long.txt
text F
wait_header a.go
text "]]"
wait_for "] next file"
text k
wait_gone "] next file"

step "the bottom line shows the keys of the comment box, and then the number of unsent comments"
text "]c"
wait_bottom "✎ a.go:3 (removed)  enter save  shift+enter new line  esc cancel"
text "why?"
wait_for "│ why?" "enter save"
keys enter
wait_for "💬 why?" "comment added"
wait_bottom "● 1 unsent comment  ? all keys  c comment  s send to agent"

step "the bottom line cuts whole keys on a narrow pane"
resize 62 30
wait_bottom "● 1 unsent comment  ? all keys  c comment  s send to agent …"
resize 40 30
wait_bottom "● 1 unsent comment  ? all keys …"
resize 150 30
wait_bottom "● 1 unsent comment  ? all keys  c comment  s send to agent  ]/["

step "each box names its keys, and ? does not open the help there"
text l
wait_for "s send 1 · esc close · y copy · e edit · d delete · enter jump"
text "?"
keys escape
wait_gone "esc close"
text G
wait_for "commits · 2 over main" "enter open · esc cancel · j k move · v select"
text vj
wait_for "enter open 2 · esc clear"
text "?"
keys escape
wait_for "enter open · esc cancel"
keys escape
wait_gone "commits · 2 over main"
text q
wait_for "Q quit (1 pending) · esc cancel · s send 1 · y copy"
keys escape
wait_gone "esc cancel"
text nd
wait_gone "💬" "pick commits"

step "each key answers in the file list"
keys tab
answers v "press tab to go to the code"
answers n "no comments here"
answers c "press tab to go to the code"
answers l "no comments yet"
answers d "press tab to go to the code"
text z
wait_gone "Changes (2)"
answers p "press z to show the file list"
answers s "no comments yet"
answers "<" "press z to show the file list"
answers y "no comments yet"
answers ">" "press z to show the file list"
keys tab
wait_for "Changes (2)"

step "each key answers on the Files tab"
text 2
wait_for "Files (4)"
wait_gone "next/prev change" "side by side" # these keys do not work here
answers "]" "press 1 for the changes"
answers "|" "no two sides to show here"
answers "[" "press 1 for the changes"
answers E "no diff here to open"
answers m "no Markdown to render here"
answers o "opened PR in browser"
answers r "refreshing"

step "each key answers on the PR tab"
text 3
wait_bottom "refreshing  ? all keys  j/k move  o open PR in browser  r refresh  1/2/3 changes/files/PR  q quit"
answers tab "no file list here"
answers u "press 1 for the changes"
answers p "no file list here"
answers b "press 1 for the changes"
answers z "no file list here"
answers t "press 1 for the changes"
answers "<" "no file list here"
answers g "press 1 for the changes"
answers ">" "no file list here"
answers B "press 1 for the changes"
answers f "no file list here"
answers G "press 1 for the changes"
answers F "no file list here"
answers "]" "press 1 for the changes"
answers w "no code to wrap here"
answers "[" "press 1 for the changes"
answers m "no Markdown to render here"
answers "|" "no two sides to show here"
answers v "no line to select here"
answers c "no line to comment on here"
answers e "no file to open here"
answers E "no diff here to open"
answers d "no comment here"
answers n "no comments here"
answers l "no comments yet"
answers N "no comments here"
answers ctrl+f "nothing to find here"
keys escape
wait_gone "nothing to find here"
quit

step "each key answers when nothing changed"
start "$work/clean" -config "$config"
resize 150 30
wait_for "Changes (0)" "no changes"
answers v "no line to select here"
answers c "no line to comment on here"
answers e "no file to open here"
answers E "no diff here to open"
answers d "no comment here"
answers n "no comments here"
answers s "no comments yet"
answers right "no code to scroll here"
answers "]" "no changes here"
answers f "no files here"
answers "[" "no changes here"
answers tab "no files here"
answers w "no code to wrap here"
answers F "no files here"
answers w "no code to wrap here"
answers left "no code to scroll here"
answers m "no Markdown to render here"
answers "|" "no two sides to show here"
answers ctrl+f "nothing to find here"
keys escape
wait_gone "nothing to find here"
quit
