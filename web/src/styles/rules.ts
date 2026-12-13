import { contrastRatio } from './color'
import { resolve, type Theme, type Token } from './tokens'

export type Violation = { rule: string; message: string }
export type Pair = { fg: string; bg: string; min: number; rule: 'UI-05' | 'UI-06' | 'UI-21'; theme?: Theme }
export type Source = { file: string; text: string }
export type Allow = { name: string; reason: string }

const COLOR_LITERAL = /#(?:[0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})(?![\w-])|\b(?:rgba?|hsla?|oklch)\(/gi
const THEMES: Theme[] = ['light', 'dark']

function hasColorLiteral(value: string): boolean {
  return new RegExp(COLOR_LITERAL.source, 'i').test(value)
}

// UI-07: a token that holds a colour literal must carry both themes.
export function checkThemed(tokens: Map<string, Token>): Violation[] {
  return [...tokens.values()]
    .filter((t) => !t.themed && hasColorLiteral(t.raw))
    .map((t) => ({ rule: 'UI-07', message: `[UI-07] ${t.name} is a colour without light-dark(): it has no dark value` }))
}

function checkPair(tokens: Map<string, Token>, pair: Pair, theme: Theme): Violation | null {
  const label = `${pair.fg} on ${pair.bg} (${theme})`
  try {
    const ratio = contrastRatio(resolve(tokens, pair.fg, theme), resolve(tokens, pair.bg, theme))
    if (ratio >= pair.min) return null
    return { rule: pair.rule, message: `[${pair.rule}] ${label} is ${ratio.toFixed(2)}:1, needs ${pair.min}:1` }
  } catch (e) {
    return { rule: pair.rule, message: `[${pair.rule}] ${label} cannot be checked: ${(e as Error).message}` }
  }
}

// UI-05, UI-06, UI-21: every pair reaches its minimum contrast in the asked themes.
export function checkPairs(tokens: Map<string, Token>, pairs: Pair[]): Violation[] {
  const out: Violation[] = []
  for (const pair of pairs) {
    for (const theme of pair.theme ? [pair.theme] : THEMES) {
      const v = checkPair(tokens, pair, theme)
      if (v) out.push(v)
    }
  }
  return out
}

function checkAllow(allow: Allow[]): Violation[] {
  return allow
    .filter((a) => !a.reason.trim())
    .map((a) => ({ rule: 'UI-07', message: `[UI-07] allow entry ${a.name} has no reason` }))
}

// The name part of a var(--x) reference, taken up to the first `,` (fallback) or `)`.
// Group 1 is the name, group 2 is set when the reference has a fallback.
const VAR_REF = /var\(\s*(--(?:\$\{[^}]*\}|[\w-])+)\s*(,)?/g

// UI-07: every var(--x) without fallback names a defined token or an allowed runtime variable.
export function checkReferences(tokens: Map<string, Token>, sources: Source[], allow: Allow[]): Violation[] {
  const out = checkAllow(allow)
  const allowed = new Set(allow.filter((a) => a.reason.trim()).map((a) => a.name))
  for (const { file, text } of sources) {
    for (const m of text.matchAll(VAR_REF)) {
      const name = m[1]
      if (m[2] || allowed.has(name) || tokens.has(name)) continue
      const why = name.includes('${') ? 'is a dynamic name and not on the allow list' : 'is not a defined token'
      out.push({ rule: 'UI-07', message: `[UI-07] ${file}: var(${name}) ${why}` })
    }
  }
  return out
}

// UI-01 for index.css: no colour literal, only var(--…).
export function checkNoLiterals(css: string): Violation[] {
  const text = css.replace(/\/\*[\s\S]*?\*\//g, '')
  return [...text.matchAll(COLOR_LITERAL)].map((m) => ({
    rule: 'UI-01',
    message: `[UI-01] colour literal ${m[0]} in css; use a var(--…) token`,
  }))
}
