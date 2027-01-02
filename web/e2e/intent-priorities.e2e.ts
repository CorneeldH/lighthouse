// AC 1 of #874: Priorities lives on the Intent tab, with all its views. Screenshot as evidence.
import { setTheme } from './design-checks.ts'
import { expect, PLANNED, test } from './fixtures.ts'

test('intent: the priorities views live on the Intent tab', async ({ page, github, lighthouse }) => {
  github.set(PLANNED)
  const url = await lighthouse.start({ token: true, cache: 'fresh' })
  await page.setViewportSize({ width: 1366, height: 768 })
  await setTheme(page, 'light')
  await page.goto(`${url}/#priorities`)
  await expect(page.getByRole('tab', { name: 'Intent' })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('tab', { name: 'Priorities' })).toHaveCount(0)
  const views = page.getByRole('region', { name: 'Priorities', exact: true }).getByRole('group', { name: 'View' })
  await views.getByRole('button', { name: /^Status/ }).click()
  await expect(page.getByTestId('view-status')).toBeVisible()
  await views.getByRole('button', { name: /^Milestones/ }).click()
  await expect(page.getByTestId('view-milestones')).toBeVisible()
  await expect(page.getByTestId('view-milestones')).toContainText('First milestone')
  await page.getByTestId('backlog').getByRole('button', { name: /Backlog/ }).first().click()
  await expect(page.getByTestId('backlog-blocks')).toBeVisible()
  await views.getByRole('button', { name: /^Dependencies/ }).click()
  await expect(page.getByTestId('view-deps')).toBeVisible()
  await page.screenshot({ path: 'test-results/intent-priorities.png', fullPage: true })
})
