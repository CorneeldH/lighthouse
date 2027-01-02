/// <reference types="node" />
import { readFileSync, readdirSync } from 'node:fs'
import { resolve as resolvePath } from 'node:path'
import { describe, expect, it } from 'vitest'
import { contrastRatio, parseColor } from './color'
import { parseTokens, resolve } from './tokens'
import { checkNoLiterals, checkPairs, checkReferences, checkThemed, type Pair } from './rules'

const good = `
:root {
  color-scheme: light dark;
  --surface: light-dark(#ffffff, #101010);
  --on-surface: light-dark(#111111, #eeeeee);
  --alias: var(--surface);
  --radius: 4px;
}
`

describe('color', () => {
  it('computes the WCAG ratio of black on white', () => {
    expect(contrastRatio('#000000', '#ffffff')).toBeCloseTo(21, 5)
  })
  it('parses short and long hex', () => {
    expect(parseColor('#fff')).toEqual([255, 255, 255])
    expect(parseColor('#0a0b0c')).toEqual([10, 11, 12])
  })
  it('parses oklch to sRGB', () => {
    expect(parseColor('oklch(1 0 0)')).toEqual([255, 255, 255])
    expect(parseColor('oklch(0 0 0)')).toEqual([0, 0, 0])
  })
  it('throws on an unknown colour', () => {
    expect(() => parseColor('banana')).toThrow()
  })
})

describe('parseTokens and resolve', () => {
  it('reads a light-dark token as themed', () => {
    const t = parseTokens('--a: light-dark(#fff, #000);').get('--a')
    expect(t).toMatchObject({ light: '#fff', dark: '#000', themed: true })
  })
  it('splits light-dark on the top-level comma only', () => {
    const t = parseTokens('--a: light-dark(oklch(1 0 0 / 0.5), rgb(0, 0, 0));').get('--a')
    expect(t).toMatchObject({ light: 'oklch(1 0 0 / 0.5)', dark: 'rgb(0, 0, 0)', themed: true })
  })
  it('reads a plain value as not themed', () => {
    expect(parseTokens('--r: 4px').get('--r')).toMatchObject({ light: '4px', dark: '4px', themed: false })
  })
  it('ignores comments', () => {
    expect(parseTokens('/* --x: 1px; */ --y: 2px;').has('--x')).toBe(false)
  })
  it('follows var chains per theme', () => {
    const t = parseTokens('--a: light-dark(#fff, #000); --b: var(--a);')
    expect(resolve(t, '--b', 'light')).toBe('#fff')
    expect(resolve(t, '--b', 'dark')).toBe('#000')
  })
  it('throws on a cycle and on an unknown token', () => {
    expect(() => resolve(parseTokens('--a: var(--b); --b: var(--a);'), '--a', 'light')).toThrow(/cycle/)
    expect(() => resolve(parseTokens('--a: 1px;'), '--nope', 'light')).toThrow(/unknown/)
  })
})

describe('checkThemed (UI-07)', () => {
  it('accepts the good fixture', () => {
    expect(checkThemed(parseTokens(good))).toEqual([])
  })
  it('mutant: a colour token without light-dark is a UI-07 violation', () => {
    const v = checkThemed(parseTokens('--surface: #ffffff;'))
    expect(v).toHaveLength(1)
    expect(v[0].rule).toBe('UI-07')
  })
})

