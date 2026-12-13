import { describe, expect, it } from 'vitest'
import { contrastRatio, parseColor } from './color'
import { parseTokens, resolve } from './tokens'
import { checkNoLiterals, checkPairs, checkReferences, checkThemed } from './rules'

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
