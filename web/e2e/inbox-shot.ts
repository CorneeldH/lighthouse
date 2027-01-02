// Screenshots of the Inbox as evidence (#1298): the two stacks, their filters and what a blockade
// keeps off them. Fixture data only.
import { expect, PLANNED, test } from './fixtures.ts'
import { setTheme } from './design-checks.ts'
import { expectRegions, TAB_HASH } from './regions.ts'

export function inboxShot(theme: 'light' | 'dark'): void {
  test(`inbox: only what can be done now, in ${theme}`, async ({ page, github, lighthouse }) => {
    github.set(PLANNED)
    const url = await lighthouse.start({ token: true, cache: 'fresh' })
    await page.setViewportSize({ width: 1366, height: 768 })
    await setTheme(page, theme)
    await page.goto(`${url}/${TAB_HASH.inbox}`)
    await expect(page.locator('html')).toHaveAttribute('data-theme', theme)
    await expectRegions(page, 'inbox', 10_000)
    // 29 (needs action) and 27 (needs session) carry an external block.
    const action = page.getByRole('region', { name: 'Needs action now', exact: true })
    const session = page.getByRole('region', { name: 'Needs session now', exact: true })
    await expect(action).toContainText('1 verborgen door een blokkade')
    await expect(session).toContainText('1 verborgen door een blokkade')
    await expect(action.getByRole('listitem').filter({ hasText: 'test/repo#29' })).toHaveCount(0)
    await expect(session.getByRole('listitem').filter({ hasText: 'test/repo#27' })).toHaveCount(0)
    await page.getByRole('region', { name: 'Inbox', exact: true }).screenshot({ path: `test-results/inbox-${theme}.png` })
  })
}
