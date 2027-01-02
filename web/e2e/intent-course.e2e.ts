// AC 2 of #874: the Course panel shows the direction documents of the checkout, read-only, above
// Priorities. Screenshot as evidence.
import { writeCheckout } from './checkout-fixture.ts'
import { setTheme } from './design-checks.ts'
import { expect, PLANNED, test } from './fixtures.ts'

test('intent: the course of the checkout stands above the priorities', async ({ page, github, lighthouse }) => {
  const checkout = await writeCheckout({ direction: true })
  try {
    github.set(PLANNED)
    const url = await lighthouse.start({ token: true, cache: 'fresh', cwd: checkout.dir })
    await page.setViewportSize({ width: 1366, height: 768 })
    await setTheme(page, 'light')
    await page.goto(`${url}/#intent`)
    const course = page.getByRole('region', { name: 'Course', exact: true })
    const priorities = page.getByRole('region', { name: 'Priorities', exact: true })
    await expect(course).toContainText('Attention is the scarce thing.')
    const summaries = course.locator('summary')
    const count = await summaries.count()
    for (let i = 0; i < count; i++) await summaries.nth(i).click()
    await expect(course.locator('details[open]')).toHaveCount(count)
    await expect(course.getByText('Keep the core small.')).toBeVisible()
    await priorities.getByRole('group', { name: 'View' }).getByRole('button', { name: /^Milestones/ }).click()
    await expect(page.getByTestId('view-milestones')).toContainText('First milestone')
    await expect(course.getByRole('link', { name: 'strategy.md' })).toHaveAttribute('href', `https://github.com/test/repo/blob/${checkout.commit}/docs/strategy.md`)
    await expect(course.locator('input, textarea, select, button, [contenteditable]')).toHaveCount(0)
    await expect(page.getByText('Tenet that must not show on Intent')).toHaveCount(0)
    expect((await course.boundingBox())!.y).toBeLessThan((await priorities.boundingBox())!.y)
    await page.screenshot({ path: 'test-results/intent-course.png', fullPage: true })
  } finally {
    await checkout.remove()
  }
})
