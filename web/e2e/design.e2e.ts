// The rules of web/DESIGN.md a rendered page measures, per tab, theme and viewport:
// UI-05 (axe color-contrast), UI-10 (rendered font), UI-13 (target size, mouse and touch),
// UI-20 (clipped or overflowing text), UI-23 (axe WCAG 2.2 AA), UI-25 and UI-26 (keyboard round),
// UI-28 (reflow at 320 px) and UI-29 (text spacing).
import type { Page } from '@playwright/test'
import {
  axeFindings,
  clickTargets,
  contrastFindings,
  detectOverflow,
  expectClean,
  type Finding,
  keyboardFindings,
  renderedFont,
  setTheme,
  type Theme,
  withTextSpacing,
} from './design-checks.ts'
import type { Scenario } from './fake-github.ts'
import { expect, PLANNED, test } from './fixtures.ts'
import { expectRegions, openStripBlock, openView, type PrioritiesView, STRIP_BLOCKS, TAB_HASH, type TabName } from './regions.ts'
import { mockDirection, openCourseDetails } from './direction-fixture.ts'
import { mockSteer, openSteerEntries } from './steer-fixture.ts'

const VIEWPORTS = [
  { width: 1280, height: 800 },
  { width: 1366, height: 768 },
  { width: 1440, height: 900 },
  { width: 1920, height: 1080 },
]
const THEMES: Theme[] = ['light', 'dark']
// UI-28: reflow at 320 CSS px; not in VIEWPORTS, which are the UI-20 sizes.
const REFLOW_VIEWPORT = { width: 320, height: 800 }

// The touch project runs the coarse-pointer target sizes.
const isTouch = (testInfo: { project: { name: string } }) => testInfo.project.name === 'touch'

// Every tab with content: the planned issues of Intent plus a question and a returned issue.
const SEEDED: Scenario = {
  ...PLANNED,
  issues: [
    ...PLANNED.issues,
    { number: 11, title: 'First question', comments: ['🤖 Vraag · fase plan\n\nKies A of B?'] },
    { number: 13, title: 'Handed back', comments: ['🤖 Teruggegeven\nreden: geen worktree'] },
  ],
}

// Sets the viewport and waits two frames: a component that measures its width (ResizeObserver)
// re-renders after the resize, and the checks measure the settled layout, not the frame between.
async function resize(page: Page, viewport: { width: number; height: number }): Promise<void> {
  await page.setViewportSize(viewport)
  await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))))
}

// The findings of one rule set at every viewport; the viewport goes into the message.
async function atViewports(page: Page, tab: TabName, check: () => Promise<Finding[]>, view?: PrioritiesView): Promise<Finding[]> {
  const all: Finding[] = []
  for (const viewport of VIEWPORTS) {
    await resize(page, viewport)
    await expectRegions(page, tab, 10_000, view)
    const found = await check()
    all.push(...found.map((f) => ({ ...f, message: `${f.message} at ${viewport.width}×${viewport.height}` })))
  }
  return all
}

// Every tab, and beside the default Dependencies view of Intent its Status view and its
// Milestones view in priority mode (the one with the move buttons).
const SCENARIOS: Array<{ tab: TabName; view?: PrioritiesView }> = [
  ...(Object.keys(TAB_HASH) as TabName[]).map((tab) => ({ tab })),
  { tab: 'intent', view: 'status' },
  { tab: 'intent', view: 'milestones-priority' },
]

