---
name: rexdiff-design
description: Architecture, API design philosophy, package boundaries, and hard invariants of rexdiff. Read before designing, refactoring, adding packages/APIs, or changing core behavior.
---

# rexdiff Design Philosophy & Invariants

## Philosophy

1. **Standard library first**: Never write an ad hoc helper when Go's stdlib (`go.mod` version and upward) already provides a better, more tested solution. Only add custom code when stdlib cannot express a security, performance, or terminal-semantics requirement (e.g., `proc.LookPath` rejecting relative `PATH` entries, `termtext` stripping bidi/control chars, `tui.lowerASCII` preserving UTF-8 byte offsets), and document why in a brief comment.
2. **Minimal exported surface & zero dead code**: Only export a symbol from `internal/*` if another package actually imports it (or it is an explicit `export_test.go` seam). Never leave unreachable functions, unused helpers, or dead parameters—CI enforces `unused`, `unparam`, `unconvert`, and whole-program `deadcode` (`golang.org/x/tools/cmd/deadcode`).
3. **Concrete wiring, zero speculative interfaces**: `internal/tui` and `cmd/rexdiff` consume `*vcs.Repo`, `*rex.Client`, and `*update.Installer` directly. Do not invent interfaces for single implementations or create separate packages for single-caller UI helpers—keep UI-only helpers unexported in `internal/tui`.
4. **One vocabulary per package**: No adapter types, duplicate option structs (`FileOptions` vs `Options`), or fluent builders where a plain options struct suffices. Design caches and trackers so their zero value is ready to use.

## Package Layout & Dependency DAG (enforced by `depguard`)

```text
cmd/rexdiff/        Composition root: flags, process env, Rex Lua install/uninstall, self-exec restart
internal/
  proc/             Subprocess execution + causal contexts (stdlib only)
  termtext/         Terminal text sanitization & tab expansion (stdlib only)
  vcs/              Pure Git, forge PRs, watcher (proc, termtext; zero UI/fuzzy deps)
  render/           Diff, single-file, cell↔source mapping, Markdown & PR <details> (termtext)
  review/           Comments, line tracking, formatting, flock store (termtext, znkr.io/diff; zero UI deps)
  rex/              Rex CLI client, typed EventKind, SendReview, Float, TurnTracker (proc)
  update/           GitHub release check & brew/go/binary installer (proc)
  tui/              Bubble Tea UI consuming concrete libs; owns unexported tree.go, fuzzy.go,
                    editor_cmd.go, clipboard.go
  testgit/          Test-only git fixture helper
test/               Black-box PTY, script, and crash-point tests
```

Library packages under `internal/` never import each other (only leaf helpers `internal/proc` and `internal/termtext`) and never import `internal/tui`.

## Hard Invariants

- **Single env boundary**: Only `cmd/rexdiff/main.go` reads the process environment (`os.Environ()`). Pass `env []string` explicitly everywhere else (enforced by `forbidigo`).
- **Causal contexts & subprocesses**: Never call `context.With*`, `context.Background`, or `context.TODO` directly (enforced by `forbidigo`). Use `internal/proc` (`proc.WithCancel`, `proc.WithTimeout`, `proc.ContextErr`, `proc.Command`, `proc.Head`), end with `cancel(nil)` on completion, and return `context.Cause(ctx)`.
- **Error wrapping**: Wrap every error leaving a package once with operation and input (`fmt.Errorf("load %s: %w", path, err)`). Pass the binary name (e.g. `"rex"`) to `proc.Error` so missing-binary messages stay `"<tool> is not installed"`.
- **Terminal safety**: Sanitize all untrusted text from git, Rex, or forges with `internal/termtext` (`Plain`, `Quote`, `ExpandTabs`), including fallback paths (e.g. `render.PRDetails` source fallback).
- **Git saved refs (`internal/vcs`)**: All `refs/worktree/rexdiff/*` invariants stay inside `internal/vcs`:
  - `SavedBase`/`SaveBase` always store a blob object.
  - `SavedTurn` returns `"", false` whenever `turn-base` is absent (ignoring stale `turn-end`).
  - `SaveTurn(ctx, tree, ended)` updates `turn-base` and `turn-end` atomically in a single `git update-ref --stdin -z` transaction.
- **Line-tracking parity**: `review.Comment.Follow` and `render.MovedLines` must share the exact same `textdiff.Edits(newText, oldText, textdiff.IndentHeuristic(), ...)` + `fastDiffLines = 10_000` (`zdiff.Fast()`) algorithm (`TestFollowMovedLinesParity`).
- **Crash-safety (`test/crash_test.go`)**: `internal/review/store.go`, `internal/tui/resume.go`, and `internal/update/update.go` are overlaid with `test/crashos`. Preserve their `"\t\"os\"\n"` import, add any new `os` symbols used there to `test/crashos/crashos.go`, and add any new user-data persistence file to `crashFiles`.
- **Derived code**: Keep `// Derived from charmbracelet/crush (FSL-1.1-MIT). See ../DERIVED.md.` on the 6 files listed in `internal/DERIVED.md`.
- **Cross-platform**: `cmd/rexdiff` must cross-compile cleanly for Linux (`amd64`, `arm64`) as well as macOS.

## Verification Gate

```sh
go vet ./...
go fix -diff ./...
go mod tidy -diff
golangci-lint run
go run golang.org/x/tools/cmd/deadcode@v0.54.0 ./cmd/rexdiff
GOOS=linux GOARCH=amd64 go build -o /dev/null ./cmd/rexdiff
GOOS=linux GOARCH=arm64 go build -o /dev/null ./cmd/rexdiff
go test -count=2 -shuffle=on ./internal/proc/... ./internal/termtext/... ./internal/vcs/... ./internal/render/... ./internal/review/... ./internal/rex/... ./internal/update/...
go test -race -count=1 ./internal/...
go test -race -count=1 -parallel 8 ./test
```
