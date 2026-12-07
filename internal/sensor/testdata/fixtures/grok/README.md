# Grok Build fixtures

Source: printable strings in `grok` 1.0.104 (`~/.grok/bin/grok`), checked 2026-12-07, except the files named below.

`permission_required.txt` is not a quota signal. The first line is the headless refusal from the installed user guide (`~/.grok/docs/user-guide/14-headless-mode.md`). The second line is stderr from a live `grok` 1.0.104 run on 2026-12-07 with no `--always-approve`: exit code 0, and the named tool did not run.

`max_turns.txt` is stderr from a live run that passed `--max-turns 4` (exit 1, no `result` event). The harness does not pass `--max-turns`. It is not a quota signal.

`stream_normal.jsonl` is the `system/init` and `result` events from a live successful run (session `01a251ff-426a-7442-9485-8224aacab96e`, model `grok-4.7`, `is_error` false). `cwd` is replaced with `/tmp/probe`. Dropped keys: `result` (assistant prose) and `request_id`. Thinking, assistant, and tool-call lines are omitted.

| File | Text | Kind |
|---|---|---|
| `limit_weekly.txt` | `You hit your weekly limit.` | EXHAUSTED `weekly` |
| `limit_free.txt` | free Grok Build usage limit | EXHAUSTED `weekly` |
| `limit_free_usage.txt` | `You hit your free usage limit.` | EXHAUSTED `weekly` |
| `limit_usage.txt` | `usage limit reached` | EXHAUSTED `weekly` |
| `limit_balance.txt` | `usage balance exhausted` | EXHAUSTED `weekly` |
| `limit_credits.txt` | `run out of credits` | EXHAUSTED `weekly` |
| `limit_subscription.txt` | `subscription:free-usage-exhausted` | EXHAUSTED `weekly` |
| `limit_free_token.txt` | `free_usage_exhausted` | EXHAUSTED `weekly` |
| `limit_spending.txt` | `You've hit your spending cap.` | EXHAUSTED `weekly` |
| `limit_team.txt` | team API rate limit (U+2019 apostrophe) | EXHAUSTED `weekly` |
| `limit_credit_plan.txt` | `You've hit the credit limit for your plan.` | EXHAUSTED `weekly` |
| `limit_plan_rate.txt` | `You’ve hit the rate limit for your plan.` | EXHAUSTED `weekly` |
| `overloaded.txt` | temporarily overloaded | DEGRADED 30s |
| `overloaded_error.txt` | `overloaded_error` | DEGRADED 30s |
| `unavailable.txt` | temporarily unavailable | DEGRADED 30s |
| `retry_deadline.txt` | live headless exit, 2026-12-07: `"error_kind": "retry_deadline"` | DEGRADED 30s |
| `rate_429.txt` | `status 429` | DEGRADED 1m |
| `rate_too_many.txt` | `too many requests` | DEGRADED 1m |
| `rate_limit_exceeded.txt` | `rate_limit_exceeded` | DEGRADED 1m |
| `auth_signed_out.txt` | `Not signed in.` | AUTH_ERROR |
| `auth_invalid_key.txt` | `invalid api key` | AUTH_ERROR |
| `auth_failed.txt` | `OIDC authentication failed` | AUTH_ERROR |
| `auth_401.txt` | `status 401` | AUTH_ERROR |
| `permission_required.txt` | headless approval refusal | no signal |
| `max_turns.txt` | `Error: max turns reached` | no signal |
| `stream_normal.jsonl` | live init + success result | no signal |

`grok usage` in 1.0.106 still prints "can't show your plan's usage here yet", so the probe opens `grok` in a hidden tmux session, sends `/usage` and reads the panel. `usage_panel.txt` is that panel from a live SuperGrok account on 2026-12-07 (19:06 BRT), cut to the usage box. The reset time is local wall-clock time without a year.
