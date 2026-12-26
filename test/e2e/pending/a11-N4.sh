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

# N11-4: the indent of 11 directories takes the room of the name.
step "a file deep in directories shows its name in the list"
tall=$work/tall
mkdir -p "$tall"
cd "$tall"
git init -q -b main
dir=.
for i in 01 02 03 04 05 06 07 08 09 10 11 12; do
	dir=$dir/d$i
	mkdir "$dir"
	echo old > "$dir/file$i.txt"
done
git add . && git commit -qm first
find . -name "file*" -exec sh -c 'for f; do echo new > "$f"; done' _ {} +
cd "$root"
start "$tall" -config "$config"
resize 110 30
wait_line "M " "11.txt"
quit
