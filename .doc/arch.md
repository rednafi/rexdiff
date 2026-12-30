# Architecture

rexdiff is a Bubble Tea program in a Rex pane. It reads the repository with git, finds
the agents with rex, and pastes the review into the agent with rex. It talks to both
through their command-line tools.

![The packages of rexdiff](../.asset/arch.svg)

The diagram comes from `.asset/arch.json`. To edit it, open `.asset/arch.excalidraw` on
excalidraw.com.

## Packages

- `internal/tui` has the screen and all the state. It consumes the concrete libraries below and owns unexported UI helpers (tree, fuzzy search, editor commands, clipboard).
- `internal/render` draws file diffs, single files, Markdown diffs, and PR `<details>` in the terminal.
- `internal/review` stores, tracks, formats, and persists review comments.
- `internal/vcs` runs git, and gh, glab, or az for the pull request.
- `internal/rex` runs rex and tracks agent turns.
- `internal/update` finds and installs a new release.
- `internal/proc` and `internal/termtext` are stdlib-only leaf helpers for subprocesses, causal contexts, and terminal text sanitization.
- `cmd/rexdiff` reads the flags, runs `rexdiff install`, and starts `internal/tui`. After an update,
  it starts the new rexdiff in the same terminal.

## Rules of the design

- The libraries do not import each other (enforced by `depguard` in `.golangci.yml`), and `internal/tui` uses only their public API.
- Only `cmd/rexdiff` reads the environment of the process. It gives the environment to
  the libraries as a value.
- Bubble Tea runs the model on one goroutine. Slow work runs in a command with a time
  limit, and sends back a message.
- Each scope compares two git trees. rexdiff makes the tree of your files with a private
  index, so the real index does not change.
- Lua does only the Rex part: the key and the action that opens the pane. Your settings
  are in `rexdiff.lua`. rexdiff writes the action to `rexdiff_toggle.lua`.
- When the right behavior is not clear, rexdiff does what herdr-reviewr does.
