// UI-19: every tab shares one content width, so the header does not shift between tabs; the Status
// view shows every status column without sideways scroll.
import { expect, PLANNED, test } from './fixtures.ts'
import { expectRegions, openView, TAB_HASH, type TabName } from './regions.ts'
import { mockDirection } from './direction-fixture.ts'
import { mockSteer } from './steer-fixture.ts'

const VIEWPORTS = [
  { width: 1280, height: 800 },
  { width: 1440, height: 900 },
  { width: 1920, height: 1080 },
]

for (const { width, height } of VIEWPORTS) {
  test(`width: header and content have the same width on every tab at ${width}×${height}`, async ({ page, github, lighthouse }) => {
    github.set(PLANNED)
    const url = await lighthouse.start({ token: true, cache: 'fresh', telemetry: true })
    await page.setViewportSize({ width, height })
    await mockSteer(page)
    await mockDirection(page)
    const widths: Record<string, { main: number; header: number }> = {}
    for (const tab of Object.keys(TAB_HASH) as TabName[]) {
      await page.goto(`${url}/${TAB_HASH[tab]}`)
      await expectRegions(page, tab, 10_000)
      const main = await page.locator('main').boundingBox()
      const header = await page.locator('main > header').boundingBox()
      widths[tab] = { main: main?.width ?? 0, header: header?.width ?? 0 }
    }
    const [first, ...rest] = Object.entries(widths)
    for (const [tab, w] of rest) {
      expect(w.main, `[UI-19] main of ${tab} has the width of ${first[0]} at ${width}×${height}`).toBeCloseTo(first[1].main, 0)
      expect(w.header, `[UI-19] header of ${tab} has the width of ${first[0]} at ${width}×${height}`).toBeCloseTo(first[1].header, 0)
    }
  })
}

test('width: status view shows every status without sideways scroll', async ({ page, github, lighthouse }) => {
  github.set(PLANNED)
  const url = await lighthouse.start({ token: true, cache: 'fresh', telemetry: true })
  await mockDirection(page)
  await page.goto(`${url}/${TAB_HASH.intent}`)
  await expectRegions(page, 'intent', 10_000)
  await openView(page, 'status')
  for (const { width, height } of VIEWPORTS) {
    await page.setViewportSize({ width, height })
    await expectRegions(page, 'intent', 10_000, 'status')
    const { scroll, client } = await page
      .getByTestId('view-status')
      .evaluate((el) => ({ scroll: el.scrollWidth, client: el.clientWidth }))
    expect(scroll, `[UI-19] status view scrolls sideways at ${width}×${height}`).toBeLessThanOrEqual(client)
  }
})