for (const { tab, view } of SCENARIOS) {
  for (const theme of THEMES) {
    test(`design: ${tab}${view ? ` ${view}` : ''} in ${theme}`, async ({ page, github, lighthouse }, testInfo) => {
      // axe, the Tab round, 320 px and text spacing at every viewport take longer than the default.
      test.setTimeout(120_000)
      const coarse = isTouch(testInfo)
      github.set(SEEDED)
      const url = await lighthouse.start({ token: true, cache: 'fresh', telemetry: true })
      await setTheme(page, theme)
      await mockSteer(page)
      await mockDirection(page)
      await page.goto(`${url}/${TAB_HASH[tab]}`)
      await expect(page.locator('html')).toHaveAttribute('data-theme', theme)
      const pointer = await page.evaluate(() => matchMedia('(pointer: coarse)').matches)
      expect(pointer, '[UI-13] the touch project must have a coarse pointer, the mouse project not').toBe(coarse)
      await openView(page, view)
      if (tab === 'steer') await openSteerEntries(page)
      if (tab === 'intent') await openCourseDetails(page)
      const ctx = { tab, theme, coarse, view }

      expectClean(await atViewports(page, tab, () => clickTargets(page, coarse), view), ctx, '[UI-13] target size')
      // The touch project exists for UI-13; the other rules do not depend on the pointer.
      if (coarse) return

      expect(await renderedFont(page), '[UI-10] the rendered font is Geist').toMatch(/^Geist/)
      expectClean(await atViewports(page, tab, () => contrastFindings(page), view), ctx, '[UI-05] text contrast')
      expectClean(await atViewports(page, tab, () => detectOverflow(page), view), ctx, '[UI-20] clipped text')
      expectClean(await atViewports(page, tab, () => axeFindings(page), view), ctx, '[UI-23] axe')
      expectClean(await atViewports(page, tab, () => withTextSpacing(page, () => detectOverflow(page, 'UI-29')), view), ctx, '[UI-29] text spacing')
      await resize(page, REFLOW_VIEWPORT)
      await expectRegions(page, tab, 10_000, view)
      expectClean(await detectOverflow(page, 'UI-28'), ctx, '[UI-28] reflow at 320 px')
      // At 320 px wide content scrolls in its own box, which the wide viewports never show.
      expectClean(await axeFindings(page), ctx, '[UI-23] axe at 320 px')
      expectClean(await keyboardFindings(page), ctx, '[UI-25/26] keyboard at 320 px')
      // Last: the Tab round moves focus and scroll.
      expectClean(await atViewports(page, tab, () => keyboardFindings(page), view), ctx, '[UI-25/26] keyboard')
    })
  }
}

