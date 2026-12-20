/// <reference types="node" />
import { existsSync, readFileSync, readdirSync } from 'node:fs'
import { dirname, resolve as resolvePath } from 'node:path'
import { describe, expect, it } from 'vitest'

// The docs set of the design system: web/DESIGN.md (rule table) and web/design/patterns/*.md.
const ROOT = process.cwd()
const read = (path: string) => readFileSync(resolvePath(ROOT, path), 'utf8')

const PATTERNS = [
  'loading',
  'empty-and-error',
  'navigation',
  'layout',
  'cards-and-lists',
  'buttons-and-states',
  'color-meaning',
  'data',
].map((p) => `design/patterns/${p}.md`)

// The skill that loads before UI work, in both harness variants (paths relative to web/).
const SKILLS = ['../.claude/skills/ui-standard/SKILL.md', '../.agents/skills/ui-standard/SKILL.md']

const RULE_IDS = Array.from({ length: 31 }, (_, i) => `UI-${String(i + 1).padStart(2, '0')}`)
const SPLIT_SEVERITY = new Set(['UI-10', 'UI-21'])
const RULE_REF = /UI-\d{2}/g
const COLOR_LITERAL = /#(?:[0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})(?![\w-])|\b(?:rgba?|hsla?|oklch)\(/i
// Generated or installed trees, not ours to document.
const SKIP_DIRS = new Set(['node_modules', 'test-results', 'playwright-report', 'dist'])
const LINK = /\[[^\]]*\]\(([^)\s]+)\)/g

type Row = { id: string; cells: string[] }

// Rows of the rule table: lines that start with `| UI-nn |`.
function ruleRows(md: string): Row[] {
  return md
    .split('\n')
    .filter((l) => /^\|\s*UI-\d{2}\s*\|/.test(l))
    .map((l) => {
      const cells = l.trim().replace(/^\||\|$/g, '').split('|').map((c) => c.trim())
      return { id: cells[0], cells }
    })
}

function rowProblems(rows: Row[]): string[] {
  const out: string[] = []
  for (const id of RULE_IDS) {
    const n = rows.filter((r) => r.id === id).length
    if (n !== 1) out.push(`${id} appears ${n} times as a table row`)
  }
  for (const r of rows) {
    const severity = r.cells[r.cells.length - 1]
    const allowed = SPLIT_SEVERITY.has(r.id) ? ['error', 'warning', 'error / warning'] : ['error', 'warning']
    if (r.cells.length !== 5 || r.cells.some((c) => c === '')) out.push(`${r.id} is not five filled cells`)
    if (!allowed.includes(severity)) out.push(`${r.id} has severity "${severity}"`)
  }
  return out
}

function unknownRefs(text: string, known: Set<string>): string[] {
  return [...new Set(text.match(RULE_REF) ?? [])].filter((id) => !known.has(id))
}

