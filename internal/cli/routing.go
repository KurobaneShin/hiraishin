package cli

import "github.com/spf13/cobra"

const routingHelp = `How hiraishin decides which agent runs a job.

1. The job names a role
   A role (roles.<name> in preferences.toml) lists the providers it may use
   (allowed_providers, in order of preference), a minimum quality tier, and
   whether a job may move to another provider mid-task.

2. Filter: providers that cannot take the job are skipped
   - disabled, paused, draining, exhausted or in cooldown
   - not in the role's allowed_providers, or listed in deny_providers
   - quality_tier below the role's min_quality_tier
   - every slot busy, or the quota brake says one more job would run the
     pool out (see Slots)
   - any quota window at or above reserve_used_pct (default 98%);
     a failover may go past it unless reserve_allow_failover = false
   - the job is pinned to another provider (hiraishin pin)

3. Score: the rest get a score, and the highest score wins
   Four factors, each from 0 to 1, multiplied by the active profile's weights:
     quality    quality_tier 1..5
     expiring   quota that would be lost at the reset, so it is spent first:
                the share left unused at the current burn, where 10% already
                counts almost in full, x (1 - time to reset / window length),
                from the shortest window whose usage and reset are known;
                0.50 (neutral) when no window has both
     scarcity   how easy the quota is to replace: 60% from scarcity_tier,
                40% from the unused weekly share
     speed      speed_tier 1..5
   Then small adjustments:
     +0.03 max  position in allowed_providers (first gets the most)
     +0.15      hiraishin prefer <provider>
     -0.08      near limit: a window at or above warn_used_pct (default 85%),
                unless the measured burn per job shows that one more job
                stays below reserve_used_pct
     ±0.12 max  learned from past outcomes of this provider on this role,
                once it has min_samples of them ([learning], hiraishin learn status);
                never lets a filtered provider back in

4. Run and watch
   The agent runs in the job's git worktree. hiraishin watch reads its output.
   On a usage-limit message it stops the agent, keeps the worktree as it is,
   and routes the job again without that provider (failover). The next agent
   gets a prompt with the previous provider, the reason, git status, diff, the
   report and the old session id to read in ai-memory. When that provider
   resets within failover_wait_max_min (default 50) of the agent stopping, the
   job waits for it instead and resumes the agent's own session, while the
   prompt cache is still warm. A role with never_switch_mid_task = true waits for the same
   provider's reset instead (WAITING_QUOTA). When no provider passes the
   filter, the job waits and is routed again at the earliest reset.

Slots
  max_concurrent is an optional cap on how many jobs one provider runs at the
  same time; unset means no fixed cap.
  "1/2 jobs" in status means 1 running and room for 1 more; "3 jobs" means 3
  running and no fixed cap. A provider with every slot busy is skipped.

  Quota brake: when a job attempt ends, the watcher records how fast each
  quota window rose while it ran, split between the jobs running on the pool
  at the time ("per job 5h 4.1%/h" in status, newest 20 weighted by length). A
  new job is refused when used + (running jobs + 1) x burn per job x
  min(time to reset, typical job length) reaches reserve_used_pct. Your own
  use of the same account counts as job use, so the estimate errs high.
  Without measurements there is no brake.

Pools
  Providers with the same shared_quota_pool draw from one subscription, for
  example opencode-glm-worker and opencode-glm-strong on zai-coding-plan.
  They share their usage windows, so status prints them once per pool.

Profiles (hiraishin profile set <name>)
  quality-first        quality 0.60  expiring 0.15  scarcity 0.15  speed 0.10
  burn-expiring-first  quality 0.20  expiring 0.50  scarcity 0.20  speed 0.10
  save-scarce          quality 0.20  expiring 0.25  scarcity 0.45  speed 0.10
  balanced             quality 0.35  expiring 0.30  scarcity 0.25  speed 0.10

See one decision in detail: hiraishin why <job_id>
Preview a decision without dispatching: hiraishin run --dry-run [--role <role>]
`

func routingTopic() *cobra.Command {
	return &cobra.Command{Use: "routing", Short: "How jobs are routed: roles, filter, score, slots, pools, failover", Long: routingHelp}
}
