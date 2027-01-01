#!/bin/sh
# Section 3: Markdown as rendered text.
. "$(dirname "$0")/lib.sh"

md=$work/md
mkdir "$md"
cd "$md"
git init -q -b main
git remote add origin https://github.com/o/r.git
link=https://example.com/$(printf '%100s' '' | tr ' ' a)/last
cat > doc.md << EOF
# Guide

## Setup

Old paragraph.

Kept.

A paragraph to remove.

- one
- two

| Name | Value |
|------|-------|
| a    | 1     |

\`\`\`go
func main() {
	run("hi")
}
\`\`\`

> A quote.

See [the docs](https://example.com/docs) and [ref].

[ref]: $link

<!-- c -->

Words at the start, $(numbered word 1 5 | tr '\n' ' ')and words at the end.
EOF
printf 'package a\n\nvar x = 1\n' > a.go
echo '# Gone' > gone.md
echo '<!-- one -->' > hidden.md
printf '# Same\n\nText *here*.\n' > same.markdown
{ printf '# Paragraphs\n\nold\n'; numbered '\nPara' 1 60; } > para.md
git add . && git commit -qm first
sed -e 's/^Old/New **bold**/' -e '/^A paragraph/,/^$/d' -e 's/two/two changed/' \
	-e 's/| 1 /| 22/' -e 's/"hi"/"bye"/' -e 's/<!-- c/<!-- d/' doc.md > "$work/doc.md"
mv "$work/doc.md" doc.md
printf 'package a\n\nvar x = 2\n' > a.go
rm gone.md
echo '<!-- two -->' > hidden.md
printf '# Next\n\n- new item\n\n````md\n```go\nx := 1\n\n*in the code*\n```\n````\n' > next.md
{ printf '# Paragraphs\n\nnew\n'; numbered '\nPara' 1 60; } > para.md
cd "$root"

step "m on a file with nothing to render says why"
start "$md" -config "$config"
resize 120 45
wait_header a.go
text m
wait_for "no Markdown to render here" "var x = 2"
text ff
wait_header gone.md
text d # its message replaces the one of m
wait_for "no comment here"
text m
wait_for "no Markdown to render here" "# Gone"
text f
wait_header hidden.md
text m
wait_for "nothing here renders" "<!-- two -->"
text 3
wait_for "Add b #7"
text m
wait_for "no Markdown to render here"
text 1

step "m renders headings, lists, tables, code and quotes"
text FF
wait_header doc.md
text m
wait_for "• one" "run(\"bye\")" "│ A quote."
wait_line " Name " "│ Value"
wait_gone "# Guide" "|---" '```' "> A quote"

step "] stops at each changed block of rendered Markdown"
wait_gone "▎   Guide" "▎ ## Setup" "▎ See the docs"
for change in "▎ New bold paragraph." "▎ − 1 line removed" "▎ • one" "▎  Name" \
	"▎   func main() {" "▎ ⚠ 1 changed line doesn't render · m to see"; do
	text "]"
	wait_cursor "$change"
done
text "["
wait_cursor "▎   func main() {"

step "a click on the name of a link, or on a wrapped link, opens it"
click "the docs"
poll "the link does not open from its name" file_has "$work/opened" "https://example.com/docs"
click "/last"
poll "the wrapped link does not open whole" file_has "$work/opened" "$link"

step "a drag over rendered Markdown copies the text without the change bar"
rm -f "$work/clip"
drag "• one" "two changed"
poll "the clipboard does not hold the list" file_has "$work/clip" "• one" "• t"
! grep -q "▎" "$work/clip" || fail "the clipboard holds the change bar: $(cat "$work/clip")"

step ": and a code search go to the rendered block, and e opens its first line"
goto 14 "Name"
text /
keys tab
text '"bye"'
wait_for "code 1"
keys enter
wait_cursor "func main() {"
text e
poll "the editor does not open the first line of the code block" file_has "$work/edited" "$md/doc.md:16"

step "ctrl+f finds the rendered text, not the source"
keys ctrl+f
text "new bold"
keys enter
wait_cursor "New bold paragraph."
keys escape
wait_gone "find new bold"
keys ctrl+f
text "**bold"
wait_for "no matches"
keys escape
wait_gone "find **bold"

