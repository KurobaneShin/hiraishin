---
name: verify
description: Drive the hiraishin CLI, its `top` TUI, its `watch` loop and its stdio MCP server the way a user does, in an isolated offline sandbox with stub provider CLIs, and keep the evidence. Use to prove a change to hiraishin works end to end (run, failover, status, pause/drain, top keys, MCP tools) beyond unit tests, or when asked to run, verify or demo hiraishin.
---

# Verify hiraishin

hiraishin is a Go CLI (`cmd/hiraishin`) that routes coding-agent jobs across provider subscriptions by quota and fails over mid-job. Users touch four surfaces: the CLI (primary), the `hiraishin top` TUI, the `hiraishin watch` loop, and `hiraishin mcp` (MCP over stdio). Drive them only through `control-hiraishin`, next to this file. Feature recipes are in `features/README.md`; read the index, then the matching feature file.

## Never touch the live instance

This machine may run a real hiraishin: a `watch` systemd user service, real jobs, the real ledger under `~/.local/share/hiraishin` and config under `~/.config/hiraishin`. Every command below runs in a per-run sandbox instead:

- `env -i`: no inherited API keys (`ZAI_API_KEY` and others), no `CLAUDE_CONFIG_DIR`, no `DBUS_SESSION_BUS_ADDRESS` or `XDG_RUNTIME_DIR`.
- `unshare -n --map-current-user`: no network. Usage sensors cannot reach api.anthropic.com, api.kimi.com or api.z.ai. The uid stays yours.
- `HOME`, `XDG_*`, `HIRAISHIN_CONFIG`, `HIRAISHIN_DATA_DIR` and `TMUX_TMPDIR` point into the sandbox.
- `PATH` is `e2e/testdata/bin:/usr/bin:/bin`. `agy`, `claude`, `codex`, `gemini`, `kimi` and `opencode` are the e2e stub scripts, never the real CLIs.

`control-hiraishin` refuses `watch --install`, `watch --uninstall` (they run `systemctl --user` on the real session) and `--adapter orca` (it drives the real Orca app). Never run `hiraishin`, `systemctl --user` or `go install` outside the control script during verification. Never `pause`, `drain`, `cancel` or `pin` the real instance. Runs are isolated from each other, so two agents can verify side by side with different `VERIFY_RUN` names.

## Launch

Requires Go (version in `go.mod`), `unshare` from util-linux with `--map-current-user`, `tmux`, `python3` and `git`.

```bash
C=.claude/skills/verify/control-hiraishin
export VERIFY_RUN=my-check
timeout 10m $C up
```

