// Browser checks of the rules in web/DESIGN.md that only a rendered page can measure:
// UI-05 (axe color-contrast), UI-10 (rendered font), UI-13 (target size) and UI-20 (clipped text).
// Every finding names its rule id; thresholds come from DESIGN.md, never from here alone.
import AxeBuilder from '@axe-core/playwright'
import { expect, type Page } from '@playwright/test'
import type { TabName } from './regions.ts'

export type Rule = 'UI-05' | 'UI-10' | 'UI-13' | 'UI-20' | 'UI-23' | 'UI-25' | 'UI-26' | 'UI-28' | 'UI-29'
export type Theme = 'light' | 'dark'

export interface Finding {
  rule: Rule
  // A readable locator: `<region> >> tag[attributes] "text"`.
  selector: string
  message: string
}

// Where a check ran, for the label of a failure.
export interface Context {
  tab: TabName
  theme: Theme
  coarse: boolean
  // The Priorities view when it is not the default Dependencies one.
  view?: string
}

// UI-13: the target sizes of DESIGN.md (mouse, and under `pointer: coarse`).
export const TARGET_MIN = { mouse: 24, coarse: 44 } as const

// The element types UI-13 measures. A link (running text) and the milestone bar blocks (`a`/`i`)
// are not in it: those are the named exceptions of DESIGN.md.
const TARGETS = 'button, [role=tab], input, select, [role=switch]'

interface Helpers {
  describe(el: Element): string
}

declare global {
  interface Window {
    __lhDesign?: Helpers
    __lhTab?: { seen: Set<Element>; names: Set<string> }
  }
}

// Installs window.__lhDesign.describe in the page: the selector text of a finding.
function installHelpers(): void {
  const regionName = (el: Element): string => {
    const region = el.closest('section, [role=region], [role=group], header, nav, [role=tabpanel]')
    if (!region) return 'page'
    const ids = region.getAttribute('aria-labelledby')
    const named = ids ? document.getElementById(ids.split(' ')[0])?.textContent : null
    const name = region.getAttribute('aria-label') ?? named ?? ''
    return name ? `${region.tagName.toLowerCase()} "${name.trim()}"` : region.tagName.toLowerCase()
  }
  const attrs = (el: Element): string =>
    ['data-testid', 'role', 'aria-label', 'type']
      .filter((a) => el.hasAttribute(a))
      .map((a) => `[${a}="${el.getAttribute(a)}"]`)
      .join('')
  const describe = (el: Element): string => {
    const text = (el.textContent ?? '').replace(/\s+/g, ' ').trim().slice(0, 40)
    return `${regionName(el)} >> ${el.tagName.toLowerCase()}${attrs(el)} "${text}"`
  }
  window.__lhDesign = { describe }
}

// Forces a theme through data-theme on <html>, now and on every later load (the stored choice of
// the header toggle), and waits until it is applied.
export async function setTheme(page: Page, theme: Theme): Promise<void> {
  await page.addInitScript((t) => localStorage.setItem('lighthouse.theme', t), theme)
  if (page.url().startsWith('http')) {
    await page.evaluate((t) => {
      localStorage.setItem('lighthouse.theme', t)
      document.documentElement.dataset.theme = t
    }, theme)
  }
}

// UI-05: axe color-contrast violations as findings.
export async function contrastFindings(page: Page): Promise<Finding[]> {
  const result = await new AxeBuilder({ page }).withRules(['color-contrast']).analyze()
  await page.evaluate(installHelpers)
  const out: Finding[] = []
  for (const violation of result.violations) {
    for (const node of violation.nodes) {
      const target = node.target.map(String).join(' ')
      const selector = await page.evaluate(
        (sel) => {
          const el = document.querySelector(sel)
          return el ? window.__lhDesign!.describe(el) : sel
        },
        node.target.map(String).at(-1) ?? target,
      )
      out.push({ rule: 'UI-05', selector, message: (node.any[0]?.message ?? violation.help).replace(/\s+/g, ' ') })
    }
  }
  return out
}

