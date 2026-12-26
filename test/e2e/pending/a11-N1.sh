#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# nav_at PLACE checks where the file list is.
nav_at() {
	shows "Changes (7)" || return 1
	x=$(column "Changes (7)") y=$(line_of "Changes (7)")
	case $1 in
	bottom) [ "$y" -gt $((rows / 2)) ] ;;
	left) [ "$y" -eq 2 ] && [ "$x" -le 3 ] && on_line "Changes (7)" "│" ;;
	top) [ "$y" -eq 2 ] && [ "$x" -le 3 ] && ! on_line "Changes (7)" "│" ;;
	right) [ "$y" -eq 2 ] && [ "$x" -gt $((cols / 2)) ] ;;
	esac
}

# rule_at LINE checks where the line above or below a stacked list is.
rule_at() { shows "────" && [ "$(line_of "────")" -eq "$1" ]; }

nav=$work/nav
mkdir -p "$nav/deep/one/two" "$nav/src/lone" "$nav/calm"
cd "$nav"
git init -q -b main
long_name=a_name_that_is_too_long_for_the_list.txt
# write WORD FILE...
write() {
	word=$1
	shift
	for f; do { echo "$word of ${f##*/}"; numbered row 1 30; } > "$f"; done
}
set -- a.txt deep/one/two/leaf.txt deep/one/two/twig.txt deep/one/other.txt src/lone/$long_name
write old "$@" calm/x.txt calm/y.txt
echo bye > gone.txt
printf '%200s oldend\n' '' | tr ' ' w >> a.txt
git add . && git commit -qm first
write new "$@"
echo hello > new.txt
printf '%200s newend\n' '' | tr ' ' w >> a.txt
rm gone.txt
git remote add origin https://github.com/o/r.git
cd "$root"

# N11-1: the line above or below a stacked list does not take a drag.
step "a drag on the line above a list below the code resizes it"
start "$nav" -config '{"file_list": "bottom"}'
resize 120 24
until_screen nav_at bottom
y=$(line_of "────")
mouse 0 10 "$y" M
mouse 32 10 $((y - 4)) M
mouse 0 10 $((y - 4)) m
until_screen rule_at $((y - 4))
quit
