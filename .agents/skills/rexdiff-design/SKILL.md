---
name: rexdiff-design
description: Architecture, API design philosophy, package boundaries, and hard invariants of rexdiff. Read before designing, refactoring, adding packages/APIs, or changing core behavior.
---

# rexdiff Design Philosophy & Invariants

## Philosophy (in priority order)

1. **Correctness and readability first**: Never trade correctness or clarity for cleverness or line-count reduction.
2. **Pragmatic stdlib-first**: Lean on Go's standard library (`go.mod` version and upward) instead of writing ad hoc helpers. When a real domain problem warrants an established dependency (e.g., `znkr.io/diff`, `chroma`, `goldmark`/`glamour`, `sahilm/fuzzy`, Bubble Tea), use it rather than rebuilding the universe—while keeping leaf packages (`proc`, `termtext`) stdlib-only. Only add custom helpers when stdlib cannot express a security, performance, or terminal-semantics requirement (e.g., `proc.LookPath` rejecting relative `PATH` entries, `termtext` stripping bidi/control chars, `tui.lowerASCII` preserving UTF-8 byte offsets), and document why.
3. **Cohesive APIs, zero unnecessary abstraction**: Put an operation and its invariants behind one clean API in the package that owns them (e.g., `rex.Client.SendReview`, `vcs.Repo.SaveTurn`). Consume concrete types (`*vcs.Repo`, `*rex.Client`, `*update.Installer`) directly—no speculative interfaces, no adapter types, no duplicate option structs, no fluent builders, and no separate packages for single-caller UI helpers (keep them unexported in `internal/tui`).
4. **Minimal exported surface & zero dead code**: `rexdiff` is a CLI, not a Go library—all non-`cmd` packages live under `internal/`. Only export a symbol if another package imports it (or it is an explicit `export_test.go` seam). Never leave unreachable functions or dead parameters (`unused`, `unparam`, `unconvert`, and whole-program `deadcode` are enforced in CI).

## Package Layout & Dependency DAG (strict allowlists in `depguard`)

```text
cmd/rexdiff/        Composition root: flags, process env, Rex Lua install/uninstall, self-exec restart
internal/
  proc/             Subprocess execution + causal contexts (stdlib only)
  termtext/         Terminal text sanitization & tab expansion (stdlib only)
  vcs/              Pure Git, forge PRs, watcher (proc, termtext)
  render/           Diff, single-file, cell↔source mapping, Markdown & PR <details> (termtext)
  review/           Comments, line tracking, formatting, flock store (termtext, znkr.io/diff)
  rex/              Rex CLI client, typed EventKind, SendReview, Float, TurnTracker (proc)
  update/           GitHub release check & brew/go/binary installer (proc)
  tui/              Bubble Tea UI consuming concrete libs; owns unexported tree.go, fuzzy.go,
                    editor_cmd.go, clipboard.go
  testgit/          Test-only git fixture helper
test/               Black-box PTY, script, and crash-point tests
```

## Hard Invariants

- **Single env & subprocess boundary**: Only `cmd/rexdiff/main.go` reads process env; pass `env []string` explicitly everywhere else. Launch subprocesses and create cancel/timeout contexts exclusively through `internal/proc` (`forbidigo`-enforced; `context.WithoutCancel` is allowed where intentional), end with `cancel(nil)`, and return `context.Cause(ctx)`.
- **Error wrapping**: Wrap every error leaving a package once with operation and input (`fmt.Errorf("load %s: %w", path, err)`). Pass the binary name (e.g. `"rex"`) to `proc.Error` so missing-binary errors stay `"<tool> is not installed"`.
- **Terminal safety & resource bounds**: Sanitize all untrusted text from git, Rex, or forges with `internal/termtext`, including fallback paths (`render.PRDetails` source fallback). Bound untrusted input sizes, PR Markdown work budgets (shared across PR body + comments), caches, and recursion depths (`maxFindRepoDepth`, `maxDiffBytes`, `maxPRTextBytes`, etc.).
- **Path containment & atomic writes**: Read untrusted repo files via `os.OpenRoot` + `IsRegular()`. Write user/config files atomically preserving symlinks and permissions (`cmd/rexdiff/install.go`'s `writeFileAtomic`).
- **Git saved refs (`internal/vcs`)**: Hide all `refs/worktree/rexdiff/*` invariants inside `internal/vcs` (`SavedBase`/`SaveBase` store a blob; `SavedTurn` returns `"", false` if `turn-base` is absent; `SaveTurn(ctx, tree, ended)` updates `turn-base` and `turn-end` atomically in one `git update-ref --stdin -z` transaction).
- **Line-tracking parity**: `review.Comment.Follow` and `render.MovedLines` must share the exact same `textdiff.Edits(newText, oldText, textdiff.IndentHeuristic(), ...)` + `fastDiffLines = 10_000` (`zdiff.Fast()`) algorithm (`TestFollowMovedLinesParity`).
- **Crash-safety (`test/crash_test.go`)**: `internal/review/store.go`, `internal/tui/resume.go`, and `internal/update/update.go` are overlaid with `test/crashos`. Preserve `"\t\"os\"\n"`, add any new `os` symbols used there to `test/crashos/crashos.go`, and add any new user-data persistence file to `crashFiles`.
- **Derived code & cross-platform**: Keep the FSL-1.1-MIT header on the 6 files in `internal/DERIVED.md`, and keep `cmd/rexdiff` cross-compiling cleanly for Linux (`amd64`, `arm64`) and macOS.

## Verification Gate

```sh
go vet ./...
go fix -diff ./...
go mod tidy -diff
golangci-lint run
out=$(go run golang.org/x/tools/cmd/deadcode@v0.54.0 ./cmd/rexdiff) && [ -z "$out" ] || { printf '%s\n' "$out" >&2; exit 1; }
GOOS=linux GOARCH=amd64 go build -o /dev/null ./cmd/rexdiff
GOOS=linux GOARCH=arm64 go build -o /dev/null ./cmd/rexdiff
go test -count=2 -shuffle=on ./internal/proc/... ./internal/termtext/... ./internal/vcs/... ./internal/render/... ./internal/review/... ./internal/rex/... ./internal/update/...
go test -race -count=1 ./internal/...
go test -race -count=1 -parallel 8 ./test
```
