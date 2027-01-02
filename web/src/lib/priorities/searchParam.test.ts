import { act, renderHook } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Repo } from '@/api/lighthouse'
import { forgeSearchLinks, usePq } from './searchParam'

const at = (url: string) => history.replaceState(null, '', url)
const url = () => `${window.location.pathname}${window.location.search}${window.location.hash}`

afterEach(() => {
  at('/')
  vi.restoreAllMocks()
})

describe('usePq', () => {
  it('starts from pq in the address', () => {
    at('/?pq=abc&x=1#h')
    const { result } = renderHook(() => usePq())
    expect(result.current[0]).toBe('abc')
  })

  it('starts empty without pq', () => {
    at('/?x=1')
    const { result } = renderHook(() => usePq())
    expect(result.current[0]).toBe('')
  })

  it('writes the term into the address and keeps the other parameters and the hash', () => {
    at('/?pq=abc&x=1#h')
    const { result } = renderHook(() => usePq())
    act(() => result.current[1]('a&b c'))
    expect(result.current[0]).toBe('a&b c')
    expect(url()).toBe('/?pq=a%26b+c&x=1#h')
  })

  it('drops pq from the address when the term is cleared', () => {
    at('/?x=1&pq=abc#h')
    const { result } = renderHook(() => usePq())
    act(() => result.current[1](''))
    expect(result.current[0]).toBe('')
    expect(url()).toBe('/?x=1#h')
  })

  it('leaves no bare question mark when pq was the only parameter', () => {
    at('/?pq=abc#h')
    const { result } = renderHook(() => usePq())
    act(() => result.current[1](''))
    expect(url()).toBe('/#h')
  })

  it('never touches localStorage', () => {
    const set = vi.spyOn(Storage.prototype, 'setItem')
    const get = vi.spyOn(Storage.prototype, 'getItem')
    at('/?pq=abc')
    const { result } = renderHook(() => usePq())
    act(() => result.current[1]('xyz'))
    expect(set).not.toHaveBeenCalled()
    expect(get).not.toHaveBeenCalled()
  })
})

describe('forgeSearchLinks', () => {
  const repo = (slug: string, search_url: string): Repo => ({ slug, search_url, issues: [], milestones: [] })
  const repos = [repo('a/x', 'https://f/a/x/issues?q={q}'), repo('a/y', ''), repo('b/z', 'https://f/b/z/-/issues?search={q}')]

  it('gives one link per selected repo with a search_url, with the encoded and trimmed term', () => {
    expect(forgeSearchLinks(repos, new Set(['a/x', 'a/y']), ' a&b c ')).toEqual([
      { label: 'a/x', href: 'https://f/a/x/issues?q=a%26b%20c' },
    ])
  })

  it('leaves out repos that are not selected', () => {
    expect(forgeSearchLinks(repos, new Set(['b/z']), '50%').map((l) => l.href)).toEqual(['https://f/b/z/-/issues?search=50%25'])
  })
})
