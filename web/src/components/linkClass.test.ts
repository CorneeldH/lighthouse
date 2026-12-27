import { describe, expect, it } from 'vitest'
import { LINK_CLASS } from './linkClass'

describe('link classes', () => {
  it('underlines a text link in the link colour and thickens it on hover', () => {
    for (const c of ['underline', 'text-link', 'underline-offset-2', 'decoration-1', 'hover:decoration-2']) {
      expect(LINK_CLASS.split(' ')).toContain(c)
    }
  })
})
