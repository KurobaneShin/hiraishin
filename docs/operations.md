# Operations

## `hiraishin doctor`

Run a pre-flight health check without changing state:

```bash
hiraishin doctor
hiraishin doctor --json
```

It checks:

1. **Harness binaries** — every enabled provider's harness binary is on `PATH`.
2. **Auth freshness** — providers in `AUTH_ERROR`, Claude credentials expiry, and required API-key environment variables.
3. **Sensor freshness** — the newest window sample for each enabled provider is within twice its configured `poll_interval_sec`.
4. **Worktree health** — every `RUNNING`, `DISPATCHING` and `FAILING_OVER` job is in a valid git worktree on the expected branch.
5. **Integration reachability** — `ai-memory`, `qmd` and `graphify` are reachable when enabled in `preferences.toml`.

`doctor` reports failures but never prints a secret token value.

## `hiraishin ledger archive`

Move old events out of the live ledger without breaking live projections, `status`, or `why`:

```bash
hiraishin ledger archive --before 30d
hiraishin ledger archive --before 30d --to /backups/hiraishin-2026-11-01.db
```

Events older than the cutoff are moved into the archive file if they belong to a terminal job (`COMPLETED`, `FAILED`, `CANCELLED`) whose last update is also older than the cutoff, or if they have no `job_id` at all (provider-only events). Events for live jobs, recent decisions and current projections stay in the live ledger.

The command runs in a single transaction and is safe to run while `hiraishin watch` is active.

## `hiraishin clean`

Free disk space held by finished worktrees and old job logs:

```bash
hiraishin clean                              # dry run: what would go, with size, and what stays, with the reason
hiraishin clean --apply
hiraishin clean --older-than 30d --json      # docs/schemas/clean.schema.json
```

The candidates are the worktrees of ledger jobs, plus `orca-ide worktree list` when Orca answers, plus every other worktree of those repositories (`git worktree list`). Main checkouts are never candidates and are not listed. Without Orca the command says so and cannot see pins. `clean` runs `git fetch origin` once per repository that has an idle worktree with no changes, in the dry run too. If the fetch fails, it warns and uses the refs already there.

A worktree is removed only if all of these hold. Otherwise it is kept, and the first failing one is the reason. Any git error keeps it.

1. No unfinished job uses it or a directory inside it.
2. It is not locked by git and not pinned in Orca.
3. No process has its working directory inside it (checked where `/proc` exists).
4. Its HEAD reflog and its newest job are both older than `--older-than` (default `14d`).
5. It has no uncommitted or untracked files, no `skip-worktree` or `assume-unchanged` file, no checked-out submodule, and no unfinished rebase, merge, cherry-pick, revert or bisect.
6. It is merged into the default branch of origin, by ancestry or by squash (merging it would change nothing).
7. No commit in its HEAD reflog is reachable only from there. Commits in the reflog of its branch are fine, because the branch is kept.
8. No other git repository is inside it, and every ignored path is a known cache or build directory (the `cacheDirs` table in `internal/reclaim/decide.go`). A `.env` keeps the worktree.

Removal uses `orca-ide worktree rm` for Orca worktrees and `git worktree remove` for the rest, never with `--force`. The branch is kept. Each worktree is checked again right before its removal. A failed removal does not stop the others, and the exit code is then `1`.

Job logs (`<data_dir>/jobs/<job_id>`) are removed for `COMPLETED`, `FAILED` and `CANCELLED` jobs last updated before the cutoff with no live attempt. `hiraishin` reads those files only while a job is unfinished. Directories with no ledger row are left alone.
