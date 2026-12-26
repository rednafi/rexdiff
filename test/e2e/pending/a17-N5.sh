#!/bin/sh
. "$(dirname "$0")/../lib.sh"

finds=$work/finds
mkdir -p "$finds/src/deep" "$finds/docs" "$finds/many"
cd "$finds"
git init -q -b main
for i in $(numbered "" 10 69); do echo "row $i" > "many/f$i.txt"; done
printf 'package a\n\nfunc Alpha() int {\n\treturn 1\n}\n' > src/alpha.go
numbered number 1 300 > src/numbers.txt
printf 'Mixed Case\nmixed case\nMIXED CASE\n' > src/case.txt
printf '%s\n' 'a [x] (y)' 'a.*b' '-dash $z' > src/special.txt
printf '\000\001 binaryword\n' > src/logo.dat
: > src/empty.txt
echo bye > src/gone.txt
printf '# Title\n\nfirst para\n\nsecond needle\n' > docs/guide.md
echo x > docs/日本語.txt
for f in src/main.go src/deep/main_test.go mxaxixn.go; do echo x > $f; done
echo '*.log' > .gitignore
git add . && git commit -qm one
numbered number 1 300 | sed 's/^number 150$/& changed/' > src/numbers.txt
git commit -qam two
{ numbered top 1 3; numbered number 1 300 | sed 's/^number 150$/& changed/'; } > src/numbers.txt
rm src/gone.txt
echo "sharedword untracked" > new.txt
echo "sharedword ignored" > x.log
cd "$root"

# N5. After a pick, the focus stays in the file list, so j leaves the file.
step "after a pick, the keys move in the code"
start "$finds" -config "$config"
resize 150 40
wait_for "Changes (3)"
keys tab
text /
keys tab
text "number 200"
wait_for "▶   203: number 200"
keys enter
wait_header src/numbers.txt
wait_cursor "number 200"
text j
wait_cursor "number 201"
quit
