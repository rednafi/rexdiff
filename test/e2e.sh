#!/bin/sh
# e2e.sh runs the rexdiff of this tree in a real Rex. The files of steps in
# test/e2e follow the sections of .doc/user.md, and the files day-*.sh tell
# stories of a day of work. Each one has its own session and repository.
#
#	REXDIFF_REX=$(which rex) test/e2e.sh [-j JOBS] [NAME...]
#
# NAME is the start of a file name: 06 runs only 06-comment.sh. JOBS is how
# many files run at the same time, by default one for each CPU.
#
# It needs a running Rex server, go, git and jq.
set -eu

: "${REXDIFF_REX:?set REXDIFF_REX to the path of rex}"
cd "$(dirname "$0")/.."

jobs=$(getconf _NPROCESSORS_ONLN)
if [ "${1:-}" = -j ]; then
	jobs=$2
	shift 2
fi
[ $# -gt 0 ] || set -- ""

files=""
for name; do
	found=""
	for file in test/e2e/"$name"*.sh; do
		case $file in test/e2e/lib* | *"*"*) continue ;; esac
		found="$found $file"
	done
	[ -n "$found" ] || { echo "no file of steps starts with $name" >&2; exit 2; }
	files="$files$found"
done

# Each key action needs a row in COVERAGE.md, and each step that a row names
# as `FILE`: "STEP" must exist.
coverage=test/e2e/COVERAGE.md
sed -n 's/^[[:space:]]*name: *"\([a-z-]*\)".*/\1/p' internal/tui/keys.go | while read -r action; do
	grep -q "^| \`$action\` .*: \"" $coverage || { echo "$coverage has no step for the key action $action" >&2; exit 1; }
done
grep -o '`[a-z0-9-]*`: "[^"]*"' $coverage | while IFS='`' read -r _ file step; do
	grep -qF "step ${step#: }" "test/e2e/$file.sh" || { echo "$coverage names no step of $file.sh$step" >&2; exit 1; }
done

out=$(mktemp -d "${TMPDIR:-/tmp}/rexdiff-e2e.XXXXXX")
trap 'rm -rf "$out"' EXIT
trap 'exit 1' HUP INT TERM
export out REXDIFF_REX REXDIFF_E2E_BIN="$out/rexdiff"
go build -buildvcs=false -o "$REXDIFF_E2E_BIN" ./cmd/rexdiff

# An unset variable ends sh with status 0, so any error output fails a file.
# Only printf may complain, about a reader such as grep -q that ends early.
touch "$out/failed"
# The largest files go first, so that no long one is alone at the end.
ls -S $files | xargs -P "$jobs" -I FILE sh -c \
	'err=$out/$(basename FILE).err
	sh FILE 2> "$err" && ! grep -qv "Broken pipe" "$err" || echo FILE >> "$out/failed"' | tee "$out/steps"

while read -r file; do cat "$out/$(basename "$file").err"; done < "$out/failed"
steps=$(grep -c . "$out/steps")
if [ -s "$out/failed" ]; then
	echo "FAIL: $steps steps ran, and these files failed:" $(cat "$out/failed")
	exit 1
fi
echo "PASS: $steps steps"
