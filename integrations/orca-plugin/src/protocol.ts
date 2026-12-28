import type { StatusDoc } from './status'

export type Snapshot = { doc: StatusDoc | null; error: string | null; at: number }
export type ProviderAction = 'pause' | 'drain' | 'resume' | 'prefer'
export type Control = { action: ProviderAction; provider: string } | { action: 'profile'; profile: string }
export type ControlResult = { ok: boolean; message: string }

declare module 'orca' {
  interface PluginRequests {
    'status.get': { input: { refresh?: boolean }; output: Snapshot }
    'control.run': { input: Control; output: ControlResult }
    'job.focus': { input: { terminalHandle: string }; output: { focused: boolean } }
  }
  interface PluginPanelEvents {
    'status.changed': Snapshot
  }
}
