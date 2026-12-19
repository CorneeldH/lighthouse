/// <reference types="node" />
import { ESLint } from 'eslint'
import { describe, expect, it } from 'vitest'
import { classify } from '../../eslint/ui-design.js'

const eslint = new ESLint({ cwd: process.cwd() })

async function ui(code: string, filePath = 'src/x.tsx') {
  const [result] = await eslint.lintText(code, { filePath })
  return result.messages.filter((m) => m.ruleId === 'ui/no-loose-style')
}

const flagged: [string, string, string][] = [
  ['UI-01', 'arbitrary colour class', '<div className="text-[#123456]" />'],
  ['UI-01', 'palette class in cn()', "const a = cn('bg-red-500', x)"],
  ['UI-01', 'variant in template literal', '`bg-${a} hover:bg-red-500`'],
  ['UI-01', 'dark variant', '<div className="dark:bg-[#fff]" />'],
  ['UI-01', 'arbitrary variant underscore', '<div className="[&_svg]:text-white" />'],
  ['UI-01', 'arbitrary variant child', '<div className="[&>svg]:bg-red-500" />'],
  ['UI-01', 'group variant with name', '<div className="group-hover/name:bg-red-500" />'],
  ['UI-01', 'peer variant with name', '<div className="peer-checked/x:bg-red-500" />'],
  ['UI-01', 'important modifier', '<div className="!text-[#123]" />'],
  ['UI-01', 'opacity suffix', '<div className="bg-white/50" />'],
  ['UI-01', 'object value', "const t = { bg: 'bg-amber-100' }"],
  ['UI-01', 'svg stroke hex', '<path stroke="#123456" />'],
  ['UI-01', 'svg fill name', '<path fill="white" />'],
  ['UI-01', 'style colour', "<div style={{ color: 'rgb(1,2,3)' }} />"],
  ['UI-01', 'style colour name', "<div style={{ color: 'red' }} />"],
  ['UI-01', 'colour in expression container', "<path fill={'white'} />"],
  ['UI-01', 'color-mix', 'const c = `color-mix(in srgb, red 50%, white)`'],
  ['UI-08', 'arbitrary radius', '<div className="rounded-[7px]" />'],
  ['UI-08', 'arbitrary padding', '<div className="p-[13px]" />'],
  ['UI-08', 'arbitrary gap', '<div className="gap-[3px]" />'],
  ['UI-09', 'shadow', '<div className="shadow-md" />'],
]

const clean: [string, string, string?][] = [
  ['colour type hint with var', '<div className="bg-[color:var(--x)]" />'],
  ['arbitrary variant on token', '<div className="[&>svg]:bg-surface" />'],
  ['tokens', '<div className="bg-surface text-on-surface" />'],
  ['currentColor', '<path fill="currentColor" />'],
  ['var()', '<path stroke="var(--outline)" />'],
  ['url()', '<path fill="url(#a)" />'],
  ['none', '<path fill="none" />'],
  ['transparent', '<path fill="transparent" />'],
  ['style var', "<div style={{ color: 'var(--on-surface)' }} />"],
  ['test file', '<div className="bg-red-500 shadow-md" />', 'src/x.test.tsx'],
  ['popover shadow', '<div className="shadow-md" />', 'src/components/ui/popover.tsx'],
  ['dialog shadow', '<div className="shadow-md" />', 'src/components/ui/dialog.tsx'],
  ['menu shadow', '<div className="shadow-md" />', 'src/components/ui/dropdown-menu.tsx'],
  ['select shadow', '<div className="shadow-md" />', 'src/components/ui/select.tsx'],
  ['tooltip shadow', '<div className="shadow-md" />', 'src/components/ui/tooltip.tsx'],
  ['plain radius, padding and gap classes stay clean', '<div className="rounded-lg p-4 gap-2" />'],
]

describe('ui/no-loose-style', () => {
  it.each(flagged)('%s: reports %s', async (rule, _name, code) => {
    const messages = await ui(code)
    expect(messages.length).toBeGreaterThan(0)
    for (const m of messages) {
      expect(m.severity).toBe(2)
      expect(m.message).toContain(`[${rule}]`)
    }
  })

  it('reports a colour in a slot once, not twice', async () => {
    expect(await ui('<path fill="white" />')).toHaveLength(1)
  })

  it('still flags shadow outside the allowed components', async () => {
    const m = await ui('<div className="shadow-md" />', 'src/components/ui/card.tsx')
    expect(m).toHaveLength(1)
    expect(m[0].message).toContain('[UI-09]')
  })

  it.each(clean)('stays quiet for %s', async (_name, code, filePath) => {
    expect(await ui(code, filePath)).toEqual([])
  })
})

describe('classify', () => {
  it('strips variants, important and opacity', () => {
    expect(classify('hover:focus:!bg-red-500/50')).toEqual([
      { rule: 'UI-01', match: 'hover:focus:!bg-red-500/50' },
    ])
  })
  it('finds several in one string', () => {
    expect(classify('p-[3px] shadow-lg text-white').map((f) => f.rule)).toEqual([
      'UI-08',
      'UI-09',
      'UI-01',
    ])
  })
  it('finds colour functions and hex', () => {
    expect(classify('oklch(1 0 0)')[0].rule).toBe('UI-01')
    expect(classify('hsl(0 0% 0%)')[0].rule).toBe('UI-01')
    expect(classify('#abcdef')[0].rule).toBe('UI-01')
  })
  it('ignores token classes and plain text', () => {
    expect(classify('bg-surface text-sm rounded-lg p-4 gap-2 hello world')).toEqual([])
    expect(classify('bg-')).toEqual([])
  })
})

describe('jsx-a11y', () => {
  it('a11y: flags a div with onClick and an img without alt [UI-24]', async () => {
    const [result] = await eslint.lintText('const a = <div onClick={f} />\nconst b = <img src="x" />', {
      filePath: 'src/x.tsx',
    })
    const errors = result.messages.filter((m) => m.severity === 2).map((m) => m.ruleId)
    expect(errors).toEqual(
      expect.arrayContaining([
        'jsx-a11y/click-events-have-key-events',
        'jsx-a11y/no-static-element-interactions',
        'jsx-a11y/alt-text',
      ]),
    )
  })
})
