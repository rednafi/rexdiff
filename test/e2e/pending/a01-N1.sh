#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# new_repo DIR makes a repository with one new file, in.txt.
new_repo() {
	mkdir -p "$1"
	git -C "$1" init -q -b main
	echo new > "$1/in.txt"
}

# open_list DIR FLAGS... starts rexdiff above several repositories.
open_list() {
	start "$@"
	resize 50 20
	wait_for "repository to review"
}

ws=$work/bugs
for i in $(numbered "" 10 39); do mkdir -p "$ws/svc-$i/.git"; done
rm -r "$ws/svc-18"
new_repo "$ws/svc-18"

# N1: the picker stops before git runs, so the pane is empty and prints the
# keys until git answers, for 10 seconds or less.
step "the screen is not empty while the picked repository opens"
cat > "$work/tools/git" << END
#!/bin/sh
touch "$work/asked"
while [ -e "$work/held" ]; do sleep 0.02; done
exec $(command -v git) "\$@"
END
chmod +x "$work/tools/git"
two=$work/two
new_repo "$two/api"
new_repo "$two/web"
open_list "$two" -config "$config"
rm -f "$work/asked"
touch "$work/held"
keys enter
asked() { [ -e "$work/asked" ]; }
poll "git does not run" asked
text zz
not_blank() { lacks zz && [ -n "$(printf '%s' "$screen" | tr -d ' \n')" ]; }
wait_seconds=3 # git gives up after 10
until_screen not_blank
wait_seconds=40
rm "$work/held" "$work/tools/git"
wait_for in.txt
quit
