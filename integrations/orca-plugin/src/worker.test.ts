import { afterEach, assert, mockHost, mountWorker, test } from 'orca/testing'
import type { OrcaWorkerApi } from 'orca/worker'
import { status } from './fixture'
import type { StatusDoc } from './status'
import { start, type Run } from './worker'

const capabilities = ['notifications:show', 'workspace:write']

function clone(): StatusDoc {
  return JSON.parse(JSON.stringify(status)) as StatusDoc
}

function fakeHiraishin(docs: StatusDoc[]) {
  const calls: string[][] = []
  let next = 0
  const run: Run = async (args) => {
    calls.push(args)
    if (args[0] === 'status') return JSON.stringify(docs[Math.min(next++, docs.length - 1)])
    if (args[0] === 'pause' && args[1] === 'agy') throw new Error('provider agy is already paused')
    return `${args.join(' ')}: done\n`
  }
  return { run, calls }
}

const pollers: ReturnType<typeof start>[] = []
afterEach(() => {
  for (const p of pollers.splice(0)) p.stop()
})

async function mountPoller(run: Run, host: ReturnType<typeof mockHost>) {
  let poller: ReturnType<typeof start> | undefined
  const worker = await mountWorker(
    { default: (orca: OrcaWorkerApi) => void (poller = start(orca, run, 3_600_000)), deactivate: () => poller?.stop() },
    { host }
  )
  if (!poller) throw new Error('start was not called')
  pollers.push(poller)
  return { worker, poller }
}

async function boot(run: Run) {
  const host = mockHost({ capabilities, results: { 'terminal.focus': { focused: true } } })
  const { worker, poller } = await mountPoller(run, host)
  await poller.tick()
  return { host, worker, poller }
}

function lastBar(host: ReturnType<typeof mockHost>) {
  const calls = host.callsOf('statusBar.update')
  return calls[calls.length - 1] as { id: string; text: string; tone: string; tooltip: string }
}

test('the status bar shows running jobs, the busy pool and the pool at its limit', async () => {
  const { host, worker } = await boot(fakeHiraishin([status]).run)
  const bar = lastBar(host)
  assert.equal(bar.id, 'hiraishin')
  assert.equal(bar.text, '4 jobs · claude-max 6% · zai limit 1h25')
  assert.equal(bar.tone, 'warning')
  assert.match(bar.tooltip, /^profile burn-expiring-first · watch running\n/)
  assert.match(bar.tooltip, /\nzai EXHAUSTED: 5h 100% ↻1h25, weekly 26% ↻4d15h/)
  assert.match(bar.tooltip, /\nclaude-max: weekly 6% ↻6d4h\n/)
  assert.ok(bar.tooltip.length <= 256 && !bar.tooltip.endsWith('…'), bar.tooltip)
  assert.ok(!bar.tooltip.includes('kimi-native'), bar.tooltip)
  assert.deepEqual(host.callsOf('notifications.show'), [])
  assert.deepEqual(worker.refusals, [])
  await worker.deactivate()
})

test('the item turns danger when the watch is stopped or a job waits for quota', async () => {
  const stopped = clone()
  stopped.watch_running = false
  const first = await boot(fakeHiraishin([stopped]).run)
  assert.equal(lastBar(first.host).tone, 'danger')
  assert.match(lastBar(first.host).text, /^watch stopped · 4 jobs/)
  await first.worker.deactivate()

  const waiting = clone()
  waiting.jobs.WAITING_QUOTA = 2
  waiting.backlog_jobs.WAITING_QUOTA = 1
  const second = await boot(fakeHiraishin([waiting]).run)
  assert.equal(lastBar(second.host).tone, 'danger')
  assert.match(lastBar(second.host).tooltip, /1 job waits for quota/)
  await second.worker.deactivate()

  const backlogOnly = clone()
  backlogOnly.jobs.WAITING_QUOTA = 1
  backlogOnly.backlog_jobs.WAITING_QUOTA = 1
  const third = await boot(fakeHiraishin([backlogOnly]).run)
  assert.equal(lastBar(third.host).tone, 'warning')
  await third.worker.deactivate()
})

test('the status text drops whole pools to stay within 64 characters', async () => {
  const crowded = clone()
  crowded.watch_running = false
  for (const p of crowded.providers) p.active_jobs = p.id === 'claude-69716dc7' ? 2 : p.id === 'claude' ? 1 : 0
  const { host, worker } = await boot(fakeHiraishin([crowded]).run)
  assert.equal(lastBar(host).text, 'watch stopped · 4 jobs · claude-max-69716dc7 49% · claude-max 6%')
  await worker.deactivate()
})

test('the item is success when every window is below 85%', async () => {
  const calm = clone()
  for (const p of calm.providers) for (const w of p.windows) w.used_pct = 10
  for (const p of calm.providers) if (p.state === 'EXHAUSTED') p.state = 'AVAILABLE'
  const { host, worker } = await boot(fakeHiraishin([calm]).run)
  assert.equal(lastBar(host).tone, 'success')
  assert.equal(lastBar(host).text, '4 jobs · claude-max 10%')
  await worker.deactivate()
})

