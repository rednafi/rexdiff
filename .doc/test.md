# Tests

![How rexdiff is tested](../.asset/test.svg)

rexdiff has library tests and black-box tests.

## Library tests

- Each library is tested through its public API only, in `package x_test`.
- A test that needs git runs real git in a temporary repository. `internal/testgit`
  hides your git config, so hooks and signing do not change the result.
- A test uses the real limits of a library. A hook in `export_test.go` lowers a limit only
  if the real size makes the test slow, or sets a clock that does not move.
- A test gives the library its own environment, with fake tools on its own `PATH`. No
  test changes the environment of the process, so all of them run in parallel.

## Black-box tests

- `TestSim` in `tui/sim_test.go` runs the model with a seed that picks the order of keys,
  messages, and time. `tui/reload_test.go` uses the same clock for fixed scenes: the agent
  edits a file, or git fails.
- The tests in `test/` build the binary and use it as you do.
- Each test types keys and clicks through a terminal emulator, and reads the screen.
- A test waits for the screen or for a file, never for a fixed time.
- Some tests wait for a line in the debug log, for example `msg="turn start"`.
- The scripts in `test/testdata/script` test the commands, for example `install`, with
  testscript.
- Shell scripts stand in for rex, gh, the clipboard, and the editors. The fake rex
  prints output recorded from a real Rex.
- The black-box tests run one at a time, because each one is a real program in a
  terminal.
- The perf tests in `test/perf_test.go` time the program on large repositories. They run
  only if `REXDIFF_PERF` names a directory for the repositories. The libraries have Go
  benchmarks: `go test -bench . ./diff ./vcs ./internal/tree`.

## End-to-end tests

`test/e2e.sh` runs rexdiff in a real Rex, as you do. It prints one line for each step:

```sh
REXDIFF_REX=$(which rex) test/e2e.sh        # all the files, one for each CPU at a time
REXDIFF_REX=$(which rex) test/e2e.sh -j 4   # 4 files at a time
REXDIFF_REX=$(which rex) test/e2e.sh 06     # only test/e2e/06-comment.sh
```

- The files in `test/e2e` follow the sections of the [user guide](user.md). Each one has its
  own session, agent and repository from `lib.sh`, and stops at its first failure.
- A step is a sentence about what rexdiff does. It waits until the screen shows a whole
  frame with the result, never for a fixed time.
- `test/e2e/COVERAGE.md` says which step or Go test covers what, and what nothing covers.
  `test/e2e.sh` fails if a key has no step there.
- `test/e2e/rex.sh` checks that rex still prints JSON in the shapes that the fake rex
  records.
- `test/e2e/pending` has the steps for known problems. When you fix one, see its step pass,
  and move it to the file of its section. Run one with
  `REXDIFF_REX=$(which rex) sh test/e2e/pending/NAME.sh`.
- `REXDIFF_E2E_KEEP=1` keeps the files of a run, such as the debug log.
