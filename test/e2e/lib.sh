# lib.sh starts each file of steps. The file gets a Rex session with the fake
# agent "agent", the repository $repo, and the helpers below. All of its
# files are in $work.
#
# lib-day.sh adds the helpers of the stories.
#
# test/e2e.sh sets REXDIFF_E2E_BIN to the rexdiff that it built.
# REXDIFF_E2E_KEEP=1 keeps $work, with the debug log of rexdiff.
set -eu

: "${REXDIFF_REX:?set REXDIFF_REX to the path of rex}"
suite=$(basename "$0" .sh)
root=$(cd "$(dirname "$0")" && git rev-parse --show-toplevel)
work=$(mktemp -d "${TMPDIR:-/tmp}/rexdiff-e2e.XXXXXX")
work=$(cd "$work" && pwd -P) # without links, the paths match what git reports
session=rexdiff-e2e-$suite-$$
# How long a step waits for what it wants. It is long for a busy machine.
wait_seconds=40

rex() { "$REXDIFF_REX" --autostart=false "$@"; }

# at_exit CMD runs CMD when the file ends, before the session ends.
exit_commands=""
at_exit() { exit_commands="$1; $exit_commands"; }

cleanup() {
	status=$?
	set +e
	if [ -z "$failed" ]; then
		# An unset variable ends sh with status 0, so count the steps too.
		[ "$n" -eq "$(grep -c '^step ' "$0")" ] || status=1
		[ "$status" = 0 ] || echo "FAIL $suite stops in step $n, $what" >&2
	fi
	eval "$exit_commands"
	rex kill "$session" > /dev/null 2>&1
	if [ -n "${REXDIFF_E2E_KEEP:-}" ]; then echo "$suite kept $work"; else rm -rf "$work"; fi
	exit "$status"
}
failed=""
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

n=0
what=""
screen=""

# step TEXT names the behavior that the next lines check.
step() {
	n=$((n + 1))
	what=$*
	printf '%-13s %2d %s\n' "$suite" "$n" "$what"
}

fail() {
	failed=1
	printf 'FAIL %s, step %d, %s: %s\n' "$suite" "$n" "$what" "$*" >&2
	printf '%s\n' "The block shows:" "$screen" >&2
	exit 1
}

# poll WHY CMD... waits until CMD passes.
poll() {
	why=$1
	shift
	end=$(($(date +%s) + wait_seconds))
	until "$@"; do
		[ "$(date +%s)" -lt "$end" ] || fail "$why"
		sleep 0.05
	done
}

export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_ATTR_NOSYSTEM=1 GIT_TEMPLATE_DIR=
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t

# --- Files

# numbered WORD FIRST LAST
numbered() { awk -v w="$1" -v a="$2" -v b="$3" 'BEGIN { for (i = a; i <= b; i++) print w, i }'; }

write_file() { echo "$2" > "$1"; }

file_is() { [ -f "$1" ] && [ "$(cat "$1")" = "$2" ]; }

# file_has FILE TEXT...
file_has() {
	f=$1
	shift
	[ -f "$f" ] || return 1
	for want; do grep -qF -- "$want" "$f" || return 1; done
}

# delete DIR tries again if a git of rexdiff writes there at the same moment.
delete() { poll "$1 stays" eval "rm -rf '$1' 2> /dev/null"; }

copies() { poll "the clipboard does not hold \"$1\"" file_is "$work/clip" "$1"; }

bin=${REXDIFF_E2E_BIN:-}
if [ -z "$bin" ]; then
	bin=$work/rexdiff
	(cd "$root" && go build -buildvcs=false -o "$bin" ./cmd/rexdiff)
fi