`up` builds `bin/hiraishin` from this checkout into the sandbox (`CGO_ENABLED=0 go build -trimpath`), runs `hiraishin init --yes` (the user's first step; it detects the five stubs), then reads `status --json --no-sensors`. Ready is the last line `ready`, after `providers=agy claude codex gemini kimi-native`. Rerun `up` after a code change: it rebuilds the binary and keeps the ledger. Each Bash call is a new shell: put `VERIFY_RUN=my-check` in front of every command or export it in the same call.

There is no long-lived server. Each `cli` call is a short process. `watch start` and `tui start` are the only background processes, and `down` stops them.

## Doctor

```bash
VERIFY_RUN=my-check $C doctor
```

Read-only. It checks: the sandbox `HOME` is not yours, the binary is newer than every file in `cmd/`, `internal/`, `go.mod` and `go.sum`, the binary version contains the `HEAD` commit, a TCP connect inside the sandbox fails, the sandbox env has no key, token, secret or session-bus variable, the provider CLIs resolve to `e2e/testdata/bin`, the config and ledger exist in the sandbox, and a started watch pid still runs our binary. It ends with `doctor: ok` (exit 0) or `doctor: problems` (exit 1). Run it first, and again whenever anything looks off. A `binary built from current sources` FAIL means: rerun `up`.

The `info hiraishin doctor ...` line is the app's own `hiraishin doctor --json`. In the sandbox it always reports `auth:claude:claude token`, the sensor `freshness` findings and `watch::running` (when no watch runs), because the stubs carry no credentials and sensors cannot reach the network. That is expected and does not fail the control doctor.

## Drive

| Action | Command |
|---|---|
| Any CLI command | `$C cli [--as STEP] -- <hiraishin args>`; exit code is hiraishin's (0 ok, 1 runtime error, 2 usage error) |
| Job fixture | `$C job NAME ["brief text"]` prints `worktree=`, `brief=`, `report=` (git repo with one commit of `app.go`) |
| One-shot watch | `$C cli --as watch -- watch --exit-when-idle --no-sensors --interval 100ms --grace 2s` |
| Background watch | `$C watch start` (ready when `watch.log` has `msg=watching`), `$C watch stop` |
| TUI | `$C tui start` (runs `top`), `$C tui wait "q quit"`, `$C tui keys p`, `$C tui capture STEP`, `$C tui stop` |
| MCP | `$C mcp [--as STEP] TOOL 'JSON' [TOOL 'JSON' ...]`; does `initialize`, `tools/list`, then each `tools/call`; exit 1 if any call has `isError` |
| Ledger read | `$C sql [--as STEP] "select ..."` (read-only, one JSON object per row) |

Load a job fixture into the shell with `eval "$($C job demo | sed 's/^/J_/')"`, then use `$J_worktree`, `$J_brief` and `$J_report`.

Stub behavior that the recipes rely on (see `e2e/testdata/bin`):

- `kimi`: the first call in a worktree appends `- [x] kimi: wrote the save layer` to the report, edits `app.go`, creates `load.go`, prints `429 You've reached your 5-hour usage limit` on stderr and hangs 60 s. Later calls in that worktree finish at once. With a fresh `init`, `run` picks `kimi-native` first (`burn-expiring-first`), so the first job always produces a failover once `watch` runs.
- `claude`, `agy`, `opencode`: append a `- [x] <name>: ...` line to the report and exit 0.
- `gemini`, `codex`: print a stream-JSON result and exit 0. They do not write the report.
- `agy -p /usage`: returns a 25 % used `5h` bucket. This is the only usage sample a sensor can record in the sandbox.

Prefer `--json` output (schemas in `docs/schemas/`) and ledger rows for assertions. Human output is for screenshots of what a user sees.

## Evidence

Everything goes to `/tmp/hiraishin-verify/$VERIFY_RUN/evidence/` (override the root with `HIRAISHIN_VERIFY_ROOT`):

- `NNN-STEP.cmd`, `.stdout`, `.stderr`, `.exit` for every `cli`, `sql` and `mcp` call; `NNN-STEP.jsonl` holds the full MCP JSON-RPC transcript.
- `NNN-STEP.screen.txt` for every `tui capture`.
- `watch.log` for a background watch.
- `index.log`: one line per step with its exit code and command.

Copy files that a proof needs from the sandbox (job reports, `git status` of a worktree) into the evidence directory before `down`. For example: `git -C $J_worktree status --porcelain > /tmp/hiraishin-verify/$VERIFY_RUN/evidence/worktree-status.txt`.

Proof standards:

- Drive the user path: the CLI command, the TUI key or the MCP tool. Do not write the ledger, call Go functions or edit config to fake a state.
- Capture the action and the resulting state: the command's output and a second read (`status --json`, `why --json`, `sql`, or a TUI capture after the key).
- Check side effects: ledger rows (`job_attempts`, `events`), worktree files and `git status`, the report file.
- The stubs replace the provider CLIs only. That is the boundary production already has: hiraishin talks to providers only by running their CLIs. Do not mock anything inside hiraishin.
- `--no-sensors` and `--dry-run` skip work. `run --dry-run` records no job (check with `sql "select count(*) n from jobs"`). Without `--no-sensors`, `status` and `run` poll sensors: in the sandbox only the `agy` stub answers, the others fail offline, and `status` can still append ledger maintenance events (expired cooldowns, reset windows). It is not read-only.

## Cleanup

```bash
VERIFY_RUN=my-check $C down
```

`down` stops the watch pid it started (only if `/proc/PID/exe` is the sandbox binary), kills the private TUI tmux server and the sandbox tmux server used by `--adapter tmux`, kills agent process groups from `data/jobs/*/attempt-*/pgid` only when a process in that group has `HIRAISHIN_DATA_DIR` set to this sandbox, then deletes `sandbox/`. It never kills by process name. The evidence directory stays and `down` prints its path and file count. Run `down` after every failed attempt as well.

## Helpers

- `control-hiraishin` (bash, executable): every command above. `control-hiraishin --help` lists them.
- The fake providers are the repo's e2e stubs in `e2e/testdata/bin`. Change them only together with `e2e/e2e_test.go`.
