# User guide

rexdiff shows the changes of a coding agent in a Rex pane beside the agent. You comment
on lines and send the comments to the agent.

## 1. Install

```sh
# macOS
brew tap rednafi/rexdiff https://github.com/rednafi/rexdiff
brew trust rednafi/rexdiff
brew install --cask rexdiff
rexdiff install

# Linux
v=$(curl -fsSL https://api.github.com/repos/rednafi/rexdiff/releases/latest | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p')
mkdir -p ~/.local/bin && curl -fsSL "https://github.com/rednafi/rexdiff/releases/download/$v/rexdiff-$v-linux-$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/').tar.gz" | tar -xz -C ~/.local/bin rexdiff && rexdiff install
```

With Go, use `go install github.com/rednafi/rexdiff/cmd/rexdiff@latest`, then run
`rexdiff install`.

## 2. Open rexdiff

Focus the pane of the agent and press Shift+Cmd+R. Press it again to close rexdiff. Each
window can have its own rexdiff.

![The Changes tab](../.asset/changes.png)

If the agent works in a directory above your repositories, rexdiff lists the ones up to 3
levels below it. Type to filter the list, and press Enter to open one. If there is only
one, rexdiff opens it at once.

![The list of repositories](../.asset/pick-repo.png)

If submodules of your repository have uncommitted changes, rexdiff lists the repository
and those submodules. The diff of the repository leaves out the files in its submodules.
Press `R` at any time to switch between the repository and any checked-out submodule,
changed ones first.

## 3. Read the diff

The diff is on the left. The changed files are on the right.

- `j` and `k` move one line. Home and End go to the first and the last line.
- `]` and `[` go to the next or previous change.
- `f` and `F` go to the next or previous file.
- Enter or the right arrow key on a folded row shows the unchanged lines.
- `w` turns line wrap on or off. Without wrap, the left and right arrow keys scroll
  sideways.
- `:` goes to a line number. Ctrl+F finds text in the file.
- `m` shows a Markdown file as rendered text. You can comment there too.
- Drag over the code with the mouse to copy it. Click a link to open it.
- Without wrap, Shift and the mouse wheel scroll sideways. So does a sideways swipe.
- Drag the line between the diff and the file list to resize the list.
- Tab or Shift+Tab moves to the file list and back. There, Enter opens or closes a
  directory, and goes from a file to its code. Esc also goes back to the code.
- `e` opens the file at the line in your editor. `E` opens the diff of the file there.

The editor is the `editor` setting, `$VISUAL`, `$EDITOR`, or the `core.editor` of git, in
that order. `E` works with VS Code and its forks, Zed, Vim, Neovim, and the JetBrains
editors. For another tool, set `diff_editor`. You can edit the new side, unless you look
at commits.

rexdiff reloads when a file changes. If git fails, the last line says why until it works
again.

Some files show a note instead of the diff:

- A binary file shows `binary file`.
- A file over 2 MB or 50,000 lines shows `file too large to show`.
- If the changes are over 128 MB together, the files that do not fit show `too many changes
  to show this file too`.
- If more than 20,000 files change, rexdiff shows only their number.
- A Markdown file over 512 KB shows as source.

## 4. Pick what to compare

- `u`: the uncommitted changes
- `b`: all the changes on the branch
- `t`: the changes since the last turn of the agent started, also your own
- `g`: the commits that you pick

Press `B` to pick the base branch, and `G` to pick the commits.

## 5. See both sides

Press `|` to see the old and the new code side by side. This needs 135 columns for the
code. Press `z` to hide the file list if the pane is narrow.

![Side by side](../.asset/split.png)

## 6. Comment

Put the cursor on a line, press `c`, type the comment, and press Enter. For more lines,
press `v` and move down first. You can also click or drag the line numbers.

Esc closes the box without a comment. To get the text back, open an empty box and press
the up arrow key. Press it again for the text before that one.

![Writing a comment](../.asset/comment.png)

The comment shows under its code, and moves with it. When the agent changes the code, the
comment is `stale`.

![Comments in the diff](../.asset/review.png)

## 7. Change the comments

- `e` edits the comment under the cursor. You can also click the comment.
- `d` deletes it. The up arrow key in an empty comment box brings the text back.
- `l` lists all the comments.

![The comment list](../.asset/list.png)

## 8. Send the review

Press `s`. rexdiff pastes the review into the input box of the agent. You press Enter. If
two or more agents work in the repository or beside rexdiff, type the number or the name of
one, or use the arrow keys, then press Enter. If the only agent works in another
repository, rexdiff asks first.

