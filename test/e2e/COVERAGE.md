# What the end-to-end steps cover

The steps run in a real Rex, the Go tests in a terminal emulator with a fake Rex. A name
such as `06-comment` is a file of steps in this directory. `TestSend*` stands for all the
tests that start with `TestSend`. CI does not run the steps, so what can lose text, send to
the wrong place or show something false has a Go test too. The files `day-*.sh` tell stories
of a day of work, and show that the parts work together. Read them first if you are new here.

## Behaviors

| Behavior                                                  | Steps                                 | Go tests                                           |
| --------------------------------------------------------- | ------------------------------------- | -------------------------------------------------- |
| Install, uninstall, old settings files                    | `install`                             | TestScripts, TestMigrateLua*                       |
| The toggle key: open, close, place, errors                | `install`, `02-pick`                  |                                                    |
| Update: download, bad checksum, restart at the same place | `install`                             | TestUpdate*, TestBrew*, TestResumeState            |
| The flags and the command line                            | `errors`                              | TestScripts, TestStartErrors                       |
| Worktrees, detached HEAD, no commit, broken git           | `errors`, `04-scopes`                 | TestBaseAfterGitError, TestWatchFails              |
| The lists of repositories and submodules                  | `02-pick`, `02-submodules`            | TestSwitch*, TestSubmodule*, TestSlowStart         |
| Movement, the file list, notes in place of a diff         | `03-read`, `05-split`                 | TestChanges                                        |
| Folds, wrap, sideways scroll, go to line, find            | `03-find`                             | TestFind*                                          |
| Rendered Markdown and its limits                          | `03-markdown`                         | TestMarkdown*                                      |
| Clicks, drags and the wheel                               | `03-mouse`, and the file of each part | TestMouse, TestClickHints                          |
| Editors: which one, its arguments, its place              | `03-edit`                             | TestEditorWithoutPane                              |
| The four scopes against git                               | `04-scopes`                           | TestScopes                                         |
| The base branch and the commits                           | `04-commits`                          | TestBase*, TestCommitRange, TestSlowCommitPicker   |
| The last turn, with one agent and with several            | `04-turns`                            | TestTurn*, TestEventsStop                          |
| Side by side                                              | `05-split`, `03-find`                 |                                                    |
| The comment box                                           | `06-comment`                          | TestInputCursor                                    |
| Edit, find and delete comments, stale comments            | `07-comments`                         | TestComment*                                       |
| Send and copy, the list of agents                         | `08-send`                             | TestSend*, TestCopy*, TestAgentPicker              |
| All the files                                             | `09-files`                            |                                                    |
| Search                                                    | `10-search`                           | TestSearch*                                        |
| The pull request on GitHub, GitLab and Azure              | `11-pr`                               |                                                    |
| Quit, signals, comments that come back                    | `12-quit`                             | TestQuit*, TestUnsent*, TestCrash*                 |
| Each setting, each moved key, wrong values                | `12-settings`                         | TestConfigNames, TestNewKeysYield, TestShiftedKeys |
| The help, the bottom line, an answer for each key         | `12-keys`                             |                                                    |
| Changes from outside while rexdiff is open                | `reload`                              | TestReload*, TestWatchFails                        |
| Sizes from 1x1 to 300x80, wide and hostile text, colors   | `sizes`                               | TestHostileText                                    |
| The JSON of Rex that the fake rex records                 | `rex`                                 |                                                    |

## Stories

| Story              | What happens                                                                |
| ------------------ | --------------------------------------------------------------------------- |
| `day-review`       | Comment, send, watch the agent work, look at its fix, send again            |
| `day-rebase`       | The agent commits and rebases under an open comment box                     |
| `day-docs`         | Docs and code in one review, rendered and as source, while the agent writes |
| `day-branches`     | Another branch, a stash and a closed pane, with comments that are not sent  |
| `day-commits`      | A review of one commit at a time, and an amend                              |
| `day-deleted-file` | The agent deletes, moves and restores the files that the user reads         |
| `day-crash`        | `kill -9`, three times                                                      |
| `day-broken-git`   | A lock, a disk that is read-only, a broken HEAD, and no `.git`              |
| `day-slow-disk`    | Each git command takes half a second, and the user does not wait            |
| `day-submodule`    | One agent in a repository, and one in its submodule                         |
| `day-agents`       | The agent asks, stops and moves away, and others come                       |
| `day-turns`        | Long and short turns, and a sleep of the laptop                             |
| `day-long-session` | The agent edits all the time while the user reads                           |
| `day-mouse`        | A change of 51 files, with the mouse                                        |
| `day-fast-typing`  | All the keys in one go                                                      |

