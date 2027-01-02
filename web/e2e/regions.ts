import { expect, type Page } from '@playwright/test'

export type TabName = 'inbox' | 'intent' | 'telemetry' | 'steer'

// The URL hash that opens each tab.
export const TAB_HASH: Record<TabName, string> = { inbox: '', intent: '#intent', telemetry: '#telemetry', steer: '#steer' }

// What must be visible per tab, once the fixtures are in: `region:<name>` and `group:<name>` are
// accessible roles, `testid:<id>` a data-testid.
export const REGIONS: Record<TabName, string[]> = {
  // The blocks of the strip stay closed on the landing: STRIP_BLOCKS opens them one at a time.
  inbox: ['region:Usage', 'region:Inbox', 'region:Needs action now', 'region:Needs session now', 'region:Machine'],
  // The Course source line only renders for a direction that is there: direction-fixture.ts.
  intent: ['region:Course', 'testid:course-source', 'region:Priorities', 'group:View', 'testid:view-deps', 'testid:node-test/repo#21', 'testid:node-test/repo#22'],
  telemetry: ['region:Components', 'region:Timeline', 'region:Trajectories', 'region:Coverage'],
  steer: ['region:Steer', 'region:Steer table'],
}

// The blocks of the Machine strip on the Inbox: the label of the button that opens each one and
// the region it opens.
export const STRIP_BLOCKS: Array<{ button: string; region: string }> = [
  { button: 'Brake faults', region: 'Brake faults' },
  { button: 'Running', region: 'Running runs' },
  { button: 'Parked', region: 'Parked runs' },
  { button: 'Queue', region: 'Queue' },
  { button: 'Night', region: 'Night' },
  { button: 'Leftovers', region: 'Leftover workspaces' },
  { button: 'Failed jobs', region: 'Failed jobs' },
]

// Opens one block of the Machine strip and waits for its region.
export async function openStripBlock(page: Page, button: string, region: string): Promise<void> {
  const machine = page.getByRole('region', { name: 'Machine', exact: true })
  await machine.getByRole('button', { name: new RegExp(`${button}$`) }).click()
  await expect(page.getByRole('region', { name: region, exact: true })).toBeVisible()
}

// The Priorities views beyond the default Dependencies one, which the design suite also visits:
// the regions that replace the Dependencies ones.
export type PrioritiesView = 'status' | 'milestones-priority'
const VIEW_REGIONS: Record<PrioritiesView, string[]> = {
  status: ['region:Course', 'region:Priorities', 'group:View', 'testid:view-status'],
  'milestones-priority': ['region:Course', 'region:Priorities', 'group:View', 'testid:view-milestones'],
}

function locate(page: Page, entry: string) {
  const [kind, name] = [entry.slice(0, entry.indexOf(':')), entry.slice(entry.indexOf(':') + 1)]
  if (kind === 'testid') return page.getByTestId(name)
  return page.getByRole(kind as 'region' | 'group', { name, exact: true })
}

// The message of the failure that an error message on the page causes. Every error message of the
// UI is an element with role=alert (UI-16), so no word list can go stale.
export const ERROR_TEXT_FAILURE = 'error message on the page'

// Fails when a region of the tab is missing.
export async function expectPresent(page: Page, tab: TabName, timeout = 5_000, view?: PrioritiesView): Promise<void> {
  for (const entry of view ? VIEW_REGIONS[view] : REGIONS[tab]) {
    await expect(locate(page, entry).first(), entry).toBeVisible({ timeout })
  }
}

// Fails when a region of the tab is missing, still loading, or shows an error message.
export async function expectRegions(page: Page, tab: TabName, timeout = 5_000, view?: PrioritiesView): Promise<void> {
  await expectPresent(page, tab, timeout, view)
  await expect(page.getByText('Loading…')).toHaveCount(0, { timeout })
  await expect(page.getByRole('alert'), ERROR_TEXT_FAILURE).toHaveCount(0, { timeout })
}

// Opens the Priorities view of a scenario, which the toolbar keeps in the page.
export async function openView(page: Page, view: PrioritiesView | undefined): Promise<void> {
  if (view === undefined) return
  const views = page.getByRole('group', { name: 'View', exact: true })
  await views.getByRole('button', { name: view === 'status' ? /^Status/ : /^Milestones/ }).click()
  if (view === 'milestones-priority') {
    await page.getByRole('group', { name: 'Order', exact: true }).getByRole('button', { name: 'Priority', exact: true }).click()
  }
}