// UI-20: text that runs out of its element, is clipped without its full text in a title or
// accessible name, or lies outside the viewport.
export async function detectOverflow(page: Page, rule: 'UI-20' | 'UI-28' | 'UI-29' = 'UI-20'): Promise<Finding[]> {
  await page.evaluate(installHelpers)
  return page.evaluate((rule) => {
    const TOLERANCE = 1
    const NONE = 'none'
    const style = (el: Element) => getComputedStyle(el)
    // The nearest ancestor that clips or scrolls on an axis; null is the viewport.
    const clipper = (el: Element, axis: 'overflowX' | 'overflowY'): Element | null => {
      for (let a: Element | null = el; a && a !== document.documentElement; a = a.parentElement) {
        if (style(a)[axis] !== 'visible') return a
      }
      return null
    }
    const scrolls = (el: Element, axis: 'overflowX' | 'overflowY') => ['auto', 'scroll'].includes(style(el)[axis])
    // sr-only text is hidden on purpose.
    const visuallyHidden = (el: Element) => {
      const r = el.getBoundingClientRect()
      return r.width <= 1 && r.height <= 1
    }
    const blockOf = (el: Element): Element => {
      let a: Element = el
      while (a.parentElement && ['inline', 'contents'].includes(style(a).display)) a = a.parentElement
      return a
    }
    // truncate or line-clamp between the text and its clipping box.
    const clamped = (el: Element, stop: Element | null): boolean => {
      for (let a: Element | null = el; a && a !== stop?.parentElement; a = a.parentElement) {
        const s = style(a)
        if (s.textOverflow === 'ellipsis' || s.getPropertyValue('-webkit-line-clamp') !== NONE) return true
      }
      return false
    }
    // The full text in title or aria-label of the element or one of its three nearest ancestors.
    const fullTextNamed = (el: Element, text: string): boolean => {
      let a: Element | null = el
      for (let i = 0; a && i < 4; i++, a = a.parentElement) {
        for (const attr of ['title', 'aria-label']) {
          if ((a.getAttribute(attr) ?? '').includes(text)) return true
        }
      }
      return false
    }
    const vw = document.documentElement.clientWidth
    const box = (el: Element | null) => {
      if (!el) return { left: 0, right: vw, top: -Infinity, bottom: Infinity }
      const r = el.getBoundingClientRect()
      const left = r.left + el.clientLeft
      const top = r.top + el.clientTop
      return { left, right: left + el.clientWidth, top, bottom: top + el.clientHeight }
    }
    type Rect = { left: number; right: number; top: number; bottom: number }
    const outsideX = (r: DOMRect, b: Rect) => r.right > b.right + TOLERANCE || r.left < b.left - TOLERANCE
    const outsideY = (r: DOMRect, b: Rect) => r.bottom > b.bottom + TOLERANCE || r.top < b.top - TOLERANCE

    // Why a text node is clipped by its clipping box (or the viewport), or null.
    const clippedBy = (el: Element, r: DOMRect): Element | 'viewport' | null => {
      const cx = clipper(el, 'overflowX')
      if (!(cx && scrolls(cx, 'overflowX')) && outsideX(r, box(cx))) return cx ?? 'viewport'
      const cy = clipper(el, 'overflowY')
      if (cy && !scrolls(cy, 'overflowY') && outsideY(r, box(cy))) return cy
      return null
    }
    // Why a text node is wrong, or null.
    const problem = (node: Text, el: Element): string | null => {
      const range = document.createRange()
      range.selectNodeContents(node)
      const r = range.getBoundingClientRect()
      if (r.width === 0 && r.height === 0) return null
      const text = (node.textContent ?? '').trim()
      const clip = clippedBy(el, r)
      if (clip === 'viewport') return `text lies outside the viewport (right ${Math.round(r.right)} > ${vw})`
      if (clip) {
        if (!clamped(el, clip)) return 'text is clipped without truncate or line-clamp'
        return fullTextNamed(el, text) ? null : 'text is truncated without its full text in title or accessible name'
      }
      const block = blockOf(el)
      const b = block.getBoundingClientRect()
      if (outsideX(r, b) || outsideY(r, b)) return 'text runs out of its element'
      return null
    }

    const out: { rule: typeof rule; selector: string; message: string }[] = []
    const root = document.documentElement
    if (root.scrollWidth > root.clientWidth + TOLERANCE) {
      out.push({ rule, selector: 'html', message: `page scrolls sideways (${root.scrollWidth} > ${root.clientWidth})` })
    }
    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT)
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      const el = n.parentElement
      if (!el || !(n.textContent ?? '').trim() || el.closest('svg, script, style')) continue
      if (!el.checkVisibility({ visibilityProperty: true }) || visuallyHidden(blockOf(el))) continue
      const why = problem(n as Text, el)
      if (why) out.push({ rule, selector: window.__lhDesign!.describe(el), message: why })
    }
    return out
  }, rule)
}

