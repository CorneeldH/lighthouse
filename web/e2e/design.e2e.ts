// The rules of web/DESIGN.md a rendered page measures, per tab, theme and viewport:
// UI-05 (axe color-contrast), UI-10 (rendered font), UI-13 (target size, mouse and touch) and
// UI-20 (clipped or overflowing text).
import type { Page } from '@playwright/test'
import {
  clickTargets,
  contrastFindings,
  detectOverflow,
  expectClean,
  type Finding,
  renderedFont,
  setTheme,
  type Theme,
} from './design-checks.ts'
import type { Scenario } from './fake-github.ts'
import { expect, PLANNED, test } from './fixtures.ts'
import { expectRegions, type PrioritiesView, TAB_HASH, type TabName } from './regions.ts'

const VIEWPORTS = [
  { width: 1366, height: 768 },
  { width: 1920, height: 1080 },
]
const THEMES: Theme[] = ['light', 'dark']

// The touch project runs the coarse-pointer target sizes.
const isTouch = (testInfo: { project: { name: string } }) => testInfo.project.name === 'touch'

// Every tab with content: the planned issues of Priorities plus a question and a returned issue.
const SEEDED: Scenario = {
  ...PLANNED,
  issues: [
    ...PLANNED.issues,
    { number: 11, title: 'First question', comments: ['🤖 Vraag · fase plan\n\nKies A of B?'] },
    { number: 13, title: 'Handed back', comments: ['🤖 Teruggegeven\nreden: geen worktree'] },
  ],
}

// The findings of one rule set at every viewport; the viewport goes into the message.
async function atViewports(page: Page, tab: TabName, check: () => Promise<Finding[]>, view?: PrioritiesView): Promise<Finding[]> {
  const all: Finding[] = []
  for (const viewport of VIEWPORTS) {
    await page.setViewportSize(viewport)
    await expectRegions(page, tab, 10_000, view)
    const found = await check()
    all.push(...found.map((f) => ({ ...f, message: `${f.message} at ${viewport.width}×${viewport.height}` })))
  }
  return all
}

// Every tab, and beside the default Dependencies view of Priorities its Status view and its
// Milestones view in priority mode (the one with the move buttons).
const SCENARIOS: Array<{ tab: TabName; view?: PrioritiesView }> = [
  ...(Object.keys(TAB_HASH) as TabName[]).map((tab) => ({ tab })),
  { tab: 'priorities', view: 'status' },
  { tab: 'priorities', view: 'milestones-priority' },
]

// Opens the Priorities view of a scenario, which the toolbar keeps in the page.
async function openView(page: Page, view: PrioritiesView | undefined): Promise<void> {
  if (view === undefined) return
  const views = page.getByRole('group', { name: 'View', exact: true })
  await views.getByRole('button', { name: view === 'status' ? /^Status/ : /^Milestones/ }).click()
  if (view === 'milestones-priority') {
    await page.getByRole('group', { name: 'Order', exact: true }).getByRole('button', { name: 'Priority', exact: true }).click()
  }
}

for (const { tab, view } of SCENARIOS) {
  for (const theme of THEMES) {
    test(`design: ${tab}${view ? ` ${view}` : ''} in ${theme}`, async ({ page, github, lighthouse }, testInfo) => {
      const coarse = isTouch(testInfo)
      github.set(SEEDED)
      const url = await lighthouse.start({ token: true, cache: 'fresh', telemetry: true })
      await setTheme(page, theme)
      await page.goto(`${url}/${TAB_HASH[tab]}`)
      await expect(page.locator('html')).toHaveAttribute('data-theme', theme)
      const pointer = await page.evaluate(() => matchMedia('(pointer: coarse)').matches)
      expect(pointer, '[UI-13] the touch project must have a coarse pointer, the mouse project not').toBe(coarse)
      await openView(page, view)
      const ctx = { tab, theme, coarse, view }

      expectClean(await atViewports(page, tab, () => clickTargets(page, coarse), view), ctx, '[UI-13] target size')
      // The touch project exists for UI-13; the other rules do not depend on the pointer.
      if (coarse) return

      expect(await renderedFont(page), '[UI-10] the rendered font is Geist').toMatch(/^Geist/)
      expectClean(await atViewports(page, tab, () => contrastFindings(page), view), ctx, '[UI-05] text contrast')
      expectClean(await atViewports(page, tab, () => detectOverflow(page), view), ctx, '[UI-20] clipped text')
    })
  }
}

// The body background (--surface) under a system colour scheme, with no theme forced.
async function systemSurface(page: Page, scheme: Theme): Promise<string> {
  await page.emulateMedia({ colorScheme: scheme })
  return page.evaluate(() => {
    delete document.documentElement.dataset.theme
    return getComputedStyle(document.body).backgroundColor
  })
}

