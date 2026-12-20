import { expect, type Page } from '@playwright/test'

export type TabName = 'controller' | 'priorities' | 'telemetry' | 'steer'

// The URL hash that opens each tab.
export const TAB_HASH: Record<TabName, string> = { controller: '', priorities: '#priorities', telemetry: '#telemetry', steer: '#steer' }

// What must be visible per tab, once the fixtures are in: `region:<name>` and `group:<name>` are
// accessible roles, `testid:<id>` a data-testid.
export const REGIONS: Record<TabName, string[]> = {
  controller: [
    'region:Usage',
    'region:Brake faults',
    'region:Open questions',
    'region:Returned',
    'region:Running runs',
    'region:Parked runs',
    'region:Queue',
    'region:Night',
    'region:Workspaces to clean up',
  ],
  priorities: ['region:Priorities', 'group:View', 'testid:view-deps', 'testid:node-test/repo#21', 'testid:node-test/repo#22'],
  telemetry: ['region:Components', 'region:Timeline', 'region:Trajectories', 'region:Coverage'],
  steer: ['region:Steer', 'region:Steer table'],
}

// The Priorities views beyond the default Dependencies one, which the design suite also visits:
// the regions that replace the Dependencies ones.
export type PrioritiesView = 'status' | 'milestones-priority'
const VIEW_REGIONS: Record<PrioritiesView, string[]> = {
  status: ['region:Priorities', 'group:View', 'testid:view-status'],
  'milestones-priority': ['region:Priorities', 'group:View', 'testid:view-milestones'],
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