describe('checkPairs (UI-05, UI-06)', () => {
  const pair = { fg: '--on-surface', bg: '--surface', min: 4.5, rule: 'UI-05' as const }
  it('accepts a readable pair in both themes', () => {
    expect(checkPairs(parseTokens(good), [pair])).toEqual([])
  })
  it('mutant: a pair below 4.5:1 is a UI-05 violation naming the rule', () => {
    const bad = parseTokens('--surface: light-dark(#ffffff, #101010); --on-surface: light-dark(#777777, #eeeeee);')
    const v = checkPairs(bad, [pair])
    expect(v).toHaveLength(1)
    expect(v[0].rule).toBe('UI-05')
    expect(v[0].message).toContain('[UI-05]')
    expect(v[0].message).toContain('light')
  })
  it('checks only the given theme', () => {
    const bad = parseTokens('--surface: light-dark(#ffffff, #101010); --on-surface: light-dark(#777777, #eeeeee);')
    expect(checkPairs(bad, [{ ...pair, theme: 'dark' }])).toEqual([])
  })
  it('reports an unresolvable pair instead of passing it', () => {
    expect(checkPairs(parseTokens(good), [{ ...pair, fg: '--missing' }])).toHaveLength(2)
  })
})

describe('checkReferences (UI-07)', () => {
  const tokens = parseTokens(good)
  const src = (text: string) => [{ file: 'a.tsx', text }]
  it('accepts a defined reference and a reference with fallback', () => {
    expect(checkReferences(tokens, src('x = "var(--surface)" + "var(--nope, red)"'), [])).toEqual([])
  })
  it('mutant: var(--bestaat-niet) is a UI-07 violation', () => {
    const v = checkReferences(tokens, src('x = "var(--bestaat-niet)"'), [])
    expect(v).toHaveLength(1)
    expect(v[0].rule).toBe('UI-07')
    expect(v[0].message).toContain('a.tsx')
  })
  it('a dynamic name is a violation without an allow entry', () => {
    const v = checkReferences(tokens, src('x = `var(--${x})`'), [])
    expect(v).toHaveLength(1)
    expect(v[0].rule).toBe('UI-07')
  })
  it('a dynamic name with an allow entry and a reason passes', () => {
    expect(checkReferences(tokens, src('x = `var(--${x})`'), [{ name: '--${x}', reason: 'set by the component' }])).toEqual([])
  })
  it('an allow entry without a reason is itself a violation', () => {
    const v = checkReferences(tokens, src('x = `var(--${x})`'), [{ name: '--${x}', reason: '' }])
    expect(v.length).toBeGreaterThan(0)
    expect(v.every((x) => x.rule === 'UI-07')).toBe(true)
    expect(v.some((x) => x.message.includes('no reason'))).toBe(true)
    expect(checkReferences(tokens, src('x = 1'), [{ name: '--q', reason: ' ' }])).toHaveLength(1)
  })
  it('allows a runtime variable by name', () => {
    expect(checkReferences(tokens, src('x = "var(--ms-color)"'), [{ name: '--ms-color', reason: 'set inline' }])).toEqual([])
  })
})

describe('checkNoLiterals (UI-01)', () => {
  it('flags a hex literal', () => {
    const v = checkNoLiterals('a{color:#fff}')
    expect(v).toHaveLength(1)
    expect(v[0].rule).toBe('UI-01')
  })
  it.each(['rgb(0,0,0)', 'rgba(0,0,0,.5)', 'hsl(0 0% 0%)', 'oklch(1 0 0)'])('flags %s', (lit) => {
    expect(checkNoLiterals(`a{color:${lit}}`)).toHaveLength(1)
  })
  it('accepts var(--x), an id selector and a comment', () => {
    expect(checkNoLiterals('#root{color:var(--x)} /* #fff */')).toEqual([])
  })
})

// The real files: tokens.css is the one source of every token, index.css only wires it.
const read = (path: string) => readFileSync(resolvePath(process.cwd(), path), 'utf8')
const tokensCss = read('src/styles/tokens.css')
const indexCss = read('src/index.css')
const realTokens = parseTokens(tokensCss)

const SURFACES = ['surface', 'surface-container-low', 'surface-container', 'surface-container-high', 'surface-raised']
const ROLES = ['act', 'think', 'done', 'wait', 'error', 'neutral']
const text = (fg: string, bg: string): Pair => ({ fg: `--${fg}`, bg: `--${bg}`, min: 4.5, rule: 'UI-05' })
const nonText = (fg: string, bg: string, rule: Pair['rule'] = 'UI-06'): Pair => ({ fg: `--${fg}`, bg: `--${bg}`, min: 3, rule })

