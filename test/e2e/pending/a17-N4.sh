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

# N4. A match far to the right of a long line shows nowhere: not in the
# results, not in the preview, and without wrap not after Enter.
step "a code match far to the right shows"
start "$repo" -config "$config"
resize 150 40
wait_for "Changes (5)"
text w
text /
keys tab
text "needle changed"
wait_for "code 1" "preview · wide.txt"
until_screen on_line "▶" "www" "needle changed"
keys enter
wait_header wide.txt
wait_for "needle changed"
quit
