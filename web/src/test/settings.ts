import { vi } from 'vitest'
import type { BranchState, Row, Settings } from '@/api/lighthouse'

// Fixtures of get-settings for the Steer settings panel and the bar on every tab.

export const LIST_CLI = "lighthouse config set worktree_audit.protected_refs '<toml-literal>'"
export const PACK_REASON = 'pack differs from serve — upgrade first'
export const NO_CHECKOUT = 'o/a has no checkout on this machine'

export function settingRow(over: Partial<Row> & Pick<Row, 'layer' | 'key'>): Row {
  return {
    kind: 'str',
    active: null,
    proposed: null,
    state: 'active',
    editable: false,
    reason: '',
    cli: '',
    choices: null,
    ...over,
  }
}

export const HOST_ROWS: Row[] = [
  settingRow({ layer: 'host.toml', key: 'dispatch.slots', kind: 'int', active: 2, editable: true }),
  settingRow({ layer: 'host.toml', key: 'hub.url', active: 'http://hub:7777', reason: 'Not editable in the UI: receives a token' }),
  settingRow({ layer: 'host.toml', key: 'hub.token_file', active: '~/.config/lighthouse/hub.token', reason: 'Not editable in the UI: token path' }),
]

export const ROWS: Row[] = [
  settingRow({ layer: 'lighthouse.toml', key: 'level', kind: 'choice', active: 'standard', proposed: 'strict', state: 'local', editable: true, choices: ['light', 'standard', 'strict'] }),
  settingRow({ layer: 'lighthouse.toml', key: 'controller.spec_review', kind: 'bool', active: true, editable: true }),
  settingRow({ layer: 'lighthouse.toml', key: 'worktree_audit.protected_refs', kind: 'list[str]', active: ['main'], reason: 'Not editable here', cli: LIST_CLI }),
  settingRow({ layer: 'lighthouse.toml', key: 'schedule', kind: 'table', active: { nightly: {} }, reason: 'Edit lighthouse.toml in a PR' }),
  settingRow({ layer: 'stand', key: 'components.md-link-check', kind: 'choice', active: 'log', proposed: 'on', state: 'pr-open', editable: true, choices: ['off', 'log', 'on'] }),
  settingRow({ layer: 'stand', key: 'components.labels', kind: 'choice', active: 'off', proposed: 'on', state: 'merged', editable: true, choices: ['off', 'log', 'on'] }),
  ...HOST_ROWS,
]

export function branch(over: Partial<BranchState> = {}): BranchState {
  return { exists: false, name: '', ahead: 0, pr: null as unknown as BranchState['pr'], pack_ok: true, pack_reason: '', ...over }
}

export function settings(over: Partial<Settings> = {}): Settings {
  return { repo: 'o/a', available: true, reason: '', rows: ROWS, branch: branch(), checked_at: '2026-12-21T10:00:00Z', ...over }
}

export function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': status === 200 ? 'application/json' : 'application/problem+json' },
  })
}

interface StubOptions {
  repos?: unknown
  get?: (repo: string) => unknown
  post?: () => Response
}

function answer(opts: StubOptions, url: string, init?: RequestInit): Promise<Response> {
  if (url.startsWith('/api/levels/repos')) return Promise.resolve(json(opts.repos ?? { repos: [{ repo: 'o/a', available: true, reason: '' }] }))
  if (init?.method === 'POST') return Promise.resolve(opts.post ? opts.post() : json(settings()))
  if (!url.startsWith('/api/settings')) return new Promise<Response>(() => {})
  const repo = new URL(url, 'http://x').searchParams.get('repo') ?? ''
  return Promise.resolve(json(opts.get?.(repo) ?? settings({ repo })))
}

// A fetch stub that answers the levels repos and the settings routes; POSTs answer with post.
export function stubSettingsFetch(opts: StubOptions = {}) {
  const fetchMock = vi.fn().mockImplementation((url: string, init?: RequestInit) => answer(opts, url, init))
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}
