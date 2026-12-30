---
name: google-go-style
description: Consult the vendored Google Go Style Guide (guide, decisions, and best practices) whenever designing Go APIs, naming symbols, handling errors, writing comments, or reviewing Go code in this repository.
---

# Google Go Style Guide (Vendored)

Source: `google/styleguide` (`gh-pages` @ `bb611bdf686091b89eaa0fc37eff2d8fa89022eb`). See `LICENSE` in this directory.

Read the vendored reference files on demand rather than guessing:

1. **`references/guide.md`** (normative & canonical) — Core principles in priority order: Clarity, Simplicity, Concision, Maintainability, Consistency.
2. **`references/decisions.md`** (normative) — Specific settled rules on naming, packages, receivers, interfaces, errors, contexts, goroutines, options, comments, and testing. Search by section heading with `Grep` before making an API or style decision.
3. **`references/best-practices.md`** (advisory) — Idiomatic patterns and tradeoffs for common Go situations (package size, option structs, error handling, tests, documentation).

When `rexdiff-design` states a repository-specific rule (such as `internal/proc` causal contexts or `depguard` boundaries), `rexdiff-design` takes precedence; otherwise follow this guide.
