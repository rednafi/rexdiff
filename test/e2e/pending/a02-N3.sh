#!/bin/sh
. "$(dirname "$0")/../lib.sh"

sup=$work/bugs/sup
mkdir -p "$sup/docs"
git init -q -b main "$work/bugs/lib"
(
	cd "$work/bugs/lib"
	printf 'package lib\n\nvar L = 1\n' > lib.go
	git add . && git commit -qm "start the lib"
	cd "$sup"
	git init -q -b main
	echo doc > docs/d.md
	for name in edited moved; do
		cp -R "$work/bugs/lib" "$name"
		printf '[submodule "%s"]\n\tpath = %s\n\turl = ../lib\n' "$name" "$name" >> .gitmodules
	done
	git add . && git commit -qm "add the submodules"
	git submodule --quiet init
	git submodule --quiet absorbgitdirs
	git -C moved commit -qm "move on" --allow-empty
) > /dev/null 2>&1 || fail "git cannot create the submodules"
sub_edit() { printf 'package lib\n\nvar L = 2\n' > "$sup/edited/lib.go"; }

# N3: if git status fails or needs more than 10 s, rexdiff opens the parent and
# does not say that it could not look into the submodules.
step "rexdiff says that it could not list the submodules"
sub_edit
mkdir "$work/bugs/tools"
real_git=$(command -v git)
cat > "$work/bugs/tools/git" << END
#!/bin/sh
case " \$* " in *" status "*) echo "fatal: status is broken" >&2; exit 128 ;; esac
exec "$real_git" "\$@"
END
cat > "$work/bugs/run" << END
#!/bin/sh
PATH=$work/bugs/tools:\$PATH exec "$bin" "\$@"
END
chmod +x "$work/bugs/tools/git" "$work/bugs/run"
real_bin=$bin
bin=$work/bugs/run
start "$sup" -config "$config"
bin=$real_bin
resize 150 30
wait_header moved
wait_for "status is broken"
quit