test('a failed read shows an error state, never the old numbers', async () => {
  let fail = false
  const run: Run = async () => {
    if (fail) throw new Error('wsl.exe: timed out')
    return JSON.stringify(status)
  }
  const { host, worker, poller } = await boot(run)
  fail = true
  await poller.tick()
  const bar = lastBar(host)
  assert.equal(bar.text, 'hiraishin: no data')
  assert.equal(bar.tone, 'danger')
  assert.match(bar.tooltip, /hiraishin status failed: wsl.exe: timed out/)
  assert.ok(!bar.tooltip.includes('Last good read: never'), bar.tooltip)
  const snapshot = await worker.request('status.get', {})
  assert.equal(snapshot.doc, null)
  assert.equal(snapshot.error, 'wsl.exe: timed out')
  const post = worker.posts[worker.posts.length - 1]
  assert.equal(post.event, 'status.changed')
  await worker.deactivate()
})

test('a tick is skipped while the previous read is still running', async () => {
  let release: (out: string) => void = () => {}
  let reads = 0
  const run: Run = () => {
    reads++
    return new Promise((resolve) => (release = resolve))
  }
  const { worker, poller } = await mountPoller(run, mockHost({ capabilities }))
  const first = poller.tick()
  const second = poller.tick()
  release(JSON.stringify(status))
  await Promise.all([first, second])
  assert.equal(reads, 1)
  await worker.deactivate()
})

test('notifies when a job ends, a job fails over and a pool hits its limit', async () => {
  const before = clone()
  const pool = before.providers.find((p) => p.pool === 'zai-coding-plan')!
  for (const p of before.providers.filter((x) => x.pool === pool.pool)) {
    p.state = 'AVAILABLE'
    p.windows[0].used_pct = 90
  }
  const after = clone()
  after.job_list = after.job_list!.filter((j) => j.name !== 'flaky-tests')
  const moved = after.job_list.find((j) => j.name === 'remote-shell')!
  moved.provider = 'opencode-kimi-worker'
  moved.failover_count = 1
  const { host, worker, poller } = await boot(fakeHiraishin([before, after]).run)
  assert.deepEqual(host.callsOf('notifications.show'), [])
  await poller.tick()
  const shown = host.callsOf('notifications.show') as { title: string; body: string }[]
  assert.deepEqual(
    shown.map((n) => n.title),
    ['hiraishin: remote-shell failed over', 'hiraishin: flaky-tests ended', 'hiraishin: zai hit its limit']
  )
  assert.equal(shown[0].body, 'claude → opencode-kimi-worker')
  assert.match(shown[1].body, /^Ran \d+m on claude$/)
  assert.equal(shown[2].body, 'Resets in 1h25')
  await worker.deactivate()
})

test('control actions run the CLI, then read status again', async () => {
  const fake = fakeHiraishin([status])
  const { worker } = await boot(fake.run)
  fake.calls.length = 0
  assert.deepEqual(await worker.request('control.run', { action: 'drain', provider: 'claude' }), { ok: true, message: 'drain claude: done' })
  assert.deepEqual(fake.calls, [['drain', 'claude'], ['status', '--json', '--no-sensors']])

  fake.calls.length = 0
  assert.deepEqual(await worker.request('control.run', { action: 'profile', profile: 'balanced' }), { ok: true, message: 'profile set balanced: done' })
  assert.deepEqual(fake.calls[0], ['profile', 'set', 'balanced'])

  fake.calls.length = 0
  for (const action of ['resume', 'prefer'] as const) await worker.request('control.run', { action, provider: 'agy' })
  assert.deepEqual(fake.calls.filter((c) => c[0] !== 'status'), [['resume', 'agy'], ['prefer', 'agy']])

  const failed = await worker.request('control.run', { action: 'pause', provider: 'agy' })
  assert.deepEqual(failed, { ok: false, message: 'provider agy is already paused' })
  await worker.deactivate()
})

test('control actions refuse unknown providers and profiles without running the CLI', async () => {
  const fake = fakeHiraishin([status])
  const { worker } = await boot(fake.run)
  fake.calls.length = 0
  assert.equal((await worker.request('control.run', { action: 'pause', provider: '--all' })).ok, false)
  assert.equal((await worker.request('control.run', { action: 'profile', profile: 'yolo' })).ok, false)
  assert.deepEqual(fake.calls, [])
  await worker.deactivate()
})

test('pressing a job focuses its Orca terminal', async () => {
  const { host, worker } = await boot(fakeHiraishin([status]).run)
  assert.deepEqual(await worker.request('job.focus', { terminalHandle: 'orca:term_abc' }), { focused: true })
  assert.deepEqual(host.callsOf('terminal.focus'), [{ terminalId: 'term_abc' }])
  assert.deepEqual(await worker.request('job.focus', { terminalHandle: 'tmux:%3' }), { focused: false })
  assert.equal(host.callsOf('terminal.focus').length, 1)
  await worker.deactivate()
})
