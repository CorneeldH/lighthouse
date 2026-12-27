import { QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, fireEvent, render, renderHook, screen, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import App from '@/App'
import { newQueryClient } from './queries'
import { useRepoFilter } from './repoFilter'

beforeEach(() => {
  localStorage.clear()
  // jsdom has no ResizeObserver; the milestone bar measures itself with one.
  vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} })
})
afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  localStorage.clear()
  window.location.hash = ''
})

describe('the Repos filter across the tabs', () => {
  const reply = (body: unknown) =>
    Promise.resolve(new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } }))
  const sources = ['a/x', 'a/y'].map((slug) => ({ slug, state: 'ready', refreshing: false }))
  const chip = async (name: string) => within(await screen.findByRole('group', { name: 'Repos' })).getByRole('button', { name })
  const goTo = (tab: string) =>
    act(() => {
      window.location.hash = `#${tab}`
      window.dispatchEvent(new HashChangeEvent('hashchange'))
    })

  // Production change that turns it red: a tab that keeps its own choice.
  it.each([
    ['inbox', 'priorities'],
    ['priorities', 'inbox'],
  ])('a repo switched off on %s is off on %s, and on again on the way back', async (first, second) => {
    const fetch = vi.fn().mockImplementation((url: string) => {
      if (url.startsWith('/api/priorities')) return reply({ repos: [], runs: [], sources })
      if (url.startsWith('/api/inbox')) return reply({ needs_action: [], needs_session: [], sources })
      return new Promise<Response>(() => {})
    })
    vi.stubGlobal('fetch', fetch)
    window.location.hash = `#${first}`
    const client = newQueryClient()
    render(
      <QueryClientProvider client={client}>
        <App />
      </QueryClientProvider>,
    )
    fireEvent.click(await chip('a/x'))
    goTo(second)
    await screen.findByRole('region', { name: second === 'inbox' ? 'Inbox' : 'Priorities' })
    expect((await chip('a/x')).getAttribute('aria-pressed')).toBe('false')
    expect((await chip('a/y')).getAttribute('aria-pressed')).toBe('true')
    expect(fetch.mock.calls.map((c) => c[0])).toContain(`/api/${second}?hidden=a%2Fx`)
    fireEvent.click(await chip('a/x'))
    goTo(first)
    await screen.findByRole('region', { name: first === 'inbox' ? 'Inbox' : 'Priorities' })
    expect((await chip('a/x')).getAttribute('aria-pressed')).toBe('true')
    client.clear()
  })
})

describe('the Repos filter with more than five repos', () => {
  // Production change that turns it red: a tab whose Repos dropdown does not name the repos.
  it.each(['inbox', 'priorities'])('%s names the selected repos', async (tab) => {
    localStorage.setItem('lighthouse.repos', JSON.stringify({ hidden: ['a/r1', 'a/r3', 'a/r4', 'a/r6'] }))
    const sources = [1, 2, 3, 4, 5, 6].map((n) => ({ slug: `a/r${n}`, state: 'ready', refreshing: false }))
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((url: string) =>
        /^\/api\/(inbox|priorities)\?/.test(url)
          ? Promise.resolve(new Response(JSON.stringify({ repos: [], runs: [], needs_action: [], needs_session: [], sources }), { status: 200, headers: { 'Content-Type': 'application/json' } }))
          : new Promise<Response>(() => {}),
      ),
    )
    window.location.hash = `#${tab}`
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
