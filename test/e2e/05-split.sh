#!/bin/sh
# Section 5: both sides, and the place and the size of the file list.
. "$(dirname "$0")/lib.sh"

# nav_at PLACE checks where the file list is.
nav_at() {
	shows "Changes (7)" || return 1
	x=$(column "Changes (7)") y=$(line_of "Changes (7)")
	case $1 in
	bottom) [ "$y" -gt $((rows / 2)) ] ;;
	left) [ "$y" -eq 2 ] && [ "$x" -le 3 ] && on_line "Changes (7)" "│" ;;
	top) [ "$y" -eq 2 ] && [ "$x" -le 3 ] && ! on_line "Changes (7)" "│" ;;
	right) [ "$y" -eq 2 ] && [ "$x" -gt $((cols / 2)) ] ;;
	esac
}

# wait_split and wait_unified wait for one of the two layouts of a.txt.
wait_split() { wait_line "old of a.txt" "new of a.txt"; }
wait_unified() { until_screen eval 'shows "old of a.txt" "new of a.txt" && ! on_line "old of a.txt" "new of a.txt"'; }

# line_x prints the column of the line beside the file list, and line_at N
# checks it. The third line of the screen has no other │ before it.
line_x() { printf '%s\n' "$screen" | sed -n 3p | jq -Rr 'split("│") | first | length + 1'; }
line_at() { [ "$(line_x)" -eq "$1" ]; }

# drag_line COLUMN drags that line.
drag_line() {
	set -- "$1" "$(line_x)"
	mouse 0 "$2" 3 M
	mouse 32 "$1" 3 M
	mouse 0 "$1" 3 m
}

# rule_at LINE checks where the line above or below a stacked list is.
rule_at() { shows "────" && [ "$(line_of "────")" -eq "$1" ]; }

nav=$work/nav
mkdir -p "$nav/deep/one/two" "$nav/src/lone" "$nav/calm"
cd "$nav"
git init -q -b main
long_name=a_name_that_is_too_long_for_the_list.txt
# write WORD FILE...
write() {
	word=$1
	shift
	for f; do { echo "$word of ${f##*/}"; numbered row 1 30; } > "$f"; done
}
set -- a.txt deep/one/two/leaf.txt deep/one/two/twig.txt deep/one/other.txt src/lone/$long_name
write old "$@" calm/x.txt calm/y.txt
echo bye > gone.txt
printf '%200s oldend\n' '' | tr ' ' w >> a.txt
git add . && git commit -qm first
write new "$@"
echo hello > new.txt
printf '%200s newend\n' '' | tr ' ' w >> a.txt
rm gone.txt
git remote add origin https://github.com/o/r.git
cd "$root"

step "| needs 135 columns for the code, z makes room, and the split comes back when the block grows"
start "$nav" -config "$config"
resize 135 24
wait_for "Changes (7)"
text z
wait_gone "Changes (7)"
text /a.txt
wait_for "▶ a.txt"
keys enter
wait_header a.txt
text "|"
wait_for "too narrow for split"
wait_unified
resize 136 24
text "|"
wait_split
wait_for "| top to bottom"
text z
wait_for "Changes (7)"
wait_gone "| top to bottom" "| side by side" # it does not fit
wait_unified
text z
wait_split
resize 135 24
wait_unified
resize 176 24
wait_split
text z
wait_for "Changes (7)"
wait_split

step "the split follows the width and the place of the file list"
text "<"
wait_unified
text ">"
wait_split
resize 160 24
wait_unified
for place in bottom left top right; do
	text p
	until_screen nav_at "$place"
	case $place in
	bottom | top) wait_split ;;
	*) wait_unified ;;
	esac
done
text p
wait_split

step "without wrap, both sides scroll"
goto '$'
wait_for oldend newend
text w
wait_gone oldend newend
wheel 67 "a.txt  +2 -2" 25
wait_line oldend newend
text w
wait_line "wrap on"
goto 0
wait_split

step "| says so if a file has no two sides"
text f
wait_for bye
text "|"
wait_for "no two sides to show here"
text F
wait_split
text "|"
wait_unified

