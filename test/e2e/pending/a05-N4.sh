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

# N4: the go to line box drops a pasted path:line without a word, although a
# compiler and a review of rexdiff print places in this form.
step ": takes the line number of a pasted path:line"
start "$reading" -config "$config"
resize 120 24
text :
paste "a.txt:33"
wait_line "│ › 33 "
keys enter
wait_cursor "line 33"
quit