step "a comment on removed lines in rendered Markdown sends those lines"
goto 7 "Kept."
text j
wait_cursor "− 1 line removed"
comment "why remove this"
text y
wait_gone "💬"
poll "the review does not have the removed line" file_has "$work/clip" "doc.md:9 (removed)" "-A paragraph to remove."
! file_has "$work/clip" "Kept." || fail "the review has the paragraph above"

step "a comment on rendered Markdown covers its block, or its item of a list"
goto 10 "• two changed"
comment "on the item"
text l
wait_for "doc.md:10  on the item"
keys escape
wait_gone "Comments (1)"
text y
wait_gone "💬"
poll "the review lacks a line of the block" file_has "$work/clip" "doc.md:10" "+- two changed"
! file_has "$work/clip" "- one" || fail "the review has the item above: $(cat "$work/clip")"

step "v on rendered Markdown takes in the lines removed between the blocks"
goto 7 "Kept."
text vjj
wait_cursor "• one"
wait_line "┃" "− 1 line removed"
comment "on both"
text y
wait_gone "💬"
poll "the review lacks the removed line" file_has "$work/clip" "doc.md:7-9" "-A paragraph to remove." " - one"

step "rendered Markdown wraps again when the block resizes, and find reads over the wrap"
goto '$'
wait_cursor "Words at the start" "words at the end."
resize 80 45
until_screen eval 'on_line "▶" "Words at the start" && ! on_line "Words at the start" "at the end."'
keys ctrl+f
paste "start, word 1 word 2 word 3 word 4 word 5 and words at the end."
keys enter
wait_line "find" "word 5 and words at the end." "1/1"
keys escape
resize 220 45
wait_cursor "Words at the start" "words at the end."

step "| and w do nothing on rendered Markdown, and the split comes back after m"
text m
wait_for "# Guide"
text "|"
wait_line "Old paragraph." "New **bold** paragraph."
text m
wait_for "• one"
text "|"
wait_for "no two sides to show here"
text w
wait_for "no code to wrap here"
text m
wait_line "Old paragraph." "New **bold** paragraph."
text "|m"
wait_for "• one"
resize 120 45

step "m stays on for the next Markdown file and in Files"
text F
wait_header a.go
wait_for "var x = 1" "var x = 2"
text ffff
wait_header next.md
wait_for "• new item" "*in the code*" # a fence of four signs holds one of three
text F
wait_header hidden.md
wait_for "1 changed line doesn't render · m to see"
text m
wait_for "<!-- two -->"
text fm
wait_header next.md
wait_for "• new item"
text 2
click same.markdown
wait_for "Text here."
wait_gone "# Same"
text m
wait_for "# Same" "Text *here*."
text 1
wait_for "- new item"

step "m keeps the line of the cursor, also in an unchanged part"
text fm
wait_header para.md
wait_for "Para 1"
goto 83 "Para 40"
text m
wait_cursor "83" "Para 40"
text m
wait_cursor "  Para 40"
quit

md_big=$work/md-big
mkdir "$md_big"
cd "$md_big"
git init -q -b main
git commit -q --allow-empty -m first
awk 'BEGIN { print "# Big\n"; for (i = 0; i < 20000; i++) print "Some *text* in a paragraph.\n" }' > big.md
{
	printf '# Blocks\n\n> > > > > > > > > > > > > deep\n\nBetween *them*.\n\n| a | b |\n|---|---|\n'
	awk 'BEGIN { for (i = 0; i < 7000; i++) print "| *x* | y |" }'
	printf '\nAfter *them*.\n'
} > blocks.md
cd "$root"

step "a Markdown file over 512 KB shows as source with a note"
start "$md_big" -config '{"markdown_view": "rendered"}'
resize 120 30
wait_line "big.md" "markdown too large to render"
wait_for "# Big" "Some *text* in a paragraph."

step "markdown_view = rendered renders without m, and a block over a limit shows as source"
text f
wait_header blocks.md
wait_for "block nested too deeply to render · source below" "> > > deep" "Between them." \
	"block too large to render · source below" "| *x* | y |"
wait_gone "# Blocks" "markdown too large"
goto '$' "After them."
text m
wait_cursor "After *them*."
quit
