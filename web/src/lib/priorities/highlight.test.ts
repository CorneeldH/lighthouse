import { describe, expect, it } from 'vitest'
import { matchesHighlight, showsSign } from './highlight'
import { parseQuery, type SearchDoc } from '../searchMatch'

describe('matchesHighlight', () => {
  it('keeps every issue lit without a choice', () => {
    expect(matchesHighlight(null, { state: 'ready', blockedIssue: false, blockedExternal: false })).toBe(true)
    expect(matchesHighlight(undefined, { state: 'done', blockedIssue: false, blockedExternal: false })).toBe(true)
  })

  it('matches a state on that state only, blocked or not', () => {
    expect(matchesHighlight('needs_action', { state: 'needs_action', blockedIssue: false, blockedExternal: false })).toBe(true)
    expect(matchesHighlight('needs_action', { state: 'needs_action', blockedIssue: true, blockedExternal: false })).toBe(true)
    expect(matchesHighlight('needs_action', { state: 'active', blockedIssue: false, blockedExternal: false })).toBe(false)
    expect(matchesHighlight('ready', { state: 'needs_session', blockedIssue: true, blockedExternal: false })).toBe(false)
  })

  it('matches controller on the issues that lie with the controller', () => {
    expect(matchesHighlight('controller', { state: 'ready', blockedIssue: false, blockedExternal: false, controller: true })).toBe(true)
    expect(matchesHighlight('controller', { state: 'active', blockedIssue: true, blockedExternal: false, controller: true })).toBe(true)
    expect(matchesHighlight('controller', { state: 'ready', blockedIssue: false, blockedExternal: false, controller: false })).toBe(false)
    expect(matchesHighlight('controller', { state: 'ready', blockedIssue: false, blockedExternal: false })).toBe(false)
  })

  it('matches dated on a dated blockade only', () => {
    expect(matchesHighlight('dated', { state: 'ready', blockedIssue: true, blockedExternal: false, dated: true })).toBe(true)
    expect(matchesHighlight('dated', { state: 'ready', blockedIssue: true, blockedExternal: false, dated: false })).toBe(false)
    expect(matchesHighlight('dated', { state: 'ready', blockedIssue: true, blockedExternal: false })).toBe(false)
  })
})

describe('blockade kinds', () => {
  const f = { blockedIssue: false, blockedExternal: false }
  it('lights blockedIssue on blockedIssue, also with blockedExternal', () => {
    expect(matchesHighlight('blockedIssue', { state: 'ready', ...f, blockedIssue: true })).toBe(true)
    expect(matchesHighlight('blockedIssue', { state: 'ready', blockedIssue: true, blockedExternal: true })).toBe(true)
    expect(matchesHighlight('blockedIssue', { state: 'ready', ...f, blockedExternal: true })).toBe(false)
  })
  it('lights blockedExternal on blockedExternal and on dated', () => {
    expect(matchesHighlight('blockedExternal', { state: 'ready', ...f, blockedExternal: true })).toBe(true)
    expect(matchesHighlight('blockedExternal', { state: 'ready', ...f, dated: true })).toBe(true)
    expect(matchesHighlight('blockedExternal', { state: 'ready', ...f, blockedIssue: true })).toBe(false)
  })
  it('lights dated on dated only', () => {
    expect(matchesHighlight('dated', { state: 'ready', ...f, blockedExternal: true })).toBe(false)
    expect(matchesHighlight('dated', { state: 'ready', ...f, blockedExternal: true, dated: true })).toBe(true)
  })
  it('lights none of the three on needs_action', () => {
    const all = { state: 'needs_action' as const, blockedIssue: true, blockedExternal: true, dated: true }
    expect(matchesHighlight('blockedIssue', all)).toBe(false)
    expect(matchesHighlight('blockedExternal', all)).toBe(false)
    expect(matchesHighlight('dated', all)).toBe(false)
    expect(showsSign(all)).toEqual({ left: false, right: false, clock: false })
  })
  it('gives the signs per kind', () => {
    expect(showsSign({ state: 'ready', ...f, blockedIssue: true })).toEqual({ left: true, right: false, clock: false })
    expect(showsSign({ state: 'ready', ...f, blockedExternal: true })).toEqual({ left: false, right: true, clock: false })
    expect(showsSign({ state: 'ready', blockedIssue: true, blockedExternal: true })).toEqual({ left: true, right: true, clock: false })
    expect(showsSign({ state: 'ready', ...f, blockedExternal: true, dated: true })).toEqual({ left: false, right: true, clock: true })
    expect(showsSign({ state: 'ready', ...f })).toEqual({ left: false, right: false, clock: false })
  })
})

describe('matchesHighlight with a search term', () => {
  const issue = { state: 'ready' as const, blockedIssue: false, blockedExternal: false }
  const doc: SearchDoc = { repo: 'o/r', number: 7, title: 'Fix the login', milestone: null, labels: [] }
  const hit = { q: parseQuery('login'), doc }
  const miss = { q: parseQuery('zzz'), doc }

  it('stays lit on a term hit without a legend choice', () => {
    expect(matchesHighlight(null, issue, hit)).toBe(true)
    expect(matchesHighlight(undefined, issue, miss)).toBe(false)
  })

  it('needs the legend choice too when a term is set', () => {
    expect(matchesHighlight('ready', issue, hit)).toBe(true)
    expect(matchesHighlight('active', issue, hit)).toBe(false)
    expect(matchesHighlight('ready', issue, miss)).toBe(false)
  })

  it('ignores an empty term', () => {
    const none = { q: parseQuery('   '), doc }
    expect(matchesHighlight(null, issue, none)).toBe(true)
    expect(matchesHighlight('active', issue, none)).toBe(false)
  })
})
