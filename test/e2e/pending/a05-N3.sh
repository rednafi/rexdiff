#!/bin/sh
. "$(dirname "$0")/../lib.sh"

reading=$work/reading-bugs
mkdir -p "$reading"
cd "$reading"
git init -q -b main
numbered line 1 80 > a.txt
git add . && git commit -qm first
{ echo top; numbered line 2 79; echo last; } > a.txt
printf 'needle %s needle END\nz\n' "$(printf '%300s' '' | tr ' ' w)" > b.txt
printf 'if x {\n\treturn 1\n}\n' > c.go
{ echo "# Doc" && echo && numbered word 1 40 | tr -d ' ' | tr '\n' ' '; } > d.md
cd "$root"

# N3: the footer offers "← collapse fold" on a fold with a comment, but the key
# does nothing and says nothing. It must close the fold or say why not.
step "the left arrow key on an opened fold with a comment gives an answer"
start "$reading" -config "$config"
resize 120 24
goto 30
comment "in the fold"
wait_for "← collapse fold"
keys left
wait_gone "← collapse fold"
until_screen eval 'shows "unmodified lines" || shows "keeps the fold open"'
quit