// The blocks of the Machine strip stay closed on the landing, so the Inbox scenarios above never
// measure them: open each block and run the rules on the page with that block open.
for (const theme of THEMES) {
  test(`design: inbox machine strip blocks in ${theme}`, async ({ page, github, lighthouse }, testInfo) => {
    test.setTimeout(180_000)
    const coarse = isTouch(testInfo)
    github.set(SEEDED)
    const url = await lighthouse.start({ token: true, cache: 'fresh', telemetry: true })
    await setTheme(page, theme)
    await page.goto(`${url}/${TAB_HASH.inbox}`)
    await expect(page.locator('html')).toHaveAttribute('data-theme', theme)
    for (const { button, region } of STRIP_BLOCKS) {
      await openStripBlock(page, button, region)
      const ctx = { tab: 'inbox' as TabName, theme, coarse }
      const open = `, ${region} open`
      expectClean(await atViewports(page, 'inbox', () => clickTargets(page, coarse)), ctx, `[UI-13] target size${open}`)
      if (coarse) continue
      expectClean(await atViewports(page, 'inbox', () => contrastFindings(page)), ctx, `[UI-05] text contrast${open}`)
      expectClean(await atViewports(page, 'inbox', () => detectOverflow(page)), ctx, `[UI-20] clipped text${open}`)
      expectClean(await atViewports(page, 'inbox', () => axeFindings(page)), ctx, `[UI-23] axe${open}`)
    }
  })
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

// Thirty words: enough text to wrap, clamp or scroll in the injected faults.
const WORDS = Array.from({ length: 30 }, (_, i) => `word${i}`).join(' ')

// Each detector finds a fault injected into the real page: an empty detector proves nothing.
test('design: the detectors catch injected faults', async ({ page, github, lighthouse }, testInfo) => {
  test.skip(isTouch(testInfo), 'runs once')
  github.set(SEEDED)
  await page.goto(await lighthouse.start({ token: true, cache: 'fresh', telemetry: true }))
  await expectRegions(page, 'inbox', 10_000)
  const before = {
    overflow: await detectOverflow(page),
    contrast: await contrastFindings(page),
    mouse: await clickTargets(page, false),
    touch: await clickTargets(page, true),
  }
  const LONG = 'Injected'.padEnd(200, 'x')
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

// Injects one fault (markup at the top of <main>, plus a style tag), runs `check`, and removes the
// fault again; returns what `check` found that `before` did not.
async function withFault(page: Page, fault: { html: string; css?: string }, check: () => Promise<Finding[]>, before: Finding[]): Promise<Finding[]> {
  await page.evaluate(({ html, css }) => {
    const host = document.createElement('section')
    host.id = 'lh-fault'
    host.setAttribute('aria-label', 'Injected')
    host.innerHTML = html
    const style = document.createElement('style')
    style.id = 'lh-fault-style'
    style.textContent = css ?? ''
    document.head.append(style)
    document.querySelector('main')!.prepend(host)
  }, fault)
  try {
    const now = await check()
    return now.filter((f) => !before.some((o) => o.selector === f.selector && o.message === f.message))
  } finally {
    await page.evaluate(() => ['lh-fault', 'lh-fault-style'].forEach((id) => document.getElementById(id)?.remove()))
  }
}

// Rule, testid and message of the findings on injected elements, digits as N.
const injected = (fs: Finding[]) =>
  fs
    .filter((f) => f.selector.includes('"Injected"'))
    .map((f) => `${f.rule} ${/data-testid="([^"]+)"/.exec(f.selector)?.[1] ?? f.selector}: ${f.message.replace(/\d+/g, 'N')}`)
    .sort()

// Each accessibility detector (UI-23, UI-25, UI-26, UI-28, UI-29) finds a fault injected into the
// real page, one fault at a time.
test('design: the accessibility detectors catch injected faults', async ({ page, github, lighthouse }, testInfo) => {
  test.skip(isTouch(testInfo), 'runs once')
  test.setTimeout(120_000)
  github.set(SEEDED)
  await page.goto(await lighthouse.start({ token: true, cache: 'fresh', telemetry: true }))
  await expectRegions(page, 'inbox', 10_000)
  const BUTTON = 'style="position:fixed;top:50px;left:50px;width:80px;height:40px"'

  const axe = await axeFindings(page)
  expect(
    injected(
      await withFault(
        page,
        { html: '<img data-testid="no-alt" src="data:image/gif;base64,R0lGODlhAQABAAAAACw=" width="40" height="40"><div data-testid="nameless" role="button" tabindex="0"></div>' },
        () => axeFindings(page),
        axe,
      ),
    ),
  ).toEqual([
    'UI-23 nameless: aria-command-name: Element does not have text that is visible to screen readers',
    'UI-23 no-alt: image-alt: Element does not have an alt attribute',
  ])

  const keys = await keyboardFindings(page)
  const keyboard = (fault: { html: string; css?: string }) => withFault(page, fault, () => keyboardFindings(page), keys)
  // A disabled button is not in the tab order on purpose: no finding.
  expect(injected(await keyboard({ html: '<button data-testid="untabbable" tabindex="-1">a</button><button data-testid="disabled" disabled>b</button>' }))).toEqual([
    'UI-25 untabbable: not reachable by Tab (N.N.N)',
  ])
  expect(injected(await keyboard({ html: '<button data-testid="no-ring">c</button>', css: '*:focus{outline:none !important}' }))).toEqual([
    'UI-26 no-ring: focused element has no focus indicator (outline or box-shadow change)',
  ])
  expect(
    injected(await keyboard({ html: `<div style="position:fixed;top:0;left:0;width:100%;height:200px;z-index:1000;background:white"></div><button data-testid="covered" ${BUTTON}>d</button>` })),
  ).toEqual(['UI-26 covered: focused element is covered by another element'])
  // A permanent outline does not change on focus: no indicator.
  expect(injected(await keyboard({ html: '<button data-testid="steady-ring">g</button>', css: '[data-testid=steady-ring]{outline:2px solid red !important;outline-offset:0 !important}' }))).toEqual([
    'UI-26 steady-ring: focused element has no focus indicator (outline or box-shadow change)',
  ])
  // Tab that does not move, and Tab that cycles back to an earlier stop.
  const TRAP = 'keyboard trap: Tab stays on or returns to this element (N.N.N)'
  expect(injected(await keyboard({ html: `<button data-testid="trap" onkeydown="if(event.key==='Tab')event.preventDefault()">t</button>` }))).toEqual([`UI-25 trap: ${TRAP}`])
  // The injected section is the first thing in the tab order, and a return to the first stop is the
  // wrap that ends a round; the lead button keeps the cycle after it.
  const cycle = `<button data-testid="lead">l</button><button data-testid="cycle-a">e</button><button data-testid="cycle-b" onkeydown="if(event.key==='Tab'){event.preventDefault();this.previousElementSibling.focus()}">f</button>`
  expect(injected(await keyboard({ html: cycle }))).toEqual([`UI-25 cycle-a: ${TRAP}`])

  await resize(page, REFLOW_VIEWPORT)
  const reflow = await withFault(page, { html: '', css: 'main{width:2000px;max-width:none !important}' }, () => detectOverflow(page, 'UI-28'), [])
  const sideways = reflow.find((f) => f.selector === 'html')
  expect(sideways?.rule).toBe('UI-28')
  expect(Number(/\((\d+) > 320\)/.exec(sideways?.message ?? '')?.[1])).toBeGreaterThanOrEqual(2000)
  // axe at 320 px: a box that scrolls sideways without anything the keyboard can focus.
  // axe only counts a box whose text lies partly outside its visible part.
  const scrollBox = { html: `<div data-testid="scroll-box" style="overflow-x:auto;width:200px"><p style="width:600px">${WORDS}</p></div>` }
  expect(injected(await withFault(page, scrollBox, () => axeFindings(page), await axeFindings(page)))).toEqual([
    'UI-23 scroll-box: scrollable-region-focusable: Element should have focusable content',
  ])

  await resize(page, VIEWPORTS[0])
  const spacing = await withTextSpacing(page, () => detectOverflow(page, 'UI-29'))
  const SPACED = { html: '<div data-testid="spaced" style="width:400px;height:26px;overflow:hidden;font-size:20px;line-height:24px">spaced out</div>' }
  expect(injected(await withFault(page, SPACED, () => detectOverflow(page, 'UI-29'), []))).toEqual([])
  expect(injected(await withFault(page, SPACED, () => withTextSpacing(page, () => detectOverflow(page, 'UI-29')), spacing))).toEqual([
    'UI-29 spaced: text is clipped without truncate or line-clamp',
  ])
})

// UI-31: past five options the milestone filter is a dropdown. Its open menu floats above the page,
// so the per-tab scenarios never see it: open it here and measure it in both themes.
const MANY_MILESTONES: Scenario = {
  ...PLANNED,
  milestones: [1, 2, 3, 4, 5, 6].map((number) => ({ number, title: number === 1 ? 'First milestone' : `Milestone ${number}`, description: '' })),
}

for (const theme of THEMES) {
  test(`design: priorities status milestone dropdown in ${theme}`, async ({ page, github, lighthouse }, testInfo) => {
    test.setTimeout(60_000)
    const coarse = isTouch(testInfo)
    github.set(MANY_MILESTONES)
    const url = await lighthouse.start({ token: true, cache: 'fresh', telemetry: true })
    await setTheme(page, theme)
    await mockDirection(page)
    await page.goto(`${url}/${TAB_HASH.intent}`)
    await openView(page, 'status')
    const ctx = { tab: 'intent' as TabName, theme, coarse, view: 'status' as PrioritiesView }

    // Six milestones plus Without milestone: seven options, so one trigger and no chip row.
    await expect(page.getByRole('group', { name: 'Milestone filter', exact: true })).toHaveCount(0)
    const trigger = page.getByRole('button', { name: 'Milestone filter All (7)' })
    await trigger.click()
    const menu = page.getByRole('menu')
    await expect(menu.getByRole('menuitemcheckbox')).toHaveCount(7)

    expectClean(await clickTargets(page, coarse), ctx, '[UI-13] target size, menu open')
    if (coarse) return
    expectClean(await contrastFindings(page), ctx, '[UI-05] text contrast, menu open')
    expectClean(await axeFindings(page), ctx, '[UI-23] axe, menu open')

    // [UI-31] Select none empties the board and keeps the menu open; Esc closes it and focus returns.
    await menu.getByRole('menuitem', { name: 'Select none' }).click()
    await expect(page.getByTestId('status-card')).toHaveCount(0)
    await expect(menu).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(menu).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Milestone filter None' })).toBeFocused()
    // [UI-25] the keyboard opens it again and Space ticks the highlighted item.
    await page.keyboard.press('Enter')
    await expect(page.getByRole('menu')).toBeVisible()
    const first = page.getByRole('menuitemcheckbox', { name: 'First milestone' })
    for (let step = 0; step < 5 && !(await first.evaluate((el) => el === document.activeElement)); step++) await page.keyboard.press('ArrowDown')
    await expect(first).toBeFocused()
    await page.keyboard.press('Space')
    await expect(first).toHaveAttribute('aria-checked', 'true')
  })
}

// A pressed shape of the legend, which the per-tab scenarios never see. The issues it dims fall below
// the text contrast on purpose, as the lit chain of the graph does, so contrast is measured on the
// legend; what makes the dimming usable is that a dimmed issue comes back in full on focus.
for (const theme of THEMES) {
  test(`design: priorities legend highlight in ${theme}`, async ({ page, github, lighthouse }, testInfo) => {
    test.setTimeout(60_000)
    const coarse = isTouch(testInfo)
    github.set(PLANNED)
    const url = await lighthouse.start({ token: true, cache: 'fresh', telemetry: true })
    await setTheme(page, theme)
    // The Dependencies view, the first one: Status has no legend, its columns name the state.
    await mockDirection(page)
    await page.goto(`${url}/${TAB_HASH.intent}`)
    await expect(page.getByTestId('view-deps')).toBeVisible()
    const ctx = { tab: 'intent' as TabName, theme, coarse }
    const legend = page.getByRole('list', { name: 'Legend' })
    const width = async () => (await legend.boundingBox())?.width
    const before = await width()
    const button = legend.getByRole('button', { name: 'needs session' })

    // [UI-25] by keyboard: Space presses it.
    await button.focus()
    await page.keyboard.press('Space')
    await expect(button).toHaveAttribute('aria-pressed', 'true')
    expect(await width(), 'the pressed item keeps its width').toBe(before)
    // 21 and 22 are in the graph, 27 (needs session, blocked external) in the block under it.
    // The block is folded on every load: open it, or 27 is not in the page.
    await page.getByRole('button', { name: /^Blocked external/ }).click()
    const card = (nr: number) => page.locator(`[data-testid="node-test/repo#${nr}"], [data-testid="blocked-external-test/repo#${nr}"]`)
    await expect(card(27)).toHaveCSS('opacity', '1')
    await expect(card(21)).toHaveCSS('opacity', '0.25')

    expectClean(await clickTargets(page, coarse), ctx, '[UI-13] target size, highlight on')
    if (coarse) return
    expectClean(await contrastFindings(page, 'ul[aria-label="Legend"]'), ctx, '[UI-05] text contrast of the legend, highlight on')
    expectClean(await axeFindings(page), ctx, '[UI-23] axe, highlight on')
    // [UI-26] focus from the keyboard brings a dimmed issue back, ring included.
    // The click moved focus below the graph; the Tab walk starts from the legend again.
    await button.focus()
    const link = card(21)
    for (let step = 0; step < 20 && !(await link.evaluate((el) => el === document.activeElement)); step++) await page.keyboard.press('Tab')
    await expect(link).toBeFocused()
    await expect(card(21)).toHaveCSS('opacity', '1')

    // The focused card lights its chain, which takes the first Escape; the second drops the choice.
    await page.keyboard.press('Escape')
    await expect(button).toHaveAttribute('aria-pressed', 'true')
    await page.keyboard.press('Escape')
    await expect(button).toHaveAttribute('aria-pressed', 'false')
    await expect(card(22)).toHaveCSS('opacity', '1')
  })
}

// The search field of Priorities and the empty search screen, which the per-tab scenarios never see:
// a term in the field, and a term that finds nothing. UI-13 measures the field (input) through clickTargets and the forge
// links of the empty screen by hand (clickTargets skips links); the touch project gives it the 44 px of a coarse pointer.
for (const theme of THEMES) {
  test(`design: priorities search in ${theme}`, async ({ page, github, lighthouse }, testInfo) => {
    test.setTimeout(60_000)
    const coarse = isTouch(testInfo)
    github.set(PLANNED)
    const url = await lighthouse.start({ token: true, cache: 'fresh', telemetry: true })
    await setTheme(page, theme)
    await mockDirection(page)
    await page.goto(`${url}/${TAB_HASH.intent}`)
    await expect(page.getByTestId('view-deps')).toBeVisible()
    const ctx = { tab: 'intent' as TabName, theme, coarse }
    const field = page.getByRole('searchbox', { name: 'Search' })

    const box = await field.boundingBox()
    expect(box?.height, `[UI-13] the search field is at least ${coarse ? 44 : 24} px high`).toBeGreaterThanOrEqual(coarse ? 44 : 24)
    await field.fill('Build the base')
    await expect(page.locator('[data-testid="node-test/repo#22"]')).toHaveCSS('opacity', '0.25')
    expectClean(await clickTargets(page, coarse), ctx, '[UI-13] target size, term in the field')

    await field.fill('zzz-no-such-issue')
    await expect(page.getByText('Nothing found for "zzz-no-such-issue"')).toBeVisible()
    expectClean(await clickTargets(page, coarse), ctx, '[UI-13] target size, empty search screen')
    // The forge links are running text, so clickTargets skips them; they carry their own minimum.
    const forgeLinks = page.getByRole('link', { name: /on the forge/ })
    expect(await forgeLinks.count(), 'the empty search screen links to the forge search').toBeGreaterThan(0)
    for (const link of await forgeLinks.all()) {
      const linkBox = await link.boundingBox()
      expect(linkBox?.height, `[UI-13] a forge link is at least ${coarse ? 44 : 24} px high`).toBeGreaterThanOrEqual(coarse ? 44 : 24)
    }
    if (coarse) return
    expectClean(await contrastFindings(page), ctx, '[UI-05] text contrast, empty search screen')
    expectClean(await axeFindings(page), ctx, '[UI-23] axe, empty search screen')
  })
}