# The fake tools. The clipboard is $work/clip, and the lines of $work/edited
# and $work/opened are the calls of the editor and of the browser.
mkdir -p "$work/tools" "$work/home" "$work/with-env"
cat > "$work/tools/pbcopy" << END
#!/bin/sh
cat > "$work/clip"
END
cp "$work/tools/pbcopy" "$work/tools/wl-copy"
cat > "$work/tools/code" << END
#!/bin/sh
printf '%s\n' "\$*" >> "$work/edited"
END
cat > "$work/tools/opener" << END
#!/bin/sh
printf '%s\n' "\$*" >> "$work/opened"
END
cat > "$work/tools/gh" << 'END'
#!/bin/sh
cat << 'JSON'
{"number": 7, "title": "Add b", "state": "OPEN", "isDraft": false,
 "url": "https://github.com/o/r/pull/7", "body": "The body of the PR.",
 "author": {"login": "ann"}, "headRefName": "feat", "baseRefName": "main",
 "comments": [{"author": {"login": "bob"}, "body": "Looks good.\n\n<details><summary>The logs</summary>\n\nA hidden line.\n\n</details>",
   "createdAt": "2020-01-01T00:00:00Z"}],
 "statusCheckRollup": [{"name": "test", "conclusion": "SUCCESS"}, {"name": "lint", "conclusion": "FAILURE"}]}
