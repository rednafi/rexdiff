#!/bin/sh
# Section 10: the search for files and code.
. "$(dirname "$0")/lib.sh"

# start_held DIR starts rexdiff with a git that waits in ls-files while the
# file $work/hold-ls-files exists, and takes longer for a grep while
# $work/slow-grep does.
start_held() {
	mkdir -p "$work/held"
	cat > "$work/held/git" << EOF
#!/bin/sh
for a; do
	case \$a in
	ls-files) while [ -e "$work/hold-ls-files" ]; do sleep 0.05; done ;;
	grep) [ ! -e "$work/slow-grep" ] || sleep 0.3 ;;
	esac
done
exec "$(command -v git)" "\$@"
EOF
	chmod +x "$work/held/git"
	start_env "PATH=$work/held:\\$PATH" "$1" -config "$config"
}

# find_code QUERY N puts QUERY into the open code search, until it shows N
# matches. A search that finds a match after 80 ms stops there and shows
# "1+", so on a slow machine it takes more than one try. A paste starts one
# search, and typed letters start one each.
find_code() {
	last=$(($(date +%s) + wait_seconds))
	while :; do
		keys ctrl+u
		wait_for "Search files and code…"
		paste "$1"
		wait_for "› $1"
		wait_gone "code 0 "
		! shows "code $2 " || return 0
		[ "$(date +%s)" -lt "$last" ] || fail "the search for $1 does not show $2 matches"
	done
}

finds=$work/finds
mkdir -p "$finds/src/deep" "$finds/docs" "$finds/many"
cd "$finds"
git init -q -b main
for i in $(numbered "" 10 69); do echo "row $i" > "many/f$i.txt"; done
printf 'package a\n\nfunc Alpha() int {\n\treturn 1\n}\n' > src/alpha.go
numbered number 1 300 > src/numbers.txt
printf 'Mixed Case\nmixed case\nMIXED CASE\n' > src/case.txt
printf '%s\n' 'a [x] (y)' 'a.*b' '-dash $z' > src/special.txt
printf '\000\001 binaryword\n' > src/logo.dat
: > src/empty.txt
echo bye > src/gone.txt
printf '# Title\n\nfirst para\n\nsecond needle\n' > docs/guide.md
echo x > docs/日本語.txt
for f in src/main.go src/deep/main_test.go mxaxixn.go; do echo x > $f; done
echo '*.log' > .gitignore
git add . && git commit -qm one
numbered number 1 300 | sed 's/^number 150$/& changed/' > src/numbers.txt
git commit -qam two
{ numbered top 1 3; numbered number 1 300 | sed 's/^number 150$/& changed/'; } > src/numbers.txt
rm src/gone.txt
echo "sharedword untracked" > new.txt
echo "sharedword ignored" > x.log
cd "$root"

step "/ lists the files, and an empty query finds no code"
start "$finds" -config "$config"
resize 150 40
wait_for "Changes (3)" "M numbers.txt"
text /
wait_for "Search files and code…" "files 73 │ code 0" "▶ .gitignore" "preview · .gitignore" "*.log"
keys tab
wait_for "no preview"
wait_gone ".gitignore" "no matches"

step "esc closes the search and keeps the place"
keys escape
wait_gone "─ results ─"
text "f]"
wait_header src/numbers.txt
wait_cursor "top 1"
text /alpha
wait_for "▶ src/alpha.go"
keys escape
wait_gone "─ results ─"
wait_header src/numbers.txt
wait_cursor "top 1"

step "the file search is fuzzy, ignores case and puts the best match first"
text /MAIN
wait_for "files 3" "▶ src/main.go" "src/deep/main_test.go"
until_screen in_order "src/main.go" "mxaxixn.go"
keys ctrl+u
text sdpmt
wait_for "files 1 " "▶ src/deep/main_test.go"
keys ctrl+u
text 語
wait_for "files 1 " "▶ docs/日本語.txt"

step "the file search leaves out ignored and deleted files"
keys ctrl+u
text x.log
wait_for "› x.log" "files 0" "no matches"
keys ctrl+u
text gone
wait_for "› gone" "files 0" "no matches"

step "enter with no match keeps the search open, and then opens a file without changes in the Files tab, in its folder"
keys ctrl+u
text alphaz
wait_for "› alphaz" "no matches"
keys enter backspace
wait_for "▶ src/alpha.go" "func Alpha() int"
keys enter
wait_header src/alpha.go
wait_for "Files (74)" "▾ src/"
wait_cursor "package a"

step "from the Files tab, a changed file opens in the Changes tab"
text /numbers
wait_for "▶ src/numbers.txt"
keys enter
wait_for "Changes (3)" "⋯ 297 unmodified lines"
wait_header src/numbers.txt

step "a code match opens at its code when a commit is picked, and takes the focus"
text G
wait_for "commits · last 50"
keys enter
wait_for "Changes (1)" "number 150 changed"
keys tab
text /
keys tab
text "number 151"
wait_for "▶   154: number 151"
keys enter
wait_gone "─ results ─"
wait_cursor "number 151"
text j
wait_cursor "number 152"
text u
wait_for "Changes (3)"

step "/ works on the PR tab too"
text 3
wait_for "no git remote"
text /
keys tab
text needle
wait_for "code 1" "▶     5: second needle"
keys enter
wait_header docs/guide.md
wait_cursor "second needle"

step "an empty query lists the last picks first"
text /
wait_for "▶ docs/guide.md"
until_screen in_order "  src/numbers.txt" "  src/alpha.go"
until_screen in_order "  src/alpha.go" "  .gitignore"

step "the next search finds a file that is new"
keys escape
noticed write_file "$finds/src/later.txt" x
wait_for later.txt
text /later
wait_for "▶ src/later.txt"
rm "$finds/src/later.txt"
keys escape
wait_gone later.txt
text /

