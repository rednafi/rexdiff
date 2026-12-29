#!/bin/sh
# The agent edits all the time while the user reads.
. "$(dirname "$0")/lib-day.sh"
change a.go 20 "// a new twenty"
change b.go 35 "// b new line"

step "the cursor stays on its code while the agent writes 15 times"
open "$repo"
text f
wait_header b.go
text "]j"
wait_cursor "// b new line"
i=1
while [ $i -le 15 ]; do
	insert b.go 1 "// edit $i,"
	insert a.go 1 "// edit $i,"
	noticed touch "$repo/n$i.txt"
	i=$((i + 1))
done
wait_for "Changes (17)" "+16 -1"
wait_header b.go
wait_cursor "// b new line"

step "a selection stays on its code, and the review has its lines of now"
text vj
wait_cursor "// b 36"
insert b.go 3 "// edit 16,"
wait_for "+19 -1"
wait_cursor "// b 36"
comment "two lines"
text s
wait_for "sent 1 comment to agent"
got agent "b.go:53-54" "+// b new line" " // b 36" "two lines"

step "side by side, the cursor stays too, and e opens the line of now"
resize 220 30
text "|"
wait_line "▶" "// b 36"
insert b.go 2 "// edit 17,"
wait_for "+21 -1"
wait_line "▶" "// b 36"
text e
poll "the editor does not open the line of now" file_has "$work/edited" "$repo/b.go:56"
text "|"
resize 150 30

step "a list and the help stay open over a reload"
text "?"
wait_for "pick commits"
echo x > "$repo/z.txt"
wait_for "Changes (18)" "pick commits"
keys escape
text /
wait_for "files 20"
echo y > "$repo/zz.txt"
wait_for "files 21"
keys escape
quit
