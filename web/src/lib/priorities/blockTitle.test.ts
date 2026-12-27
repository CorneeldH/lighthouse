import { describe, expect, it } from 'vitest'
import { blockTitle } from './blockTitle'

describe('blockTitle', () => {
  it('names the state after the title', () => {
    expect(blockTitle('7 Fix it', { state: 'ready', waits: null })).toBe('7 Fix it · to do')
  })
  it('names what the issue waits on', () => {
    expect(blockTitle('7 Fix it', { state: 'needs_session', waits: 'waits on 5' })).toBe('7 Fix it · needs session · waits on 5')
  })
  it('names the controller between the state and the wait', () => {
    expect(blockTitle('345 Fix', { state: 'ready', waits: 'waits on 401', controller: true })).toBe('345 Fix · to do · controller · waits on 401')
    expect(blockTitle('345 Fix', { state: 'active', waits: null, controller: true })).toBe('345 Fix · active · controller')
  })
  it('claims no state for an issue outside the view', () => {
    expect(blockTitle('9 ', { state: 'ready', waits: null, external: true })).toBe('9')
  })
})
