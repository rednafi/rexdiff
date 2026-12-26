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

# N3: in the commits scope, e uses the line number of the commit in the file of
# the working tree.
step "e in the commits scope opens the line of the working tree"
printf 'package b\n\n// one\n// two\nvar B = 2\n' > "$ed/b.go"
start_editors "EDITOR=" "$ed" -config '{"editor": "setting {line} {file}"}'
resize 150 30
wait_for "Changes (7)"
text g
wait_for "add b"
keys enter
wait_for "Changes (1)" "var B = 2"
goto 3 "var B = 2"
text e
ran "setting 5 $ed/b.go"
quit
