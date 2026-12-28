import {
  atom,
  Badge,
  Button,
  Callout,
  Heading,
  IconButton,
  plugin,
  Progress,
  read,
  RelativeTime,
  Row,
  Select,
  set,
  Spinner,
  Stack,
  Table,
  Text,
  type PanelContext
} from 'orca'
import type { Control, ControlResult, Snapshot } from './protocol'
import { duration, pools, PROFILES, type Provider, type StatusDoc } from './status'

const snapshot = atom<Snapshot | null>(null)
const result = atom<ControlResult | null>(null)
const busy = atom(false)

function failed(error: unknown): Snapshot {
  return { doc: null, error: error instanceof Error ? error.message : String(error), at: Date.now() }
}

async function load(refresh: boolean): Promise<void> {
  try {
    set(snapshot, await plugin.request('status.get', { refresh }))
  } catch (error) {
    set(snapshot, failed(error))
  }
}

async function control(input: Control): Promise<void> {
  set(busy, true)
  try {
    set(result, await plugin.request('control.run', input))
  } catch (error) {
    set(result, { ok: false, message: error instanceof Error ? error.message : String(error) })
  }
  set(busy, false)
}

async function focus(terminalHandle: string): Promise<void> {
  await plugin.request('job.focus', { terminalHandle }).catch(() => undefined)
}

export function setup(ctx: PanelContext): void {
  ctx.subscriptions.push(plugin.on('status.changed', (next) => set(snapshot, next)))
  void load(false)
}

const paused = new Set(['PAUSED', 'DRAINING'])

function ProviderRow({ provider, disabled }: { provider: Provider; disabled: boolean }) {
  const id = provider.id
  return (
    <Row justify="between" gap="xs">
      <Row gap="xs">
        <Text truncate>{id}</Text>
        <Badge tone={provider.state === 'AVAILABLE' ? 'success' : provider.state === 'DEGRADED' ? 'warning' : 'danger'}>
          {provider.state.toLowerCase()}
        </Badge>
        <Text muted size="xs">
          {provider.active_jobs}/{provider.max_concurrent || '∞'}
        </Text>
      </Row>
      <Row gap="none">
        {paused.has(provider.state) ? (
          <IconButton icon="play" label={`Resume ${id}`} size="sm" variant="ghost" disabled={disabled} onPress={() => control({ action: 'resume', provider: id })} />
        ) : (
          <>
            <IconButton icon="pause" label={`Pause ${id}`} size="sm" variant="ghost" disabled={disabled} onPress={() => control({ action: 'pause', provider: id })} />
            <IconButton icon="stop" label={`Drain ${id}`} size="sm" variant="ghost" disabled={disabled} onPress={() => control({ action: 'drain', provider: id })} />
          </>
        )}
        <IconButton icon="star" label={`Prefer ${id}`} size="sm" variant="ghost" disabled={disabled} onPress={() => control({ action: 'prefer', provider: id })} />
      </Row>
    </Row>
  )
}

function Quota({ doc }: { doc: StatusDoc }) {
  return (
    <Stack gap="sm">
      {pools(doc).map((pool) => (
        <Stack gap="xs" key={pool.key}>
          {pool.windows.map((w) => {
            const used = Math.round(w.used_pct ?? 0)
            const reset = typeof w.resets_in_seconds === 'number' ? ` · resets ${duration(w.resets_in_seconds)}` : ''
            return <Progress key={w.name} label={`${pool.label} ${w.name} ${used}%${reset}`} value={Math.min(used, 100)} />
          })}
        </Stack>
      ))}
    </Stack>
  )
}

function Jobs({ doc }: { doc: StatusDoc }) {
  const list = doc.job_list
  if (!list) {
    const counts = Object.entries(doc.jobs).map(([state, n]) => `${n} ${state.toLowerCase().replace('_', ' ')}`)
    return (
      <Text muted>
        {counts.join(' · ') || 'No active jobs'}. Job details need a hiraishin build with job_list in status --json.
      </Text>
    )
  }
  const handles = new Map(list.map((j) => [j.id, j.terminal_handle]))
  return (
    <Table
      label="Jobs"
      emptyText="No active jobs"
      columns={[
        { key: 'name', label: 'Job' },
        { key: 'provider', label: 'Provider', width: 'sm' },
        { key: 'state', label: 'State', width: 'sm', hideBelow: 'sm' },
        { key: 'age', label: 'Age', width: 'xs', align: 'end' }
      ]}
      rows={list.map((j) => ({
        key: j.id,
        cells: {
          name: j.backlog ? `${j.name} (backlog)` : j.name,
          provider: j.provider ?? '-',
          state: j.state.toLowerCase().replace('_', ' '),
          age: { type: 'relative', at: Date.parse(j.created_at), format: 'duration' }
        }
      }))}
      onRowAction={({ key }) => {
        const handle = handles.get(key)
        if (handle) void focus(handle)
      }}
    />
  )
}

export default function Panel() {
  const snap = read(snapshot)
  const outcome = read(result)
  const working = read(busy)
  if (!snap) return <Spinner label="Reading hiraishin status" />
  const doc = snap.doc
  return (
    <Stack gap="md">
      <Row justify="between">
        <Heading>hiraishin</Heading>
        {doc && <Badge tone={doc.watch_running ? 'success' : 'danger'}>{doc.watch_running ? 'watch running' : 'watch stopped'}</Badge>}
      </Row>
      {!doc && (
        <Callout tone="danger" title="hiraishin status failed">
          <Stack gap="sm">
            <Text>{snap.error ?? 'No data'}</Text>
            <Row>
              <Button size="sm" icon="refresh" onPress={() => load(true)}>
                Retry
              </Button>
            </Row>
          </Stack>
        </Callout>
      )}
      {outcome && (
        <Callout tone={outcome.ok ? 'success' : 'danger'}>
          <Text>{outcome.message || 'Done'}</Text>
        </Callout>
      )}
      {doc && (
        <>
          <Select
            label="Profile"
            value={doc.profile}
            disabled={working}
            options={PROFILES.map((p) => ({ value: p, label: p }))}
            onChange={(profile) => control({ action: 'profile', profile })}
          />
          <Heading level={3}>Quota</Heading>
          <Quota doc={doc} />
          <Heading level={3}>Jobs</Heading>
          <Jobs doc={doc} />
          <Heading level={3}>Providers</Heading>
          <Stack gap="xs">
            {doc.providers
              .filter((p) => p.state !== 'DISABLED')
              .map((p) => (
                <ProviderRow key={p.id} provider={p} disabled={working} />
              ))}
          </Stack>
        </>
      )}
      <Text muted size="xs">
        Updated <RelativeTime at={snap.at} />
      </Text>
    </Stack>
  )
}