step "arrows, ctrl+n and ctrl+p pick a match, letters type"
keys tab
find_code row 60
wait_for "▶     1: row 10" "preview · many/f10.txt"
# The rows with the file names cannot have the cursor.
keys down
wait_for "▶     1: row 11" "preview · many/f11.txt"
keys ctrl+n
wait_for "▶     1: row 12"
keys up ctrl+p
wait_for "▶     1: row 10"
text jk
wait_for "› rowjk" "code 0"

step "tab goes back to the files and keeps the query, and an empty query clears the code matches"
find_code case 3
wait_for "▶     1: Mixed Case"
keys tab
wait_for "› case" "▶ src/case.txt"
keys tab
wait_for "▶     1: Mixed Case"
keys ctrl+u
wait_for "Search files and code…" "code 0"
wait_gone "Mixed Case" "no matches"

step "the code search ignores case until the query has a capital"
find_code mixed 3
wait_for "1: Mixed Case" "2: mixed case" "3: MIXED CASE"
keys ctrl+u
text Mixed
wait_for "code 1" "1: Mixed Case"
wait_gone "2: mixed case"

step "the code search takes special characters as they are"
for want in '[x] (y)|1: a [x] (y)' '.*|2: a.*b' '-dash $z|3: -dash $z'; do
	keys ctrl+u
	paste "${want%%|*}\n" # the new line does not count
	wait_for "› ${want%%|*}" "code 1" "▶     ${want#*|}"
done

step "the code search finds untracked files, not ignored or binary ones"
keys ctrl+u
text sharedword
wait_for "code 1" "new.txt" "▶     1: sharedword untracked"
lacks x.log || fail "the search shows an ignored file"
keys ctrl+u
text word
wait_for "› word" "code 1"
lacks logo.dat || fail "the search shows a binary file"
keys enter
wait_header new.txt
wait_cursor "sharedword untracked"

step "the query takes pasted text and edits at its cursor"
text /al
paste "pha\n"
wait_for "› alpha" "▶ src/alpha.go"
keys home
text sr
paste c/
wait_for "› src/alpha" "▶ src/alpha.go"

step "the preview says why it shows no text"
keys end ctrl+u
text logo
wait_for "▶ src/logo.dat" "binary file"
keys ctrl+u
text empty
wait_for "▶ src/empty.txt" "no preview"

step "page down, page up and the wheel scroll the preview, which centers and marks a code match"
keys ctrl+u
text numbers
wait_for "preview · src/numbers.txt" "top 1" "number 1"
keys pagedown
wait_for "number 20"
wait_gone "top 1"
keys pageup
wait_for "top 1"
wheel 65 "top 3" 4
wait_gone "top 1"
wait_for "▶ src/numbers.txt" "number 20"
keys enter
wait_header src/numbers.txt
wait_cursor "@@ -1,3 +1,6 @@"
text /
keys tab
text "number 200"
wait_for "▶   203: number 200" "▶  203  number 200" "202  number 199" "204  number 201"

step "page down skips no line in a short preview"
keys tab ctrl+u
resize 150 26
text numbers
wait_for "preview · src/numbers.txt" "10  number 7"
lacks "number 8" || fail "the preview shows more than the step needs"
keys pagedown
wait_gone "10  number 7"
wait_for "number 8"
resize 150 40
keys tab

step "a code match behind a tab, or far to the right, shows as code"
{ printf 'key\tthe value\n'; printf '%300s' '' | tr ' ' w; echo ' the far end'; } > "$finds/table.txt"
find_code "the value" 1
wait_for "▶     1: key" "preview · table.txt"
find_code "the far" 1
wait_line "▶" www "the far end"
rm "$finds/table.txt"

step "a long list scrolls with the cursor and stops at 200 matches"
find_code number 200+
wait_for "▶     4: number 1"
i=0
down=""
while [ $i -lt 205 ]; do down="$down down" i=$((i + 1)); done
keys $down
wait_for "▶   203: number 200" "▶  203  number 200"
keys up
wait_for "▶   202: number 199"

step "a tall screen says that there are more than 50 files"
keys tab ctrl+u
text many/
wait_for "files 60" "▶ many/f10.txt"
resize 150 120
wait_for "many/f59.txt" "… more"
lacks many/f60.txt || fail "the list shows more than 50 files"
resize 150 40
wait_gone "… more"

step "the wheel moves the pick, a click picks and a second click opens"
keys tab
find_code row 60
wait_for "▶     1: row 10"
wheel 65 "1: row 11" 1
wait_for "▶     1: row 11"
click "many/f13.txt" # a heading, so nothing changes
click "1: row 14"
wait_for "▶     1: row 14" "preview · many/f14.txt"
click "1: row 14"
wait_header many/f14.txt
wait_gone "─ results ─"

step "a click outside closes the search"
text /alpha
wait_for "▶ src/alpha.go"
mouse 0 2 1 M
mouse 0 2 1 m
wait_gone "─ results ─"
wait_header many/f14.txt
quit

step "a search typed while the changes load shows after the load"
touch "$work/hold-ls-files"
start_held "$finds"
resize 150 40
wait_for "loading changes…"
text /alpha
rm "$work/hold-ls-files"
wait_for "› alpha" "▶ src/alpha.go"
keys enter
wait_header src/alpha.go

step "while git still searches, nothing says that there is no match, and Enter waits for it"
text /
keys tab
find_code "number 2" 111
touch "$work/slow-grep"
printf '99\r' | rex send -s "$session" -b "$block"
in_code() { header src/numbers.txt && on_line "▶" "number 299"; }
says_no_matches() { shows "no matches"; }
watch in_code says_no_matches
quit