// UI-10: the first family of the body text, when that font face is loaded; else `not loaded: <family>`.
export async function renderedFont(page: Page): Promise<string> {
  return page.evaluate(async () => {
    await document.fonts.ready
    const first = getComputedStyle(document.body).fontFamily.split(',')[0].trim().replace(/^["']|["']$/g, '')
    const loaded = [...document.fonts].some((f) => f.family.replace(/^["']|["']$/g, '') === first && f.status === 'loaded')
    return loaded ? first : `not loaded: ${first}`
  })
}

// UI-13: visible targets smaller than the minimum of DESIGN.md in either dimension.
export async function clickTargets(page: Page, coarse: boolean): Promise<Finding[]> {
  await page.evaluate(installHelpers)
  const min = coarse ? TARGET_MIN.coarse : TARGET_MIN.mouse
  return page.evaluate(
    ({ selector, min }) => {
      const out: { rule: 'UI-13'; selector: string; message: string }[] = []
      for (const el of document.querySelectorAll(selector)) {
        if (el instanceof HTMLInputElement && el.type === 'hidden') continue
        if (!el.checkVisibility({ visibilityProperty: true })) continue
        const r = el.getBoundingClientRect()
        if (r.width >= min && r.height >= min) continue
        out.push({
          rule: 'UI-13',
          selector: window.__lhDesign!.describe(el),
          message: `target ${Math.round(r.width)}×${Math.round(r.height)}px, below ${min}px`,
        })
      }
      return out
    },
    { selector: TARGETS, min },
  )
}

// Fails with one line per finding, `[UI-xx] selector: message`.
export function expectClean(findings: Finding[], ctx: Context, label: string): void {
  const lines = [...new Set(findings.map((f) => `[${f.rule}] ${f.selector}: ${f.message}`))]
  expect.soft(lines, `${label} (${ctx.tab}${ctx.view ? ` ${ctx.view}` : ''}, ${ctx.theme}${ctx.coarse ? ', touch' : ''})`).toEqual([])
}

// UI-23: the WCAG 2.2 AA tags axe runs.
export const WCAG_TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'] as const

// Measured elsewhere: color-contrast by UI-05, target-size by UI-13 (with its named exceptions).
const AXE_SKIPPED = ['color-contrast', 'target-size']

// UI-23: every axe violation of the WCAG 2.2 AA tags, except the rules UI-05 and UI-13 own.
export async function axeFindings(page: Page): Promise<Finding[]> {
  const result = await new AxeBuilder({ page }).withTags([...WCAG_TAGS]).analyze()
  await page.evaluate(installHelpers)
  const out: Finding[] = []
  for (const violation of result.violations) {
    if (AXE_SKIPPED.includes(violation.id)) continue
    for (const node of violation.nodes) {
      const last = node.target.map(String).at(-1) ?? ''
      const selector = await page.evaluate(
        (sel) => {
          const el = document.querySelector(sel)
          return el ? window.__lhDesign!.describe(el) : sel
        },
        last,
      )
      out.push({ rule: 'UI-23', selector, message: `${violation.id}: ${(node.any[0]?.message ?? violation.help).replace(/\s+/g, ' ')}` })
    }
  }
  return out
}

// UI-25 and UI-26: the keyboard round. Tab from the top of the page, at most this many steps.
const MAX_TAB_STEPS = 200

// What belongs in the tab order; disabled, inert, aria-hidden and aria-disabled things do not.
const FOCUSABLE =
  'a[href],button:not(:disabled),input:not(:disabled):not([type=hidden]),select:not(:disabled),textarea:not(:disabled),[role=button],[role=tab],[tabindex]:not([tabindex="-1"])'

// UI-25 (WCAG 2.1.1, 2.1.2) and UI-26 (2.4.7, 2.4.11): Tab through the page; every stop must be
// visible, show a focus indicator (an outline, or a box-shadow that differs from the unfocused
// one) and not lie under something else; the round must end; and every visible control must be a
// stop. Stops are remembered in page scope, by element and by describe text, so a re-render that
// replaces a node neither ends the round early nor makes a reached control look unreached.
export async function keyboardFindings(page: Page): Promise<Finding[]> {
  await page.evaluate(installHelpers)
  await page.evaluate(() => {
    // blur() leaves the sequential focus starting point on the last clicked element, so the round
    // would start mid-page; focusing an anchor at the top of <body> moves it to the start.
    const start = document.createElement('div')
    start.id = 'lh-tab-start'
    start.tabIndex = -1
    document.body.prepend(start)
    start.focus({ preventScroll: true })
    window.scrollTo(0, 0)
    window.__lhTab = { seen: new Set(), names: new Set() }
    // A transition would keep the unfocused box-shadow equal to the focused one for a moment.
    const style = document.createElement('style')
    style.id = 'lh-tab-style'
    style.textContent = '* { transition: none !important }'
    document.head.append(style)
  })
  const out: Finding[] = []
  let ended = false
  for (let step = 0; step < MAX_TAB_STEPS && !ended; step++) {
    await page.keyboard.press('Tab')
    const stop = await page.evaluate(() => {
      const el = document.activeElement as HTMLElement | null
      const tab = window.__lhTab!
      if (!el || el === document.body || tab.seen.has(el)) return { done: true, name: '', problems: [] as string[] }
      const name = window.__lhDesign!.describe(el)
      tab.seen.add(el)
      tab.names.add(name)
      const r = el.getBoundingClientRect()
      const s = getComputedStyle(el)
      const focusedShadow = s.boxShadow
      const outline = s.outlineStyle !== 'none' && parseFloat(s.outlineWidth) > 0
      el.blur()
      const restShadow = getComputedStyle(el).boxShadow
      el.focus({ preventScroll: true })
      if (!el.checkVisibility({ visibilityProperty: true }) || r.width * r.height === 0) {
        return { done: false, name, problems: ['focused element is not visible'] }
      }
      const top = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2)
      const checks: [boolean, string][] = [
        [!outline && focusedShadow === restShadow, 'focused element has no focus indicator (outline or box-shadow change)'],
        [!el.contains(top), 'focused element is covered by another element'],
      ]
      return { done: false, name, problems: checks.filter(([bad]) => bad).map(([, why]) => why) }
    })
    ended = stop.done
    for (const message of stop.problems) out.push({ rule: 'UI-26', selector: stop.name, message })
  }
  if (!ended) {
    out.push({ rule: 'UI-25', selector: 'page', message: `keyboard trap: Tab did not leave or loop the page within ${MAX_TAB_STEPS} steps (2.1.2)` })
  }
  // Every visible control must have been a stop (only meaningful when the round ended).
  const unreached = await page.evaluate((focusable) => {
    const tab = window.__lhTab!
    ;['lh-tab-style', 'lh-tab-start'].forEach((id) => document.getElementById(id)?.remove())
    delete window.__lhTab
    return [...document.querySelectorAll(focusable)]
      .filter((el) => !el.closest('[inert], [aria-hidden=true]') && !el.matches('[aria-disabled=true], :disabled'))
      .filter((el) => el.checkVisibility({ visibilityProperty: true }) && el.getBoundingClientRect().width > 0)
      .filter((el) => !tab.seen.has(el) && !tab.names.has(window.__lhDesign!.describe(el)))
      .map((el) => window.__lhDesign!.describe(el))
  }, FOCUSABLE)
  if (ended) for (const selector of unreached) out.push({ rule: 'UI-25', selector, message: 'not reachable by Tab (2.1.1)' })
  return out
}

// UI-29 (WCAG 1.4.12): the text spacing a user may set; nothing may be lost or clipped.
export const TEXT_SPACING_CSS =
  '* { line-height: 1.5 !important; letter-spacing: 0.12em !important; word-spacing: 0.16em !important } p { margin-bottom: 2em !important }'

// Runs `fn` with the text spacing CSS applied, and removes it again.
export async function withTextSpacing<T>(page: Page, fn: () => Promise<T>): Promise<T> {
  const tag = await page.addStyleTag({ content: TEXT_SPACING_CSS })
  try {
    return await fn()
  } finally {
    await tag.evaluate((el) => (el as Element).remove())
  }
}
