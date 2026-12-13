// The rules of web/DESIGN.md a rendered page measures, per tab, theme and viewport:
// UI-05 (axe color-contrast), UI-10 (rendered font), UI-13 (target size, mouse and touch) and
// UI-20 (clipped or overflowing text). Findings of the UI that PR 3 migrates are in KNOWN.
import type { Page } from '@playwright/test'
import {
  clickTargets,
  contrastFindings,
  detectOverflow,
  expectClean,
  type Finding,
  type Known,
  renderedFont,
  type Rule,
  setTheme,
  stale,
  type Theme,
  unknown,
} from './design-checks.ts'
import type { Scenario } from './fake-github.ts'
import { expect, PLANNED, test } from './fixtures.ts'
import { expectRegions, TAB_HASH, type TabName } from './regions.ts'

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
async function atViewports(page: Page, tab: TabName, check: () => Promise<Finding[]>): Promise<Finding[]> {
  const all: Finding[] = []
  for (const viewport of VIEWPORTS) {
    await page.setViewportSize(viewport)
    await expectRegions(page, tab, 10_000)
    const found = await check()
    all.push(...found.map((f) => ({ ...f, message: `${f.message} at ${viewport.width}×${viewport.height}` })))
  }
  return all
}

for (const tab of Object.keys(TAB_HASH) as TabName[]) {
  for (const theme of THEMES) {
    test(`design: ${tab} in ${theme}`, async ({ page, github, lighthouse }, testInfo) => {
      const coarse = isTouch(testInfo)
      github.set(SEEDED)
      const url = await lighthouse.start({ token: true, cache: 'fresh', telemetry: true })
      await setTheme(page, theme)
      await page.goto(`${url}/${TAB_HASH[tab]}`)
      await expect(page.locator('html')).toHaveAttribute('data-theme', theme)
      const pointer = await page.evaluate(() => matchMedia('(pointer: coarse)').matches)
      expect(pointer, '[UI-13] the touch project must have a coarse pointer, the mouse project not').toBe(coarse)
      const ctx = { tab, theme, coarse }

      expectClean(await atViewports(page, tab, () => clickTargets(page, coarse)), ctx, ['UI-13'], '[UI-13] target size')
      // The touch project exists for UI-13; the other rules do not depend on the pointer.
      if (coarse) return

      expect(await renderedFont(page), '[UI-10] the rendered font is Geist').toMatch(/^Geist/)
      expectClean(await atViewports(page, tab, () => contrastFindings(page)), ctx, ['UI-05'], '[UI-05] text contrast')
      expectClean(await atViewports(page, tab, () => detectOverflow(page)), ctx, ['UI-20'], '[UI-20] clipped text')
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
  await page.evaluate((long) => {
    const host = document.createElement('section')
    host.setAttribute('aria-label', 'Injected')
    host.innerHTML = `
      <div data-testid="clip" style="width:100px;overflow:hidden;white-space:nowrap">${long}</div>
      <div data-testid="ellipsis" style="width:100px;overflow:hidden;white-space:nowrap;text-overflow:ellipsis">${long}</div>
      <div data-testid="ellipsis-titled" title="${long}" style="width:100px;overflow:hidden;white-space:nowrap;text-overflow:ellipsis">${long}</div>
      <div data-testid="runs-out" style="width:100px">${long}</div>
      <p data-testid="faint" style="color:#999;background:#aaa">faint text</p>
      <button data-testid="tiny" style="width:12px;height:12px;padding:0">x</button>
      <button data-testid="mouse-only" style="width:30px;height:30px;padding:0">y</button>`
    document.querySelector('main')!.prepend(host)
  }, LONG)
  const added = (now: Finding[], old: Finding[]) => now.filter((f) => !old.some((o) => o.selector === f.selector))
  const ids = (fs: Finding[]) => fs.map((f) => `${f.rule} ${/data-testid="([^"]+)"/.exec(f.selector)?.[1] ?? f.selector}`).sort()

  expect(ids(added(await detectOverflow(page), before.overflow))).toEqual([
    'UI-20 clip',
    'UI-20 ellipsis',
    'UI-20 html',
    'UI-20 runs-out',
    'UI-20 tiny', // the 12px button also clips its own label
  ])
  expect(ids(added(await contrastFindings(page), before.contrast))).toEqual(['UI-05 faint'])
  expect(ids(added(await clickTargets(page, false), before.mouse))).toEqual(['UI-13 tiny'])
  expect(ids(added(await clickTargets(page, true), before.touch))).toEqual(['UI-13 mouse-only', 'UI-13 tiny'])

  await page.evaluate(() => (document.body.style.fontFamily = 'serif'))
  expect(await renderedFont(page)).toBe('not loaded: serif')
})

// KNOWN hides only what it names, in its own context, and an entry that matches nothing is stale.
// Playwright wants a destructured first argument to reach testInfo.
// eslint-disable-next-line no-empty-pattern
test('design: KNOWN covers only its own findings', ({}, testInfo) => {
  test.skip(isTouch(testInfo), 'runs once')
  const known: Known[] = [
    { rule: 'UI-13', selector: /"Refresh"/, issue: '#901', why: 'test', tabs: ['controller'], themes: ['dark'] },
  ]
  const finding: Finding = { rule: 'UI-13', selector: 'header >> button "Refresh"', message: 'small' }
  const ctx = { tab: 'controller' as TabName, theme: 'dark' as Theme, coarse: false }
  const rules: Rule[] = ['UI-13']
  expect(unknown([finding], ctx, known)).toEqual([])
  expect(unknown([finding], { ...ctx, theme: 'light' }, known)).toEqual([finding])
  expect(unknown([finding], { ...ctx, tab: 'telemetry' }, known)).toEqual([finding])
  expect(unknown([{ ...finding, rule: 'UI-20' }], ctx, known)).toHaveLength(1)
  expect(unknown([{ ...finding, selector: 'header >> button "Theme"' }], ctx, known)).toHaveLength(1)
  expect(stale([finding], ctx, rules, known)).toEqual([])
  expect(stale([], ctx, rules, known)).toEqual(known)
  expect(stale([], { ...ctx, theme: 'light' }, rules, known)).toEqual([])
})
