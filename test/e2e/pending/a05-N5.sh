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

# N5: find counts lines and scrolls to the first match of a line only, so it
# never shows a second match further to the right on a cut line.
step "find goes to the second match on a cut line"
start "$reading" -config "$config"
resize 120 24
text f
wait_header b.txt
text w
wait_gone "needle END"
keys ctrl+f
text needle
keys enter
wait_cursor "needle www"
keys enter
wait_for "needle END"
quit
