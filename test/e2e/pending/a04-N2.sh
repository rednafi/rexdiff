#!/bin/sh
. "$(dirname "$0")/../lib.sh"

moves=$work/moves
mkdir -p "$moves/dir"
cd "$moves"
git init -q -b main
echo a > a.txt
echo one > dir/one.txt
echo two > dir/two.txt
echo ok > mode.sh
echo z > z.txt
git add . && git commit -qm first
echo A > a.txt
echo ONE > dir/one.txt
echo TWO > dir/two.txt
echo Z > z.txt
chmod +x mode.sh
for i in 1 2 3 4 5 6 7 8 9; do
	for j in 0 1 2 3; do echo new > "n$i$j.txt"; done
done
cd "$root"

# wait_list TEXT waits until the file list has the focus, with its cursor on
# the row TEXT.
wait_list() { wait_line "│▎$1"; }

start "$moves" -config "$config"
resize 130 16
wait_for "Changes (41)"
wait_header dir/one.txt

# N2: with the focus in the file list, PageUp, PageDown, ctrl+u and ctrl+d
# move the code, but j, k, the arrows, Home and End move the list.
step "the page keys move in the file list when it has the focus"
keys tab home
wait_list "▾ dir/"
keys pagedown
wait_gone "▾ dir/"
keys pageup
wait_list "▾ dir/"
