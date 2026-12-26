#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# The pull request has its own repository and its own fake gh, glab and az.
# Each tool logs its call, then runs the script pr.<tool>. No other tool is in
# the PATH, so a tool without a script is not installed.
pr_repo=$work/pr-repo
pr_tools=$work/pr-tools
all_tools=$tools_path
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

gh_pr .
start "$pr_repo" -config "$pr_config"
resize 120 24
text 3
wait_for "Add b #7"

# K8: a line that wraps on a narrow pane shifts the target of a click.
step "a click on a link works on a narrow pane"
gh_pr '.title = "word " * 20 | .body = "[docs](https://example.com/docs)"'
rm -f "$work/opened"
resize 40 24
keys home
text r
click docs
poll "the link does not open" file_is "$work/opened" "https://example.com/docs"
