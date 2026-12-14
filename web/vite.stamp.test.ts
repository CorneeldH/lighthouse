import { describe, expect, it } from 'vitest'
import { buildStamp, shouldStamp } from './vite.stamp.ts'

// A fake git: maps the argv of a call to its output; every call but the first must pass -C <root>.
function fakeRun(status: string, root = '/repo') {
  return (args: string[]): string => {
    const cmd = args.join(' ')
    if (cmd === 'rev-parse --show-toplevel') return `${root}\n`
    if (cmd === `-C ${root} log -1 --format=%H -- web/`) return 'aaa111\n'
    if (cmd === `-C ${root} rev-parse HEAD`) return 'bbb222\n'
    if (cmd === `-C ${root} status --porcelain -- web/`) return status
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

  it('passes a root with spaces as one argument', () => {
    expect(buildStamp(fakeRun('', '/my repo')).root).toBe('/my repo')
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

  it('still stamps when CI is empty, 0 or false', () => {
    expect(shouldStamp({ CI: '' })).toBe(true)
    expect(shouldStamp({ CI: '0' })).toBe(true)
    expect(shouldStamp({ CI: 'false' })).toBe(true)
  })
})