JSON
END
chmod +x "$work/tools"/*
tools_path=$work/tools:$(dirname "$(command -v git)"):/usr/bin:/bin

# $repo is on the branch feat, with one commit over main and 5 changed files.
repo=$work/repo
mkdir "$repo"
cd "$repo"
git init -q -b main
printf 'package a\n\nfunc A() int {\n\treturn 1\n}\n' > a.go
numbered line 1 40 > long.txt
printf '# Title\n\nSome text.\n\n- one\n- two\n' > README.md
{ echo short; printf '%300s' '' | tr ' ' w; echo " needle end"; } > wide.txt
echo bye > gone.txt
git add . && git commit -qm first
git checkout -qb feat
printf 'package a\n\nvar B = 2\n' > b.go
git add . && git commit -qm "add b"
printf 'package a\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n' > a.go
{ echo first; numbered line 2 39; echo last; } > long.txt
printf '# Title\n\nSome **new** text with [a link](https://example.com/x).\n\n- one\n- two\n' > README.md
{ echo short; printf '%300s' '' | tr ' ' w; echo " needle changed"; } > wide.txt
git rm -q gone.txt
git remote add origin https://github.com/o/r.git
cd "$root"

# --- Agents

# This fake agent writes its input to $work/NAME.in. Like a real one, it turns
# bracketed paste on. It takes its orders from the FIFO $work/NAME.ctl.
cat > "$work/fake-agent" << END
#!/bin/sh
exec 3<> "$work/\$1.ctl" 4<&0
osc() { printf '\033]7501;state=%s%s%s\007' "\$1" "\$app" "\${2:-}"; }
app=\${2:+:app=\$2}
stty -icanon -echo min 1 time 0
printf '\033[?2004h'
cat <&4 >> "$work/\$1.in" &
osc "\$3"
while read -r order arg <&3; do
	case \$order in
	cd) cd "\$arg" ;;
	exit) kill "\$!"; exit ;;
	sub) osc "\$arg" :id=sub ;;
	*) osc "\$order" ;;
	esac
done
END
chmod +x "$work/fake-agent"

# hire NAME DIR [APP [STATE]] starts the agent NAME in DIR. $hired is its
# block. It is an idle pi if you do not say more.
hire() {
	rm -f "$work/$1.ctl"
	mkfifo "$work/$1.ctl"
	hired=$(rex run -s "$session" --cwd "$2" --label "$1" --shell=none --focus=false --json -- \
		"$work/fake-agent" "$1" "${3-pi}" "${4:-idle}" | jq -r '.block_ids[0]')
	poll "the agent $1 reports no status" is_in_state "$hired" "${4:-idle}"
}

is_in_state() { [ "$(rex block call -s "$session" -b "$1" program_status | jq -r '.records[0].state // ""')" = "$2" ]; }

# tell NAME ORDER... gives the agent NAME its new state, such as working. The
# order "cd DIR" moves it, "exit" stops it, and "sub STATE" sets the state of a
# sub-agent.
tell() {
	fifo=$work/$1.ctl
	shift
	echo "$*" > "$fifo"
}

dismiss() { rex block close "$1" -s "$session" > /dev/null; }

log=$work/log
begun() { grep 'msg="turn start"\|msg="turn raced"' "$log" || true; }

# begins NAME starts a turn of the agent NAME, and passes when rexdiff has its
# snapshot of the start. rexdiff cannot tell a turn from a write in the second
# before it, and then the turn does not count.
begins() {
	begun0=$(begun | wc -l)
	tell "$1" working
	poll "rexdiff does not see the turn of $1" eval '[ "$(begun | wc -l)" -gt "$begun0" ]'
	begun | tail -n 1 | grep -q "turn start"
}

# start_turn NAME [DIR] starts a turn that counts, in the repository DIR. So
# the files get an old time first.
start_turn() {
	find "${2:-$repo}" -name .git -prune -o -exec touch -t 202001010000 {} +
	until begins "$1"; do tell "$1" idle; done
}

# noticed CMD... changes files with CMD, and returns when the watcher of rexdiff
# has seen the change. Use it for a change that must not show, and for a file
# that comes and goes. The first check of the watcher reports all files, so it
# must come before.
changes_seen() { grep -s 'msg=watch' "$log" | grep -c 'files=true' || true; }
noticed() {
	poll "rexdiff does not watch the files" eval '[ "$(changes_seen)" -gt "$seen_at_start" ]'
	seen=$(changes_seen)
	"$@"
	poll "rexdiff does not notice the change" eval '[ "$(changes_seen)" -gt "$seen" ]'
}

# A session starts with one program. The agent joins it, so that hire can
# start it, and then the program goes.
rex new "$session" --cwd "$repo" --shell=none -- /bin/cat > /dev/null
session_id=$(rex session inspect "$session" --json | jq -r .session_id)
first=$(rex api call -s "$session" session.list_blocks '{}' | jq -r '.blocks[0].block_id')
hire agent "$repo"
agent=$hired
dismiss "$first"

# --- rexdiff

block=""
cols=0
rows=0
config='{"focus_agent_after_send": false, "editor": "code -g {file}:{line}", "url_opener": "opener"}'

# start DIR FLAGS... starts rexdiff as $block, and waits for its first frame.
# A resize before that can get lost: Bubble Tea reads the size before it
# listens for changes.
start() {
	dir=$1
	shift
	seen_at_start=$(changes_seen)
	block=$(rex run -s "$session" --cwd "$dir" --label under-test --shell=none --keep-open --focus=false --json -- \
		/usr/bin/env PATH="$tools_path" HOME="$work/home" XDG_CONFIG_HOME= REX_CONFIG= WAYLAND_DISPLAY=w \
		EDITOR= VISUAL= REXDIFF_AGENT= REXDIFF_LOG= REXDIFF_RESUME= REXDIFF_LATEST_URL=http://127.0.0.1:9/none \
		GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_ATTR_NOSYSTEM=1 \
		GIT_CONFIG_COUNT=2 GIT_CONFIG_KEY_0=maintenance.auto GIT_CONFIG_VALUE_0=false \
		GIT_CONFIG_KEY_1=gc.auto GIT_CONFIG_VALUE_1=0 \
		"$bin" -log "$log" "$@" "$dir" | jq -r '.block_ids[0]')
	# A detached block shows in no app, so no app sets its size.
	rex api call -s "$session" session.detach_block \
		"{\"session_id\": \"$session_id\", \"block_id\": \"$block\"}" > /dev/null
	poll "rexdiff draws nothing" drawn
}

drawn() { [ -n "$(rex capture -s "$session" -b "$block" | tr -d ' \n')" ]; }

# start_env VARIABLES DIR FLAGS... is start with more variables, such as
# "NO_COLOR=1 PATH=$work/other:\$PATH".
start_env() {
	printf '#!/bin/sh\nexport %s\nexec "%s" "$@"\n' "$1" "$bin" > "$work/with-env/rexdiff"
	chmod +x "$work/with-env/rexdiff"
	shift
	plain_bin=$bin bin=$work/with-env/rexdiff
	start "$@"
	bin=$plain_bin
}

# focused prints the block that has the focus.
focused() {
	rex session inspect "$session" --json |
		jq -r '.active_window_id as $w | .windows[] | select(.window_id == $w).focused_block_id'
}

process() { rex block call -s "$session" -b "$block" process | jq -r "$1"; }
running() { [ "$(process '.child.name // ""')" = rexdiff ]; }
stopped() { ! running; }

quit() {
	text q
	poll "q does not quit" stopped
}

# discard quits with unsent comments.
discard() {
	text qQ
	poll "Q does not quit" stopped
}

# wait_exit CODE waits until rexdiff stops, and checks its exit code.
wait_exit() {
	poll "rexdiff does not stop" stopped
	code=$(process .last_exit.exit_code)
	[ "$code" = "$1" ] || fail "the exit code is $code, want $1"
}

# close_pane closes the block, as the toggle key does.
close_pane() {
	pid=$(process .child.pid)
	dismiss "$block"
	poll "rexdiff runs after its pane closed" gone "$pid"
}
gone() { ! kill -0 "$1" 2> /dev/null; }

# resize COLS ROWS
resize() {
	cols=$1 rows=$2
	rex block call -s "$session" -b "$block" resize "{\"columns\": $cols, \"rows\": $rows}" > /dev/null
}

# resize_through COLSxROWS... waits for a whole frame at each size.
resize_through() {
	for size; do
		resize "${size%x*}" "${size#*x}"
		wait_frame
	done
}

# wait_review waits for the changes after a pick in a list of repositories, and
# gives them the usual size.
wait_review() {
	wait_for "1 Changes"
	resize 150 30
}

# --- The screen

# capture joins the lines that the terminal wrapped, so a line that is too
# long makes the frame too short.
capture() { screen=$(rex capture -s "$session" -b "$block" --unwrap | tail -n "$rows"); }

newline='
'

# whole reports whether $screen is a whole frame, and says why not in $why.
whole() {
	why="the screen shows a crash"
	case $screen in *panic:* | *"goroutine 1 ["* | *"runtime error"* | *"fatal error:"* | *"DATA RACE"*) return 1 ;; esac
	why="the frame is not whole at ${cols}x$rows"
	# The lists that open before the review are narrow in the steps.
	[ "$cols" -ge 60 ] && [ "$rows" -ge 5 ] || return 0
	case ${screen%%"$newline"*} in
	*"╭"*) on_line "╰" "╯" ;; # a box in place of the screen
	*" Changes "*" Files "*) # the settings can change the keys before them
		rest=$screen lines=1
		while case $rest in *"$newline"*) ;; *) false ;; esac do
			rest=${rest#*"$newline"} lines=$((lines + 1))
		done
		[ "$lines" -eq "$rows" ] && [ -n "$(printf '%s' "$rest" | tr -d ' ')" ] ;;
	*) return 1 ;;
	esac
}

shows() {
	for want; do
		case $screen in *"$want"*) ;; *) return 1 ;; esac
	done
}

lacks() {
	for want; do
		case $screen in *"$want"*) return 1 ;; esac
	done
}

# on_line TEXT... passes if one line has each TEXT.
on_line() {
	printf '%s\n' "$screen" | while IFS= read -r line; do
		ok=1
		for want; do case $line in *"$want"*) ;; *) ok=0 ;; esac; done
		[ "$ok" = 0 ] || exit 3
	done
	[ $? -eq 3 ]
}

# header NAME checks the file header on the second line.
header() {
	line=$(printf '%s\n' "$screen" | sed -n 2p | sed 's/^ *//')
	case $line in "$1  "*) ;; *) return 1 ;; esac
}

