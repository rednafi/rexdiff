# AGENTS.md

Design contract and guardrails for `rexdiff`. Keep changes small, stdlib-first, and aligned with the package boundaries below.

## Repo Skills (Read Before Editing Go Code)

- [`.agents/skills/go-style/SKILL.md`](.agents/skills/go-style/SKILL.md) — Go style, package design, naming, errors, concurrency, and testing rules.
- [`.agents/skills/go-modernize/SKILL.md`](.agents/skills/go-modernize/SKILL.md) — Go 1.27 modernize & standard-library-first rules (`go fix` + stdlib replacement table).

## Package Layout & Dependency DAG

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
  tui/              Bubble Tea UI consuming concrete *vcs.Repo, *rex.Client, *update.Installer;
                    owns unexported UI-only helpers (tree.go, fuzzy.go, editor_cmd.go, clipboard.go)
  testgit/          Test-only git fixture helper
test/               Black-box PTY, script, and crash-point tests
```

- **Enforced by `depguard` in `.golangci.yml`**: library packages under `internal/` do not import each other (only leaf helpers `internal/proc` and `internal/termtext`), and none of them import `internal/tui` or UI libraries (except `internal/render`).
- **No speculative interfaces**: wire concrete `*vcs.Repo`, `*rex.Client`, and `*update.Installer` directly in `internal/tui` and `cmd/rexdiff`. Do not create wrapper/adapter packages for single-caller UI helpers—keep them unexported in `internal/tui`.
- **Minimal exported surface & zero dead code**: keep everything unexported unless another package actually imports it (or it is an explicit `export_test.go` test seam). Never leave unused functions, constants, types, or parameters; `unused`, `unparam`, `unconvert`, and whole-program `deadcode` (`golang.org/x/tools/cmd/deadcode`) are enforced in CI.
- **Single env boundary**: only `cmd/rexdiff/main.go` reads the process environment (`os.Environ()`). Pass `env []string` explicitly everywhere else (enforced by `forbidigo`).

## Go 1.27 & Standard Library First

- Prefer the Go 1.27 standard library over ad hoc helpers:
  - `encoding/json/v2` (`json.MarshalWrite`, `json.UnmarshalRead`, `omitzero`)
  - `fs.Glob(os.DirFS(...), ...)` instead of `filepath.Glob` + custom glob quoting
  - `os.OpenRoot`, `filepath.Localize` for path containment
  - `errors.AsType[T]`, `cmp.Or`, `min`/`max`, `clear`, `new(expr)`
  - `sync.WaitGroup.Go`, `sync.OnceFunc`
  - `strings.Cut`, `strings.CutLast`, `strings.CutPrefix`/`CutSuffix`, `strings.Lines`, `strings.SplitSeq`, `strings.FieldsSeq`, `strings.FieldsFuncSeq`
  - `slices.*`, `maps.*`, `iter.Seq` / `iter.Pull`
  - Tests: `t.Context()`, `b.Loop()`, `testing/synctest`, `t.Parallel()`
- Only write custom helpers when stdlib cannot express a security, performance, or terminal-semantics requirement (e.g. `proc.LookPath` rejecting relative `PATH` entries, `termtext` stripping bidi/control chars, `tui.lowerASCII` preserving UTF-8 byte offsets), and document why.
- Keep `go fix -diff ./...` empty.

## Core Invariants

- **Contexts & subprocesses**: never call `context.WithCancel`/`WithTimeout`/`WithDeadline` or `context.Background`/`TODO` directly (enforced by `forbidigo`). Use `internal/proc` (`proc.WithCancel`, `proc.WithTimeout`, `proc.ContextErr`, `proc.Command`, `proc.Head`). Return `context.Cause(ctx)`, not `ctx.Err()`.
- **Errors**: wrap every error leaving a package once with operation and input (`fmt.Errorf("load %s: %w", path, err)`). Keep missing-binary errors clean (e.g. `proc.Error(ctx, "rex", ...)` -> `"rex is not installed"`).
- **Terminal safety**: sanitize all untrusted text from git, Rex, or forges with `internal/termtext` (`Plain`, `Quote`, `ExpandTabs`), including fallback code paths (e.g. `render.PRDetails` source fallback).
- **Git saved refs (`internal/vcs`)**: hide all `refs/worktree/rexdiff/*` invariants inside `internal/vcs`:
  - `SavedBase`/`SaveBase` always store a blob object.
  - `SavedTurn` returns `"", false` whenever `turn-base` is absent (ignoring stale `turn-end`).
  - `SaveTurn(ctx, tree, ended)` updates `turn-base` and `turn-end` atomically in one `git update-ref --stdin -z` transaction.
- **Line-tracking parity**: `review.Comment.Follow` and `render.MovedLines` must use the exact same `textdiff.Edits(newText, oldText, textdiff.IndentHeuristic(), ...)` + `fastDiffLines = 10_000` (`zdiff.Fast()`) algorithm. Verified by `TestFollowMovedLinesParity` in `internal/tui/comment_test.go`.
- **Crash-safety (`test/crash_test.go`)**: `internal/review/store.go`, `internal/tui/resume.go`, and `internal/update/update.go` are overlaid with `test/crashos`. Keep the `"\t\"os\"\n"` import intact, add any new `os` symbols used there to `test/crashos/crashos.go`, and add any new user-data persistence file to `crashFiles`.
- **Derived code**: keep `// Derived from charmbracelet/crush (FSL-1.1-MIT). See ../DERIVED.md.` on the 6 files listed in `internal/DERIVED.md`.
- **Cross-platform**: `cmd/rexdiff` must cross-compile cleanly for Linux (`amd64`, `arm64`) as well as macOS.

## Verification Before Commit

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
