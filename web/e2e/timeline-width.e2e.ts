// The Timeline chart fills the content width of the Telemetry tab (#946): the SVG is as wide as the
// Timeline region it sits in, at both viewports the tab is used on.
import { expect, test } from './fixtures.ts'
import { expectRegions, TAB_HASH } from './regions.ts'

const VIEWPORTS = [
  { width: 1366, height: 768 },
  { width: 1920, height: 1080 },
]

for (const { width, height } of VIEWPORTS) {
  test(`timeline: the chart fills the content width at ${width}×${height}`, async ({ page, github, lighthouse }) => {
    github.set({ issues: [] })
    const url = await lighthouse.start({ token: true, cache: 'fresh', telemetry: true })
    await page.setViewportSize({ width, height })
    await page.goto(`${url}/${TAB_HASH.telemetry}`)
    await expectRegions(page, 'telemetry', 10_000)
    const region = page.getByRole('region', { name: 'Timeline', exact: true })
    const chart = region.getByRole('img', { name: /Cost per week/ })
    await expect(chart).toBeVisible()
    const regionBox = await region.boundingBox()
    const chartBox = await chart.boundingBox()
    const main = await page.locator('main').boundingBox()
    expect(regionBox && chartBox && main, 'Timeline region, chart and main have a box').toBeTruthy()
    // The region is the content width of the tab; the chart takes it, minus at most the region's own padding.
    expect(regionBox!.width, `region of ${width}×${height} is the width of main`).toBeGreaterThanOrEqual(main!.width * 0.95)
    expect(chartBox!.width, `chart of ${width}×${height} fills the Timeline region`).toBeGreaterThanOrEqual(regionBox!.width * 0.9)
  })
}
