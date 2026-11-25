# Provider status

A user detects the installed agent CLIs into a config file, then asks hiraishin which providers exist, how full each quota window is, how many job slots are free and when windows reset. `doctor` is the pre-flight check of binaries, auth, sensors, worktrees and integrations.

## Sub-features

- `init-detect` writes `preferences.toml` with one provider per detected CLI and no secret values.
- `status-human` prints pools, window bars, states, slots and a note when `watch` is not running.
- `status-json` prints the same state as JSON (`docs/schemas/status.schema.json`).
- `status-errors` rejects a bad flag with exit code `2`.
- `doctor-report` lists findings; the human form exits `1` when any check fails.

## How to get to it (user POV)

- `hiraishin init [--yes] [--force]`.
- `hiraishin status [--json] [--no-sensors]`.
- `hiraishin doctor [--json]`.
- The header of `hiraishin top` and the MCP tool `hiraishin_status` show the same state.

## Driving it with control-hiraishin

Preconditions:

- Fresh sandbox from `$C up`, `$C doctor` ok.

- **Init.** `up` already ran it as the first evidence step. Read `/tmp/hiraishin-verify/$VERIFY_RUN/evidence/001-init.stdout`. It starts with `Wrote .../sandbox/home/.config/hiraishin/preferences.toml` and lists `agy`, `claude`, `codex`, `gemini` and `kimi-native` with harness, tiers, slots and pool. To drive it again, run `$C cli --as init-again -- init --yes`. Exit `1`, stderr ends with `preferences.toml: file exists`; `--force` overwrites it.
- **Human status.** Run `$C cli --as status -- status --no-sensors`. Exit `0`; the header is `hiraishin  profile burn-expiring-first · 5 providers · watch not running`; pools `google-antigravity`, `claude-max`, `openai-codex`, `google-gemini-cli` and `kimi-code` each list their provider with `available` and `0/N jobs`; a line starts with `watch not running:`.
- **JSON status.** Run `$C cli --as status-json -- status --json --no-sensors`. `.profile` is `burn-expiring-first`, `.watch_running` is `false`, `.jobs` is `{}`, and `.providers[]` has five entries with `.state` `AVAILABLE`, `.active_jobs` `0` and `.max_concurrent` `1` for `agy`, `2` for the others.
- **Sensor sample.** Run `$C cli --as status-sensors -- status`. The `agy` stub answers its `/usage` probe offline, so `google-antigravity` shows `5h` at `25%`. The other providers stay `?` because they have no credentials and no network.
- **Watch flag.** Run `$C watch start`, then `$C cli --as status-watching -- status --json --no-sensors`. `.watch_running` is `true`, and `$C cli -- status --no-sensors` no longer prints `watch not running`. Run `$C watch stop` after.
- **Bad flag.** Run `$C cli --as status-bad-flag -- status --bogus`. Exit `2`.
- **Doctor.** Run `$C cli --as doctor -- doctor --json`. Exit `0` (the JSON form does not fail the exit code); `.healthy` is `false`; failing findings are `auth`/`claude token`, `sensor`/`freshness` for every provider without a sample (all five on a fresh sandbox, only `claude` and `kimi-native` after `status` polled sensors), and `watch`/`running` when no watch runs; the five `binary` findings are `ok`. Run `$C cli --as doctor-human -- doctor`: exit `1`, last stderr line `hiraishin: doctor found problems`.

## Gotchas

- `status` without `--no-sensors` polls sensors and may write ledger events. It is not a read-only probe.
- `status` and `top` read the same ledger. A `pause` from another step shows up here. Start from a fresh `VERIFY_RUN` when a recipe needs every provider `AVAILABLE`.
- The sandbox `doctor` can never be healthy: the stubs carry no Claude token and sensors cannot reach the network. Assert the specific findings, not `.healthy`.
- `init` detects providers from `PATH` and `$HOME` only. The opencode-based providers (`glm-claude` and others) need an `opencode.json` in the sandbox `HOME`; the default sandbox has none.
