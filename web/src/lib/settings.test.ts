// Class: pure-logic. At risk: a fraction or empty text sent as an int, a bool sent as text, and
// an editor that starts from the active value while a proposal stands beside it.
import { describe, expect, it } from 'vitest'
import { settingRow } from '@/test/settings'
import { editText, formatValue, parseValue } from './settings'

describe('settings helpers', () => {
  it.each([
    ['int', '3', 3],
    ['int', '3.5', undefined],
    ['int', '', undefined],
    ['float', '0.5', 0.5],
    ['float', 'x', undefined],
    ['bool', 'false', false],
    ['bool', 'true', true],
    ['str', '42', '42'],
  ])('parseValue(%s, %j) is %j', (kind, text, want) => {
    expect(parseValue(kind, text)).toBe(want)
  })

  it('the editor starts from the proposal when there is one', () => {
    expect(editText(settingRow({ layer: 'stand', key: 'k', active: 'log', proposed: 'on', state: 'local' }))).toBe('on')
    expect(editText(settingRow({ layer: 'stand', key: 'k', active: 2, state: 'active' }))).toBe('2')
    expect(editText(settingRow({ layer: 'stand', key: 'k', proposed: null, state: 'local' }))).toBe('')
  })

  it('formats a value bare when it is text and as JSON otherwise', () => {
    expect(formatValue('standard')).toBe('standard')
    expect(formatValue(['main'])).toBe('["main"]')
    expect(formatValue(null)).toBe('not set')
  })
})
