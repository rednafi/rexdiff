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

# N1: find in rendered Markdown looks at one screen line at a time, so it does
# not find words that the wrap puts on two lines.
step "find in rendered Markdown finds words across a wrapped line"
start "$reading" -config "$config"
resize 120 24
text FFF
text fff
wait_header d.md
text m
wait_gone "# Doc"
wait_for "word1 "
# the last word of the first line, and the first word of the next one
first=$(printf '%s\n' "$screen" | grep -n 'word1 ' | cut -d: -f1)
last=$(printf '%s\n' "$screen" | sed -n "${first}p" | grep -o 'word[0-9]*' | tail -n 1)
next=$(printf '%s\n' "$screen" | sed -n "$((first + 1))p" | grep -o 'word[0-9]*' | head -n 1)
keys ctrl+f
text "$last $next"
keys enter
wait_line "find $last $next" "1/1"
quit
