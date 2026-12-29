#!/bin/sh
# Section 11: the pull request.
. "$(dirname "$0")/lib.sh"

# The pull request has its own repository and its own fake gh, glab and az.
# Each tool logs its call, then runs the script pr.<tool>. No other tool is in
# the PATH, so a tool without a script is not installed.
pr_repo=$work/pr-repo
pr_tools=$work/pr-tools
mkdir -p "$pr_tools" "$pr_repo"
ln -s "$(command -v git)" "$(command -v cat)" "$pr_tools" # the fake pbcopy needs cat
ln -s "$work/tools/pbcopy" "$work/tools/wl-copy" "$work/tools/opener" "$pr_tools"
for tool in gh glab az; do
	cat > "$work/pr.fake.$tool" << EOF
#!/bin/sh
PATH=/usr/bin:/bin
printf '%s\n' "$tool \$* GH_HOST=\${GH_HOST:-}" >> "$work/pr.calls"
. "$work/pr.$tool"
EOF
	chmod +x "$work/pr.fake.$tool"
done

# forge TOOL SCRIPT installs TOOL, and SCRIPT is what it does.
forge() {
	printf '%s\n' "$2" > "$work/pr.$1.new"
	mv "$work/pr.$1.new" "$work/pr.$1"
	cp -p "$work/pr.fake.$1" "$pr_tools/$1"
}

cat > "$work/pr.base" << 'JSON'
{"number": 7, "title": "Add b", "state": "OPEN", "isDraft": false,
 "url": "https://github.com/o/r/pull/7", "body": "The body.", "author": {"login": "ann"},
 "headRefName": "feat", "baseRefName": "release", "comments": [], "statusCheckRollup": []}
JSON

# gh_pr FILTER makes gh print the pull request that the jq FILTER changes.
gh_pr() {
	jq "$1" "$work/pr.base" > "$work/pr.json"
	forge gh "cat '$work/pr.json'"
}

# remote URL sets the only remote of the repository.
remote() {
	git -C "$pr_repo" remote remove origin 2> /dev/null || true
	git -C "$pr_repo" remote add origin "$1"
}

git -C "$pr_repo" init -q -b main
echo one > "$pr_repo/a.txt"
git -C "$pr_repo" add .
git -C "$pr_repo" commit -qm first
git -C "$pr_repo" branch release
git -C "$pr_repo" branch other
git -C "$pr_repo" checkout -qb feat
echo two >> "$pr_repo/a.txt"
remote https://github.com/o/r.git
tools_path=$pr_tools
pr_config='{"url_opener": "opener", "github_host": "git.corp", "gitlab_host": "lab.corp", "azure_devops_host": "tfs.corp"}'

step "r replaces a gh that hangs"
forge gh "echo \$\$ > '$work/pr.pid'; exec sleep 100"
start "$pr_repo" -config "$pr_config"
resize 120 30
wait_for "Changes (1)"
click "3 PR"
wait_for "loading the pull request…"
text o
wait_for "no PR to open"
poll "gh does not start" test -s "$work/pr.pid"
gh_pr .
text r
wait_for "Add b #7" "│ GitHub"
gh_gone() { ! kill -0 "$(cat "$work/pr.pid")" 2> /dev/null; }
poll "the gh that hangs still runs" gh_gone

step "the pull request shows its state"
wait_for "● open  feat → release  by ann  https://github.com/o/r/pull/7"
gh_pr '.isDraft = true'
text r
wait_for "● draft"
text 1B
wait_line "release" "pr base" # also for a draft
keys escape
text 3
wait_for "● draft"
gh_pr '.state = "MERGED"'
text r
wait_for "● merged"
gh_pr '.state = "CLOSED" | .isDraft = true'
text r
wait_for "● closed"