# title_has TEXT checks the title of the block.
title_has() { rex block call -s "$session" -b "$block" title | grep -qF -- "$1"; }

# in_order TEXT... passes if each TEXT is on a lower line than the one before.
in_order() {
	shows "$@" || return 1
	above=0
	for want; do
		below=$(line_of "$want")
		[ "$below" -gt "$above" ] || return 1
		above=$below
	done
}

# lists ENTRY... checks entries of the help. The columns of the help have the
# width of their longest key, so one space stands for many.
lists() {
	squeezed=$(printf '%s\n' "$screen" | tr -s ' ')
	for want; do
		case "$squeezed " in *" $want "* | *" $want
"*) ;; *) return 1 ;; esac
	done
}

# until_screen CMD... captures the screen until CMD passes and the frame is
# whole.
until_screen() {
	end=
	while :; do
		capture
		why="the screen does not pass: $*"
		"$@" && whole && return 0
		now=$(date +%s)
		end=${end:-$((now + wait_seconds))}
		if [ "$now" -ge "$end" ]; then
			running || why="rexdiff does not run. $why"
			fail "$why"
		fi
		sleep 0.05
	done
}

# watch GOOD BAD looks at the screen until GOOD passes, and fails if BAD passes
# before that.
watch() {
	end=$(($(date +%s) + wait_seconds))
	until capture && "$1"; do
		! "$2" || fail "the screen passes $2"
		[ "$(date +%s)" -lt "$end" ] || fail "the screen does not pass $1"
	done
}