![The review in the agent](../.asset/sent.png)

Press `y` to copy the review instead. Use `y` for a review over 256 KB.

## 9. See all the files

Press `2` to see all the files of the repository. You can comment there too.

![All files](../.asset/files.png)

## 10. Search

Press `/` to find a file. Press Tab to find code.

![Search](../.asset/search.png)

## 11. See the pull request

Press `3` to see the pull request of the branch, with its comments. On GitHub, it also
shows the checks. This needs gh, glab, or az.

- `o` opens the pull request in the browser.
- The right arrow key opens the folded `<details>` blocks. The left arrow key closes
  them.

## 12. Change the settings

The settings are in `~/.config/rex/rexdiff.lua`:

```lua
local settings = {
  key = "shift+cmd+r",   -- the toggle key, or false for none
  placement = "split",   -- split, zoomed, tab, or overlay
  direction = "right",   -- of the split: right or down
  layout = "unified",    -- or split
  editor = "code -g {file}:{line}",
  diff_editor = "vimdiff {old} {new}",
  editor_placement = "right", -- right, down, or float
  keybindings = { send = { "S" } },
}
```

All the settings:

| Setting                                           | Value                                                    | Default              |
| ------------------------------------------------- | -------------------------------------------------------- | -------------------- |
| `key`                                             | the toggle key, or `false` for none                      | `"shift+cmd+r"`      |
| `placement`                                       | `split`, `zoomed`, `tab`, or `overlay`                   | `split`              |
| `direction`                                       | of the split: `right` or `down`                          | `right`              |
| `layout`                                          | `unified` or `split`                                     | `unified`            |
| `default_scope`                                   | `uncommitted`, `branch`, or `last-turn`                  | `uncommitted`        |
| `markdown_view`                                   | `source` or `rendered`                                   | `source`             |
| `file_list`                                       | `right`, `bottom`, `left`, or `top`                      | `right`              |
| `file_list_width`                                 | columns of a list at the side, 16 or more                | a share of the pane  |
| `diff_signs`                                      | `true` shows `+` and `-`, not colored bars               | `false`              |
| `editor`                                          | the command for `e`, with `{file}` and `{line}`          | see section 3        |
| `diff_editor`                                     | the command for `E`, with `{old}`, `{new}`, and `{line}` | see section 3        |
| `editor_placement`                                | of a terminal editor: `right`, `down`, or `float`        | `right`              |
| `url_opener`                                      | the command that opens a link, with `{url}`              | `open` or `xdg-open` |
| `review_prefix`                                   | text above the comments of each review                   | none                 |
| `focus_agent_after_send`                          | `false` keeps the focus in rexdiff                       | `true`               |
| `github_host`, `gitlab_host`, `azure_devops_host` | the host name of your own server                         | none                 |
| `keybindings`                                     | a list of keys for each action                           | see `?`              |

A GUI editor, such as `code -g`, opens its own window with each `editor_placement`.

The key actions are `down`, `up`, `page-down`, `page-up`, `half-down`, `half-up`, `top`,
`bottom`, `next-hunk`, `prev-hunk`, `next-file`, `prev-file`, `expand`, `collapse`,
`focus`, `scope-uncommitted`, `scope-branch`, `scope-last-turn`, `scope-commits`,
`base-pick`, `commit-pick`, `switch-submodule`, `tab-changes`, `tab-all-files`, `tab-pr`,
`wrap`, `rendered`, `split`, `navigator-position`, `navigator-hide`, `navigator-grow`,
`navigator-shrink`, `select`, `comment`, `edit`, `edit-diff`, `delete`, `next-comment`,
`prev-comment`, `comments`, `search`, `find`, `goto-line`, `send`, `copy`, `open-pr`,
`refresh`, `keys`, `quit`, and `quit-discard`. The keys that you give an action replace its
default keys. If you give one of the keys Home, End, `E`, or `R` to another action, your
setting wins.

After a change, run `rex config reload`.

Press `?` to see all the keys.

![All keys](../.asset/help.png)

Press `U` to update when the bottom line shows a new version. Press `q` or Ctrl+C to
quit. While Find or a list is open, Ctrl+C only closes that. If there are unsent comments,
rexdiff asks first, and `Q` then drops them. If you close the pane with Shift+Cmd+R, your
comments come back the next time.
`rexdiff uninstall` removes rexdiff from Rex.
