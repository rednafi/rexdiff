---
name: go-style
description: Go style guide for rexdiff (clarity, package design, naming, errors, concurrency, and testing). Use when writing or reviewing Go code in this repository.
---

# Go Style Guide

Follow Effective Go, Go Code Review Comments, and the Google Go Style Guide, with these concrete rules for `rexdiff`:

## Package & API Design
- **Concrete by default**: wire concrete types (`*vcs.Repo`, `*rex.Client`, `*update.Installer`). Do not introduce interfaces for single implementations or speculative mocking.
- **No wrapper/adapter packages**: single-caller UI helpers live unexported in `internal/tui` (e.g. `tree.go`, `fuzzy.go`, `editor_cmd.go`, `clipboard.go`).
- **One vocabulary per package**: avoid duplicate option structs, row adapters, or fluent builders when a plain options struct works.
- **Zero value useful**: design types like `render.Cache`, `render.MarkdownCache`, `review.Comments`, `rex.TurnTracker`, and `proc.Head` so their zero value is ready to use.

## Naming & Receivers
- **Avoid stutter**: `render.File` instead of `render.RenderFile`; `review.Store` instead of `review.ReviewStore`.
- **Short, consistent receivers**: 1–2 letters (`r` for `*Repo`, `m` for `*model`, `c` for `*Client`), never `this` or `self`.
- **Value vs pointer receivers**: use value receivers for small immutable/value types (`Tally.Total()`, `Row.Line()`, `Theme.dark()`); use pointer receivers when mutating or holding locks/large state.

## Control Flow & Errors
- **Early returns**: handle errors and edge cases first; keep the happy path unindented.
- **Wrap once at package boundaries**: `fmt.Errorf("load %s: %w", path, err)` with operation and input. Do not double-wrap inside the same package.
- **Typed/sentinel inspection**: use `errors.Is` and `errors.AsType[T]` (never `errors.As` or string matching when a sentinel/type exists).
- **Clean missing-binary errors**: pass the binary name (e.g. `"rex"`) to `proc.Error` so messages stay `"<tool> is not installed"`.

## Contexts & Concurrency
- **Context first**: `ctx context.Context` is always the first parameter; never store a `context.Context` in a struct (except `tui.model` for Bubble Tea's `tea.Model` interface, with `//nolint:containedctx`).
- **Causal cancellation**: always create contexts via `internal/proc` (`proc.WithCancel`, `proc.WithTimeout`, `proc.ContextErr`), end with `cancel(nil)` on normal completion, and return `context.Cause(ctx)` (not `ctx.Err()`).
- **Clear ownership**: every goroutine must have a bounded lifetime and stop on `ctx.Done()`. Prefer `sync.WaitGroup.Go`. Document single-goroutine state machines explicitly (e.g. `TurnTracker`, `Cache`).

## Comments & Formatting
- Format with `gofmt` / `gofumpt` (enforced by `golangci-lint`).
- Every exported type, function, method, and const block has a doc comment starting with its name.
- Comment *why* (invariants, git/terminal quirks, security boundaries), not *what*.

## Testing
- Prefer table-driven tests with `t.Parallel()`, `t.Helper()`, `t.TempDir()`, and `t.Context()`.
- Test library packages through their public API (`package foo_test`) unless testing unexported invariants directly.
- Use `b.Loop()` in benchmarks and `testing/synctest` for deterministic time/concurrency tests instead of `time.Sleep`.
