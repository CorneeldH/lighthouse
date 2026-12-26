// Screenshot of the Telemetry Timeline as evidence (#946): the e2e fixture has one trajectory in
// March, so the weeks after it collapse into one summarised row. Fixture data only, no real host.
import { expect, test } from './fixtures.ts'
import { expectRegions, TAB_HASH } from './regions.ts'
import { setTheme } from './design-checks.ts'

export function timelineShot(theme: 'light' | 'dark'): void {
  test(`timeline: screenshot in ${theme}`, async ({ page, github, lighthouse }) => {
    github.set({ issues: [] })
    const url = await lighthouse.start({ token: true, cache: 'fresh', telemetry: true })
    await page.setViewportSize({ width: 1366, height: 768 })
    await setTheme(page, theme)
    await page.goto(`${url}/${TAB_HASH.telemetry}`)
    await expect(page.locator('html')).toHaveAttribute('data-theme', theme)
    await expectRegions(page, 'telemetry', 10_000)
    const region = page.getByRole('region', { name: 'Timeline', exact: true })
    await expect(region.getByText(/no activity/)).toBeVisible()
    await region.screenshot({ path: `test-results/timeline-${theme}.png` })
  })
}
