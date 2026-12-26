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

# N4: a new file in an open ignored folder never shows if it comes within a
# second after you open a file.
step "a new file in an ignored folder shows, also right after a click"
for i in 1 2 3 4; do
	if [ $((i % 2)) = 1 ]; then name=a.txt; else name=.gitignore; fi
	settle
	click_row "$name"
	echo new > "$odd/out/new$i.log"
	until_screen listed "new$i.log"
done
