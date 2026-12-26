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

# N2: a comment on "− 1 line removed" goes to the agent with the text of the
# paragraph above it, not with the removed line.
step "a comment on removed lines in rendered Markdown sends those lines"
printf '# T\n\nKept.\n\nThe removed text.\n\nEnd.\n' | md_repo n2
printf '# T\n\nKept.\n\nEnd.\n' > "$work/n2/f.md"
start "$work/n2" -config "$rendered_config"
resize 120 30
wait_for "− 1 line removed"
text "]"
wait_cursor "− 1 line removed"
comment "why remove this"
text y
wait_for "copied 1 comment"
poll "the review does not name the removed line" file_has "$work/clip" "why remove this" "The removed text."
