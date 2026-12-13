import { expect, type Page } from '@playwright/test'

export type TabName = 'controller' | 'priorities' | 'telemetry'

// The URL hash that opens each tab.
export const TAB_HASH: Record<TabName, string> = { controller: '', priorities: '#priorities', telemetry: '#telemetry' }

// What must be visible per tab, once the fixtures are in: `region:<name>` and `group:<name>` are
// accessible roles, `testid:<id>` a data-testid.
export const REGIONS: Record<TabName, string[]> = {
  controller: [
    'region:Brake faults',
    'region:Open questions',
    'region:Returned',
    'region:Running runs',
    'region:Parked runs',
    'region:Queue',
    'region:Night',
  ],
  priorities: ['region:Priorities', 'group:View', 'testid:view-deps', 'testid:node-test/repo#21', 'testid:node-test/repo#22'],
  telemetry: ['region:Components', 'region:Timeline', 'region:Trajectories', 'region:Coverage'],
}

// The text of every failure panel: the forge wording, the runs and brake wording, the tab boundary.
const ERROR_TEXT =
  /Forge unreachable|Forge not configured|Server unreachable|Runs unavailable|Brake faults unavailable|Reload the page to try again/

function locate(page: Page, entry: string) {
  const [kind, name] = [entry.slice(0, entry.indexOf(':')), entry.slice(entry.indexOf(':') + 1)]
  if (kind === 'testid') return page.getByTestId(name)
  return page.getByRole(kind as 'region' | 'group', { name, exact: true })
}

// The message of the failure that an error text on the page causes.
export const ERROR_TEXT_FAILURE = 'error text on the page'

// Fails when a region of the tab is missing.
export async function expectPresent(page: Page, tab: TabName, timeout = 5_000): Promise<void> {
  for (const entry of REGIONS[tab]) {
    await expect(locate(page, entry).first(), entry).toBeVisible({ timeout })
  }
}

// Fails when a region of the tab is missing, still loading, or shows an error message.
export async function expectRegions(page: Page, tab: TabName, timeout = 5_000): Promise<void> {
  await expectPresent(page, tab, timeout)
  await expect(page.getByText('Loading…')).toHaveCount(0, { timeout })
  await expect(page.getByText(ERROR_TEXT), ERROR_TEXT_FAILURE).toHaveCount(0, { timeout })
}