// Milestone colours: 4 families x 3 tints.
const MS_TOKENS = [1, 2, 3, 4].flatMap((f) => [1, 2, 3].map((t) => `--ms-${f}-${t}`))

const PAIRS: Pair[] = [
  ...SURFACES.flatMap((s) => [text('on-surface', s), text('on-surface-variant', s), nonText('focus-ring', s)]),
  text('on-primary', 'primary'),
  ...SURFACES.map((s) => text('link', s)),
  ...ROLES.map((r) => text(`on-${r}-container`, `${r}-container`)),
  // A -mark is an inked title, so text: 4.5:1 on the surfaces it is drawn on. --brand-mark (the logo dot) is no text.
  ...ROLES.flatMap((r) => ['surface', 'surface-raised', 'surface-container-low'].map((s) => text(`${r}-mark`, s))),
  nonText('outline', 'surface'),
  // The border of a block that lies with the controller (Block.tsx, border-on-surface), on the surfaces a block sits on.
  ...['surface', 'surface-raised', 'surface-container-low', 'surface-container-high'].map((s) => nonText('on-surface', s)),
  nonText('outline', 'surface-raised'),
  // The meter of RunRow: done steps and the current step against the track.
  nonText('done-mark', 'surface-container-high'),
  nonText('on-surface-variant', 'surface-container-high'),
  ...[1, 2, 3, 4, 5, 6, 7, 8].map((n) => nonText(`data-${n}`, 'surface', 'UI-21')),
  ...MS_TOKENS.map((t) => nonText(t.slice(2), 'surface', 'UI-21')),
  // The light shape of a needs session block: its number, and the outline round it.
  text('on-human-surface', 'human-surface'),
  nonText('outline', 'human-surface'),
]

// Runtime variables a component sets itself, and names that only occur in doc comments.
const ALLOW = [
  { name: '--ms-color', reason: 'set per block by MilestoneBar' },
  { name: '--x', reason: 'example name in a doc comment of styles/rules.ts' },
  { name: '--y', reason: 'example name in a doc comment of styles/tokens.ts' },
]

function sources(): { file: string; text: string }[] {
  return readdirSync(resolvePath(process.cwd(), 'src'), { recursive: true, encoding: 'utf8' })
    .filter((f) => /\.(css|ts|tsx)$/.test(f) && !/\.test\.tsx?$/.test(f))
    .map((f) => ({ file: f, text: read(`src/${f}`) }))
}

// .human-pill pins the light values in both themes and darkens the milestone colour.
const SHADE = /\.human-pill\s*\{[^}]*color-mix\(in srgb, var\(--ms-color\) (\d+)%, var\(--human-pill-shade\)\)/
const light = (name: string) => parseColor(resolve(realTokens, name, 'light'))
const hex = (c: number[]) => `#${c.map((v) => Math.round(v).toString(16).padStart(2, '0')).join('')}`
const pill = (name: string) => {
  const share = Number(SHADE.exec(indexCss)?.[1]) / 100
  const shade = light('--human-pill-shade')
  return hex(light(name).map((v, i) => v * share + shade[i] * (1 - share)))
}

