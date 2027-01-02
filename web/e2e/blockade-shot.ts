// Screenshots of the blockade signs on Priorities as evidence (#1259): stripes left of the number
// for a blockade by an issue, right for an external one, both for both, and a clock for a dated one.
// Fixture data only.
import { mockDirection } from './direction-fixture.ts'
import { expect, test } from './fixtures.ts'
import type { Scenario } from './fake-github.ts'
import { setTheme } from './design-checks.ts'
import { expectRegions, openView, TAB_HASH } from './regions.ts'

const WAIT = '<!-- lighthouse: {"kind":"wait_date","version":1,"form":"until","date":"2027-01-13"} -->'

const SCENARIO: Extract<Scenario, { issues: unknown }> = {
  issues: [
    { number: 21, title: 'Build the base', comments: [], milestone: 1 },
    { number: 22, title: 'Blocked by an issue', comments: [], milestone: 1, blockedBy: [21] },
    { number: 23, title: 'Blocked external', comments: [], milestone: 1, labels: ['blocked-external'] },
    { number: 24, title: 'Blocked by both', comments: [], milestone: 1, blockedBy: [21], labels: ['blocked-external'] },
    { number: 25, title: 'Dated', comments: [WAIT], milestone: 1, labels: ['blocked-external'] },
    { number: 26, title: 'Four digits, blocked by an issue', comments: [], milestone: 1, blockedBy: [21] },
    { number: 1260, title: 'Four digits, blocked external', comments: [], milestone: 1, labels: ['blocked-external'] },
  ],
  milestones: [{ number: 1, title: 'First milestone', description: '' }],
}

export function blockadeShot(view: 'deps' | 'milestones', theme: 'light' | 'dark'): void {
  test(`blockade signs: ${view} in ${theme}`, async ({ page, github, lighthouse }) => {
    github.set(SCENARIO)
    const url = await lighthouse.start({ token: true, cache: 'fresh' })
    await page.setViewportSize({ width: 1366, height: 768 })
    await setTheme(page, theme)
    await mockDirection(page)
    await page.goto(`${url}/${TAB_HASH.intent}`)
    await expect(page.locator('html')).toHaveAttribute('data-theme', theme)
    await openView(page, view === 'milestones' ? 'milestones-priority' : undefined)
    await expectRegions(page, 'intent', 10_000, view === 'milestones' ? 'milestones-priority' : undefined)
    // The external blockades of Dependencies sit in a collapsed section.
    if (view === 'deps') await page.getByRole('button', { name: /Blocked external/ }).click()
    const region = page.getByRole('region', { name: 'Priorities', exact: true })
    await region.screenshot({ path: `test-results/blockade-${view}-${theme}.png` })
  })
}