## Not covered

| Behavior                                                                 | Why                                                                    |
| ------------------------------------------------------------------------ | ---------------------------------------------------------------------- |
| The key press of the toggle, and clicks in the Rex app                   | A Rex app must be open. The steps run the action of the key.           |
| Real editors, browsers, gh, glab and az                                  | They need a login or open a window. The steps check the calls.         |
| An update with Homebrew or `go install`                                  | It needs the network. TestBrew* has a fake brew.                       |
| The poll of the pull request each minute, and gh that hangs for a minute | A step would wait for a minute.                                        |
| Rex or a clipboard tool that hangs                                       | A step would wait for the time limit. TestCopyHangs has the clipboard. |
| The connection to Rex that breaks and comes back                         | A step would have to kill a process of the Rex server.                 |
| More than 200,000 files, and a code search that takes over 2 seconds     | The repository is too slow to make.                                    |
| How long rexdiff waits between two reloads after a slow one              | A step would have to measure time.                                     |
| The note that a submodule changed, in a rexdiff that is open             | TestSubmoduleNote checks it. It comes only with the next reload.       |
| An agent in a script that goes on with another program                   | rexdiff still takes the script for the agent. In a shell it does not.  |
| Mode 2027 of the terminal after rexdiff                                  | Bubble Tea turns it off, also if it was on before.                     |
| The place of the terminal cursor                                         | `rex capture` does not show it. TestInputCursor checks it.             |

## Keys

`test/e2e.sh` fails if a key action of `tui/keys.go` has no row here, or if a step here does
not exist.