step "the checks count each result, and name the first 100 failed ones"
gh_pr '.statusCheckRollup = [
	(["SUCCESS", "SKIPPED", "NEUTRAL", "FAILURE", "CANCELLED", "TIMED_OUT", "ACTION_REQUIRED", ""][] | {name: "run-\(.)", conclusion: .}),
	(["SUCCESS", "ERROR", "PENDING"][] | {context: "ci/\(.)", state: .})]'
text r
wait_for "checks: ✓ 4  ✗ 5  ◌ 2" "✗ run-FAILURE" "✗ run-CANCELLED" "✗ run-TIMED_OUT" "✗ run-ACTION_REQUIRED" "✗ ci/ERROR"
lacks run-SUCCESS run-SKIPPED ci/PENDING || fail "a check that did not fail has a line"
gh_pr '.statusCheckRollup = [range(150) | {name: "check\(.)", conclusion: "FAILURE"}]'
resize 120 120
text r
wait_for "✗ 150" "✗ check99" "… 50 more failed checks" "The body."
resize 120 30

step "each comment and review shows its author and age, the oldest first"
gh_pr '.reviews = [{author: {login: "rev"}, state: "CHANGES_REQUESTED", body: "Please rename B.", submittedAt: (now - 90000 | todate)}]
	| .comments = [{author: {login: "bob"}, body: "From **bob**.", createdAt: (now - 11000 | todate)},
	{author: {login: "cy"}, body: "From cy.", createdAt: (now - 180000 | todate)}]'
text r
until_screen in_order "cy  2d" "From cy." "rev  1d" "Please rename B." "bob  3h" "From bob."

step "a click opens one details block, the arrow keys open and close all, and r keeps them"
gh_pr '.body = "<details open><summary>Plan</summary>\n\nplan text\n\n</details>"'
text r
wait_for "▾ Plan" "plan text"
gh_pr '.body = "<details><summary>Outer</summary>\n\nout text\n\n<details><summary>Inner</summary>\n\nin text\n\n</details></details>\n\nAfter."'
text r
wait_for "▸ Outer" "After."
lacks Inner "out text" "<details>" || fail "closed details show their text"
click "▸ Outer"
wait_for "▾ Outer" "out text" "▸ Inner"
wait_gone "in text"
keys left
wait_gone "out text"
keys right
wait_for "▾ Outer" "out text" "▾ Inner" "in text" "After."
gh_pr "$(printf '.title = "New title" | .body = %s' "$(jq .body "$work/pr.json")")"
text r
wait_for "New title #7" "▾ Inner" "in text"
keys left
wait_for "▸ Outer"
wait_gone "in text"

step "a click on a link in the pull request opens it, a drag copies text"
gh_pr '.body = "See [the docs](https://example.com/docs) and [a file](file:///etc/passwd)."'
rm -f "$work/opened"
text r
click "the docs"
wait_for "opened link in browser"
poll "the link does not open" file_is "$work/opened" "https://example.com/docs"
drag "See the" "docs https"
wait_for copied
poll "the clipboard does not hold the text" file_is "$work/clip" "See the d"

step "o opens only a web address"
gh_pr '.url = "file:///etc/passwd"'
text r
wait_for "by ann  file:///etc/passwd"
text o
wait_for "open failed: unsupported link scheme"
file_is "$work/opened" "https://example.com/docs" || fail "o opened a file"

step "j, end, home and the wheel scroll a long pull request"
gh_pr '.body = ([range(1; 41) | "- para \(.)."] | join("\n")) | .comments = [range(1; 131) | {author: {login: "user\(.)"}, body: "ok"}]'
text r
wait_for "para 1." "Add b #7"
wait_gone "para 40."
text jjjj
wait_gone "Add b #7"
keys home
wait_for "para 1." "Add b #7"
wheel 65 "para 1." 10
wait_gone "Add b #7"
keys end
wait_for "user130"
wait_gone "para 40."
keys home
wait_for "Add b #7"
resize 120 120
wait_for "… 30 older comments" # it shows the newest 100
resize 120 30

