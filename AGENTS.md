# AGENTS.md

Before writing, refactoring, or reviewing Go code in this repository, read the applicable project-local skills in `.agents/skills/`:

| Skill | Path | When to read |
| --- | --- | --- |
| `rexdiff-design` | [`.agents/skills/rexdiff-design/SKILL.md`](.agents/skills/rexdiff-design/SKILL.md) | Philosophy (correctness, readability, API cohesion, pragmatic stdlib-first, minimal exported surface), package DAG, invariants, and verification gate |
| `use-modern-go` | [`.agents/skills/use-modern-go/SKILL.md`](.agents/skills/use-modern-go/SKILL.md) | Vendored JetBrains Modern Go Guidelines CLI (`list` / `explain`) for Go 1.27+ idioms |
| `google-go-style` | [`.agents/skills/google-go-style/SKILL.md`](.agents/skills/google-go-style/SKILL.md) | Vendored Google Go Style Guide (`guide.md`, `decisions.md`, `best-practices.md`) |

Additional repo docs: [`.doc/arch.md`](.doc/arch.md), [`.doc/dev.md`](.doc/dev.md) (`m.timed`/`m.stoppable`, commit format), and [`.doc/test.md`](.doc/test.md) (test layers & placement). Mechanical guardrails are enforced by `.golangci.yml`, `go fix -diff ./...`, and `deadcode` in CI.

## Zero AI Attribution (Strict)

Never leave AI attribution, trailers, or advertisements (`Co-authored-by`, `Made with ...`, Grok, Cursor, Claude, Gemini, etc.) in commits, PR bodies, comments, release notes, code, or docs. Agent harnesses may auto-inject them on `git commit` or `gh pr create`:
- Before pushing, verify `git log --format="%h %s%n%b"` has no `Co-authored-by` trailer (strip with `git filter-branch` / `git commit-tree` if injected).
- Create PRs via `gh api -X POST repos/{owner}/{repo}/pulls` (or immediately strip any injected footer with `gh api -X PATCH repos/{owner}/{repo}/pulls/{number}`) and verify `gh pr view` is clean.
- Always embed real screenshots in PR bodies and release notes whenever a change touches the UI or visuals.
