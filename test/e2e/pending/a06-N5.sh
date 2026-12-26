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

# N5: a copy from rendered Markdown takes the change bar "▎" of the screen.
step "a drag over rendered Markdown copies no change bar"
echo x | md_repo n5
printf -- '- one\n- two\n' > "$work/n5/f.md"
start "$work/n5" -config "$rendered_config"
resize 120 30
drag "one" "two"
wait_for copied
poll "the clipboard holds no list" file_has "$work/clip" "• t"
! grep -q "▎" "$work/clip" || fail "the clipboard holds the change bar: $(cat "$work/clip")"