step "the file list cuts long names from the left"
text ppp
until_screen nav_at right
resize 100 24
wait_for "▾ deep/one/" "▾ two/" "M …" "for_the_list.txt +1 -1"
wait_gone "src/lone"
resize 300 24
text "<<<<"
wait_line "M src/lone/$long_name" "+1 -1"
text ">>>>"

step "a drag on the line of a list on the left stops at a limit"
text pp
resize 100 24
until_screen nav_at left
drag_line 40
until_screen line_at 40
drag_line 99
until_screen line_at 62
drag_line 1
until_screen line_at 17

step "< and > change the height of a list above or below the code"
text p
until_screen nav_at top
until_screen rule_at 6
text "<<<<<<<<<"
until_screen rule_at 12
text ">>>>>>>>>>>>"
until_screen rule_at 4
text "<<"
until_screen rule_at 6
text pp
until_screen nav_at bottom
until_screen rule_at 19
text "<"
until_screen rule_at 18
text ">"
until_screen rule_at 19

step "a drag on the line of a list above or below the code changes its height"
mouse 0 20 19 M
mouse 32 20 15 M
mouse 0 20 15 m
until_screen rule_at 15
mouse 0 20 15 M
mouse 32 20 19 M
mouse 0 20 19 m
until_screen rule_at 19

step "a click opens the right file and the right line with the list in each place"
resize 160 24
click_both() {
	until_screen nav_at "$1"
	click "M $2"
	wait_for "new of $2"
	click "row 2"
	wait_cursor "row 2"
	text p
}
click_both bottom other.txt
click_both left twig.txt
click_both top leaf.txt
click_both right other.txt

step "tab puts the focus on the file list, z gives it back to the code, and < and p do not change a hidden list"
keys tab home
wait_line "▎▾ deep/one/"
text z
wait_gone "Changes (7)"
text j
wait_cursor "row 3"
keys tab
wait_line "▎▾ deep/one/"
text "z<p"
wait_for "press z to show the file list"
text z
until_screen nav_at bottom
until_screen rule_at 19

step "f and a search open the closed directory of a file"
text ppp
until_screen nav_at right
keys tab home
click "▾ deep/one/"
wait_line "▎▸ deep/one/"
text f
wait_for "new of leaf.txt" "▾ deep/one/"
click "▾ deep/one/"
wait_line "▎▸ deep/one/"
text /twig
wait_for "▶ deep/one/two/twig.txt"
keys enter
wait_header deep/one/two/twig.txt
wait_for "▾ deep/one/" "▾ two/" "M twig.txt"

step "a list below the code goes away while the block is too short for it"
text p
until_screen nav_at bottom
resize 160 6
wait_gone "Changes (7)"
wait_for "new of twig.txt"
keys home tab # tab cannot go to the list now
text j
wait_cursor "old of twig.txt"
resize 160 24
until_screen nav_at bottom
quit

step "a wide list leaves room for the code in a narrow block"
start "$nav" -config '{"file_list_width": 40}'
resize 60 24
wait_line "M leaf.txt" "+1 -1"
wait_for "old of" "new of"
quit

odd=$work/odd
mkdir -p "$odd"
cd "$odd"
git init -q -b main
dir=.
for i in 01 02 03 04 05 06 07 08 09 10 11 12; do
	dir=$dir/d$i
	mkdir "$dir"
	echo old > "$dir/file$i.txt"
done
git add . && git commit -qm first
find . -name "file*" -exec sh -c 'for f; do echo new > "$f"; done' _ {} +
printf '+%250s+end\n' '' | tr ' ' - > table.txt
cd "$root"

step "a file deep in directories shows its name in the list"
start "$odd" -config "$config"
resize 110 30
wait_line "M " "11.txt"

step "a long line of dashes wraps without empty rows"
open_file table.txt
wait_for "+end"
no_gap() { printf '%s\n' "$screen" | grep -A 1 '1 ▎ +---' | tail -n 1 | grep -q -e '---'; }
until_screen no_gap
quit
quit
