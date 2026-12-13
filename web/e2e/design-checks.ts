// Browser checks of the rules in web/DESIGN.md that only a rendered page can measure:
// UI-05 (axe color-contrast), UI-10 (rendered font), UI-13 (target size) and UI-20 (clipped text).
// Every finding names its rule id; thresholds come from DESIGN.md, never from here alone.
import AxeBuilder from '@axe-core/playwright'
import { expect, type Page } from '@playwright/test'
import type { TabName } from './regions.ts'

export type Rule = 'UI-05' | 'UI-10' | 'UI-13' | 'UI-20'
export type Theme = 'light' | 'dark'

export interface Finding {
  rule: Rule
  // A readable locator: `<region> >> tag[attributes] "text"`.
  selector: string
  message: string
}

// Where a check ran: a KNOWN entry matches only inside its own context.
export interface Context {
  tab: TabName
  theme: Theme
  coarse: boolean
  // The Priorities view when it is not the default Dependencies one.
  view?: string
}

// A finding of the UI that PR 3 of the design system migrates (#901). PR 3 empties this list and
// removes it. An entry hides only findings of its rule whose selector matches, in the tabs and
// themes it names (all when left out); every other finding fails the test.
export interface Known {
  rule: Rule
  selector: RegExp
  issue: '#901'
  why: string
  tabs?: TabName[]
  // The Priorities views it applies to (all when left out); `deps` is the default view.
  views?: string[]
  themes?: Theme[]
  // true: only in the touch project; false: only in the mouse project; left out: both.
  coarse?: boolean
}

export const KNOWN: Known[] = [
  {
    rule: 'UI-13',
    selector: /^div "(Running|Parked) runs" >> button\[aria-label="Run details"\]/,
    issue: '#901',
    why: 'the run details toggle is a 16×16px icon button',
    tabs: ['controller'],
  },
  {
    rule: 'UI-13',
    selector: /^section "Trajectories" >> button\[type="button"\] "(size|repo|recovery|issue|cost)"$/,
    issue: '#901',
    why: 'the sortable column headers of Trajectories are 20px high',
    tabs: ['telemetry'],
  },
  {
    rule: 'UI-13',
    selector: /^div "Repos" >> button\[type="button"\] /,
    issue: '#901',
    why: 'the repo filter chips of Priorities are 22px high',
    tabs: ['priorities'],
  },
  {
    rule: 'UI-13',
    selector: /^div "Milestone filter" >> button\[type="button"\] /,
    issue: '#901',
    why: 'the milestone filter chips of the Status view are 22px high',
    tabs: ['priorities'],
    views: ['status'],
  },
  {
    rule: 'UI-13',
    selector: /^div "Priorities" >> button\[aria-label="[^"]+ milestone (up|down)"\]/,
    issue: '#901',
    why: 'the move buttons of the Milestones view in priority mode are 20×20px',
    tabs: ['priorities'],
    views: ['milestones-priority'],
  },
  {
    rule: 'UI-13',
    selector: /^div "Order" >> button\[aria-label="(Priority|% done)"\]/,
    issue: '#901',
    why: 'the order segments of the Milestones view are 28px high, below the touch size',
    tabs: ['priorities'],
    views: ['milestones-priority'],
    coarse: true,
  },
  {
    rule: 'UI-05',
    selector: /^section >> span\[data-testid="status-waits"\] "waits on 21"$/,
    issue: '#901',
    why: 'the "waits on" badge of the Status view is white on a 3.56:1 blue in the dark theme',
    tabs: ['priorities'],
    views: ['status'],
    themes: ['dark'],
  },
  {
    rule: 'UI-20',
    selector: /^section >> span "Unbreakablex+"$/,
    issue: '#901',
    why: 'a long title without spaces is cut off in the Status view without a title',
    tabs: ['priorities'],
    views: ['status'],
  },
  {
    rule: 'UI-13',
    selector: /^div "Theme" >> button\[type="button"\] "(System|Light|Dark)"$/,
    issue: '#901',
    why: 'the theme toggle segments are 28px high, below the touch size',
    coarse: true,
  },
  {
    rule: 'UI-13',
    selector: /^header >> button\[type="button"\] "Refresh"$/,
    issue: '#901',
    why: 'the Refresh button is 28px high, below the touch size',
    coarse: true,
  },
  {
    rule: 'UI-13',
    selector: /^page >> button\[role="tab"\]\[type="button"\] "(Controller|Priorities|Telemetry)"$/,
    issue: '#901',
    why: 'the tabs are 40px high, below the touch size',
    coarse: true,
  },
  {
    rule: 'UI-13',
    selector: /^div "(View|Sort)" >> button\[type="button"\] /,
    issue: '#901',
    why: 'the view and sort segments of Priorities are 28px high, below the touch size',
    tabs: ['priorities'],
    coarse: true,
  },
  {
    rule: 'UI-13',
    selector: /^section "(Components|Trajectories)" >> select/,
    issue: '#901',
    why: 'the filter selects of Telemetry are 30px high, below the touch size',
    tabs: ['telemetry'],
    coarse: true,
  },
  {
    rule: 'UI-05',
    selector: /^section "Timeline" >> span "Line"$/,
    issue: '#901',
    why: 'the legend label "Line" takes the orange series colour as text: 3.02:1 on the light surface',
    tabs: ['telemetry'],
    themes: ['light'],
  },
  {
    rule: 'UI-20',
    selector: /^div "Running runs" >> span "Unbreakablex+"$/,
    issue: '#901',
    why: 'a run title without spaces runs out of its row instead of truncating with a title',
    tabs: ['controller'],
  },
]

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
export async function detectOverflow(page: Page): Promise<Finding[]> {
  await page.evaluate(installHelpers)
  return page.evaluate(() => {
    const TOLERANCE = 1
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
        if (s.textOverflow === 'ellipsis' || s.getPropertyValue('-webkit-line-clamp') !== 'none') return true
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

    const out: { rule: 'UI-20'; selector: string; message: string }[] = []
    const root = document.documentElement
    if (root.scrollWidth > root.clientWidth + TOLERANCE) {
      out.push({ rule: 'UI-20', selector: 'html', message: `page scrolls sideways (${root.scrollWidth} > ${root.clientWidth})` })
    }
    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT)
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      const el = n.parentElement
      if (!el || !(n.textContent ?? '').trim() || el.closest('svg, script, style')) continue
      if (!el.checkVisibility({ visibilityProperty: true }) || visuallyHidden(blockOf(el))) continue
      const why = problem(n as Text, el)
      if (why) out.push({ rule: 'UI-20', selector: window.__lhDesign!.describe(el), message: why })
    }
    return out
  })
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

