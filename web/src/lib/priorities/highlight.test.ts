import { describe, expect, it } from 'vitest'
import { matchesHighlight, showsCross } from './highlight'

describe('matchesHighlight', () => {
  it('keeps every issue lit without a choice', () => {
    expect(matchesHighlight(null, { state: 'ready', blocked: false })).toBe(true)
    expect(matchesHighlight(undefined, { state: 'done', blocked: false })).toBe(true)
  })

  it('matches a state on that state only, blocked or not', () => {
    expect(matchesHighlight('needs_action', { state: 'needs_action', blocked: false })).toBe(true)
    expect(matchesHighlight('needs_action', { state: 'needs_action', blocked: true })).toBe(true)
    expect(matchesHighlight('needs_action', { state: 'active', blocked: false })).toBe(false)
    expect(matchesHighlight('ready', { state: 'needs_session', blocked: true })).toBe(false)
  })

  it('matches blocked on the blockade, whatever the state', () => {
    expect(matchesHighlight('blocked', { state: 'ready', blocked: true })).toBe(true)
    expect(matchesHighlight('blocked', { state: 'needs_session', blocked: true })).toBe(true)
    expect(matchesHighlight('blocked', { state: 'ready', blocked: false })).toBe(false)
  })

  it('matches controller on the issues that lie with the controller', () => {
    expect(matchesHighlight('controller', { state: 'ready', blocked: false, controller: true })).toBe(true)
    expect(matchesHighlight('controller', { state: 'active', blocked: true, controller: true })).toBe(true)
    expect(matchesHighlight('controller', { state: 'ready', blocked: false, controller: false })).toBe(false)
    expect(matchesHighlight('controller', { state: 'ready', blocked: false })).toBe(false)
  })

  it('matches dated on a dated blockade only', () => {
    expect(matchesHighlight('dated', { state: 'ready', blocked: true, dated: true })).toBe(true)
    expect(matchesHighlight('dated', { state: 'ready', blocked: true, dated: false })).toBe(false)
    expect(matchesHighlight('dated', { state: 'ready', blocked: true })).toBe(false)
  })

  it('has no cross on needs action: that step can be taken now', () => {
    expect(showsCross({ state: 'needs_action', blocked: true })).toBe(false)
    expect(showsCross({ state: 'needs_session', blocked: true })).toBe(true)
    expect(matchesHighlight('blocked', { state: 'needs_action', blocked: true })).toBe(false)
  })
})
