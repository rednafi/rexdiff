#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# md_repo NAME makes the repository $work/NAME. Its commit holds f.md from
# stdin. The caller then changes f.md.
md_repo() {
	mkdir "$work/$1"
	git -C "$work/$1" init -q -b main
	cat > "$work/$1/f.md"
	git -C "$work/$1" add .
	git -C "$work/$1" commit -qm first
}
rendered_config='{"focus_agent_after_send": false, "markdown_view": "rendered"}'

# N4: the unchanged lines are folded in the source, so m from there goes to
# another line, and a second m does not go back.
step "m and m again keep the line in an unchanged part"
{ printf '# T\n\nold\n'; numbered '\nPara' 1 60; } | md_repo n4
{ printf '# T\n\nnew\n'; numbered '\nPara' 1 60; } > "$work/n4/f.md"
start "$work/n4" -config "$rendered_config"
resize 120 30
wait_for "Para 1"
goto 83 "Para 40"
text m
until_screen eval 'shows "⋯" || on_line "83" "Para 40"'
text m
wait_cursor "▶  Para 40"