step "details that close at the end leave no blank page"
gh_pr '.body = "<details><summary>The logs</summary>\n\n" + ([range(60) | "log \(.)\n\n"] | add) + "</details>\n\nThe end."'
text r
wait_for "▸ The logs"
keys right
wait_for "log 1"
keys end
wait_for "log 59" "The end."
keys left
wait_for "▸ The logs" "The end."

step "text that is too long or too deep still shows"
gh_pr '.body = ("> " * 100) + "deep text" | .comments = [{author: {login: "bob"}, body: ("many words\n\n" * 2000)}]'
text r
keys home
wait_for "text nested too deeply to render"
keys end
wait_for "… truncated · o to open in browser"
keys home

step "hostile text does not change the terminal"
gh_pr '"\u001b]0;PWNED\u0007\u001b[2J\u001b[31m\u202e" as $x | .title = "Bad \($x)title 中😀" | .body = "Bad \($x)body"
	| .author.login = "an\($x)n" | .comments = [{author: {login: "b\($x)ob"}, body: "Bad \($x)comment"}]
	| .statusCheckRollup = [{name: "bad \($x)check\non two lines", conclusion: "FAILURE"}]'
text r
wait_for "title 中😀 #7" "Bad ]0;PWNED[2J[31mbody" "Bad ]0;PWNED[2J[31mcomment" "✗ bad ]0;PWNED[2J[31mcheck"
wait_line "✗ bad" "on two lines"
! title_has PWN || fail "a pull request changed the title of the block"

step "the pull request fits a narrow pane, and a click hits the right line there"
gh_pr '.title = "A long title " + ("word " * 20) + "end" | .headRefName = "a-long-branch-name" * 8
	| .body = "| a | b |\n|---|---|\n| 1 | " + ("cell " * 40) + "|\n\n```\n" + ("x" * 300) + "\n```"'
text r
wait_for "A long title"
resize_through 40x15 10x3 40x15
wait_for "A long title" "→ release  by ann"
rm -f "$work/opened"
gh_pr '.title = "word " * 20 | .body = "[docs](https://example.com/docs)"'
text r
click docs
poll "the link does not open" file_is "$work/opened" "https://example.com/docs"
resize 120 30
gh_pr .
text r
wait_for "Add b #7"

step "a failed read keeps the pull request and says why"
forge gh "echo 'HTTP 502: Bad Gateway' >&2; echo more >&2; exit 1"
text r
wait_for "refresh failed: gh pr: HTTP 502: Bad Gateway" "Add b #7" "The body."

step "a branch switch shows the pull request of the new branch"
gh_pr .
# by_branch SCRIPT makes gh run SCRIPT on the branch other.
by_branch() {
	forge gh "case \$(cat .git/HEAD) in
	*/feat) cat '$work/pr.json' ;;
	*/other) $1 >&2; exit 1 ;;
	*) echo 'could not determine current branch' >&2; exit 1 ;;
	esac"
}
by_branch "echo 'HTTP 502: Bad Gateway'"
git -C "$pr_repo" checkout -q other
wait_line "  gh pr: HTTP 502: Bad Gateway"
lacks "Add b" "│ GitHub" || fail "the old pull request still shows"
by_branch "echo 'no pull requests found for branch \"other\"'"
text r
wait_for "no pull request for this branch"
text o
wait_for "no PR to open"
git -C "$pr_repo" checkout -q feat
wait_for "Add b #7"

step "a detached HEAD, as in a rebase, keeps the pull request"
git -C "$pr_repo" checkout -q --detach
wait_for "refresh failed: gh pr: could not determine current branch" "Add b #7"
git -C "$pr_repo" checkout -q feat

step "a commit reads the pull request again"
gh_pr '.title = "After the commit"'
git -C "$pr_repo" commit -q --allow-empty -m empty
wait_for "After the commit #7"

