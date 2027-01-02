// Class: pure-logic (markdown of a direction point as plain text). At risk: the text on screen.
import { describe, expect, it } from 'vitest'
import { plainText } from './plainText'

describe('plainText', () => {
  it.each([
    ['a link', 'zie [M1](https://github.com/x/y/milestone/2).', 'zie M1.'],
    ['inline code', 'naast `lighthouse.db`', 'naast lighthouse.db'],
    ['bold', '- **intent**: weten', '- intent: weten'],
    ['italic', '*Kolom: taste* en _nooit_ dat', 'Kolom: taste en nooit dat'],
    ['nested', '**[`M1`](u) *nu***', 'M1 nu'],
    ['markers that are not emphasis', 'SELECT * FROM needs_action_table', 'SELECT * FROM needs_action_table'],
    ['markers inside code', '`a_*b*_c`', 'a_*b*_c'],
  ])('%s', (_name, md, want) => {
    expect(plainText(md)).toBe(want)
  })
})
