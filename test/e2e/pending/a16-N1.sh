#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# settle waits for two watcher checks. The first one starts to watch a folder
# or a file that just opened.
settle() {
	checks=$(grep -c "msg=watch" "$work/log")
	poll "the watcher does not run" eval '[ "$(grep -c "msg=watch" "$work/log")" -ge $((checks + 2)) ]'
}

folders=$work/folders
mkdir -p "$folders/bin" "$folders/src" "$folders/nested"
git init -q -b main "$folders"
cd "$folders"
mkdir -p .git/info
echo bin/ > .git/info/exclude
echo object > bin/a.o
echo a > src/a.txt
echo b > src/b.txt
git add . && git commit -qm first
git init -q -b main nested
(cd nested && echo inner > inner.txt && git add . && git commit -qm inner)
cd "$root"
start "$folders" -config "$config"
resize 150 30
text 2
wait_for "▸ bin/" "▸ nested/" "▸ src/"

# N1: with no file at the top, Files opens on an ignored folder as if it were
# a file, and says "could not read this file".
step "Files does not open a folder as a file"
settle
until_screen lacks "could not read this file"
