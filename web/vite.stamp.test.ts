import { describe, expect, it } from 'vitest'
import { buildStamp, shouldStamp } from './vite.stamp.ts'

// A fake git: maps a command (after "git -C <root> ") to its output.
function fakeRun(status: string) {
  return (cmd: string): string => {
    if (cmd === 'git rev-parse --show-toplevel') return '/repo\n'
    if (cmd === 'git -C /repo log -1 --format=%H -- web/') return 'aaa111\n'
    if (cmd === 'git -C /repo rev-parse HEAD') return 'bbb222\n'
    if (cmd === 'git -C /repo status --porcelain -- web/') return status
    throw new Error(`unexpected: ${cmd}`)
  }
}

describe('buildStamp', () => {
  it('is clean when git status is empty', () => {
    expect(buildStamp(fakeRun(''))).toEqual({
      webCommit: 'aaa111',
      head: 'bbb222',
      root: '/repo',
      dirty: false,
    })
  })

  it('is dirty when git status lists changes', () => {
    expect(buildStamp(fakeRun(' M web/src/App.tsx\n')).dirty).toBe(true)
  })

  it('records an empty stamp that is dirty when git fails', () => {
    const run = (): string => {
      throw new Error('not a git repository')
    }
    expect(buildStamp(run)).toEqual({ webCommit: '', head: '', root: '', dirty: true })
  })
})

describe('shouldStamp', () => {
  it('stamps outside CI', () => {
    expect(shouldStamp({})).toBe(true)
  })

  it('does not stamp when CI is set', () => {
    expect(shouldStamp({ CI: 'true' })).toBe(false)
    expect(shouldStamp({ CI: '1' })).toBe(false)
  })
})
