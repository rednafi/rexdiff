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

start "$moves" -config "$config"
resize 130 16
wait_for "Changes (41)"
wait_header dir/one.txt

# N4: a change of the file mode shows as +0 -0 and "no change to the content".
# Nothing says that the mode changed.
step "a change of the file mode shows the new mode"
click "M mode.sh"
wait_header mode.sh
wait_for 100755

quit
rm -rf "$moves"
