// AC 3 of #874: a checkout without direction documents says how to turn them on. Screenshot as
// evidence.
import { writeCheckout } from './checkout-fixture.ts'
import { setTheme } from './design-checks.ts'
import { expect, PLANNED, test } from './fixtures.ts'

test('intent: a checkout without direction documents says how to turn them on', async ({ page, github, lighthouse }) => {
  const checkout = await writeCheckout({ direction: false })
  try {
    github.set(PLANNED)
    const url = await lighthouse.start({ token: true, cache: 'fresh', cwd: checkout.dir })
    await page.setViewportSize({ width: 1366, height: 768 })
    await setTheme(page, 'light')
    await page.goto(`${url}/#intent`)
    const course = page.getByRole('region', { name: 'Course', exact: true })
    await expect(course).toContainText('This repo has no direction documents.')
    await expect(course).toContainText('lighthouse init --direction')
    // The evidence shows the whole tab, so wait until Priorities has read the forge.
    await expect(page.getByRole('region', { name: 'Priorities', exact: true })).not.toContainText('loading…')
    await page.screenshot({ path: 'test-results/intent-no-direction.png', fullPage: true })
  } finally {
    await checkout.remove()
  }
})
