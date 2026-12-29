#!/bin/sh
# Narrow and wide panes, long and hostile texts, and colors.
. "$(dirname "$0")/lib.sh"

# straight reports whether the right border of the open box, or else the
# line beside the file list, is in one column on each line. A wide character
# takes two columns, so a name or a text that is cut wrong moves the line.
straight() {
	printf '%s\n' "$screen" | jq -Rne '
		def wide: (. >= 4352 and . <= 4447) or (. >= 11904 and . <= 42191) or
			(. >= 44032 and . <= 55203) or (. >= 63744 and . <= 64255) or
			(. >= 65281 and . <= 65376) or (. >= 127744 and . <= 129791);
		def cells: [explode[] | ([.] | implode), (if wide then "" else empty end)];
		[inputs | cells] as $s
		| ($s | map(index("╮")) | map(. != null) | index(true)) as $top
		| if $top then ($s[$top] | index("╮")) as $x
			| ($s | map(.[$x] == "╯") | index(true)) as $end
			| $end != null and all($s[$top + 1:$end][]; .[$x] == "│")
		else ($s[1] | rindex("│")) as $x
			| $x != null and all($s[1:-1][]; .[$x] == "│") end' > /dev/null
}

# colors prints the screen with its escape sequences.
colors() { rex capture -s "$session" -b "$block" --format=vt | tail -n "$rows"; }

# theme BACKGROUND FOREGROUND sets the colors that the terminal reports.
theme() {
	rex block call -s "$session" -b "$block" set_theme \
		"{\"background\": \"$1\", \"foreground\": \"$2\"}" > /dev/null
}

# tinted LOW HIGH TEXT checks that the line of TEXT has a background with a
# red value from LOW to HIGH.
tinted() {
	red=$(colors | grep -F "$3" | head -n 1 | grep -o '48;2;[0-9]*' | tail -n 1 | cut -d ';' -f 3)
	[ -n "$red" ] && [ "$red" -ge "$1" ] && [ "$red" -le "$2" ]
}

# find_file NAME [DIR/] opens a changed file with the file search.
find_file() {
	text "/$1"
	wait_line "▶ ${2:-}"
	wait_for "files 1"
	keys enter
	wait_gone "files 1"
	wait_line "$1  +"
}

sizes=$work/sizes
deep=internal/services/payments/authorization/handlers
mkdir -p "$sizes/$deep"
cd "$sizes"
git init -q -b main
numbered line 1 60 > "$deep/payment_authorization_handler_test.go"
prose="// $(numbered word 1 40 | tr '\n' ' ')PROSEEND"
printf 'package a\n\nvar name = "old"\n%s\nvar last = 1\n' "$prose" > wide.go
for f in 中文中文中文中文中文中文中文中文中文中文.txt 😀😀😀😀😀😀😀😀😀😀😀😀x.txt; do echo old > "$f"; done
git add . && git commit -qm first
git branch release/a-very-long-name-of-a-release-branch-that-somebody-typed-in-full
git checkout -qb feat
for i in 01 02 03 04 05 06 07 08 09 10 11 12 13 14 15 16 17 18 19 20; do
	git commit -q --allow-empty -m "提交$i 中文提交信息中文提交信息中文提交信息 😀😀😀 and a long subject that goes on and on"
done
{ numbered line 1 59; echo "the last line"; } > "$deep/payment_authorization_handler_test.go"
printf 'package a\n\nvar name = "中文 is wide" // tail\n%s\nvar last = 1\n' "$prose" > wide.go
for f in 中文*.txt 😀*.txt; do echo new > "$f"; done
git remote add origin https://github.com/o/r.git
cd "$root"

