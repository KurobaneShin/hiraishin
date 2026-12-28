# Provider: Grok Build (`grok`)

Official CLI binary: `grok` (also installed as `agent`). Checked against `grok` 1.0.104 (`c886b8920efa`) on 2026-12-07 and the user guide shipped with that binary (`~/.grok/docs/user-guide/`).

`hiraishin` launches the CLI in the job worktree. It does not read `~/.grok/auth.json` except in `doctor`, and it never prints the token, the refresh token, or the account identity.

## Launch Commands

### Headless (Non-Interactive)

```bash
grok -p "$prompt" \
  --output-format stream-json \
  --always-approve \
  [--model <model>] \
  [--reasoning-effort <level>]
```

The dispatch script `cd`s to the worktree and passes the prompt as `$prompt`. `--cwd` is not passed.

`--always-approve` (alias `--yolo`) is the same mode as `--permission-mode bypassPermissions`. It is mandatory. Without it, a headless run that needs approval refuses the tool, writes one stderr line, and still exits 0. A watcher that only trusts the exit code would mark that job complete. Live check, 2026-12-07, no approve flag: exit 0, target file absent, stderr `permission required: ai-memory__memory_handoff_list was not run, as a headless run cannot ask for approval`. The user guide gives the same sentence for `Edit calc.py`.

`stream-json` init reports `"permissionMode":"default"` even when `--always-approve` or `--permission-mode bypassPermissions` is set. That is what the user guide says for this output format, and four live runs confirmed it. The flag that skips prompts is `--always-approve`, not the init field.

MCP tools stay enabled. The owner's jobs rely on the ai-memory MCP server (handoffs, recall) and its lifecycle hooks, so the harness passes no `--deny` rule. `--always-approve` approves MCP calls like any other tool. The harness does not edit `~/.grok/config.toml`.

The harness does not pass `--max-turns`, `--no-memory`, `--disable-web-search`, or `--no-subagents`. A live run that did pass `--max-turns 4` exited 1 with stderr `Error: max turns reached` and no `result` event. That line is not a quota signal.

### Same-Provider Resume

```bash
grok -p "$prompt" \
  --output-format stream-json \
  --always-approve \
  --resume <session_id>
```

`-r` / `--resume` continues an existing session. `-s` / `--session-id` sets the id of a new session and is not a resume flag. `CanResume` is true for `grok-build`. `sensor.SessionID` reads `session_id` from `system/init` and from `result`.

Live resume of session `01a251ff-426a-7442-9485-8224aacab96e` returned the same id, `is_error: false`, exit 0.

### Resume After Overload

A headless run that waits too long for the model gives up on its own and exits 1:

```text
Error: Internal error: {"message": "The model did not answer within 300s, the headless retry deadline.", "error_kind": "retry_deadline"}
```

Two `grok-build` jobs died this way on 2026-12-07. `grok.overloaded` classifies the line as `DEGRADED` (30s cooldown). When an attempt exits nonzero after the watcher has seen a `DEGRADED` line, the job is not failed:

1. The attempt ends with `exit_reason = provider_degraded` and the job goes to `FAILING_OVER`.
2. The job waits in `WAITING_QUOTA` until the provider cooldown ends, then relaunches on the same provider with `--resume <session_id>` and the continue prompt. The overload line is the stated reason.
3. The fourth degraded exit of the same job ends as `provider_degraded_limit`. The job then fails over to another allowed provider outside the `grok` pool, with the cross-provider resume prompt. A `never_switch_mid_task` job fails instead. When a provider that already ended with `provider_degraded_limit` in this job exits degraded again, the job fails, so it cannot move between overloaded providers forever.

With no session id seen, the first degraded exit already fails over to another provider. The rule lives in `internal/watch/watch.go` and applies to every harness, not only `grok-build`.

### Interactive

```bash
grok
```

Not used by `hiraishin`.

## CLI Flags Reference

