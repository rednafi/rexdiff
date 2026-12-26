# lib-day.sh starts each story: one user, one agent, one repository. A story
# checks that the parts of rexdiff work together, so it goes on where a file
# of a section stops, and it checks less in each part.
. "$(dirname "$0")/lib.sh"

# new_repo NAME makes $repo, on the branch feat with one commit over main. The
# lines of a.go and b.go have their number: line 20 of a.go is "// a 20".
new_repo() {
	repo=$work/$1
	git init -q -b main "$repo"
	{ echo "package a"; numbered "// a" 2 40; } > "$repo/a.go"
	{ echo "package b"; numbered "// b" 2 40; } > "$repo/b.go"
	printf '# Guide\n\nThe first text.\n\n- one\n- two\n' > "$repo/doc.md"
	commit first
	in_repo git checkout -qb feat
	echo "package c" > "$repo/c.go"
	commit "add c"
}

# in_repo CMD... runs a command in $repo. A merge with a conflict fails on
# purpose, so the screen is the check.
in_repo() { (cd "$repo" && "$@") > /dev/null 2>&1 || true; }

commit() { in_repo git add -A && in_repo git commit -m "$1"; }

# replace FILE gives the file the text of stdin in one move, as an editor does.
replace() {
	cat > "$work/edit"
	mv "$work/edit" "$repo/$1"
}

# change FILE LINE TEXT changes one line.
change() { awk -v n="$2" -v t="$3" 'NR == n { print t; next } { print }' "$repo/$1" | replace "$1"; }

# insert FILE N TEXT puts N lines above the first one.
insert() { { numbered "$3" 1 "$2"; cat "$repo/$1"; } | replace "$1"; }

# open DIR FLAGS... starts rexdiff at the usual size, and waits until it knows
# the agents. A turn that starts before that does not count.
open() {
	start "$@" -config "$config"
	resize 150 30
	wait_for "1 Changes" "send → "
}

# got NAME TEXT... waits until the agent NAME has each TEXT.
got() {
	name=$1
	shift
	poll "the agent $name did not get: $*" file_has "$work/$name.in" "$@"
}

# The agent moves to the repository of the story.
new_repo project
old=$agent
hire agent "$repo"
agent=$hired
dismiss "$old"
