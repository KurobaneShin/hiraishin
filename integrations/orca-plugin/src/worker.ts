import { execFile } from 'node:child_process'
import type { OrcaWorkerApi } from 'orca/worker'
import type { Control, ControlResult, Snapshot } from './protocol'
import { diff, failureSummary, parseStatus, PROFILES, summarize, type StatusDoc, type Summary } from './status'

export type Run = (args: string[]) => Promise<string>

const ITEM = 'hiraishin'
const WSL = 'C:\\Windows\\System32\\wsl.exe'
const SHELL = ['sh', '-c', 'PATH="$HOME/.local/bin:$HOME/go/bin:$PATH"; exec hiraishin "$@"', 'hiraishin']

export const runHiraishin: Run = (args) =>
  new Promise((resolve, reject) => {
    const [file, argv] = process.platform === 'win32' ? [WSL, ['-e', ...SHELL, ...args]] : [SHELL[0], [...SHELL.slice(1), ...args]]
    execFile(file, argv, { timeout: 10_000, windowsHide: true, maxBuffer: 4 << 20 }, (error, stdout, stderr) =>
      error ? reject(new Error(stderr.trim() || error.message)) : resolve(stdout)
    )
  })

function message(error: unknown): string {
  return error instanceof Error ? error.message : String(error)
}

function controlArgs(control: Control, doc: StatusDoc | null): string[] | string {
  if (control.action === 'profile') {
    return PROFILES.includes(control.profile) ? ['profile', 'set', control.profile] : `unknown profile ${control.profile}`
  }
  if (!doc?.providers.some((p) => p.id === control.provider)) return `unknown provider ${control.provider}`
  return [control.action, control.provider]
}

export function start(orca: OrcaWorkerApi, run: Run, intervalMs: number) {
  let snapshot: Snapshot = { doc: null, error: null, at: 0 }
  let lastGood: StatusDoc | null = null
  let lastGoodAt: number | null = null
  let inFlight: Promise<void> | null = null

  async function show(summary: Summary): Promise<void> {
    await orca.host.call('statusBar.update', { id: ITEM, ...summary }).catch((e: unknown) => orca.log(`statusBar.update: ${message(e)}`))
  }

  async function poll(): Promise<void> {
    const at = Date.now()
    try {
      const doc = parseStatus(await run(['status', '--json', '--no-sensors']))
      const notices = diff(lastGood, doc)
      lastGood = doc
      lastGoodAt = at
      snapshot = { doc, error: null, at }
      await show(summarize(doc))
      for (const notice of notices) {
        await orca.host.call('notifications.show', notice).catch((e: unknown) => orca.log(`notifications.show: ${message(e)}`))
      }
    } catch (error) {
      snapshot = { doc: null, error: message(error), at }
      await show(failureSummary(snapshot.error as string, lastGoodAt))
    }
    orca.panels.post('status.changed', snapshot)
  }

  function tick(): Promise<void> {
    inFlight ??= poll().finally(() => (inFlight = null))
    return inFlight
  }

  async function refresh(): Promise<void> {
    if (inFlight) await inFlight
    await tick()
  }

  orca.panels.handle('status.get', async ({ refresh: fresh }) => {
    if (fresh || snapshot.at === 0) await refresh()
    return snapshot
  })

  orca.panels.handle('control.run', async (control): Promise<ControlResult> => {
    const args = controlArgs(control, lastGood)
    if (typeof args === 'string') return { ok: false, message: args }
    let result: ControlResult
    try {
      result = { ok: true, message: (await run(args)).trim() }
    } catch (error) {
      result = { ok: false, message: message(error) }
    }
    await refresh()
    return result
  })

  orca.panels.handle('job.focus', async ({ terminalHandle }) => {
    if (!terminalHandle.startsWith('orca:')) return { focused: false }
    return orca.host.call('terminal.focus', { terminalId: terminalHandle.slice('orca:'.length) })
  })

  void tick()
  const timer = setInterval(() => void tick(), intervalMs)
  return { tick, stop: () => clearInterval(timer) }
}

let stop: (() => void) | undefined

export default function activate(orca: OrcaWorkerApi): void {
  stop = start(orca, runHiraishin, 15_000).stop
}

export function deactivate(): void {
  stop?.()
}
