# Run and failover

A user queues a job with a brief and a git worktree. hiraishin picks a provider, launches its CLI in the worktree, and `watch` stops the agent when it hits a usage limit, keeps every dirty file, and relaunches the next allowed provider in the same worktree. `why` explains each routing decision.

## Sub-features

- `run-dry` shows the provider a job would get and why, and queues nothing.
- `run-dispatch` queues the job and launches the picked provider in the worktree.
- `failover-limit` stops a provider that printed a limit message and relaunches the next one.
- `failover-worktree` keeps tracked edits, untracked files and the report across the switch.
- `failover-resume-prompt` gives the next provider a resume prompt with the stop reason, `git status`, `git diff --stat` and the report.
- `why-trace` lists every decision of the job with its trigger, the picked provider and the rejected ones.

## How to get to it (user POV)

- `hiraishin run --brief <brief.md> --worktree <dir> [--dry-run] [--json]`.
- `hiraishin watch` (foreground) or the background watch service.
- `hiraishin why <job_id> [--json] [--all]`; `run` prints this command after a dispatch.
- MCP tools `hiraishin_pick_provider`, `hiraishin_dispatch` and `hiraishin_why` reach the same paths (see [MCP server](./mcp.md)).

## Driving it with control-hiraishin

Preconditions:

- Fresh sandbox from `$C up`, `$C doctor` ok. No job ran yet, so `kimi-native` has no limit recorded.
- A job fixture: `eval "$($C job demo | sed 's/^/J_/')"`.

- **Dry run.** Ask where the job would go. Run `$C cli --as dry-run -- run --brief $J_brief --worktree $J_worktree --dry-run --no-sensors --json`. Exit `0`; `.job.id` is `dry-run`, `.decisions[0].trigger` is `dry_run` and `.decisions[0].chosen_provider` is `kimi-native`.
- **Nothing queued.** Run `$C sql --as jobs-after-dry-run "select count(*) n from jobs"`. Output `{"n": 0}`.
- **Dispatch.** Queue the job. Run `ID=$($C cli --as run -- run --brief $J_brief --worktree $J_worktree --json | python3 -I -c 'import json,sys; print(json.load(sys.stdin)["job"]["id"])')`. Exit `0`; the `NNN-run.stdout` evidence has `.decision.chosen_provider` `kimi-native`, `.decision.trigger` `initial_dispatch` and a `.dispatch` object.
- **Agent stalled.** Run `$C cli --as status-running -- status --json --no-sensors`. Provider `kimi-native` has `active_jobs` `1` and `.jobs.RUNNING` is `1`. The kimi stub has printed its 429 and hangs.
- **Failover.** Run the user's watch until the job ends. Run `$C cli --as watch -- watch --exit-when-idle --no-sensors --interval 100ms --grace 2s`. Exit `0`; stderr has `limit hit, failing over` with `provider=kimi-native pattern=kimi.limit_5h dirty_files=2`, then `dispatching` with `provider=gemini trigger=failover`, then `job completed` with `provider=gemini`.
- **Why trace.** Run `$C cli --as why -- why $ID --json --all`. `.job.state` is `COMPLETED`; `.decisions` has two entries: `initial_dispatch` to `kimi-native`, then `failover` to `gemini`. Run `$C cli --as why-human -- why $ID` for the readable trace.
- **Attempts in the ledger.** Run `$C sql --as attempts "select attempt_num, provider_id, exit_reason from job_attempts where job_id='$ID' order by attempt_num"`. Rows: `1 kimi-native limit_hit`, `2 gemini completed`.
- **Worktree kept.** Run `git -C $J_worktree status --porcelain | tee /tmp/hiraishin-verify/$VERIFY_RUN/evidence/worktree-status.txt` and `cp $J_report /tmp/hiraishin-verify/$VERIFY_RUN/evidence/report.md`. Status has ` M app.go` and `?? load.go`; the report has `- [x] kimi: wrote the save layer`.
- **Limit remembered.** Run `$C cli --as status-after -- status --no-sensors`. `kimi-native` shows `limit reached` with `429 You've reached your 5-hour usage limit` and its `5h` window at `100%` `inferred`.
- **Resume prompt (`failover-resume-prompt`).** Use a new `VERIFY_RUN` and `up`, so `kimi-native` is fresh. Pause the providers that outrank `agy`: run `$C cli --as pause-gemini -- pause gemini`, the same for `claude` and `codex`. Create a job fixture, `run` it (it goes to `kimi-native`), then run the watch command above. Stderr has `dispatching` with `provider=agy trigger=failover`. `$J_worktree/.git/agy-prompt.txt` contains `previous agent (kimi-native) stopped: 429 You've reached your 5-hour usage limit`, `## git status --porcelain`, ` M app.go`, `?? load.go`, `## git diff --stat HEAD` and `- [x] kimi: wrote the save layer`. The report ends with `- [x] agy: finished the brief`. Copy the prompt file into the evidence directory before `down`.

## Gotchas

- `kimi-native` stays `limit reached` for the rest of the sandbox's life after one failover. A second job in the same `VERIFY_RUN` starts on another provider and never fails over. Use a new `VERIFY_RUN` for each failover proof.
- The kimi stub keys its first-call behavior on `.git/mock-kimi-limited` in the worktree. A reused worktree fixture does not hit the limit again.
- The default failover target is `gemini`. Its stub writes neither the report nor a prompt file, so `failover-resume-prompt` needs the `agy` path above.
- Without `watch` the kimi agent hangs 60 s and the job stays `RUNNING`. `run` alone never fails over.
- `run` without `--dry-run` polls sensors before it decides (only `--dry-run` accepts `--no-sensors`). Offline, only the `agy` stub answers; the pick is still `kimi-native` on a fresh sandbox.
- `--adapter orca` is refused by the control script. `--adapter tmux` works and stays on the sandbox tmux server.
