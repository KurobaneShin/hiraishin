# MCP server

`hiraishin mcp` serves the control plane over stdio MCP so an orchestrating agent can read quota state, ask for a provider, dispatch a job and apply runtime controls. Each tool returns the same JSON as the matching CLI command with `--json`, and controls are stored in the ledger with source `mcp`.

## Sub-features

- `mcp-handshake` answers `initialize` with server name `hiraishin` and the build version.
- `mcp-tools` lists `hiraishin_dispatch`, `hiraishin_drain`, `hiraishin_pause`, `hiraishin_pick_provider`, `hiraishin_pin`, `hiraishin_status` and `hiraishin_why`.
- `mcp-status` returns the `status --json` document.
- `mcp-pick` returns a dry-run decision without queuing a job.
- `mcp-dispatch` queues and launches a job like `run --json`.
- `mcp-controls` pauses, drains and pins with ledger source `mcp`.
- `mcp-errors` returns `isError` for an unknown job or provider.

## How to get to it (user POV)

- Register `hiraishin mcp` as a stdio MCP server in an agent harness, then call the tools.

## Driving it with control-hiraishin

Preconditions:

- Fresh sandbox from `$C up`, `$C doctor` ok.
- A job fixture: `eval "$($C job mcp1 | sed 's/^/J_/')"`.

- **Handshake and tools.** Run `$C mcp --as mcp-status hiraishin_status '{}'`. Exit `0`; output starts with `server {"name": "hiraishin", "version": "v0...."}` and `tools hiraishin_dispatch hiraishin_drain hiraishin_pause hiraishin_pick_provider hiraishin_pin hiraishin_status hiraishin_why`, then `== hiraishin_status isError=False` and a status document with `"profile": "burn-expiring-first"`.
- **Pick.** Run `$C mcp --as mcp-pick hiraishin_pick_provider '{"role":"default"}'`. `isError=False` and the decision's `chosen_provider` is `kimi-native`. `$C sql --as jobs-after-pick "select count(*) n from jobs"` stays `{"n": 0}`.
- **Dispatch.** Run `$C mcp --as mcp-dispatch hiraishin_dispatch "{\"brief\":\"$J_brief\",\"worktree\":\"$J_worktree\",\"adapter\":\"process\",\"role\":\"default\"}"`. The result has `.job.id`, `.decision.chosen_provider` `kimi-native` and a `.dispatch` object. Second view: `$C cli --as why-mcp-job -- why <job id> --json` returns the same decision.
- **Controls.** Run `$C mcp --as mcp-controls hiraishin_pause '{"provider":"codex","reason":"maintenance"}' hiraishin_drain '{"provider":"agy"}'`. Both results have `isError=False`; `codex` has `"state": "PAUSED"`, and `agy` also reports `PAUSED` because it runs no job. Second view: `$C sql --as mcp-events "select kind, provider_id, source from events where source='mcp'"` lists `job.queued` (from the dispatch), `provider.paused` for `codex` and `provider.draining` for `agy`, all with source `mcp`.
- **Error.** Run `$C mcp --as mcp-error hiraishin_why '{"id":"job_nope"}'`. Exit `1`; `== hiraishin_why isError=True`.
- **Proof.** The `NNN-mcp-*.jsonl` files hold every request and reply.

## Gotchas

- The server exits when stdin closes, before it answers queued requests. Piping a fixed request list into `hiraishin mcp` prints nothing. Use `$C mcp`, which waits for each reply.
- Tool argument names follow the JSON schema in `tools/list` (see the `.jsonl` transcript), not the CLI flag names. Read them there before calling a tool you have not driven yet.
- `hiraishin_dispatch` launches a real stub agent. The kimi stub hangs 60 s; run `watch` or `$C down` to stop it.
- `adapter` `orca` would drive the real Orca app. `$C mcp` refuses any argument containing `"orca"`.
