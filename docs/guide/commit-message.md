# Commit Message Guide

NetProbe Pi uses [Conventional Commits](https://www.conventionalcommits.org/). There is
**no ticket tracker** — work is organised as the 18 ordered sessions in the plan
(§13), and each session ends `go test -race ./...` green + `golangci-lint run` clean,
then commits. Scope commits by the Go package/area they touch. Versions ship as **git
tags** (`v1.0.0`), not commits — see plan §10/§13.

## GoLand AI Commit Message Prompt

Copy this prompt into GoLand's AI commit message settings (Settings → Tools → AI
Assistant → *Commit Message Generation*):

```
Generate a Conventional Commits message following these STRICT rules:

STEP 1 - HEADER FORMAT:
type(scope): short summary

- scope is OPTIONAL: the Go package or area touched
  (speedtest, store, tui, touch, session, config, netinfo, wancheck, cmd, build).
  Omit the scope for cross-cutting changes rather than inventing one.
- Use imperative mood ("add", not "added" or "adds").

HEADER LENGTH CONSTRAINT:
- MAXIMUM 72 characters total, aim for 50
- COUNT before outputting
- Example: "feat(speedtest): parse Ookla JSON into ParseResult" = 50 chars

STEP 2 - BODY FORMAT (semantic improvements):
- Describe what changed and why (behaviour/design), not file names
- 2-3 bullets maximum, imperative mood
- Focus on behaviour, not implementation trivia

ALLOWED TYPES:
feat, fix, docs, style, refactor, perf, test, build, ci, chore, revert

COMPLETE EXAMPLES:

Example 1 (with scope):
feat(speedtest): parse Ookla JSON into ParseResult

- Add pure ParseResult mapping download, upload, ping and jitter
- Table-test against captured Ookla fixtures in testdata
- Return *SpeedtestError on malformed JSON instead of panicking

Example 2 (with scope):
fix(session): close session when link-loss grace expires

- Persist a failed row with failure_reason and null metrics
- Keep Update pure; drive close from linkDownMsg after the grace tick

Example 3 (no scope):
chore: init go module and cobra command skeleton

- Add run, diagnostics, migrate and version subcommands
- Wire constructor injection in cmd/netprobe/main.go

Output plain text only, no markdown code blocks.
```

---

## Hard Requirements

### 1. Scope (optional)

Conventional Commits allows an optional `(scope)` after the type. Use the Go package or
area the change lives in — it maps directly to the `internal/*` layout:

- `feat(speedtest): ...`, `fix(store): ...`, `refactor(tui): ...`, `test(touch): ...`
- Common scopes: `config`, `netinfo`, `wancheck`, `speedtest`, `staticip`, `store`,
  `email`, `clock`, `session`, `touch`, `tui`, `cmd`, `build`.

**If a change is cross-cutting** (touches many packages, or none in particular), **omit
the scope**. NEVER invent a scope that doesn't name a real package/area.

### 2. Header Length

- Maximum **72 characters** total, aim for **50** (standard git convention; no commitlint
  is configured to enforce it, so this is on you).
- If over, shorten the summary until it fits.
- Example: `feat(speedtest): parse Ookla JSON into ParseResult` = 50 chars ✓

### 3. Imperative Mood

Write the subject (and body bullets) in the imperative, as a command:

- ✓ `add`, `fix`, `parse`, `close`, `wire`
- ✗ `added`, `fixes`, `parsing`, `closed`

### 4. Body Format (Semantic)

**DO write behaviour/design:**

```
- Add ctx-timeout Runner wrapper around the Ookla CLI
- Split pure ParseResult from Service.Run for table tests
- Persist failed rows so history can render them red
```

**DON'T write file listings:**

```
- speedtest/service.go: add Run method
- speedtest/parse.go: add ParseResult func
- store/repo.go: tweak scan
```

### 5. Output Format

Plain text only. No markdown code blocks.

---

## Required Structure

**With scope:**

```
type(scope): short summary

- Behaviour/improvement one
- Behaviour/improvement two
```

**Without scope:**

```
type: short summary

- Behaviour/improvement one
- Behaviour/improvement two
```

---

## Allowed Types

Per the Conventional Commits / Angular convention, with NetProbe usage:

| Type       | Usage in NetProbe Pi                                             |
|------------|-----------------------------------------------------------------|
| `feat`     | New behaviour or screen (test interval, history view, WAN glyph)|
| `fix`      | Bug fix (grace-close race, JSON parse edge case)                |
| `docs`     | Documentation only (the plan, this guide, README)               |
| `style`    | Formatting only (`gofmt`/`golangci-lint`) — no logic change     |
| `refactor` | Restructure with no behaviour change (extract an interface)     |
| `perf`     | Performance (fewer allocations, faster `View()` render)         |
| `test`     | Add/adjust tests, hand-written fakes, golden files              |
| `build`    | Makefile, cross-compile, pi-gen image, `install.sh`/systemd unit|
| `ci`       | CI pipeline config (none defined yet — reserved)                |
| `chore`    | Maintenance: `go.mod` deps, `.env.example`, `go mod tidy`       |
| `revert`   | Reverting a previous commit                                     |

> Versions are **git tags** (`v1.0.0`), stamped into the binary via
> `-X main.version=$(git describe --tags --always)` — there is no `release` commit type.
> See plan §10 (Makefile) and §13 (session order).

---

## Self-Check Checklist

Before outputting, verify:

1. **☐ Type valid?**
    - One of the allowed types above.

2. **☐ Scope (if used) names a real package/area?**
    - Matches an `internal/*` package or a known area — otherwise omit it.

3. **☐ Header ≤ 72 characters (ideally ≤ 50)?**
    - Count: type + `(scope)` + `: ` + summary.

4. **☐ Imperative mood?**
    - `add`, not `added`/`adds`.

5. **☐ Body explains behaviour, not files?**
    - Bullets describe *what changed and why*, NOT file names with edits.

6. **☐ Plain text output?**
    - No markdown code blocks around the message.

If any check fails, revise before output.
