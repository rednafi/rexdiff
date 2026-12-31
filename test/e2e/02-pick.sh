#!/bin/sh
# Section 2: the list of the repositories below the directory of the agent.
. "$(dirname "$0")/lib.sh"

# new_repo DIR makes a repository with one new file, in.txt.
new_repo() {
	mkdir -p "$1"
	git -C "$1" init -q -b main
	echo new > "$1/in.txt"
}

# list_is ROW... checks all the rows of the repository list. The row with
# the cursor starts with "▶ ", the others with two spaces.
list_is() {
	got=$(printf '%s\n' "$screen" | sed -nE 's/^ *│ ((▶| ) .*[^ ┃│]) *[┃│]? *│$/\1/p')
	[ "$got" = "$(printf '%s\n' "$@")" ]
}

# open_list DIR FLAGS... starts rexdiff above several repositories.
open_list() {
	start "$@"
	resize 50 20
	wait_for "repository to review"
}

# found_by_toggle passes if rexdiff_toggle.lua would close the block: the
# status must come from the process in the foreground.
found_by_toggle() {
	pid=$(rex block call -s "$session" -b "$block" program_status | jq -r '.records[0] | select(.app == "rexdiff") | .owner.pid')
	[ -n "$pid" ] && [ "$pid" = "$(rex block call -s "$session" -b "$block" process | jq -r .foreground.pid)" ]
}

# The list needs only a .git in a directory, but git must open api and web.
ws=$work/ws
new_repo "$ws/api"
new_repo "$ws/web"
mkdir -p "$ws/api/nested/.git" "$ws/.dot/.git" "$ws/.hidden/inside/.git" "$ws/Upper/Case/.git" \
	"$ws/group/sub/third/.git" "$ws/group/sub/x/fourth/.git" "$ws/plain/src"
ln -s "$ws/api" "$ws/link"

step "the list has the repositories up to 3 levels down, not those in a repository"
open_list "$ws" -config "$config"
until_screen list_is "▶ .dot" "  Upper/Case" "  api" "  group/sub/third" "  web"

step "the arrow keys, ctrl+n, ctrl+p, ctrl+j and ctrl+k move in the list"
keys up down ctrl+n # the cursor is at the top already
wait_cursor api
keys ctrl+j down down # one more than there are
wait_cursor web
keys up ctrl+p
wait_cursor api
keys ctrl+k up
wait_cursor .dot

step "typed and pasted text filters the list, also j, k and q"
text case
until_screen list_is "▶ Upper/Case"
keys ctrl+u
text jkq
wait_for "› jkq" "no matches"
keys enter # nothing to open
text x
wait_for "› jkqx" "no matches"
keys backspace backspace backspace backspace
until_screen list_is "▶ .dot" "  Upper/Case" "  api" "  group/sub/third" "  web"
paste 'sub/third\n'
until_screen list_is "▶ group/sub/third"
keys ctrl+u
until_screen shows web

step "the wheel and a click move in the list, a second click opens"
wheel 65 api 3
wait_cursor third
wheel 64 api 2
wait_cursor Upper/Case
mouse 0 1 1 M # outside the list
set -- $(at web)
mouse 2 "$1" "$2" M # the right button
keys down
wait_cursor api
click web
wait_cursor web
click web
wait_review
wait_for "Changes (1)" "A in.txt"
wait_line "web" "1 Changes" # the header names the picked repository
quit

step "Esc and ctrl+c close the list with exit code 0"
for key in escape ctrl+c; do
	open_list "$ws" -config "$config"
	text web
	until_screen list_is "▶ web"
	keys "$key"
	wait_exit 0
	capture
	lacks "rexdiff:" "repository to review" || fail "$key leaves text in the block"
done

step "the toggle finds rexdiff in the list, after the pick and at an error"
open_list "$ws" -config "$config"
poll "the toggle does not find the list" found_by_toggle
text web
until_screen list_is "▶ web"
keys enter
wait_review
wait_for "Changes (1)"
poll "the toggle does not find the review" found_by_toggle
quit
mkdir -p "$work/gone/a/.git" "$work/gone/b/.git"
open_list "$work/gone" -config "$config"
rm -r "$work/gone/a"
keys enter
wait_for "rexdiff: open" "no such" "esc close"
poll "the toggle does not find the error" found_by_toggle
keys escape
poll "Esc does not close the error" stopped

