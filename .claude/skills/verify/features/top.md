# Live view

`hiraishin top` is a full-screen terminal view of quota windows, usage trend, reset countdowns, jobs per worktree and recent failovers. A user selects a provider with the arrow keys and pauses, drains or resumes it, or cycles the objective profile, without leaving the view.

## Sub-features

- `top-render` shows the header, one block per pool with window bars and provider rows, a `jobs` block, a `failovers` block and the key footer.
- `top-select` moves the `›` cursor between providers with `Up` and `Down`.
- `top-pause` pauses the selected provider with `p`.
- `top-drain` drains the selected provider with `d`.
- `top-resume` resumes the selected provider with `r`.
- `top-profile` switches to the next profile with `tab`.
- `top-quit` exits with `q` or `ctrl+c`.

## How to get to it (user POV)

- Run `hiraishin top` in a terminal.

## Driving it with control-hiraishin

Preconditions:

- Fresh sandbox from `$C up`, `$C doctor` ok. For `top-render` with a failover row, finish the failover journey in [Run and failover](./run-and-failover.md) first in the same `VERIFY_RUN`.

- **Open.** Run `$C tui start` and `$C tui wait "q quit"`. The screen shows `hiraishin  profile burn-expiring-first · 5 providers`, the pools, and the footer `↑↓ select · p pause · d drain · r resume · tab profile · q quit`. Run `$C tui capture top-open`.
- **Select.** The cursor starts on the first provider, `› ● agy`. Run `$C tui keys Down Down Down` and `$C tui wait "› ● gemini"`. Run `$C tui capture top-selected`.
- **Pause.** Run `$C tui keys p` and `$C tui wait "1 paused"`. The `gemini` row reads `○ gemini       paused`. Run `$C tui capture top-paused`. Second view: `$C cli --as status-after-p -- status --json --no-sensors` shows `gemini` `PAUSED`, and `$C sql --as tui-events "select kind, provider_id, source from events where kind like 'provider.%' order by seq desc limit 1"` shows `provider.paused` for `gemini` with `source` `cli`.
- **Resume.** Run `$C tui keys r` and `$C tui wait "gemini: AVAILABLE"`. The `gemini` row reads `available` again.
- **Profile.** Run `$C tui keys Tab` and `$C tui wait "profile save-scarce"`. Run `$C tui capture top-profile`. Second view: `$C cli --as profile-after-tab -- profile` prints `save-scarce`.
- **Quit.** Run `$C tui keys q`. The program exits and the private tmux server goes with it; `$C tui stop` is then a no-op.

## Gotchas

- `d` on a provider with no running job pauses it at once, so `tui wait "draining"` times out. Wait for `paused` instead, or start a job on that provider first.
- In the default sandbox each pool holds one provider, listed `agy`, `claude`, `codex`, `gemini`, `kimi-native`. Count `Down` presses from `agy`, and `tui wait "› ● <provider>"` before pressing `p`, `d` or `r`.
- A captured row can hold a tab instead of spaces after the provider name. Do not wait for text that spans that gap.
- The view refreshes on a timer. Use `tui wait TEXT`, not a fixed sleep, before each capture.
- `top` reads the sandbox ledger only. Offline, every window bar except `agy` `5h` stays `?`.
