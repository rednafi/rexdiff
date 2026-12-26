#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# start_held DIR starts rexdiff with a git that waits in ls-files while the
# file $work/hold-ls-files exists, and in grep while $work/hold-grep does.
start_held() {
	mkdir -p "$work/held"
	cat > "$work/held/git" << EOF
#!/bin/sh
for a; do
	case \$a in ls-files | grep) while [ -e "$work/hold-\$a" ]; do sleep 0.05; done ;; esac
done
exec "$(command -v git)" "\$@"
EOF
	chmod +x "$work/held/git"
	free_path=$tools_path
	tools_path=$work/held:$tools_path
	start "$1" -config "$config"
	tools_path=$free_path
}

finds=$work/finds
mkdir -p "$finds/src/deep" "$finds/docs" "$finds/many"
cd "$finds"
git init -q -b main
for i in $(numbered "" 10 69); do echo "row $i" > "many/f$i.txt"; done
printf 'package a\n\nfunc Alpha() int {\n\treturn 1\n}\n' > src/alpha.go
numbered number 1 300 > src/numbers.txt
printf 'Mixed Case\nmixed case\nMIXED CASE\n' > src/case.txt
printf '%s\n' 'a [x] (y)' 'a.*b' '-dash $z' > src/special.txt
printf '\000\001 binaryword\n' > src/logo.dat
: > src/empty.txt
echo bye > src/gone.txt
printf '# Title\n\nfirst para\n\nsecond needle\n' > docs/guide.md
echo x > docs/日本語.txt
for f in src/main.go src/deep/main_test.go mxaxixn.go; do echo x > $f; done
echo '*.log' > .gitignore
git add . && git commit -qm one
numbered number 1 300 | sed 's/^number 150$/& changed/' > src/numbers.txt
git commit -qam two
{ numbered top 1 3; numbered number 1 300 | sed 's/^number 150$/& changed/'; } > src/numbers.txt
rm src/gone.txt
echo "sharedword untracked" > new.txt
echo "sharedword ignored" > x.log
cd "$root"

# N2. Enter opens a match of the old query (file and line) while git still searches for the
# new one.
step "enter does not open a match of the query before"
start_held "$finds"
resize 150 40
wait_for "Changes (3)"
text /
keys tab
text "number 2"
wait_for "▶     5: number 2"
touch "$work/hold-grep"
text 99
wait_for "› number 299"
keys enter
rm "$work/hold-grep"
# The step passes if Enter waits for the match, and also if it does nothing.
wait_line "▶" "number 299"
text q
keys escape
quit
