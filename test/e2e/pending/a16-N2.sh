#!/bin/sh
. "$(dirname "$0")/../lib.sh"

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

# N2: an untracked nested repository, such as a worktree of an agent, opens as
# an empty folder.
step "a nested repository opens and shows its files"
click_row "▸ nested/"
until_screen listed "▾ nested/"
until_screen listed inner.txt
quit