step "the pull request comes from upstream, if there is one"
git -C "$pr_repo" remote add upstream https://example.com/o/r.git
git -C "$pr_repo" checkout -q other
wait_for "the remote is not on GitHub, GitLab, or Azure DevOps"
git -C "$pr_repo" remote remove upstream
text r
wait_for "After the commit #7"
git -C "$pr_repo" checkout -q feat

step "q quits while gh hangs"
rm "$work/pr.pid"
forge gh "echo \$\$ > '$work/pr.pid'; exec sleep 100"
text r
poll "gh does not start" test -s "$work/pr.pid"
quit
poll "the gh that hangs still runs" gh_gone

step "without a remote, a tool or a login, the tab says what is missing"
git -C "$pr_repo" remote remove origin
rm -f "$pr_tools/gh"
start "$pr_repo" -config "$pr_config"
resize 120 30
text 3
wait_for "no git remote"
remote https://github.com/o/r.git
text r
wait_for "gh is not installed"
remote https://gitlab.com/o/r.git
text r
wait_for "glab is not installed"
remote https://dev.azure.com/o/p/_git/r
text r
wait_for "az is not installed"
remote https://example.com/github.com/r.git
text r
wait_for "the remote is not on GitHub, GitLab, or Azure DevOps"
forge gh "printf 'To get started with GitHub CLI, please run:  gh auth login\nAlternatively, populate a variable.\n' >&2; exit 4"
remote git@github.com:o/r.git
text r
wait_for "To get started with GitHub CLI, please run: gh auth login"

step "a host from the settings picks the tool"
gh_pr '.url = "https://git.corp/o/r/pull/7"'
remote ssh://git@git.corp:22/o/r.git
text r
wait_for "https://git.corp/o/r/pull/7"
file_has "$work/pr.calls" "GH_HOST=git.corp" || fail "gh does not get the host"

step "glab shows a merge request with its comments"
forge glab "case \$2 in
	view) echo '{\"iid\": 8, \"title\": \"An MR\", \"state\": \"opened\", \"web_url\": \"https://lab.corp/o/r/-/merge_requests/8\",
		\"description\": \"MR body.\", \"source_branch\": \"feat\", \"target_branch\": \"main\", \"author\": {\"username\": \"lee\"}}' ;;
	note) echo '[{\"notes\": [{\"body\": \"added 1 commit\", \"system\": true, \"author\": {\"username\": \"lee\"}},
		{\"body\": \"A note.\", \"author\": {\"username\": \"max\"}}]}]' ;;
	esac"
remote git@lab.corp:o/r.git
text r
wait_for "│ GitLab" "An MR #8" "● open  feat → main  by lee" "MR body." max "A note."
lacks "added 1 commit" || fail "a system note shows as a comment"
text o
wait_for "opened MR in browser"
poll "the merge request does not open" file_has "$work/opened" "https://lab.corp/o/r/-/merge_requests/8"
forge glab "printf '\n   ERROR  \n\n  No open merge request available for \"feat\".\n\n' >&2; exit 1"
text r
wait_for "no pull request for this branch"

step "az shows a pull request"
az_pr() {
	forge az "echo '[{\"pullRequestId\": 9, \"title\": \"On Azure\", \"status\": \"$1\", \"description\": \"Azure body.\",
		\"sourceRefName\": \"refs/heads/feat\", \"targetRefName\": \"refs/heads/main\", \"createdBy\": {\"displayName\": \"Kim Lee\"},
		\"repository\": {\"webUrl\": \"https://tfs.corp/p/_git/r\"}}]'"
}
az_pr active
remote https://tfs.corp/p/_git/r
text r
wait_for "│ Azure DevOps" "On Azure #9" "● open  feat → main  by Kim Lee  https://tfs.corp/p/_git/r/pullrequest/9" "Azure body."
az_pr completed
text r
wait_for "● merged"
az_pr abandoned
text r
wait_for "● closed"
forge az "echo '[]'"
text r
wait_for "no pull request for this branch"
quit
