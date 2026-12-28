# hiraishin verification map

This directory is the maintained source for verifying the user-facing behavior of hiraishin. Read the index before driving the app, then use the matching feature file as the recipe. Every command runs through `control-hiraishin` from `../SKILL.md`.

## Baseline preconditions

- `C=.claude/skills/verify/control-hiraishin` from the repo root.
- `VERIFY_RUN=<name>` is set in every Bash call. Use a new name per verification run.
- `$C up` printed `ready` and `providers=agy claude codex gemini kimi-native`.
- `$C doctor` printed `doctor: ok`.
- The sandbox is fresh: no job ran yet, no provider is paused, the profile is `burn-expiring-first`.
- Never drive a hiraishin that `control-hiraishin` did not start. The live `watch` service and the real ledger are off limits.

## Driving conventions

- Start every recipe from the baseline unless its preconditions say otherwise. When a recipe needs a fresh sandbox, use a new `VERIFY_RUN`.
- Treat every command as literal. Keep quoted names and flags unchanged.
- Run CLI commands through `$C cli --as <step> -- <args>`, TUI keys through `$C tui keys`, MCP calls through `$C mcp`.
- Assert on `--json` output and ledger rows. Use human output only to show what a user sees.
- Prefer stable handles: provider IDs (`kimi-native`, `gemini`, `agy`, `claude`, `codex`), job IDs (`job_...`), TUI text (`q quit`, `paused`, `draining`), MCP tool names.
- Job IDs are new on every run. Read them from `run --json` (`.job.id`) and reuse them.

## Proof and skip reporting

- CLI proof is the `NNN-STEP.cmd/.stdout/.stderr/.exit` set that `cli` writes.
- TUI proof is a `tui capture` before and after the key, plus a CLI or ledger read of the changed state.
- MCP proof is the `.jsonl` transcript plus a CLI read of the same state.
- Mutation proof includes a second read: `status --json`, `why --json` or `sql`.
- Name the feature file and sub-feature ID with every claim.
- Report an unreachable path with the attempted command and the unmet precondition. Do not report a skipped entry point as verified through a different path.
- Evidence stays in `/tmp/hiraishin-verify/$VERIFY_RUN/evidence` after `$C down`.

## Feature entry contract

Each feature file starts with an H1 title and one paragraph describing the user-visible behavior. It then uses exactly four H2 sections in this order.

1. `Sub-features` lists short IDs with one line for each behavior.
2. `How to get to it (user POV)` lists every user entry point.
3. `Driving it with control-hiraishin` starts with `Preconditions:` and uses labeled bullets that pair each user action with an exact command and observable result.
4. `Gotchas` lists traps that can waste or invalidate a verification run.

Keep implementation details out of the map. Name only user paths, stable handles, required state, commands, and observable proof.

## Features

- [Run and failover](./run-and-failover.md) covers `run --dry-run`, dispatch, limit-hit failover by `watch` with the worktree kept, and `why`.
- [Provider status](./status.md) covers `init`, `status`, `status --json` and `doctor`.
- [Runtime controls](./runtime-controls.md) covers `pause`, `drain`, `resume`, `prefer`, `pin`, `unpin`, `cancel` and `profile set`.
- [Live view](./top.md) covers the `top` TUI and its keys.
- [MCP server](./mcp.md) covers `hiraishin mcp` tools and their parity with the CLI.

Not mapped yet: `backlog` and `run --backlog`, `sim`, `learn`, `outcome`, `ledger`, `watch --install` (cannot be verified in the sandbox: it needs the real systemd user session).
