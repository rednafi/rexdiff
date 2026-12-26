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

# N8. A code match with a tab inside shows as a quoted Go string, with the
# line number inside the quotes.
step "a code match with a tab shows as code"
printf 'key\tvalue\n' > "$finds/table.txt"
start "$finds" -config "$config"
resize 150 40
wait_for "Changes (4)"
text /
keys tab
text value
wait_for "code 1" "preview · table.txt"
wait_for "▶     1: key"
keys escape
quit
rm "$finds/table.txt"