step "the pane says which repository opens, and keeps the keys that you type then"
real_git=$(command -v git)
cat > "$work/tools/git" << END
#!/bin/sh
touch "$work/asked"
while [ -e "$work/held" ]; do sleep 0.02; done
exec "$real_git" "\$@"
END
chmod +x "$work/tools/git"
open_list "$ws" -config "$config"
text web
until_screen list_is "▶ web"
rm -f "$work/asked"
touch "$work/held"
keys enter
poll "git does not run" test -e "$work/asked"
wait_for "opening web…"
text 2
lacks "repository to review" || fail "the list stays"
rm "$work/held" "$work/tools/git"
wait_review
wait_for "Files (1)"
quit

step "a long list scrolls with the cursor, and typed text puts the cursor on the best match"
for i in $(numbered "" 10 39); do mkdir -p "$work/many/svc-$i/.git"; done
new_repo "$work/many/svc-18"
open_list "$work/many" -config "$config"
keys down down down
wait_cursor svc-13
text svc-3
wait_cursor svc-30
keys ctrl+u
wait_for "▶ svc-10" "svc-19"
wait_gone svc-20
wheel 65 svc-10 12
wait_for "▶ svc-22" "svc-13"
wait_gone svc-12
resize 50 8 # one row
until_screen list_is "▶ svc-22"
resize 50 60
wait_for svc-10 "▶ svc-22" svc-39

step "two clicks at one place in a scrolled list open the repository there"
resize 50 20
wait_for "▶ svc-22" svc-18
set -- $(at svc-18)
mouse 0 "$1" "$2" M
wait_cursor svc-18
mouse 0 "$1" "$2" M
wait_review
wait_line svc-18 "1 Changes"
quit

step "hostile and long names show escaped, with their end"
names=$work/names
long=a_very_long_directory_name/and_another_long_directory_name
esc=$(printf 'esc\033]0;PWNED\007\033[2J')
new_repo "$names/$esc"
mkdir -p "$names/$long/the-first/.git" "$names/$long/the-second/.git" "$names/-dash/.git" \
	"$names/$(printf 'new\nline')/.git" "$names/$(printf 'rtl\342\200\256evil')/.git"
open_list "$names" -config "$config"
until_screen list_is "▶ -dash" "  …d_another_long_directory_name/the-first" "  …_another_long_directory_name/the-second" \
	'  "esc\x1b]0;PWNED\a\x1b[2J"' '  "new\nline"' '  "rtl\u202eevil"'
text PWN
until_screen list_is '▶ "esc\x1b]0;PWNED\a\x1b[2J"'
keys enter
wait_review
wait_for "Changes (1)" "A in.txt"
! title_has PWN || fail "a name changed the title of the block"
quit

step "one repository opens at once, one 4 levels down does not"
new_repo "$work/one/a/b/only"
start "$work/one" -config "$config"
resize 150 30
wait_for "Changes (1)" "A in.txt"
quit
mv "$work/one/a/b" "$work/one/a/c"
mkdir "$work/one/a/b"
mv "$work/one/a/c" "$work/one/a/b/c"
start "$work/one" -config "$config"
resize 50 20
wait_for "no git repository" "3 levels" "esc close"
keys escape
poll "Esc does not close the error" stopped

step "a bare repository opens the list of its worktrees, and the flags apply"
bare=$work/bare/proj
mkdir -p "$bare" "$work/bare/zzz/.git"
git clone -q --bare "$repo" "$bare/.bare"
echo "gitdir: ./.bare" > "$bare/.git"
git -C "$bare" worktree add -q wt-feat feat
git -C "$bare" worktree add -q wt-main main
open_list "$work/bare" -config "$config" -scope branch
until_screen list_is "▶ proj" "  zzz"
keys enter
until_screen list_is "▶ wt-feat" "  wt-main"
keys enter
wait_review
wait_for "vs main" "Changes (1)" "A b.go"
quit
