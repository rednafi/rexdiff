#!/bin/sh
. "$(dirname "$0")/../lib.sh"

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

# N11-3: a stacked list without room is off the screen, and tab still focuses it.
step "tab does not move the focus to a list that does not show"
start "$nav" -config '{"file_list": "bottom"}'
resize 120 6
wait_cursor "@@"
keys tab
text j
wait_cursor "old of leaf.txt"
quit
