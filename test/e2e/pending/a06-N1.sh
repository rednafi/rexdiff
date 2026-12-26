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

# N1: a changed block that renders to nothing, such as an HTML comment,
# says "m to see". If the file holds nothing else, m only flashes "nothing
# here renders" and the change stays hidden.
step "m shows the source of a file that renders to nothing"
echo '<!-- one -->' | md_repo n1
echo '<!-- two -->' > "$work/n1/f.md"
start "$work/n1" -config "$rendered_config"
resize 120 30
wait_for "1 changed line doesn't render · m to see"
text m
wait_for "<!-- two -->"
