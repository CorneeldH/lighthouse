import { describe, expect, it } from 'vitest'
import type { SourceStatus } from '@/api/lighthouse'
import { sourcePollInterval } from './sourcePoll'

const src = (slug: string, state: SourceStatus['state'], refreshing = false): SourceStatus => ({ slug, state, refreshing })
const NORMAL = 60_000

describe('sourcePollInterval', () => {
  it('polls fast while a requested repo loads or refreshes', () => {
    expect(sourcePollInterval([src('a/x', 'loading')], new Set(['a/x']), NORMAL)).toBe(2000)
    expect(sourcePollInterval([src('a/x', 'ready', true)], new Set(['a/x']), NORMAL)).toBe(2000)
  })

  it('polls every 15 s when only failed repos remain', () => {
    expect(sourcePollInterval([src('a/x', 'failed'), src('a/y', 'ready')], new Set(['a/x', 'a/y']), NORMAL)).toBe(15000)
  })

  it('loading wins over failed', () => {
    expect(sourcePollInterval([src('a/x', 'failed'), src('a/y', 'loading')], new Set(['a/x', 'a/y']), NORMAL)).toBe(2000)
  })

  it('uses the normal interval when everything is ready or off', () => {
    expect(sourcePollInterval([src('a/x', 'ready'), src('a/y', 'off')], new Set(['a/x', 'a/y']), NORMAL)).toBe(NORMAL)
    expect(sourcePollInterval([], new Set(), NORMAL)).toBe(NORMAL)
  })

  it('does not count a repo that is not requested', () => {
    expect(sourcePollInterval([src('a/x', 'ready'), src('a/y', 'loading'), src('a/z', 'failed')], new Set(['a/x']), NORMAL)).toBe(NORMAL)
  })
})
