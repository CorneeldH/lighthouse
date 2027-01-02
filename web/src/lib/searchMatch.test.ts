import { describe, expect, it } from 'vitest'
import { hasQuery, isNumberHit, matchesSearch, parseQuery, type SearchDoc } from './searchMatch'

const doc = (over: Partial<SearchDoc> = {}): SearchDoc => ({
  repo: 'o/repo',
  number: 1,
  title: 'Render tabs',
  milestone: null,
  labels: [],
  ...over,
})

describe('parseQuery', () => {
  it('treats empty and whitespace as no query', () => {
    expect(parseQuery('')).toEqual({ kind: 'none' })
    expect(parseQuery('   ')).toEqual({ kind: 'none' })
    expect(hasQuery(parseQuery('  '))).toBe(false)
    expect(hasQuery(parseQuery('x'))).toBe(true)
  })

  it('parses a bare number with or without hash as text plus number', () => {
    expect(parseQuery(' 123 ')).toEqual({ kind: 'text', text: '123', number: 123 })
    expect(parseQuery('#123')).toEqual({ kind: 'text', text: '123', number: 123 })
  })

  it('parses repo#n and owner/repo#n as a number query with repo', () => {
    expect(parseQuery('repo#123')).toEqual({ kind: 'number', number: 123, repo: 'repo' })
    expect(parseQuery('o/repo#123')).toEqual({ kind: 'number', number: 123, repo: 'o/repo' })
    expect(parseQuery('g/sub/p#12')).toEqual({ kind: 'number', number: 12, repo: 'g/sub/p' })
  })

  it('lower-cases and trims text, and does not crash on odd input', () => {
    expect(parseQuery('  ReNdEr ')).toEqual({ kind: 'text', text: 'render' })
    expect(parseQuery('#')).toEqual({ kind: 'text', text: '#' })
    expect(parseQuery('#abc')).toEqual({ kind: 'text', text: '#abc' })
    expect(parseQuery('repo#')).toEqual({ kind: 'text', text: 'repo#' })
  })
})

describe('matchesSearch', () => {
  it('matches everything without a query', () => {
    expect(matchesSearch(parseQuery(''), doc())).toBe(true)
  })

  it('finds a number in every repo and a title containing it', () => {
    const q = parseQuery('#123')
    expect(matchesSearch(q, doc({ repo: 'o/a', number: 123, title: 'x' }))).toBe(true)
    expect(matchesSearch(q, doc({ repo: 'o/b', number: 123, title: 'x' }))).toBe(true)
    expect(matchesSearch(q, doc({ number: 5, title: 'see 123' }))).toBe(true)
    expect(matchesSearch(q, doc({ number: 5, title: 'other' }))).toBe(false)
    expect(matchesSearch(parseQuery('123'), doc({ number: 123 }))).toBe(true)
  })

  it('compares the repo case-insensitively, like the text', () => {
    const hit = doc({ repo: 'CorneelDH/Lighthouse', number: 12 })
    expect(matchesSearch(parseQuery('corneeldh/lighthouse#12'), hit)).toBe(true)
    expect(matchesSearch(parseQuery('LIGHTHOUSE#12'), hit)).toBe(true)
    expect(isNumberHit(parseQuery('lighthouse#12'), hit)).toBe(true)
    expect(matchesSearch(parseQuery('lighthouse#13'), hit)).toBe(false)
  })

  it('points repo#n at one issue only', () => {
    const hit = doc({ repo: 'o/repo', number: 123 })
    const other = doc({ repo: 'o/other', number: 123 })
    expect(matchesSearch(parseQuery('repo#123'), hit)).toBe(true)
    expect(matchesSearch(parseQuery('repo#123'), other)).toBe(false)
    expect(matchesSearch(parseQuery('o/repo#123'), hit)).toBe(true)
    expect(matchesSearch(parseQuery('o/repo#123'), other)).toBe(false)
    expect(matchesSearch(parseQuery('repo#124'), hit)).toBe(false)
    expect(matchesSearch(parseQuery('po#123'), hit)).toBe(false)
    expect(matchesSearch(parseQuery('g/sub/p#12'), doc({ repo: 'g/sub/p', number: 12 }))).toBe(true)
  })

  it('matches a title substring case-insensitively', () => {
    expect(matchesSearch(parseQuery('ReNdEr'), doc())).toBe(true)
    expect(matchesSearch(parseQuery('nope'), doc())).toBe(false)
  })

  it('matches labels and milestone title', () => {
    const d = doc({ labels: ['2-area:server'], milestone: 'Beta Launch' })
    expect(matchesSearch(parseQuery('AREA:server'), d)).toBe(true)
    expect(matchesSearch(parseQuery('beta la'), d)).toBe(true)
    expect(matchesSearch(parseQuery('beta la'), doc())).toBe(false)
  })

  it('is a substring compare, not a regex', () => {
    expect(matchesSearch(parseQuery('a.b'), doc({ title: 'axb' }))).toBe(false)
    expect(matchesSearch(parseQuery('a.b'), doc({ title: 'a.b' }))).toBe(true)
    expect(matchesSearch(parseQuery('('), doc({ title: 'f(x)' }))).toBe(true)
    expect(matchesSearch(parseQuery('#'), doc())).toBe(false)
  })
})

describe('isNumberHit', () => {
  it('is true only for a hit on the number', () => {
    expect(isNumberHit(parseQuery('123'), doc({ number: 123 }))).toBe(true)
    expect(isNumberHit(parseQuery('123'), doc({ number: 5, title: 'see 123' }))).toBe(false)
    expect(isNumberHit(parseQuery('repo#123'), doc({ number: 123 }))).toBe(true)
    expect(isNumberHit(parseQuery('repo#123'), doc({ repo: 'o/other', number: 123 }))).toBe(false)
    expect(isNumberHit(parseQuery('render'), doc())).toBe(false)
    expect(isNumberHit(parseQuery(''), doc())).toBe(false)
  })
})
