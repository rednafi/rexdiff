# AGENTS.md

Before writing, refactoring, or reviewing Go code in this repository, read the applicable project-local skills in `.agents/skills/`:

| Skill | Path | When to read |
| --- | --- | --- |
| `rexdiff-design` | [`.agents/skills/rexdiff-design/SKILL.md`](.agents/skills/rexdiff-design/SKILL.md) | Package DAG, API philosophy (stdlib-first, minimal exported surface, concrete wiring, zero dead code), invariants, and verification gate |
| `use-modern-go` | [`.agents/skills/use-modern-go/SKILL.md`](.agents/skills/use-modern-go/SKILL.md) | Vendored JetBrains Modern Go Guidelines CLI (`list` / `explain`) for Go 1.27+ idioms |
| `google-go-style` | [`.agents/skills/google-go-style/SKILL.md`](.agents/skills/google-go-style/SKILL.md) | Vendored Google Go Style Guide (`guide.md`, `decisions.md`, `best-practices.md`) |

Mechanical guardrails (package DAG, env boundary, causal contexts, legacy stdlib bans, formatting, and zero dead code) are enforced by `.golangci.yml`, `go fix -diff ./...`, and `deadcode` in CI. Run the verification gate in `rexdiff-design` before committing.
