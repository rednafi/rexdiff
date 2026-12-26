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

# N11-5: ansi.Wrap adds empty rows in a run of dashes longer than two rows.
step "a long line of dashes wraps without empty rows"
dashes=$work/dashes
mkdir -p "$dashes"
cd "$dashes"
git init -q -b main
git commit -q --allow-empty -m first
printf '+%250s+end\n' '' | tr ' ' - > table.txt
cd "$root"
start "$dashes" -config "$config"
resize 100 24
wait_for "+end"
no_gap() { printf '%s\n' "$screen" | grep -A 1 '1 ▎ +---' | tail -n 1 | grep -q -e '---'; }
until_screen no_gap
quit