wait_for() { until_screen shows "$@"; }
wait_gone() { until_screen lacks "$@"; }
wait_line() { until_screen on_line "$@"; }
wait_cursor() { until_screen on_line "▶" "$@"; }
wait_header() { until_screen header "$1"; }
wait_frame() { until_screen true; }

# at TEXT prints the 1-based column and line of TEXT. A character is a
# column, so no wide character may be before TEXT.
at() {
	printf '%s\n' "$screen" | jq -Rnr --arg t "$1" \
		'[inputs] | to_entries | map(select(.value | contains($t))) | first
		| "\((.value | split($t) | first | explode | length) + 1) \(.key + 1)"'
}
column() { at "$1" | cut -d ' ' -f 1; }
line_of() { at "$1" | cut -d ' ' -f 2; }

# --- Keys and the mouse

# keys takes key names, such as enter, escape or ctrl+f.
keys() { rex send-key -s "$session" -b "$block" "$@"; }

enter=$(printf '\r')
text() { rex send -s "$session" -b "$block" "$1"; }

# paste TEXT, where \n is a new line.
paste() { printf '\033[200~%b\033[201~' "$1" | rex send -s "$session" -b "$block"; }

# goto LINE [TEXT] moves the cursor to a line, which shows TEXT.
goto() {
	text ":$1$enter"
	[ -z "${2:-}" ] || wait_cursor "$2"
}

# comment TEXT comments on the line of the cursor.
comment() {
	text "c$1$enter"
	wait_for "💬 $1"
}

# mouse BUTTON COLUMN LINE M|m sends an SGR mouse event. M is a press and
# m is a release.
mouse() { printf '\033[<%d;%d;%d%s' "$@" | rex send -s "$session" -b "$block"; }

# press_at BUTTON COLUMN LINE N clicks N times in one write, so that a slow
# machine does not turn a double click into two clicks. BUTTON is 0 for left,
# 1 for middle and 2 for right.
press_at() {
	i=$4 events=""
	while [ "$i" -gt 0 ]; do
		events="$events$(printf '\033[<%d;%d;%dM\033[<%d;%d;%dm' "$1" "$2" "$3" "$1" "$2" "$3")"
		i=$((i - 1))
	done
	rex send -s "$session" -b "$block" "$events"
}

# clicks BUTTON TEXT N
clicks() {
	wait_for "$2"
	b=$1 times=$3
	set -- $(at "$2")
	press_at "$b" "$1" "$2" "$times"
}

click() { clicks 0 "$1" 1; }

# drag FROM TO
drag() {
	wait_for "$1" "$2"
	set -- $(at "$1") $(at "$2")
	mouse 0 "$1" "$2" M
	mouse 32 "$3" "$4" M
	mouse 0 "$3" "$4" m
}

# wheel BUTTON TEXT N sends N wheel events at TEXT. BUTTON is 64 for up, 65 for
# down, 66 for left and 67 for right. Add 4 for Shift.
wheel() {
	wait_for "$2"
	b=$1 i=$3
	set -- $(at "$2")
	while [ "$i" -gt 0 ]; do
		mouse "$b" "$1" "$2" M
		i=$((i - 1))
	done
}

# --- The file list, if it is on the right

# row NAME prints the column and the line of NAME in the file list. The
# header of the open file has the same name, so at would find that.
row() {
	printf '%s\n' "$screen" | jq -Rnr --arg t "$1" '[inputs] | to_entries | map(
		.key as $y | (.value | split("│")) as $p | select(($p | length) > 1 and ($p[-1] | contains($t)))
		| "\(($p[:-1] | map(length + 1) | add) + ($p[-1] | split($t) | first | length) + 1) \($y + 1)")
		| first // empty'
}
listed() { [ -n "$(row "$1")" ]; }
unlisted() { [ -z "$(row "$1")" ]; }

click_row() {
	until_screen listed "$1"
	set -- $(row "$1")
	press_at 0 "$1" "$2" 1
}

# open_file NAME [HEADER]
open_file() {
	click_row "$1"
	wait_header "${2:-$1}"
}
