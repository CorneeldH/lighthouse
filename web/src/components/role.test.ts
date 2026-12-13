import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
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

// Tailwind generates CSS only for class names that stand whole in the scanned source. A class
// built at runtime renders unstyled, and jsdom cannot see that, so the source is checked.
describe('roleClass and the Tailwind scanner', () => {
  const source = readFileSync(join(dirname(fileURLToPath(import.meta.url)), 'role.ts'), 'utf8')
  const roles: Role[] = ['act', 'think', 'done', 'wait', 'error', 'neutral']

  it.each(roles)('writes every class of %s out in full in role.ts', (role) => {
    for (const cls of roleClass(role).split(' ')) expect(source).toMatch(new RegExp(`['\\s]${cls}['\\s]`))
  })
})
