---
name: go-modernize
description: Go 1.27 modernization and standard-library-first rules for rexdiff. Use when writing, refactoring, or reviewing Go code.
---

# Go 1.27 Modernize & Stdlib-First Guide

Always prefer the Go 1.27 standard library and modern idioms over ad hoc helpers. Only write custom code when stdlib cannot express a security, performance, or terminal-semantics requirement—and document why in a brief comment.

## Preferred Go 1.24–1.27 Standard Library Idioms

| Instead of ad hoc / legacy code | Use Go 1.27 stdlib |
| --- | --- |
| `interface{}` | `any` |
| `errors.As(err, &target)` | `target, ok := errors.AsType[T](err)` |
| `wg.Add(1); go func() { defer wg.Done(); ... }()` | `wg.Go(func() { ... })` |
| `var once sync.Once; once.Do(...)` for cleanup | `sync.OnceFunc(fn)` |
| `if x == "" { x = y }` chains | `cmp.Or(x, y, z)` |
| `if a < b { return a }` / `min`/`max` helpers | built-in `min`, `max` |
| `v := true; p := &v` | `new(true)` (Go 1.26 `new(expr)`) |
| `json:",omitempty"` on structs/zero values | `json:",omitzero"` with `encoding/json/v2` |
| `json.Marshal` + `w.Write` / `io.ReadAll` + `json.Unmarshal` | `json.MarshalWrite(w, v)` / `json.UnmarshalRead(r, &v)` |
| `filepath.Glob` + custom glob-meta quoting | `fs.Glob(os.DirFS(dir), pattern)` |
| Manual `filepath.Clean` + prefix containment checks | `os.OpenRoot(dir)` / `filepath.Localize(rel)` |
| `for i := 0; i < n; i++` | `for i := range n` |
| `for i := len(s)-1; i >= 0; i--` | `for i, v := range slices.Backward(s)` |
| Manual slice search/sort/filter/clone/concat | `slices.Contains`, `ContainsFunc`, `IndexFunc`, `BinarySearch`, `SortFunc`, `SortedStableFunc`, `DeleteFunc`, `Clone`, `Concat`, `Repeat` |
| Manual map key sort/clone/clear | `slices.Sorted(maps.Keys(m))`, `maps.Clone`, `clear(m)` |
| `for _, l := range strings.Split(s, "\n")` | `for l := range strings.SplitSeq(s, "\n")` or `strings.Lines(s)` |
| `for _, w := range strings.Fields(s)` | `for w := range strings.FieldsSeq(s)` / `strings.FieldsFuncSeq` |
| `strings.Index` / `LastIndexByte` slicing | `strings.Cut`, `strings.CutLast`, `strings.CutPrefix`, `strings.CutSuffix` |
| `s += chunk` in a loop | `strings.Builder` (`WriteString`, `WriteByte`, `WriteRune`) |
| `sort.Search` / `sort.Slice` | `slices.BinarySearch` / `slices.SortFunc` |
| Custom no-op `slog.Handler` | `slog.DiscardHandler` |
| `context.Background()` in tests | `t.Context()` |
| `for i := 0; i < b.N; i++` | `for b.Loop()` |
| `time.Sleep` in concurrency/timer tests | `testing/synctest` |

## Required Workflow After Go Edits
1. Run `go fix -diff ./...` (apply with `go fix ./...` if non-empty) so all 26 Go 1.27 `cmd/fix` analyzers stay clean.
2. Run `golangci-lint run` (enforces `modernize`, `intrange`, `copyloopvar`, `usestdlibvars`, `perfsprint`, `errorlint`, `depguard`, `forbidigo`).
3. Audit any new helper function: if a stdlib function does the job with equal safety and clarity, delete the helper and use stdlib.