step "a pane of 70 columns shows the code, the file list, the scopes, the base, the keys and the end of a deep path"
start "$sizes" -config "$config"
resize 70 24
wait_for "3 PR" "uncommitted" "last turn" "commits" "Changes (4)" "▶" "? all keys" "→ expand fold" "q quit"
until_screen straight
wait_line "…" "payment_authorization_handler_test.go  +1 -1"
text b
wait_for "vs main"
text u
wait_gone "vs main"
text /payment
wait_line "▶" "handler_test.go"
keys escape
wait_gone "files 1"

step "a pane of 70 columns shows the keys of the comment box, and the place and the text of a comment on a deep file"
text "]c"
wait_for "✎" "enter save"
text "say why"
keys enter
wait_line "M …" .go "●1"
text l
wait_line "▶" ":60" "say why"
keys escape
text d
wait_gone "💬"

step "names of wide characters keep the file list straight and the line counts whole"
# A name of wide characters is cut between two of them at one width, and
# inside one of them at the next width.
counts_whole() { [ "$(printf '%s\n' "$screen" | grep -c ' +1 -1 *$')" -eq 4 ] && straight; }
text ff
for width in 60 61 91 95; do
	resize "$width" 24
	until_screen counts_whole
	wait_for "文.txt  +1 -1"
done

step "p puts the list below the code, so that a narrow pane shows a long name whole"
resize 70 24
text p
wait_line "M" "payment_authorization_handler_test.go" "+1 -1"
text ppp
until_screen straight

step "a drag over wide characters copies them whole"
find_file wide.go
wait_for "中文 is wide"
set -- $(at "中文 is wide")
mouse 0 "$1" "$2" M
mouse 32 $(($1 + 6)) "$2" M
mouse 0 $(($1 + 6)) "$2" m
wait_for copied
poll "the clipboard does not hold \"中文 is\"" file_is "$work/clip" "中文 is"

step "in a small pane, the comment box shows and saves wide characters whole"
resize 40 10
goto 3 "中文"
text c
wait_for "enter save"
text "把这个名字改成英文 😀 because the log needs it"
wait_for "needs it"
keys enter
wait_for "💬 把这个"
text y
poll "the clipboard has no whole comment" file_has "$work/clip" "wide.go:3" "把这个名字改成英文 😀 because the log needs it"
wait_gone "💬"
find_file wide.go
resize 60 8
goto 3
text c
wait_for "enter save"
text "typed low"
wait_line "│ typed low"
keys escape
wait_gone "│ typed low"

step "a long list of commits fits a pane of 60x14, and j reaches the last one"
resize 60 14
text G
wait_for "commits · 20 over main" "提交20" "enter open"
until_screen straight
text jjjjjjjjjjjjjjjjjjj
wait_line "▶" "提交01"
until_screen straight
keys escape
wait_gone "commits · 20"

step "a long branch name fits the list and the header"
resize 60 14
text B
wait_for "base branch" "release/a-very-long-name"
until_screen straight
text in-full
keys enter
wait_gone "base branch"
resize 160 24
wait_for "vs release/a-very-long-name-of-a-release-branch-that-somebody-typed-in-full ▾"
text u

step "search in a pane of 60x15 shows the results, the preview and the code"
resize 60 15
text /wide.go
wait_for "▶ wide.go" "preview · wide.go" "files 1"
until_screen straight
keys tab
wait_for "code 0"
keys ctrl+u
text "中文"
wait_line "▶" '3: var name = "中文 is wide"'
until_screen straight
keys escape
wait_gone "preview"

step "the cursor stays on its line, and long lines wrap again, while the pane resizes"
find_file wide.go
goto 5
resize 70 24
wait_cursor "var last"
wait_for PROSEEND
resize_through 20x5 300x80 61x7 1x1 140x40 45x12 33x9 200x9 80x24
wait_cursor "var last"
wait_for PROSEEND

step "the colors of changed lines and of the current file follow a light and a dark theme"
resize 100 24
find_file wide.go
theme "#ffffff" "#111111"
poll "the changed line has no light background" tinted 200 255 "is wide"
current_marked() { colors | grep -Eq "48;2;[0-9;]*m[^$(printf '\033')]*wide\.go"; }
poll "the file list does not mark the name of the current file" current_marked
theme "#101010" "#eeeeee"
poll "the changed line has no dark background" tinted 0 100 "is wide"
quit

