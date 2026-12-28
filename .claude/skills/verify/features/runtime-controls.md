# Runtime controls

A user overrides routing without editing the config: pause or drain a provider, resume it, boost one provider for a while, pin a job to a provider, cancel a job, or switch the objective profile. Every control is stored in the ledger and shows up in `status`, `top` and `why`.

## Sub-features

- `pause` stops new dispatches and failovers to a provider.
- `drain` lets running jobs finish, then pauses the provider.
- `resume` returns a paused or draining provider to service.
- `prefer` adds a time-limited boost to one provider; `--clear` removes it.
- `pin` binds a job to one provider and blocks automatic switching; `unpin` restores the role policy.
- `cancel` stops a job's agent and marks the job `CANCELLED`, leaving the worktree as is.
- `profile` shows the active profile; `profile set` switches it.
- `controls-errors` rejects an unknown provider or profile with exit code `2`.

## How to get to it (user POV)

- `hiraishin pause|drain|resume <provider> [--reason <text>] [--json]`.
- `hiraishin prefer <provider> [--ttl 2h] [--role <role>] [--clear]`.
- `hiraishin pin <job_id> <provider> [--json]`, `hiraishin unpin <job_id>`, `hiraishin cancel <job_id>`.
- `hiraishin profile`, `hiraishin profile set <quality-first|burn-expiring-first|save-scarce|balanced|custom>`.
- `top` keys `p`, `d`, `r` and `tab` (see [Live view](./top.md)); MCP tools `hiraishin_pause`, `hiraishin_drain`, `hiraishin_pin` (see [MCP server](./mcp.md)).

## Driving it with control-hiraishin

Preconditions:

- Fresh sandbox from `$C up`, `$C doctor` ok.

- **Pause.** Run `$C cli --as pause -- pause gemini --reason verify --json`. Exit `0`; stdout is `{"schema_version": 1, "provider": "gemini", "state": "PAUSED"}`. Run `$C cli --as status-paused -- status --json --no-sensors`: `gemini` has `.state` `PAUSED`.
- **Paused provider is skipped.** Create a fixture with `eval "$($C job p1 | sed 's/^/J_/')"` and run `$C cli --as dry-run-paused -- run --brief $J_brief --worktree $J_worktree --dry-run --no-sensors`. The `gemini` row reads `✗ gemini       skipped   state=PAUSED`; `kimi-native` is still `picked`.
- **Resume.** Run `$C cli --as resume -- resume gemini`. Stdout `gemini: AVAILABLE`.
- **Drain without jobs.** Run `$C cli --as drain -- drain claude`. Stdout `claude: PAUSED`: with no running job, drain pauses at once (the ledger still records `provider.draining`). Run `$C cli --as resume-claude -- resume claude`.
- **Prefer.** Run `$C cli --as prefer -- prefer agy --ttl 1h`. Stdout `Preferring agy (role any)`. Run `$C cli --as dry-run-prefer -- run --brief $J_brief --worktree $J_worktree --dry-run --no-sensors`: `✓ agy` is `picked`, its `bonus` line has `prefer +0.150`, and the summary says `largest edge: prefer (+0.150)`. Run `$C cli --as prefer-clear -- prefer agy --clear`. Stdout `Cleared preference for agy (role any)`.
- **Pin, unpin, cancel.** Start a real job: `ID=$($C cli --as run -- run --brief $J_brief --worktree $J_worktree --json | python3 -I -c 'import json,sys; print(json.load(sys.stdin)["job"]["id"])')`. It runs on `kimi-native` and the stub hangs. Run `$C cli --as pin -- pin $ID agy --json`: `.provider` `agy`, `.job_id` `$ID`, `.state` `RUNNING`. Run `$C cli --as unpin -- unpin $ID`: `Unpinned $ID`. Run `$C cli --as cancel -- cancel $ID`: `Cancelled $ID; worktree <path> left as is`. Then `$C cli --as why-cancelled -- why $ID --json`: `.job.state` `CANCELLED`; `pgrep -g "$(cat /tmp/hiraishin-verify/$VERIFY_RUN/sandbox/data/jobs/$ID/attempt-1/pgid)"` finds no process (before `cancel` it finds the stub's processes).
- **Profile.** Run `$C cli --as profile -- profile`: `burn-expiring-first`. Run `$C cli --as profile-set -- profile set quality-first`: `Active profile: quality-first`.
- **Ledger trail.** Run `$C sql --as control-events "select kind, provider_id, source from events where source='cli' order by seq"`. Rows in order: `provider.paused` and `provider.resumed` for `gemini`, `provider.draining` and `provider.resumed` for `claude`, `runtime.prefer_set` and `runtime.prefer_cleared` for `agy`, then `job.queued`, `job.pinned`, `job.unpinned`, `job.cancelled` and `runtime.profile_set`, all with `source` `cli`.
- **Errors.** Run `$C cli --as pause-unknown -- pause nope`: exit `2`, stderr `hiraishin: provider "nope" is not in preferences.toml`. Run `$C cli --as profile-unknown -- profile set nope`: exit `2`, stderr `hiraishin: unknown profile "nope"`.

## Gotchas

- `drain` with no running job on that provider reports `PAUSED`, not `DRAINING`. To see `DRAINING`, drain a provider that has a running job.
- Pausing a provider in a sandbox changes every later recipe in that `VERIFY_RUN`. Resume it, or use a new `VERIFY_RUN`.
- `pin` on a job that is not running still records the pin; it does not relaunch the agent. Proof of a pinned switch needs `watch` and a limit hit.
- `cancel` kills the agent's process group; do not expect the worktree to be reset.
