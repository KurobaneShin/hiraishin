import { defineCheck } from 'orca/testing'
import { status } from './fixture'

export default defineCheck({
  live: {},
  fixture: { requests: { 'status.get': () => ({ doc: status, error: null, at: Date.parse(status.generated_at) }) } },
  failed: { requests: { 'status.get': () => ({ doc: null, error: 'wsl.exe: timed out', at: Date.parse(status.generated_at) }) } }
})
