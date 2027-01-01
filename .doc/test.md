# Tests

Each layer catches what the one above it cannot see.

| Layer            | Where                                         | What it catches                                                                                  |
| ---------------- | --------------------------------------------- | ------------------------------------------------------------------------------------------------ |
| Library tests    | `internal/*/*_test.go`                        | a wrong answer of `proc`, `termtext`, `vcs`, `render`, `review`, `rex`, or `update`              |
| Simulation       | `internal/tui/sim*_test.go`                   | an order of keys, file changes, turns and messages that loses the place, the text or the truth   |
| Model            | the other tests in `internal/tui`             | a wrong screen at one size, one click or one late message                                        |
| Faults           | `internal/tui/sim_faults_test.go`             | no recovery after git, rex or the disk fails                                                     |
| Screen           | `internal/tui/screen_test.go`                 | old text that stays in the terminal                                                              |
| Black-box tests  | `test/*_test.go`                              | a break in the built program: keys, mouse, flags, settings, tools, signals, data races           |
| Crash points     | `test/crash_test.go`                          | a comment that is lost when rexdiff stops, or the disk fails, at any step of a save or an update |
| End-to-end suite | `test/e2e.sh`                                 | a break between rexdiff and the real Rex                                                         |
| Bombadil         | `test/bombadil`                               | a random use of the real program that breaks a property                                          |

CI runs the first seven with the race detector. It does not run the last two.

## Where a new test belongs

Each behavior has one test, in the lowest row of the table that can check it well. That is
mostly a step of the end-to-end suite. CI does not run those steps, so a bug that crashes,
loses text, picks a wrong file or agent, or shows something false gets one fast test too.
Before you add a test, look for the one that already has the setup, and add a line or a row.

- A function of a library gives a wrong answer: a test of that library, through its public
  API.
- A bug needs an order or a moment: a script in `internal/tui/sim_cases_test.go`. It has no
  assertions, because the simulation checks its properties after each step.
- What you expect is true at all times: a property in `internal/tui/sim_props_test.go`.
- The screen is wrong after a script, and no property can know that: a scene, as in
  `internal/tui/late_test.go`.
- The screen is wrong at one of many sizes or places: a `ui`, as in
  `internal/tui/box_test.go`. It types, clicks and reads the screen fast, but has no git
  and no clock.
- A bug is in what the terminal, a tool or the operating system does: a black-box test.
- New code writes what the user typed: add its file to `crashFiles` in `test/crash_test.go`.
- The user guide has a new sentence: a step in the file of its section in `test/e2e`.

## Library tests

```sh
go test ./internal/proc/... ./internal/termtext/... ./internal/vcs/... ./internal/render/... ./internal/review/... ./internal/rex/... ./internal/update/...
```

They run the real git in a temporary repository. `internal/testgit` hides your git config
and gives each test its own `PATH`, so all of them run in parallel.

## Simulation and faults

The simulation runs the model of rexdiff on a fake clock. A seed picks what happens. The
same seed gives the same run, and a failure prints the script that leads to it.

```sh
go test ./internal/tui                                                 # a few seeds, all the cases
SIM_SEED=123 go test -run 'TestSim$' ./internal/tui                    # replay one seed
SIM_BASE=1000 SIM_SEEDS=100 go test -timeout 0 -run 'TestSim$' ./internal/tui
go test -run 'TestFaults/git_hangs' ./internal/tui                     # one fault
```

The comment at the top of `internal/tui/sim_test.go` tells you how to add a case.

## Screen

Bubble Tea sends only the cells that change. `TestScreen` plays random keys and sizes, and
compares the terminal with a full drawing of the same frame after each step. A failure names
its seed and prints the last steps. The seeds are fixed, so run the test again to replay it:

```sh
go test -run 'TestScreen/seed_3' ./internal/tui
```

## Black-box tests

They build rexdiff, run it in a terminal emulator, and type and click as you do.

```sh
go test ./test                       # add -race to find data races in rexdiff too
go test -run 'TestTurnRaced$' ./test
```

- git is real. Shell scripts stand in for rex, gh, the clipboard and the editors. The fake
  rex prints what a real Rex printed, from `test/testdata/rex`.
- A test waits for the screen, a file or a line in the debug log, never for a fixed time.
  Wait for a short message before you wait for anything else, because it ends after 4
  seconds.
- All tests run in parallel, so each one makes its own repository and its own tools.
- The scripts in `test/testdata/script` test the commands, such as `rexdiff install`.
- `test/perf_test.go` measures rexdiff on large repositories. It runs only if `REXDIFF_PERF`
  names a directory for them.

## Crash points

`TestCrash` builds a rexdiff that counts each step that touches a file. It plays a story
once to count the steps. Then it plays it again for each step, and stops rexdiff or breaks
the disk there. The next rexdiff must have each comment one time. The name of a failure has
the step and the fault, and replays it:

```sh
go test -run 'TestCrash/comment/kill_at_4' ./test
```

## End-to-end suite

It needs a running Rex and jq, and prints a line for each step.

```sh
REXDIFF_REX=$(which rex) test/e2e.sh          # all the files, one for each CPU at a time
REXDIFF_REX=$(which rex) test/e2e.sh -j 4 06  # 4 at a time, only the names that start with 06
```

The files follow the sections of the [user guide](user.md). `test/e2e/COVERAGE.md` says
which step or Go test covers what, and what nothing covers. `REXDIFF_E2E_KEEP=1` keeps the
files of a run, such as the debug log.

## Bombadil

[Bombadil](https://github.com/antithesishq/bombadil) uses the real program at random for as
long as you let it, and checks properties of the screen. Run it before a release, and after
a large change:

```sh
test/bombadil/run.sh AREA SECONDS
```

`test/bombadil/README.md` tells you how to replay a failure and how to add a property.
