import { assert, mockHost, mount, test } from 'orca/testing'
import { status } from './fixture'
import * as panel from './panel'
import type { Control, Snapshot } from './protocol'
import type { StatusDoc } from './status'

function snapshot(doc: StatusDoc | null, error: string | null = null): Snapshot {
  return { doc, error, at: Date.parse(status.generated_at) }
}

function host(first: Snapshot) {
  const controls: Control[] = []
  const focused: string[] = []
  const reads: { refresh?: boolean }[] = []
  const h = mockHost({
    requests: {
      'status.get': (input) => {
        reads.push(input ?? {})
        return first
      },
      'control.run': (input) => {
        controls.push(input)
        return { ok: input.action !== 'pause', message: input.action === 'pause' ? 'provider agy is already paused' : `${input.action}: done` }
      },
      'job.focus': ({ terminalHandle }) => {
        focused.push(terminalHandle)
        return { focused: true }
      }
    }
  })
  return { h, controls, focused, reads }
}

test('shows quota bars per pool, running jobs and provider controls', async () => {
  const { h } = host(snapshot(status))
  const view = await mount(panel, { host: h })
  assert.deepEqual(view.errors, [])
  assert.deepEqual(view.warnings, [])
  assert.ok(view.find({ type: 'Heading', text: 'hiraishin' }))
  assert.ok(view.find({ type: 'Badge', text: 'watch running' }))
  assert.equal(view.valueOf({ label: 'Profile' }), 'burn-expiring-first')
  assert.equal(view.find({ type: 'Progress', label: 'zai 5h 100% · resets 1h25' })?.props.value, 100)
  assert.equal(view.find({ type: 'Progress', label: 'claude-max weekly 6% · resets 6d4h' })?.props.value, 6)
  assert.equal(view.find({ label: /^kimi-native/ }), null)
  assert.deepEqual(view.rowsOf({ label: 'Jobs' }), status.job_list!.map((j) => j.id))
  assert.ok(view.find({ label: 'Drain claude' }))
  assert.ok(view.find({ label: 'Prefer opencode-glm-worker' }))
  assert.equal(view.find({ label: 'Resume claude' }), null)
  assert.deepEqual(view.refusals, [])
  await view.unmount()
})

test('provider buttons and the profile switch run the CLI through the worker', async () => {
  const { h, controls } = host(snapshot(status))
  const view = await mount(panel, { host: h })
  await view.press({ label: 'Drain claude' })
  assert.ok(view.find({ type: 'Callout', text: /drain: done/ }))
  await view.press({ label: 'Pause agy' })
  assert.ok(view.find({ type: 'Callout', text: /provider agy is already paused/ }))
  await view.select({ label: 'Profile' }, 'balanced')
  assert.deepEqual(controls, [
    { action: 'drain', provider: 'claude' },
    { action: 'pause', provider: 'agy' },
    { action: 'profile', profile: 'balanced' }
  ])
  await view.unmount()
})

test('a paused provider offers resume instead of pause and drain', async () => {
  const doc = JSON.parse(JSON.stringify(status)) as StatusDoc
  doc.providers.find((p) => p.id === 'agy')!.state = 'PAUSED'
  const { h, controls } = host(snapshot(doc))
  const view = await mount(panel, { host: h })
  assert.equal(view.find({ label: 'Pause agy' }), null)
  assert.equal(view.find({ label: 'Drain agy' }), null)
  await view.press({ label: 'Resume agy' })
  assert.deepEqual(controls, [{ action: 'resume', provider: 'agy' }])
  await view.unmount()
})

test('pressing a job focuses its terminal', async () => {
  const { h, focused } = host(snapshot(status))
  const view = await mount(panel, { host: h })
  const job = status.job_list![1]
  await view.activateRow({ label: 'Jobs' }, job.id)
  assert.deepEqual(focused, [job.terminal_handle])
  await view.unmount()
})

test('a failed read shows the error and no numbers, and retry asks for a fresh read', async () => {
  const { h, reads } = host(snapshot(null, 'wsl.exe: timed out'))
  const view = await mount(panel, { host: h })
  assert.ok(view.find({ type: 'Callout', text: /wsl.exe: timed out/ }))
  assert.equal(view.findAll({ type: 'Progress' }).length, 0)
  assert.equal(view.find({ label: 'Jobs' }), null)
  await view.press({ text: 'Retry' })
  assert.deepEqual(reads[reads.length - 1], { refresh: true })
  await view.unmount()
})

test('the worker post replaces what the panel shows', async () => {
  const { h } = host(snapshot(status))
  const view = await mount(panel, { host: h })
  await view.post('status.changed', snapshot(null, 'exit status 1'))
  assert.ok(view.find({ type: 'Callout', text: /exit status 1/ }))
  assert.equal(view.findAll({ type: 'Progress' }).length, 0)
  await view.post('status.changed', snapshot(status))
  assert.equal(view.find({ type: 'Callout' }), null)
  assert.equal(view.findAll({ type: 'Progress' }).length > 0, true)
  await view.unmount()
})

test('an older hiraishin without job_list shows job counts', async () => {
  const doc = JSON.parse(JSON.stringify(status)) as StatusDoc
  delete doc.job_list
  const { h } = host(snapshot(doc))
  const view = await mount(panel, { host: h })
  assert.equal(view.find({ label: 'Jobs' }), null)
  assert.ok(view.find({ type: 'Text', text: /4 running/ }))
  assert.deepEqual(view.errors, [])
  await view.unmount()
})
