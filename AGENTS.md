# AGENTS.md

Before writing, refactoring, or reviewing Go code in this repository, read the applicable project-local skills in `.agents/skills/`:

| Skill | Path | When to read |
| --- | --- | --- |
| `rexdiff-design` | [`.agents/skills/rexdiff-design/SKILL.md`](.agents/skills/rexdiff-design/SKILL.md) | Philosophy (correctness, readability, API cohesion, pragmatic stdlib-first, minimal exported surface), package DAG, invariants, and verification gate |
| `use-modern-go` | [`.agents/skills/use-modern-go/SKILL.md`](.agents/skills/use-modern-go/SKILL.md) | Vendored JetBrains Modern Go Guidelines CLI (`list` / `explain`) for Go 1.27+ idioms |
| `google-go-style` | [`.agents/skills/google-go-style/SKILL.md`](.agents/skills/google-go-style/SKILL.md) | Vendored Google Go Style Guide (`guide.md`, `decisions.md`, `best-practices.md`) |

Additional repo docs: [`.doc/arch.md`](.doc/arch.md), [`.doc/dev.md`](.doc/dev.md) (`m.timed`/`m.stoppable`, commit format), and [`.doc/test.md`](.doc/test.md) (test layers & placement). Mechanical guardrails are enforced by `.golangci.yml`, `go fix -diff ./...`, and `deadcode` in CI. Never add AI attribution (`Co-authored-by`, Cursor, Claude, Gemini, etc.) to commits, PRs, code, or docs.
