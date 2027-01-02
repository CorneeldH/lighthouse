import { describe, expect, it } from 'vitest'
import { assignColors, NO_MILESTONE_COLOR } from './palette'

const fam = (c: string | undefined) => /^var\(--ms-(\d)-(\d)\)$/.exec(c ?? '')?.[1]

describe('assignColors', () => {
  it('two repos get different families', () => {
    const c = assignColors([{ repo: 'a', number: 1 }, { repo: 'b', number: 1 }], ['a', 'b'])
    expect(c.get('a#m1')).not.toBe(c.get('b#m1'))
    expect(fam(c.get('a#m1'))).toBe('1')
    expect(fam(c.get('b#m1'))).toBe('2')
  })

  it('a milestone keeps its colour when another repo leaves the filter', () => {
    const order = ['a', 'b']
    const both = assignColors([{ repo: 'a', number: 1 }, { repo: 'b', number: 1 }], order)
    const only = assignColors([{ repo: 'b', number: 1 }], order)
    expect(only.get('b#m1')).toBe(both.get('b#m1'))
  })

  it('a milestone keeps its colour when another milestone closes', () => {
    const order = ['a', 'b']
    const all = assignColors([{ repo: 'b', number: 2 }, { repo: 'b', number: 3 }], order)
    const fewer = assignColors([{ repo: 'b', number: 3 }], order)
    expect(fewer.get('b#m3')).toBe(all.get('b#m3'))
  })

  it('the same input order does not matter', () => {
    const ms = [{ repo: 'a', number: 1 }, { repo: 'b', number: 4 }, { repo: 'a', number: 2 }]
    const order = ['a', 'b']
    expect(assignColors([...ms].reverse(), order)).toEqual(assignColors(ms, order))
  })

  it('more milestones than tints repeat the tints inside the family', () => {
    const ms = Array.from({ length: 7 }, (_, i) => ({ repo: 'a', number: i + 1 }))
    const c = assignColors(ms, ['a'])
    const set = new Set(c.values())
    expect(set).toEqual(new Set(['var(--ms-1-1)', 'var(--ms-1-2)', 'var(--ms-1-3)']))
    expect(c.get('a#m1')).toBe(c.get('a#m4'))
  })

  it('more repos than families repeat the families', () => {
    const order = ['a', 'b', 'c', 'd', 'e']
    const c = assignColors(order.map((repo) => ({ repo, number: 1 })), order)
    expect(fam(c.get('e#m1'))).toBe('1')
    expect(c.get('e#m1')).toBe(c.get('a#m1'))
  })

  it('a repo outside repoOrder gets a stable colour', () => {
    const ms = [{ repo: 'zz', number: 2 }]
    for (const order of [[], ['a', 'b']]) {
      const one = assignColors(ms, order).get('zz#m2')
      const two = assignColors([...ms, { repo: 'q', number: 1 }], order).get('zz#m2')
      expect(one).toMatch(/^var\(--ms-[1-4]-[1-3]\)$/)
      expect(two).toBe(one)
    }
  })

  it('number 0 stays in range', () => {
    expect(assignColors([{ repo: 'a', number: 0 }], ['a']).get('a#m0')).toBe('var(--ms-1-1)')
  })

  it('never yields the no-milestone colour', () => {
    const c = assignColors([{ repo: 'a', number: 1 }], ['a'])
    expect([...c.values()]).not.toContain(NO_MILESTONE_COLOR)
  })
})