describe('tokens.css and index.css', () => {
  it('[UI-07] every colour token carries a light and a dark value', () => {
    expect(checkThemed(realTokens)).toEqual([])
  })
  it('[UI-05,UI-06,UI-21] every pair reaches its contrast in both themes', () => {
    expect(checkPairs(realTokens, PAIRS)).toEqual([])
  })
  it.each([...[1, 2, 3, 4, 5, 6, 7, 8].map((n) => `--data-${n}`), ...MS_TOKENS, '--neutral-mark'])(
    '[UI-05] the number in the pill is readable on %s, and the pill on its surface', (name) => {
      expect(contrastRatio(pill(name), hex(light('--on-human-pill')))).toBeGreaterThanOrEqual(4.5)
      for (const theme of ['light', 'dark'] as const) {
        expect(contrastRatio(pill(name), resolve(realTokens, '--human-surface', theme))).toBeGreaterThanOrEqual(3)
      }
    },
  )
  it('[UI-07] an element that pins color-scheme declares the tokens again, so they take its theme', () => {
    expect(tokensCss).toMatch(/:root,\s*\.human-pill,\s*\.scheme-light\s*\{\s*\/\*[^*]*\*\/\s*--surface:/)
  })
  it('[UI-06] the cross shows on the human surface in both themes', () => {
    for (const theme of ['light', 'dark'] as const) {
      expect(contrastRatio(hex(light('--on-surface-variant')), resolve(realTokens, '--human-surface', theme))).toBeGreaterThanOrEqual(3)
    }
  })
  it('[UI-07] --link is an alias of --on-surface', () => {
    expect(realTokens.get('--link')?.light).toBe('var(--on-surface)')
    expect(resolve(realTokens, '--link', 'dark')).toBe(resolve(realTokens, '--on-surface', 'dark'))
  })
  it('[UI-11] index.css redefines --link inside a panel of act, think, done and wait only', () => {
    for (const r of ['act', 'think', 'done', 'wait']) {
      expect(indexCss).toMatch(new RegExp(`\\[data-panel-role="${r}"\\]\\s*\\{[^}]*--link:\\s*var\\(--${r}-mark\\)`))
    }
    expect(indexCss).not.toContain('data-panel-role="error"')
    expect(indexCss).not.toContain('data-panel-role="neutral"')
  })
  it('warm paper: page and panel differ per theme', () => {
    expect(resolve(realTokens, '--surface', 'light')).toBe('#EDE6DA')
    expect(resolve(realTokens, '--surface-raised', 'light')).toBe('#FAF7F1')
    expect(resolve(realTokens, '--surface-raised', 'dark')).toBe('#24201A')
  })
  it('[UI-07] every var(--x) in src names a defined token', () => {
    const all = parseTokens(`${tokensCss}\n${indexCss}`)
    expect(checkReferences(all, sources(), ALLOW)).toEqual([])
  })
  it('[UI-01] index.css holds no colour literal', () => {
    expect(checkNoLiterals(indexCss)).toEqual([])
  })
  it('[UI-12] the focus ring is a token and index.css draws it on :focus-visible', () => {
    expect(realTokens.has('--focus-ring')).toBe(true)
    expect(indexCss).toMatch(/:focus-visible\s*\{[^}]*outline:\s*2px solid var\(--focus-ring\)/)
  })
  it('[UI-14] index.css honours reduced motion and keeps spinners turning slowly', () => {
    expect(indexCss).toContain('@media (prefers-reduced-motion: reduce)')
    expect(indexCss).toMatch(/\.animate-spin\s*\{[^}]*animation-duration:\s*1\.5s/)
  })
  it('[UI-07] tokens.css keeps the color-scheme selectors that make the theme toggle work', () => {
    expect(tokensCss).toMatch(/:root\s*\{[^}]*color-scheme:\s*light dark;/)
    expect(tokensCss).toMatch(/:root\[data-theme="light"\]\s*\{[^}]*color-scheme:\s*light;/)
    expect(tokensCss).toMatch(/:root\[data-theme="dark"\]\s*\{[^}]*color-scheme:\s*dark;/)
  })
  it('tokens.css loads outside Tailwind and states the dark theme once', () => {
    expect(tokensCss).not.toMatch(/@import|@theme|@apply/)
    expect(tokensCss.split('[data-theme="dark"]').length - 1).toBeLessThanOrEqual(1)
  })
})
