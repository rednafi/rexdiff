#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# settle waits for two watcher checks. The first one starts to watch a folder
# or a file that just opened.
settle() {
	checks=$(grep -c "msg=watch" "$work/log")
	poll "the watcher does not run" eval '[ "$(grep -c "msg=watch" "$work/log")" -ge $((checks + 2)) ]'
}

odd=$work/odd
mkdir -p "$odd/out/sub"
cd "$odd"
git init -q -b main
echo out/ > .gitignore
echo log > out/build.log
echo object > out/sub/a.o
echo object > out/sub/b.o
echo a > a.txt
numbered l 1 50001 > huge.txt
git add . && git commit -qm first
cd "$root"
start "$odd" -config "$config"
resize 150 30
text 2
click_row "▸ out/"
click_row "▸ sub/"

# N3: if an ignored folder closes, the file that you read in it goes away, and
# another file shows. In a folder of the repository it stays.
step "the open file stays if its ignored folder closes"
open_file a.o out/sub/a.o
settle
click_row "▾ sub/"
until_screen unlisted a.o
settle
settle
wait_header out/sub/a.o
