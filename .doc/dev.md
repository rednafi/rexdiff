# Development

You need Go at the version in `go.mod`, git, and golangci-lint v2.15.0:

```sh
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
```

## Run a change in Rex

```sh
./dev.sh
```

This builds rexdiff and opens it beside an "agent" pane in the Rex session
`rexreview-test`. Run it again after each change. The log is in `/tmp/rexdiff.log`. Set
`REXDIFF_DEMO` to show another repository.

Outside Rex, `go run ./cmd/rexdiff` works in any git repository, but cannot send.

## Check

Run the canonical verification gate in [`.agents/skills/rexdiff-design/SKILL.md`](../.agents/skills/rexdiff-design/SKILL.md), plus:

```sh
go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...
```

To run the tests against a real Rex too:

```sh
REXDIFF_REX=$(which rex) go test ./test/
REXDIFF_REX=$(which rex) test/e2e.sh
```

`test/e2e.sh` also needs jq.

## Release

```sh
gh release create vX.Y.Z
```

GitHub Actions runs the tests again, builds the binaries, and updates the Homebrew cask.

## Rules

- Clean text from git, Rex, or a pull request with `internal/termtext` before you show
  it.
- Start a program and make causal contexts with `internal/proc` (`proc.Command`, `proc.WithCancel`, `proc.WithTimeout`, `proc.ContextErr`), so that each timeout and each cancel has a cause.
  End it with `cancel(nil)` when the work is done: the cause is then "<name>: done". Give
  `cancel` an error when you stop the work early.
- When a context is done, return `context.Cause(ctx)`, not `ctx.Err()`.
- In `internal/tui`, run slow work with `m.timed` or `m.stoppable`. A call into `internal/update` is the
  exception, because `internal/update` sets its own time limits.
- Keep the crush notice in each file that `internal/DERIVED.md` lists.
- Write commit messages in this form: `fix(tui): keep the view on failed reloads`.
