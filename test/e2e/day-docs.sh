#!/bin/sh
# Docs and code in one review, with the Markdown rendered and as source, while
# the agent goes on writing.
. "$(dirname "$0")/lib-day.sh"
change a.go 20 "// a new twenty"
guide() { echo "# Guide"; echo; numbered "- item" 1 30; echo; echo "The last words."; }
guide | replace doc.md

step "the cursor and a comment stay on their item in both views"
open "$repo"
text f
wait_header doc.md
text m
wait_for "• item 5"
goto 20 "• item 18"
comment "check this item"
text m
wait_cursor "- item 18"
wait_for "💬 check this item"
text m
wait_cursor "• item 18"

step "both stay there when the agent writes above them"
{ echo "New first words."; echo; guide; } | replace doc.md
wait_for "New first words." "💬 check this item"
wait_cursor "• item 18"
wait_gone stale

step "find goes to a word in both views"
keys ctrl+f
text "last words"
keys enter
wait_cursor "The last words."
keys escape
text m
wait_cursor "The last words."

step "side by side shows the source of the docs, and then the code"
resize 220 30
text "|"
wait_line "- one" "The last words."
wait_for "💬 check this item"
text F
wait_header a.go
wait_line "// a 20" "// a new twenty"
goto 20
comment "code too"

step "the review has the docs and the code, each with its line of now"
text s
wait_for "sent 2 comments to agent"
got agent "doc.md:22" "+- item 18" "check this item" "a.go:20" "+// a new twenty" "code too"
quit
