import { QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, render, renderHook, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import App from '@/App'
import { newQueryClient } from './queries'
import { initialRepo, useRepoFilter } from './repoFilter'

beforeEach(() => {
  localStorage.clear()
})
afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  localStorage.clear()
})

describe('the Repos filter with more than five repos', () => {
  // Production change that turns it red: a Repos dropdown that does not name the repos.
  it('the Inbox names the selected repos', async () => {
    localStorage.setItem('lighthouse.repos', JSON.stringify({ hidden: ['a/r1', 'a/r3', 'a/r4', 'a/r6'] }))
    const sources = [1, 2, 3, 4, 5, 6].map((n) => ({ slug: `a/r${n}`, state: 'ready', refreshing: false }))
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((url: string) =>
        url.startsWith('/api/inbox?')
          ? Promise.resolve(new Response(JSON.stringify({ needs_action: [], needs_session: [], sources }), { status: 200, headers: { 'Content-Type': 'application/json' } }))
          : new Promise<Response>(() => {}),
      ),
    )
    const client = newQueryClient()
    render(
      <QueryClientProvider client={client}>
        <App />
      </QueryClientProvider>,
    )
    expect(await screen.findByRole('button', { name: 'Repos 2 of 6: a/r2, a/r5' })).toBeTruthy()
    client.clear()
  })
})

describe('useRepoFilter', () => {
  it('a change reaches every mounted reader at once', () => {
    const one = renderHook(useRepoFilter)
    const two = renderHook(useRepoFilter)
    act(() => one.result.current.toggle('a/x'))
    expect(two.result.current.hidden).toEqual(['a/x'])
  })

  it('follows a change made in another browser tab', () => {
    const view = renderHook(useRepoFilter)
    act(() => {
      localStorage.setItem('lighthouse.repos', JSON.stringify({ hidden: ['a/y'] }))
      window.dispatchEvent(new StorageEvent('storage', { key: 'lighthouse.repos' }))
    })
    expect(view.result.current.hidden).toEqual(['a/y'])
  })

  it('starts from the earlier choice of the Inbox until the first change', () => {
    localStorage.setItem('lighthouse.inbox', JSON.stringify({ hidden: ['a/x'] }))
    const view = renderHook(useRepoFilter)
    expect(view.result.current.hidden).toEqual(['a/x'])
    act(() => view.result.current.toggle('a/x'))
    expect(view.result.current.hidden).toEqual([])
  })

  it('setAll keeps the choice of a repo outside the list', () => {
    localStorage.setItem('lighthouse.repos', JSON.stringify({ hidden: ['gone/z'] }))
    const view = renderHook(useRepoFilter)
    act(() => view.result.current.setAll(['a/x', 'a/y'], false))
    expect(view.result.current.hidden).toEqual(['a/x', 'a/y', 'gone/z'])
    act(() => view.result.current.setAll(['a/x', 'a/y'], true))
    expect(view.result.current.hidden).toEqual(['gone/z'])
  })

  it.each(['{nope', 'null', '{"hidden":"a/x"}', '{"hidden":[1]}'])('reads %s as every repo on', (raw) => {
    localStorage.setItem('lighthouse.repos', raw)
    expect(renderHook(useRepoFilter).result.current.hidden).toEqual([])
  })

  it('still filters this page when localStorage refuses the write', () => {
    const refuse = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('blocked')
    })
    const view = renderHook(useRepoFilter)
    act(() => view.result.current.toggle('a/x'))
    expect(view.result.current.hidden).toEqual(['a/x'])
    // The next write that lands ends the fallback, so it does not leak into another test.
    refuse.mockRestore()
    act(() => view.result.current.toggle('a/x'))
    expect(view.result.current.hidden).toEqual([])
  })
})

describe('initialRepo', () => {
  it.each([
    [['a/x', 'a/y'], [], 'a/y', 'a/y'],
    [['a/x', 'a/y'], ['a/x'], '', 'a/y'],
    [['a/x', 'a/y'], [], 'gone/z', 'a/x'],
    [['a/x', 'a/y'], ['a/x', 'a/y'], '', 'a/x'],
    [[], [], 'a/x', ''],
  ])('of %j with %j hidden and %j chosen is %j', (slugs, hidden, chosen, want) => {
    expect(initialRepo(slugs, hidden, chosen)).toBe(want)
  })
})