| Action               | Key      | Step                                                                                                                    |
| -------------------- | -------- | ----------------------------------------------------------------------------------------------------------------------- |
| `down`               | `j ↓`    | `03-read`: "j and k, and the arrow keys, move one line"                                                                 |
| `up`                 | `k ↑`    | `03-read`: "j and k, and the arrow keys, move one line"                                                                 |
| `next-hunk`          | `]`      | `03-read`: "] goes through the changes, then a second press opens the next changed file"                                |
| `prev-hunk`          | `[`      | `03-read`: "] and [ skip the files without lines to show, and [ opens the last change"                                  |
| `next-file`          | `f`      | `03-read`: "f and F go to the next and previous file"                                                                   |
| `prev-file`          | `F`      | `03-read`: "f and F go to the next and previous file"                                                                   |
| `collapse`           | `←`      | `03-find`: "the arrow keys scroll a cut line, and stop at its start"                                                    |
| `expand`             | `→`      | `03-find`: "the arrow keys scroll a cut line, and stop at its start"                                                    |
| `page-up`            | `pgup`   | `03-read`: "the page keys move a page, ctrl+d and ctrl+u half a page"                                                   |
| `page-down`          | `pgdn`   | `03-read`: "the page keys move a page, ctrl+d and ctrl+u half a page"                                                   |
| `half-up`            | `ctrl+u` | `03-read`: "the page keys move a page, ctrl+d and ctrl+u half a page"                                                   |
| `half-down`          | `ctrl+d` | `03-read`: "the page keys move a page, ctrl+d and ctrl+u half a page"                                                   |
| `top`                | `home`   | `03-read`: "Home and End go to the first and the last line, and the cursor stops there"                                 |
| `bottom`             | `end`    | `03-read`: "Home and End go to the first and the last line, and the cursor stops there"                                 |
| `focus`              | `tab`    | `03-read`: "the arrow keys, the page keys, Home and End move in the file list when it has the focus"                    |
| `scope-uncommitted`  | `u`      | `04-scopes`: "u lists what differs from HEAD, staged or not"                                                            |
| `scope-branch`       | `b`      | `04-scopes`: "b adds the commits of the branch, but not the new ones of its base"                                       |
| `scope-last-turn`    | `t`      | `04-turns`: "t says that no agent works here, until one comes"                                                          |
| `scope-commits`      | `g`      | `04-commits`: "g goes back to the picked commits without the list"                                                      |
| `base-pick`          | `B`      | `04-commits`: "B lists the PR base, the default branch, then the newest branches"                                       |
| `commit-pick`        | `G`      | `04-commits`: "G shows a merge as one commit, against its first parent"                                                 |
| `switch-submodule`   | `R`      | `02-submodules`: "R switches between the repository and its checked-out submodules without reopening rexdiff"           |
| `tab-changes`        | `1`      | `09-files`: "1 and 2 go back to the same place"                                                                         |
| `tab-all-files`      | `2`      | `09-files`: "1 and 2 go back to the same place"                                                                         |
| `tab-pr`             | `3`      | `11-pr`: "without a remote, a tool or a login, the tab says what is missing"                                            |
| `wrap`               | `w`      | `03-find`: "the next file and w start at the left again, and find stops at both matches of a cut line"                  |
| `rendered`           | `m`      | `03-markdown`: "m renders headings, lists, tables, code and quotes"                                                     |
| `split`              | `\|`     | `05-split`: "the split follows the width and the place of the file list"                                                |
| `navigator-position` | `p`      | `05-split`: "the split follows the width and the place of the file list"                                                |
| `navigator-hide`     | `z`      | `05-split`: "tab puts the focus on the file list, z gives it back to the code, and < and p do not change a hidden list" |
| `navigator-grow`     | `<`      | `05-split`: "< and > change the height of a list above or below the code"                                               |
| `navigator-shrink`   | `>`      | `05-split`: "< and > change the height of a list above or below the code"                                               |
| `select`             | `v`      | `06-comment`: "v selects lines down or up, and v or esc clears them"                                                    |
| `comment`            | `c`      | `06-comment`: "c opens the box below a removed, an added and an unchanged line"                                         |
| `edit`               | `e`      | `03-edit`: "e on a comment edits it, and not the file"                                                                  |
| `edit-diff`          | `E`      | `03-edit`: "e and E open a renamed file, and a name with shell characters"                                              |
| `delete`             | `d`      | `07-comments`: "the up arrow brings back a deleted comment, on another file too"                                        |
| `next-comment`       | `n`      | `07-comments`: "n and N go around at the ends, and scroll to the text of the comment"                                   |
| `prev-comment`       | `N`      | `07-comments`: "n and N go around at the ends, and scroll to the text of the comment"                                   |
| `comments`           | `l`      | `07-comments`: "the keys move in the list of comments, enter goes to the comment, and l closes the list"                |
| `search`             | `/`      | `10-search`: "/ lists the files, and an empty query finds no code"                                                      |
| `find`               | `ctrl+f` | `03-find`: "ctrl+f counts the matches as you type, also in a fold"                                                      |
| `goto-line`          | `:`      | `03-find`: ": from the file list goes to the code, and counts the old lines in a deleted file"                          |
| `keys`               | `?`      | `12-keys`: "? lists each key with what it does, also on a narrow pane"                                                  |
| `send`               | `s`      | `08-send`: "the agent gets the prefix, each path and range, and each line with its sign"                                |
| `copy`               | `y`      | `08-send`: "y copies a review that is too large to send"                                                                |
| `open-pr`            | `o`      | `11-pr`: "glab shows a merge request with its comments"                                                                 |
| `refresh`            | `r`      | `11-pr`: "r replaces a gh that hangs"                                                                                   |
| `quit`               | `q`      | `12-quit`: "q and ctrl+c quit at once without comments, and leave the terminal and no files"                            |
| `quit-discard`       | `Q`      | `12-quit`: "Q drops the comments and the text for good"                                                                 |
| `update`             | `U`      | `install`: "a click on another key does not update, after a failed download rexdiff goes on, and U tries again"         |