step "NO_COLOR shows no color, and the marks still tell the lines"
start_env NO_COLOR=1 "$sizes" -config "$config"
resize 100 24
wait_for "Changes (4)"
find_file wide.go
text "]"
wait_cursor '3    ▎ var name = "old"'
wait_for '3 ▎ var name = "中文 is wide"'
text vj
wait_line "┃" '"old"'
if colors | grep -Eq '[[;][34]8;[25];|\[(3[0-7]|9[0-7])m'; then fail "NO_COLOR leaves a color"; fi
keys escape
quit

# with_box OPEN SHOWS CLOSE checks that the box from OPEN still shows SHOWS
# after many resizes. CLOSE closes it.
with_box() {
	eval "$1"
	wait_for "$2"
	resize_through 10x3 300x80 1x1 20x5 200x50 40x10 150x30
	wait_for "$2"
	eval "$3"
	wait_gone "$2"
}

step "the screen stays whole from 1x1 to 300x80, and so does each open box"
start "$repo" -config "$config"
resize 150 30
wait_for "Changes (5)"
resize_through 10x3 1x1 20x5 40x10 300x80 13x7 150x30
wait_for "Changes (5)"
with_box 'text "?"' "pick commits" 'keys escape'
with_box 'text /long' "preview · long.txt" 'keys escape'
with_box 'keys ctrl+f; text Title' "find Title" 'keys escape'
text "]"
with_box 'text c; text "typed so far"' "typed so far" 'keys escape'
comment unsent
with_box 'text q' "1 unsent comment will be lost" 'keys escape'
wait_for "💬 unsent"
discard

hostile=$work/hostile
mkdir -p "$hostile"
cd "$hostile"
git init -q -b main
long_dir=$(printf 'very_long_directory_name_%s/' 01 02 03 04 05 06 07 08 09 10)
mkdir -p "$long_dir"
echo "package main" > "${long_dir}xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx_final_file_name.go"
printf 'title\n' > "$(printf 'esc\033]0;PWNED\007title.txt')"
printf 'ctl\n' > "$(printf 'ctl\001\007\033[31mRED\033[0m.txt')"
printf 'nl\n' > "$(printf 'new\nline.txt')"
printf 'rtl\n' > "$(printf '\342\200\256evil_rtl_override_gnp.exe')"
printf 'zw\n' > "$(printf 'zero\342\200\213width\357\273\277bom.txt')"
printf 'cjk\n' > 中文中文中文中文中文中文中文中文中文中文.txt
printf 'emoji\n' > 😀😀😀😀😀😀😀😀😀😀😀😀.txt
printf 'normal\n\033[31mred\033[0m\n\033[2J\033[Hclear\n\033]0;PWNED\007title\n\007bell\010back\177del\n' > ansi.txt
git add . && git commit -qm "hostile $(printf '\033]0;PWNED\007') message"
find . -path ./.git -prune -o -type f -exec sh -c \
	'for f; do printf "added \033[35mmagenta\033[0m \033]0;PWNED\007 中😀 line\n" >> "$f"; done' _ {} +
printf 'new\n' > "$(printf 'untracked \033[7mrev\033]0;PWNED\007.txt')"
cd "$root"

step "hostile names and contents show escaped, and do not change the terminal"
start "$hostile" -config "$config"
resize 120 30
wait_for "Changes (10)" '"new\nline.txt"' 'WNED\atitle.txt"' "␛]0;PWNED␇ 中😀 line"
for _ in 1 2 3 4 5 6 7 8 9 10; do
	text f
	wait_frame
done
resize_through 40x10 10x3 300x80 120x30
! title_has PWN || fail "a file changed the title of the block"
