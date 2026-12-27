import type { Page } from '@playwright/test'

// The e2e serve runs with --repo and no [dispatch] repos, so it has no checkout with an installed
// level. These routes answer the two Steer requests with a filled report instead, so the design
// suite measures the table in every state: this machine, a fresh machine, a stale machine (the
// wait label with ⚠), a machine that never sent, no lines, not measured, a base row and entries.
export const STEER_REPO = 'test/repo'

const HOUR = 3_600_000
const DAY = 24 * HOUR

function ago(ms: number): string {
  return new Date(Date.now() - ms).toISOString()
}

function steerBody(): unknown {
  const entries = [
    { machine: 'mac', component: 'md-link-check', at: ago(9 * DAY + 2 * HOUR), line: 'dead link in docs/guide.md' },
    { machine: 'beelink', component: 'md-link-check', at: ago(3 * HOUR), line: 'absolute link in README.md' },
  ]
  return {
    available: true,
    reason: '',
    repo: STEER_REPO,
    report: {
      repo: STEER_REPO,
      level: 'standard',
      level_source: 'installed',
      installed: true,
      scope: 'hub',
      hub: '',
      machines: [
        { name: 'beelink', own: true, last_sent: null, stale: false },
        { name: 'ghost', own: false, last_sent: null, stale: false },
        { name: 'laptop', own: false, last_sent: ago(2 * HOUR), stale: false },
        { name: 'mac', own: false, last_sent: ago(9 * DAY), stale: true },
      ],
      notes: ['hub: hub database unreadable, own count only: e2e note'],
      rows: [
        {
          name: 'commit-test-gate',
          kind: 'component',
          stand: 'on',
          log: [
            { machine: 'beelink', count: null },
            { machine: 'laptop', count: 7 },
            { machine: 'mac', count: null },
          ],
          catches: null,
          prevents: 'A red commit that nobody notices until CI.',
          entries: [],
          entries_total: 7,
        },
        {
          name: 'md-link-check',
          kind: 'component',
          stand: 'log',
          log: [
            { machine: 'beelink', count: 9 },
            { machine: 'laptop', count: null },
            { machine: 'mac', count: 5 },
          ],
          catches: null,
          prevents: 'Dead or absolute links in docs.',
          entries,
          entries_total: 14,
        },
        { name: 'labels', kind: 'flag', stand: 'true', log: [], catches: null, prevents: 'Issues without labels.', entries: [], entries_total: 0 },
        { name: 'run.sh', kind: 'base', stand: 'base', log: [], catches: null, prevents: 'A hook that cannot run.', entries: [], entries_total: 0 },
      ],
    },
  }
}

// The settings of STEER_REPO in every state the panel draws: a proposal on the branch, an open
// PR, a merged one, a list with its command, a table, a command key, and the host.toml rows with
// a token and a token path; the round waits for a PR that the pack proof refuses.
function settingsBody(): unknown {
  const row = (r: Record<string, unknown>) => ({ kind: 'str', active: null, proposed: null, state: 'active', editable: false, reason: '', cli: '', choices: null, ...r })
  const stands = ['off', 'log', 'on']
  return {
    repo: STEER_REPO,
    available: true,
    reason: '',
    checked_at: new Date().toISOString(),
    branch: { exists: true, name: 'settings/serve-20261221T100000-a1b2', ahead: 1, pr: null, pack_ok: false, pack_reason: 'pack differs from serve — upgrade first' },
    rows: [
      row({ layer: 'lighthouse.toml', key: 'level', kind: 'choice', active: 'standard', proposed: 'strict', state: 'local', editable: true, choices: ['light', 'standard', 'strict'] }),
      row({ layer: 'lighthouse.toml', key: 'controller.spec_review', kind: 'bool', active: true, editable: true }),
      row({ layer: 'lighthouse.toml', key: 'worktree_audit.protected_refs', kind: 'list[str]', active: ['main'], reason: 'Not editable here', cli: "lighthouse config set worktree_audit.protected_refs '<toml-literal>'" }),
      row({ layer: 'lighthouse.toml', key: 'schedule.nightly', kind: 'table', active: { cron: '0 3 * * *' }, reason: 'Edit lighthouse.toml in a PR' }),
      row({ layer: 'lighthouse.toml', key: 'test_gate.command', active: 'make test', reason: 'Not editable in the UI: runs a command', cli: "lighthouse config set test_gate.command '<value>'" }),
      row({ layer: 'stand', key: 'components.md-link-check', kind: 'choice', active: 'log', proposed: 'on', state: 'pr-open', editable: true, choices: stands }),
      row({ layer: 'stand', key: 'components.labels', kind: 'choice', active: 'off', proposed: 'on', state: 'merged', editable: true, choices: stands }),
      row({ layer: 'host.toml', key: 'dispatch.slots', kind: 'int', active: 2, editable: true }),
      row({ layer: 'host.toml', key: 'hub.url', active: 'http://hub:7777', reason: 'Not editable in the UI: receives a token' }),
      row({ layer: 'host.toml', key: 'hub.token_file', active: '~/.config/lighthouse/hub.token', reason: 'Not editable in the UI: token path' }),
    ],
  }
}

// Routes /api/levels/repos, /api/steer and /api/settings of page to the filled report.
export async function mockSteer(page: Page): Promise<void> {
  await page.route('**/api/settings?*', (route) => route.fulfill({ json: settingsBody() }))
  await page.route('**/api/levels/repos', (route) =>
    route.fulfill({ json: { repos: [{ repo: STEER_REPO, available: true, reason: '' }] } }),
  )
  await page.route('**/api/steer?*', (route) => route.fulfill({ json: steerBody() }))
}

// Opens the entries of md-link-check, so the checks also see the entries table.
export async function openSteerEntries(page: Page): Promise<void> {
  const show = page.getByRole('region', { name: 'Steer table', exact: true }).getByRole('button', { name: '▸ show 14 entries' })
  await show.click()
  await page.getByRole('table', { name: 'Entries of md-link-check' }).waitFor({ state: 'visible' })
}
