// Screenshots of the Priorities search as evidence (#1214): the field with a term that lights up
// its hits, and the screen for a term that finds nothing. Fixture data only.
import { setTheme } from './design-checks.ts'
import { mockDirection } from './direction-fixture.ts'
import { expect, PLANNED, test } from './fixtures.ts'
import { expectRegions, TAB_HASH } from './regions.ts'

export function searchShot(screen: 'lit' | 'empty', theme: 'light' | 'dark'): void {
  test(`priorities search: ${screen} in ${theme}`, async ({ page, github, lighthouse }) => {
    github.set(PLANNED)
    const url = await lighthouse.start({ token: true, cache: 'fresh' })
    await page.setViewportSize({ width: 1366, height: 768 })
    await setTheme(page, theme)
    await mockDirection(page)
    await page.goto(`${url}/${TAB_HASH.intent}`)
    await expect(page.locator('html')).toHaveAttribute('data-theme', theme)
    await expectRegions(page, 'intent', 10_000)
    const field = page.getByRole('searchbox', { name: 'Search' })
    if (screen === 'lit') {
      await field.fill('Needs a session')
      await expect(page.locator('[data-testid="node-test/repo#21"]')).toHaveCSS('opacity', '0.25')
    } else {
      await field.fill('zzz-no-such-issue')
      await expect(page.getByText('Nothing found for "zzz-no-such-issue"')).toBeVisible()
    }
    const region = page.getByRole('region', { name: 'Priorities', exact: true })
    await region.screenshot({ path: `test-results/search-${screen}-${theme}.png` })
  })
}
