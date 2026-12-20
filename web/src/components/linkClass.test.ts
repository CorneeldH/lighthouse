import { describe, expect, it } from 'vitest'
import { HUMAN_TURN_CLASS, LINK_CLASS } from './linkClass'

describe('link classes', () => {
  it('underlines a text link in the link colour and thickens it on hover', () => {
    for (const c of ['underline', 'text-link', 'underline-offset-2', 'decoration-1', 'hover:decoration-2']) {
      expect(LINK_CLASS.split(' ')).toContain(c)
    }
  })

  it('marks a human turn in the act colour, thicker on hover than at rest', () => {
    for (const c of ['underline', 'decoration-2', 'decoration-act-mark', 'hover:decoration-[3px]']) {
      expect(HUMAN_TURN_CLASS.split(' ')).toContain(c)
    }
    expect(HUMAN_TURN_CLASS).toContain('underline underline-offset-2 decoration-2')
  })
})
