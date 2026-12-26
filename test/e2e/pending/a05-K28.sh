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

# K28: the sideways scroll has no end. The end of the longest line must stay on
# the screen.
step "the sideways scroll stops at the end of the longest line"
start "$reading" -config "$config"
resize 120 24
text f
wait_header b.txt
text w
wait_gone "needle END"
wheel 67 "b.txt  +2 -0" 60
text j # the cursor moves after rexdiff read all the wheel events
wait_cursor "    1 ▎"
wait_for "needle END"
quit