// data-theme overrides the system colour scheme: the body takes the --surface of the forced theme.
for (const [system, forced] of [
  ['dark', 'light'],
  ['light', 'dark'],
] as const) {
  test(`design: data-theme ${forced} wins over a ${system} system`, async ({ page, github, lighthouse }, testInfo) => {
    test.skip(isTouch(testInfo), 'theme does not depend on the pointer')
    github.set({ issues: [] })
    await page.goto(await lighthouse.start({ token: true, cache: 'fresh' }))
    const surface = { light: await systemSurface(page, 'light'), dark: await systemSurface(page, 'dark') }
    expect(surface.light, 'the two themes have a different --surface').not.toBe(surface.dark)

    await page.emulateMedia({ colorScheme: system })
    await setTheme(page, forced)
    await page.reload()
    await expect(page.locator('html')).toHaveAttribute('data-theme', forced)
    await expect(page.locator('body')).toHaveCSS('background-color', surface[forced])
  })
}

// Each detector finds a fault injected into the real page: an empty detector proves nothing.
test('design: the detectors catch injected faults', async ({ page, github, lighthouse }, testInfo) => {
  test.skip(isTouch(testInfo), 'runs once')
  github.set(SEEDED)
  await page.goto(await lighthouse.start({ token: true, cache: 'fresh', telemetry: true }))
  await expectRegions(page, 'controller', 10_000)
  const before = {
    overflow: await detectOverflow(page),
    contrast: await contrastFindings(page),
    mouse: await clickTargets(page, false),
    touch: await clickTargets(page, true),
  }
  const LONG = 'Injected'.padEnd(200, 'x')
  const WORDS = Array.from({ length: 30 }, (_, i) => `word${i}`).join(' ')
  await page.evaluate(([long, words]) => {
    const host = document.createElement('section')
    host.setAttribute('aria-label', 'Injected')
    host.innerHTML = `
      <div data-testid="clip" style="width:100px;overflow:hidden;white-space:nowrap">${long}</div>
      <div data-testid="ellipsis" style="width:100px;overflow:hidden;white-space:nowrap;text-overflow:ellipsis">${long}</div>
      <div data-testid="ellipsis-titled" title="${long}" style="width:100px;overflow:hidden;white-space:nowrap;text-overflow:ellipsis">${long}</div>
      <div data-testid="runs-out" style="width:100px">${long}</div>
      <div data-testid="runs-out-inside" style="width:60px">Unbreakable${'x'.repeat(30)}</div>
      <div data-testid="clip-y" style="width:300px;height:1em;overflow:hidden">line one<br>line two<br>line three</div>
      <div data-testid="clamp" style="width:100px;display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:2;overflow:hidden">${words}</div>
      <div data-testid="clamp-titled" title="${words}" style="width:100px;display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:2;overflow:hidden">${words}</div>
      <p data-testid="faint" style="color:#999;background:#aaa">faint text</p>
      <button data-testid="tiny" style="width:12px;height:12px;padding:0">x</button>
      <button data-testid="mouse-only" style="width:30px;height:30px;padding:0">y</button>`
    document.querySelector('main')!.prepend(host)
  }, [LONG, WORDS])
  const added = (now: Finding[], old: Finding[]) => now.filter((f) => !old.some((o) => o.selector === f.selector))
  const ids = (fs: Finding[]) => fs.map((f) => `${f.rule} ${/data-testid="([^"]+)"/.exec(f.selector)?.[1] ?? f.selector}`).sort()
  // Rule, testid and message: each branch of the detector must fire for its own fault.
  const withMessage = (fs: Finding[]) => fs.map((f) => `${ids([f])[0]}: ${f.message.replace(/\d+/g, 'N')}`).sort()

  expect(withMessage(added(await detectOverflow(page), before.overflow))).toEqual([
    'UI-20 clamp: text is truncated without its full text in title or accessible name',
    'UI-20 clip-y: text is clipped without truncate or line-clamp', // one per line of the vertically clipped text
    'UI-20 clip-y: text is clipped without truncate or line-clamp',
    'UI-20 clip-y: text is clipped without truncate or line-clamp',
    'UI-20 clip: text is clipped without truncate or line-clamp',
    'UI-20 ellipsis: text is truncated without its full text in title or accessible name',
    'UI-20 html: page scrolls sideways (N > N)',
    'UI-20 runs-out-inside: text runs out of its element',
    'UI-20 runs-out: text lies outside the viewport (right N > N)',
    'UI-20 tiny: text runs out of its element', // the 12px button also clips its own label
  ])
  expect(ids(added(await contrastFindings(page), before.contrast))).toEqual(['UI-05 faint'])
  expect(ids(added(await clickTargets(page, false), before.mouse))).toEqual(['UI-13 tiny'])
  expect(ids(added(await clickTargets(page, true), before.touch))).toEqual(['UI-13 mouse-only', 'UI-13 tiny'])

  await page.evaluate(() => (document.body.style.fontFamily = 'serif'))
  expect(await renderedFont(page)).toBe('not loaded: serif')
})
