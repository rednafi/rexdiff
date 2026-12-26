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

# N2: find turns a pasted tab into a space, so code copied with its indent
# has no match.
step "find finds pasted code that starts with a tab"
start "$reading" -config "$config"
resize 120 24
text ff
wait_header c.go
keys ctrl+f
paste "$(printf '\treturn 1')"
keys enter
wait_cursor "return 1"
quit
