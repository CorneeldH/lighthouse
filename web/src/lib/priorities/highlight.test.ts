import { describe, expect, it } from 'vitest'
import { matchesHighlight } from './highlight'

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
})
