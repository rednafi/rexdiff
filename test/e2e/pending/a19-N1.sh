#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# start_editors VARIABLES DIR FLAGS... starts rexdiff with the fake editors. The
# files of E go to $work/tmp.
start_editors() {
	variables=$1
	shift
	start_env "TMPDIR=$work/tmp PATH=$work/editors:\$PATH $variables" "$@"
}

# The editors: e and E. The fake editors are in $work/editors. Each one writes
# its name and its arguments to $work/ran.
ed=$work/ed

# fake NAME makes a fake editor from the script on stdin.
fake() {
	{
		echo '#!/bin/sh'
		echo "echo \"\${0##*/} \$*\" | sed 's#$work/tmp/rexdiff-diff-[0-9]*#TMP#g' > '$work/ran'"
		cat
	} > "$work/editors/$1"
	chmod +x "$work/editors/$1"
}

# attach puts the block of start back in the window, below the agent. Rex
# opens a pane only beside a block that is in a window.
attach() {
	rex api call -s "$session" session.move_block "{\"session_id\": \"$session_id\", \"block_id\": \"$block\",
		\"anchor_block_id\": \"$agent\", \"direction\": \"vertical\"}" > /dev/null
}

# ran COMMAND waits until an editor ran as COMMAND, and forgets it.
ran() {
	poll "the editor does not run as: $1" file_is "$work/ran" "$1"
	rm "$work/ran"
}

mkdir -p "$ed/dir" "$work/editors" "$work/tmp"
cd "$ed"
git init -q -b main
printf 'package a\n\nfunc A() int {\n\treturn 1\n}\n' > a.go
printf 'bye\n' > gone.txt
numbered line 1 9 > old.txt
numbered same 1 9 > same.txt
printf 'bin\000one\n' > data.bin
printf '# Title\n\nSome text.\n' > doc.md
echo a > "it's \$(touch pwned).txt"
git add . && git commit -qm first
printf 'package b\n\nvar B = 2\n' > b.go
git add . && git commit -qm "add b"
printf 'package a\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n' > a.go
printf 'package b\n\nvar B = 3\n' > b.go
git rm -q gone.txt
git mv old.txt dir/new.txt && echo "line 10" >> dir/new.txt
printf 'bin\000two\n' > data.bin
printf '# Title\n\nSome **new** text.\n' > doc.md
echo b > "it's \$(touch pwned).txt"
git config core.editor "wrong core.editor"
cd "$root"
for name in setting onpath; do fake "$name" < /dev/null; done
fake sides << E
cat "\$1" > "$work/old"
cat "\$2" > "$work/new"
E
fake nvim << 'E'
for a; do [ ! -f "$a" ] || file=$a; done # the last one
echo "editing ${file##*/}"
read -r line
echo "$line" >> "$file"
E
fake broken << 'E'
echo "starting" >&2
echo "no display" >&2
exit 3
E
fake late << E
until [ -e "$work/save" ]; do [ -d "$work" ] && sleep 0.05 || exit; done
echo saved > "$work/saved"
E

# N1: rexdiff finds the editor on its own PATH, but Rex starts the pane with
# the PATH of the login shell.
step "e runs a terminal editor in a pane with the PATH of rexdiff"
start_editors "EDITOR=onpath" "$ed"
attach
resize 150 30
wait_for "Changes (7)"
open_file a.go
text e
ran "onpath +1 $ed/a.go"
quit
rex block close -s "$session" "$block" > /dev/null