// A link target is fine when it is external, an in-page anchor, or a relative path that exists.
function linkProblems(file: string, md: string, exists: (p: string) => boolean): string[] {
  const out: string[] = []
  for (const m of md.matchAll(LINK)) {
    const target = m[1]
    if (/^(?:https?:|mailto:|#)/.test(target)) continue
    if (/^(?:\/|[a-z]:[\\/]|file:)/i.test(target)) {
      out.push(`${file}: absolute link ${target}`)
      continue
    }
    const path = decodeURIComponent(target.split('#')[0])
    if (!exists(resolvePath(dirname(file), path))) out.push(`${file}: ${target} points nowhere`)
  }
  return out
}

function walk(dir: string, keep: (f: string) => boolean): string[] {
  return readdirSync(resolvePath(ROOT, dir), { recursive: true, encoding: 'utf8' })
    .filter((f) => !f.split(/[\\/]/).some((part) => SKIP_DIRS.has(part)) && keep(f))
    .map((f) => `${dir === '.' ? '' : `${dir}/`}${f}`)
}

const design = existsSync(resolvePath(ROOT, 'DESIGN.md')) ? read('DESIGN.md') : ''
const known = new Set(ruleRows(design).map((r) => r.id))

describe('docs checks catch a broken docs set', () => {
  const full = RULE_IDS.map((id) => `| ${id} | r | c | lint | ${SPLIT_SEVERITY.has(id) ? 'error / warning' : 'error'} |`).join('\n')
  it('accepts a complete table', () => {
    expect(rowProblems(ruleRows(full))).toEqual([])
  })
  it('flags a missing, a doubled and a badly rated row', () => {
    const broken = full
      .replace(/\| UI-03 .*\n/, '')
      .replace('| UI-04 | r | c | lint | error |', '| UI-04 | r | c | lint | error |\n| UI-04 | r | c | lint | error |')
      .replace('| UI-05 | r | c | lint | error |', '| UI-05 | r | c | lint | blocker |')
      .replace('| UI-06 | r | c | lint | error |', '| UI-06 | r | c | error |')
      .replace('| UI-07 | r | c | lint | error |', '| UI-07 | r | c | lint | error / warning |')
    expect(rowProblems(ruleRows(broken))).toEqual([
      'UI-03 appears 0 times as a table row',
      'UI-04 appears 2 times as a table row',
      'UI-05 has severity "blocker"',
      'UI-06 is not five filled cells',
      'UI-07 has severity "error / warning"',
    ])
  })
  it('flags a rule id that is not in the table', () => {
    expect(unknownRefs('see [UI-05] and UI-99', new Set(['UI-05']))).toEqual(['UI-99'])
  })
  it('flags an absolute and a dangling link, not an external one or an anchor', () => {
    const md = '[a](/etc/x.md) [b](missing.md) [c](https://e.org) [d](#top) [e](ok.md#part)'
    expect(linkProblems('/w/x.md', md, (p) => p === '/w/ok.md')).toEqual([
      '/w/x.md: absolute link /etc/x.md',
      '/w/x.md: missing.md points nowhere',
    ])
  })
  it('flags a hex and an oklch literal, not an anchor or a tab hash', () => {
    expect(COLOR_LITERAL.test('`#fbf8f3`')).toBe(true)
    expect(COLOR_LITERAL.test('oklch(0.9 0 0)')).toBe(true)
    expect(COLOR_LITERAL.test('`#telemetry/trajectory/<id>`')).toBe(false)
  })
})

describe('web/DESIGN.md and the patterns', () => {
  it('[DESIGN.md] has UI-01 … UI-31 each once as a rated table row', () => {
    expect(design).not.toBe('')
    expect(rowProblems(ruleRows(design))).toEqual([])
  })

  it('[DESIGN.md] every pattern file exists', () => {
    expect(PATTERNS.filter((p) => !existsSync(resolvePath(ROOT, p)))).toEqual([])
  })

  it('[DESIGN.md] every rule id cited in patterns, lint, styles and e2e is in the table', () => {
    const sources = [
      ...PATTERNS.filter((p) => existsSync(resolvePath(ROOT, p))),
      'eslint.config.js',
      ...walk('eslint', (f) => /\.(?:js|ts)$/.test(f)),
      ...walk('src/styles', (f) => /\.ts$/.test(f) && !f.endsWith('docs.test.ts')),
      ...walk('e2e', (f) => /\.(?:ts|mjs|js)$/.test(f)),
    ]
    const unknown = sources.flatMap((f) => unknownRefs(read(f), known).map((id) => `${f}: ${id}`))
    expect(unknown).toEqual([])
  })

  it('[DESIGN.md] the ui-standard skill exists in both harnesses, equal, and cites only ids in the table', () => {
    const [claude, agents] = SKILLS.map((s) => (existsSync(resolvePath(ROOT, s)) ? read(s) : ''))
    expect(claude).not.toBe('')
    expect(agents).toBe(claude)
    const unknown = SKILLS.flatMap((f) => unknownRefs(read(f), known).map((id) => `${f}: ${id}`))
    expect(unknown).toEqual([])
  })

  it('[UI-01] DESIGN.md and the patterns hold no colour value', () => {
    const files = ['DESIGN.md', ...PATTERNS].filter((p) => existsSync(resolvePath(ROOT, p)))
    expect(files.filter((f) => COLOR_LITERAL.test(read(f)))).toEqual([])
  })

  it('every markdown link under web/ is relative and points to something', () => {
    const files = walk('.', (f) => f.endsWith('.md'))
    const problems = files.flatMap((f) => linkProblems(resolvePath(ROOT, f), read(f), existsSync))
    expect(problems).toEqual([])
    // The recursive listing also walks node_modules before the filter; on a loaded CI runner that exceeds the 5s default.
  }, 30_000)
})
