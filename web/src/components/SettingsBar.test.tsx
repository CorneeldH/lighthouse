// Class: pure-logic (the render of get-settings across the repos). At risk: a bar for a round
// that already has a PR, a bar that hides a repo, a repo that is unavailable but still asked,
// and a bar without the way to Steer.
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { newQueryClient } from '@/lib/queries'
import { branch, settings, stubSettingsFetch } from '@/test/settings'
import { SettingsBar } from './SettingsBar'

let client: QueryClient | undefined

afterEach(() => {
  cleanup()
  client?.clear()
  client = undefined
  vi.unstubAllGlobals()
})

const REPOS = {
  repos: [
    { repo: 'o/a', available: true, reason: '' },
    { repo: 'o/b', available: true, reason: '' },
    { repo: 'o/c', available: false, reason: 'no checkout' },
  ],
}

function show(get: (repo: string) => unknown) {
  const fetchMock = stubSettingsFetch({ repos: REPOS, get })
  client = newQueryClient()
  render(
    <QueryClientProvider client={client}>
      <SettingsBar />
    </QueryClientProvider>,
  )
  return fetchMock
}

const ROUND = branch({ exists: true, name: 'settings/serve-x', ahead: 1 })

describe('SettingsBar', () => {
  it('names each repo with a round without PR and links to Steer', async () => {
    const fetchMock = show((repo) => settings({ repo, branch: repo === 'o/a' ? ROUND : branch() }))
    const bar = await screen.findByRole('status', { name: 'Settings not in a PR' })
    expect(bar.textContent).toContain('o/a: 1 change not in a PR')
    expect(bar.textContent).not.toContain('o/b')
    expect(screen.getByRole('link', { name: 'Open Steer' }).getAttribute('href')).toBe('#steer')
    const asked = fetchMock.mock.calls.map(([u]) => String(u))
    expect(asked).toContain('/api/settings?repo=o%2Fb')
    expect(asked).not.toContain('/api/settings?repo=o%2Fc')
  })

  it.each(['MERGED', 'CLOSED'])('shows nothing when the PR of the round is %s', async (state) => {
    const fetchMock = show((repo) => settings({ repo, branch: { ...ROUND, pr: { number: 7, state, url: 'u' } } }))
    await waitFor(() => expect(fetchMock.mock.calls.filter(([u]) => String(u).startsWith('/api/settings')).length).toBe(2))
    expect(screen.queryByRole('status', { name: 'Settings not in a PR' })).toBeNull()
  })

  it('shows nothing when the round has a PR', async () => {
    const fetchMock = show((repo) => settings({ repo, branch: { ...ROUND, pr: { number: 7, state: 'OPEN', url: 'u' } } }))
    await waitFor(() => expect(fetchMock.mock.calls.filter(([u]) => String(u).startsWith('/api/settings')).length).toBe(2))
    expect(screen.queryByRole('status', { name: 'Settings not in a PR' })).toBeNull()
  })
})
