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

# N3: the inner fence closes a fence of four backticks, so the code after a
# blank line shows as prose.
step "a code block of four backticks holds one of three"
echo x | md_repo n3
printf '# T\n\n````md\n```go\nx := 1\n\n*in the code*\n```\n````\n\nEnd.\n' > "$work/n3/f.md"
start "$work/n3" -config "$rendered_config"
resize 120 30
wait_for "x := 1" "in the code" "End."
wait_for "*in the code*"