| Flag | Purpose | Used by `hiraishin` | Source | Status |
|---|---|---|---|---|
| `-p` / `--prompt`, `--prompt-file` | Headless prompt | Yes (`-p` and the script's `$prompt`) | `grok --help`, `14-headless-mode.md` | verified 1.0.104 |
| `--output-format stream-json` | Newline-delimited events (`system/init`, `assistant`, `result`) | Yes | `14-headless-mode.md`, live runs | verified 1.0.104 |
| `--always-approve` | Run tools without an approval prompt | Yes | `14-headless-mode.md`, `22-permissions-and-safety.md` | verified 1.0.104 |
| `--resume` / `-r <session id>` | Resume that session | Yes, on failover to the same provider and after an overload exit | `14-headless-mode.md`, live resume | verified 1.0.104 |
| `--model` / `-m` | Model id | Yes, when `model` is set | `grok --help`, live `grok-4.7` and `grok-4.7-build-fast` | verified 1.0.104 |
| `--reasoning-effort` / `--effort` | `none`, `minimal`, `low`, `medium`, `high`, `xhigh`, `max` | Yes, when `effort` is set. The harness does not validate the level | `14-headless-mode.md`, `grok --help` | verified 1.0.104 |
| `--permission-mode bypassPermissions` | Same mode as `--always-approve` | No. The harness passes `--always-approve` | `14-headless-mode.md` | verified 1.0.104 |
| `--max-turns` | Headless turn cap | No | live exit 1 `Error: max turns reached` | verified 1.0.104 |

Models present as keys of `~/.grok/models_cache.json` on this machine: `grok-4.7`, `grok-4.7-build-fast`, `grok-4.6`, `grok-4.5`. `doctor` fails only when that cache parses, ids are extracted, and the configured id is absent. A missing or unreadable cache stays OK. An empty `model` is reported as the CLI default.

## Output & Log Formats

| Event | What `hiraishin` uses | Status |
|---|---|---|
| `system/init` | `session_id`, `model`. `permissionMode` is `default` in this format and is not the approval switch | live 1.0.104 |
| `assistant`, `thinking`, `tool_call` | Ignored by `Classify` (not an error event) | `classifiable` |
| `result` with `is_error: false` | Completion is the process exit code, not this line. Usage fields seen live: `inputTokens`, `outputTokens`, `cacheReadTokens`, `cacheWriteTokens`, `reasoningTokens` | live 1.0.104 |
| no `result` line, error on stderr, nonzero exit | Failed attempt. Example: `Error: max turns reached` | user guide and live 1.0.104 |
| stderr `permission required: … was not run, as a headless run cannot ask for approval` | Not a quota signal. Exit stays 0, so the launch flag is the fix | user guide and live 1.0.104 |

A trimmed live success stream is `internal/sensor/testdata/fixtures/grok/stream_normal.jsonl`. `cwd` is replaced with `/tmp/probe`. The assistant `result` prose and `request_id` are dropped.

## Quota Windows & Reset Rules

One window, shared by the suggested `grok` and `grok-fast` providers (`shared_quota_pool = "grok"`):

| Window | Kind | Duration | Cron | Source |
|---|---|---|---|---|
| `weekly` | `fixed_reset` | 168 | none | CLI string `You hit your weekly limit.` in `grok` 1.0.104. 168h is the week length the other harnesses already use, not a duration measured from this account. Reset alignment is `[unverified]`. |

There is no 5-hour window. `hiraishin init` must not copy the default rolling 5h window onto Grok.

On a limit hit with no cron and no timezone, the watcher sets the next reset to now plus `duration_hours` (`internal/watch/watch.go` `windowReset`). That instant can be later than the account's real reset. The real reset instant was not observed.

Spending-cap, credit-limit, plan rate-limit, and team API-limit sentences are hard stops on this same window. The account has only one configured window, so a hit benches the pool until that reset.

Secondary pages (not first-party; checked 2026-12-07; `[unverified]`): quotawire, sloane.ai, aipricing.guru, aiplantracker, and frontierlog describe one weekly shared pool. `https://docs.x.ai/docs/grok` redirected to `https://docs.grok.com/docs/grok`, which returned 404. No official quota page was captured. Do not read a plan name out of `auth.json`.

## How to Read Usage (Sensor Chain)

1. **Tier 1 — Official usage endpoint:** `grok usage --json` on this machine prints that the plan usage cannot be shown here and exits 1. The user guide says plan usage needs the background service. `grok leader list` found no background service. No usage URL is called. Do not add a parser until a real JSON body exists.
2. **Tier 2 — Local logs:** not used. `sensor.mode = "output_regex"` skips the endpoint and the log probe.
3. **Tier 3 — Output regex:** `FamilyGrok` rules below. A hit is `confidence = "inferred"`. `doctor` treats `output_regex` with no percentage sample as OK (`no percentage sample; limits come from output`).

`/usage` inside the TUI is not a sensor. Starting a leader only to scrape it is out of scope.

## Exact Limit & Error Messages (Fixtures)

Fixtures: [internal/sensor/testdata/fixtures/grok/](../../internal/sensor/testdata/fixtures/grok/README.md). Limit lines are isolated sentences found in the `grok` 1.0.104 binary. `.` in the pattern matches the curly apostrophe (U+2019). First match wins.

| Rule ID | Signal | Window | Cooldown | Pattern summary | Status |
|---|---|---|---|---|---|
| `grok.auth` | `AUTH_ERROR` | — | — | `not signed in`, `invalid api key`, `authentication failed`, `401` next to unauthorized, `error`/`status` 401 | binary 1.0.104 |
| `grok.limit_weekly` | `EXHAUSTED` | `weekly` | — | weekly limit, free Grok Build usage limit, free usage limit, credit limit, plan rate limit, `usage limit reached`, `usage balance exhausted`, `out of credits`, `free-usage-exhausted` / `free_usage_exhausted`, spending cap, team API rate limit | binary 1.0.104 |
| `grok.overloaded` | `DEGRADED` | — | 30s | `temporarily overloaded`, `temporarily unavailable`, `overloaded_error`, `"error_kind": "retry_deadline"`. Checked before the 429 rule so `HTTP 429` on an overload sentence stays a short cooldown | binary 1.0.104 |
| `grok.rate_429` | `DEGRADED` | — | 1m | `429`, `too many requests`, `rate_limit_exceeded` | binary 1.0.104 |

Not quota: `permission required:`, `Error: max turns reached`, bare UI labels `Weekly limit` / `Monthly limit`, and a retry line such as `subagent turn rate limited; waiting` (`rate limit` is a prefix of `rate limited`). Bare HTTP 402 and 403 are not mapped. `You hit your free usage limit.` is packed in the binary next to `status 403`; the fixture is the sentence alone.

## Terms of Service

No verbatim ToS quote. The official docs fetch did not return a page (`docs.x.ai` redirected, `docs.grok.com/docs/grok` was 404). `[unverified]` until a first-party terms page is read.

`hiraishin` only runs the official `grok` binary locally in the user's worktree ([ADR 0001](../adr/0001-no-proxy.md)). It does not relay the OAuth token.

## Open Risks

1. **Weekly reset instant.** 168h and "now + 168h" on a hit are not the account's displayed reset. A job can stay benched after the real window has reopened, or the next real reset can be sooner than the ledger says.
2. **No percentage.** Failover happens when the CLI prints a limit line. `doctor` will not warn that the weekly pool is nearly full.
3. **`stream-json` permission field.** Init `permissionMode` stays `default` under always-approve. Do not branch on that field.
4. **Exit 0 on a refused tool.** Only the always-approve flag closes that hole. The refusal text is intentionally not a limit signal.
5. **MCP stays on.** Jobs need the ai-memory MCP server and hooks; `--always-approve` runs MCP calls without a prompt.
6. **Overload versus weekly.** An overload line that also contains HTTP 429 is a 30s cooldown, not a weekly bench. A real weekly sentence does not depend on the status code.
7. **Plan tier.** This document does not claim Plus, Premium, Super, or Ultra for the logged-in account.