function applies(k: Known, ctx: Context): boolean {
  if (k.tabs && !k.tabs.includes(ctx.tab)) return false
  if (k.views && !k.views.includes(ctx.view ?? 'deps')) return false
  if (k.themes && !k.themes.includes(ctx.theme)) return false
  return k.coarse === undefined || k.coarse === ctx.coarse
}

// The findings no KNOWN entry covers, in this context.
export function unknown(findings: Finding[], ctx: Context, known: Known[] = KNOWN): Finding[] {
  const listed = known.filter((k) => applies(k, ctx))
  return findings.filter((f) => !listed.some((k) => k.rule === f.rule && k.selector.test(f.selector)))
}

// The KNOWN entries of these rules that apply here and match no finding: stale, so they must go.
export function stale(findings: Finding[], ctx: Context, rules: Rule[], known: Known[] = KNOWN): Known[] {
  return known
    .filter((k) => rules.includes(k.rule) && applies(k, ctx))
    .filter((k) => !findings.some((f) => f.rule === k.rule && k.selector.test(f.selector)))
}

// Fails with one line per finding, `[UI-xx] selector: message`, that KNOWN does not cover, and per
// KNOWN entry that no longer matches.
export function expectClean(findings: Finding[], ctx: Context, rules: Rule[], label: string): void {
  const lines = [...new Set(unknown(findings, ctx).map((f) => `[${f.rule}] ${f.selector}: ${f.message}`))]
  const old = stale(findings, ctx, rules).map((k) => `[${k.rule}] stale KNOWN entry ${k.selector} (${k.issue}): remove it`)
  expect.soft([...lines, ...old], `${label} (${ctx.tab}${ctx.view ? ` ${ctx.view}` : ''}, ${ctx.theme}${ctx.coarse ? ', touch' : ''})`).toEqual([])
}
