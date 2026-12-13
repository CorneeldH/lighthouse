import { describe, expect, it } from 'vitest'
import { type Role, roleClass } from './role'

const MEANINGS: Exclude<Role, 'neutral'>[] = ['act', 'think', 'done', 'wait', 'error']

describe('roleClass', () => {
  it.each(MEANINGS)('gives %s its container pair', (role) => {
    expect(roleClass(role)).toBe(`bg-${role}-container text-on-${role}-container`)
  })

  it('gives neutral the surface pair', () => {
    expect(roleClass('neutral')).toBe('bg-surface-container-high text-on-surface-variant')
  })
})
