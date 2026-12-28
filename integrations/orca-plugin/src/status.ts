export type Window = {
  name: string
  kind?: string
  used_pct?: number | null
  resets_at?: string
  resets_in_seconds?: number | null
  confidence?: string
  burn_ready_in_seconds?: number
  forecast?: unknown
}

export type Provider = {
  id: string
  harness?: string
  pool?: string
  state: string
  active_jobs: number
  max_concurrent: number
  job_burn?: unknown
  cooldown_until?: string
  last_error?: string
  windows: Window[]
}

export type Job = {
  id: string
  name: string
  state: string
  provider?: string
  worktree: string
  terminal_handle?: string
  backlog: boolean
  failover_count: number
  created_at: string
  updated_at: string
}

export type StatusDoc = {
  schema_version: number
  generated_at: string
  profile: string
  watch_running: boolean
  providers: Provider[]
  jobs: Record<string, number>
  backlog_jobs: Record<string, number>
  job_list?: Job[]
}

export type Tone = 'success' | 'warning' | 'danger'
export type Summary = { text: string; tone: Tone; tooltip: string }
export type Notice = { title: string; body: string }

export type Pool = {
  key: string
  label: string
  providers: Provider[]
  windows: Window[]
  activeJobs: number
  exhausted: boolean
  maxPct: number
}

export const WARN_PCT = 85
const TEXT_MAX = 64
const TOOLTIP_MAX = 256
export const PROFILES = ['quality-first', 'burn-expiring-first', 'save-scarce', 'balanced', 'custom']

export function parseStatus(raw: string): StatusDoc {
  const doc = JSON.parse(raw) as StatusDoc
  if (doc?.schema_version !== 1 || !Array.isArray(doc.providers)) {
    throw new Error(`unsupported hiraishin status (schema_version ${String(doc?.schema_version)})`)
  }
  return doc
}

export function duration(seconds: number): string {
  const minutes = Math.max(0, Math.round(seconds / 60))
  if (minutes < 60) return `${minutes}m`
  const hours = Math.floor(minutes / 60)
  if (hours < 48) return `${hours}h${String(minutes % 60).padStart(2, '0')}`
  return `${Math.floor(hours / 24)}d${hours % 24}h`
}

function pct(w: Window): number | null {
  return typeof w.used_pct === 'number' ? w.used_pct : null
}

export function pools(doc: StatusDoc): Pool[] {
  const byKey = new Map<string, Provider[]>()
  for (const p of doc.providers) {
    if (p.state === 'DISABLED') continue
    const key = p.pool || p.id
    byKey.set(key, [...(byKey.get(key) ?? []), p])
  }
  const heads = new Map<string, number>()
  for (const key of byKey.keys()) {
    const head = key.split('-')[0]
    heads.set(head, (heads.get(head) ?? 0) + 1)
  }
  return [...byKey].map(([key, providers]) => {
    const windows = providers[0].windows
    const head = key.split('-')[0]
    const maxPct = Math.max(0, ...windows.map((w) => pct(w) ?? 0))
    return {
      key,
      label: heads.get(head) === 1 ? head : key,
      providers,
      windows,
      activeJobs: providers.reduce((n, p) => n + p.active_jobs, 0),
      exhausted: maxPct >= 100 || providers.every((p) => p.state === 'EXHAUSTED'),
      maxPct
    }
  })
}

export function limitReset(pool: Pool): number | null {
  const full = pool.windows.filter((w) => (pct(w) ?? 0) >= 100 && typeof w.resets_in_seconds === 'number')
  return full.length ? Math.max(...full.map((w) => w.resets_in_seconds as number)) : null
}

function poolLabel(pool: Pool): string {
  if (!pool.exhausted) return `${pool.label} ${Math.round(pool.maxPct)}%`
  const reset = limitReset(pool)
  return reset === null ? `${pool.label} limit` : `${pool.label} limit ${duration(reset)}`
}

function windowLine(w: Window): string {
  const used = pct(w)
  const reset = typeof w.resets_in_seconds === 'number' ? ` ↻${duration(w.resets_in_seconds)}` : ''
  return `${w.name} ${used === null ? '?' : `${Math.round(used)}%`}${reset}`
}

function fit(parts: string[], max: number): string {
  let text = ''
  for (const part of parts) {
    const next = text ? `${text} · ${part}` : part
    if (next.length > max) break
    text = next
  }
  return text
}

function cap(text: string, max: number): string {
  return text.length > max ? `${text.slice(0, max - 1)}…` : text
}

export function waitingJobs(doc: StatusDoc): number {
  return (doc.jobs.WAITING_QUOTA ?? 0) - (doc.backlog_jobs.WAITING_QUOTA ?? 0)
}

export function summarize(doc: StatusDoc): Summary {
  const running = doc.jobs.RUNNING ?? 0
  const all = pools(doc)
  const active = all.filter((p) => p.activeJobs > 0 && !p.exhausted).sort((a, b) => b.activeJobs - a.activeJobs)
  const full = all.filter((p) => p.exhausted)
  const near = all.filter((p) => !p.exhausted && p.activeJobs === 0 && p.maxPct >= WARN_PCT)
  const shown = [...active, ...full, ...near].slice(0, 3).map(poolLabel)
  const waiting = waitingJobs(doc)
  const text = fit([...(doc.watch_running ? [] : ['watch stopped']), `${running} ${running === 1 ? 'job' : 'jobs'}`, ...shown], TEXT_MAX)
  const tone: Tone =
    !doc.watch_running || waiting > 0 ? 'danger' : all.some((p) => p.maxPct >= WARN_PCT || p.exhausted) ? 'warning' : 'success'
  const tooltip = [
    `profile ${doc.profile} · watch ${doc.watch_running ? 'running' : 'stopped'}`,
    ...(waiting > 0 ? [`${waiting} ${waiting === 1 ? 'job waits' : 'jobs wait'} for quota`] : []),
    ...all.map((p) => {
      const states = [...new Set(p.providers.map((x) => x.state))].filter((x) => x !== 'AVAILABLE').join('/')
      return `${p.label}${states ? ` ${states}` : ''}: ${p.windows.map(windowLine).join(', ') || 'no windows'}`
    })
  ].join('\n')
  return { text, tone, tooltip: cap(tooltip, TOOLTIP_MAX) }
}

export function failureSummary(error: string, lastGoodAt: number | null): Summary {
  const last = lastGoodAt === null ? 'never' : new Date(lastGoodAt).toLocaleTimeString()
  return { text: 'hiraishin: no data', tone: 'danger', tooltip: cap(`hiraishin status failed: ${error}\nLast good read: ${last}`, TOOLTIP_MAX) }
}

export function diff(prev: StatusDoc | null, next: StatusDoc): Notice[] {
  if (!prev) return []
  const notices: Notice[] = []
  if (prev.job_list && next.job_list) {
    const now = Date.parse(next.generated_at)
    const current = new Map(next.job_list.map((j) => [j.id, j]))
    for (const before of prev.job_list) {
      const after = current.get(before.id)
      if (!after) {
        notices.push({
          title: `hiraishin: ${before.name} ended`,
          body: `Ran ${duration((now - Date.parse(before.created_at)) / 1000)} on ${before.provider ?? 'no provider'}`
        })
      } else if (after.failover_count > before.failover_count || (before.provider && after.provider && before.provider !== after.provider)) {
        notices.push({
          title: `hiraishin: ${after.name} failed over`,
          body: `${before.provider ?? 'no provider'} → ${after.provider ?? 'waiting for a provider'}`
        })
      }
    }
  }
  const wasFull = new Set(pools(prev).filter((p) => p.exhausted).map((p) => p.key))
  for (const pool of pools(next)) {
    if (!pool.exhausted || wasFull.has(pool.key)) continue
    const reset = limitReset(pool)
    notices.push({
      title: `hiraishin: ${pool.label} hit its limit`,
      body: reset === null ? pool.providers.map((p) => p.id).join(', ') : `Resets in ${duration(reset)}`
    })
  }
  return notices
}
