import { QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Validation } from '@/api/lighthouse'
import type { TelemetryFilter } from '@/lib/api'
import { newQueryClient } from '@/lib/queries'
import { ComponentsView } from './ComponentsView'

const clients: ReturnType<typeof newQueryClient>[] = []

afterEach(() => {
  cleanup()
  clients.splice(0).forEach((c) => c.clear())
  vi.unstubAllGlobals()
})

function Host() {
  const [filter, setFilter] = useState<TelemetryFilter>({})
  return <ComponentsView filter={filter} onFilterChange={setFilter} />
}

describe('ComponentsView', () => {
  it('keeps the FilterBar mounted while the data of a new filter loads', async () => {
    const options = { areas: null, harnesses: null, models: null, pr_sizes: null, repos: null, routes: ['1', '2'], sizes: null }
    const body = JSON.stringify({ blocks: [], options })
    let release: () => void = () => {}
    const gate = new Promise<void>((r) => {
      release = r
    })
    const fetchMock = vi.fn().mockImplementation((url: string) => {
      const respond = () => new Response(body, { status: 200, headers: { 'Content-Type': 'application/json' } })
      return String(url).includes('route=2') ? gate.then(respond) : Promise.resolve(respond())
    })
    vi.stubGlobal('fetch', fetchMock)
    const client = newQueryClient()
    clients.push(client)
    render(
      <QueryClientProvider client={client}>
        <Host />
      </QueryClientProvider>,
    )
    const select = await screen.findByLabelText('Route')
    fireEvent.change(select, { target: { value: '2' } })
    await waitFor(() => expect(fetchMock.mock.calls.some((c) => String(c[0]).includes('route=2'))).toBe(true))
    expect(screen.getByLabelText('Route')).toBe(select)
    release()
    await waitFor(() => expect(screen.queryByText('Loading…')).toBeNull())
    expect(screen.getByLabelText('Route')).toBe(select)
  })
})

const options = { areas: null, harnesses: null, models: null, pr_sizes: null, repos: null, routes: null, sizes: null }

function renderWithValidation(validation: Validation[] | null) {
  const body = JSON.stringify({ blocks: [], options, validation })
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(body, { status: 200, headers: { 'Content-Type': 'application/json' } })))
  const client = newQueryClient()
  clients.push(client)
  render(
    <QueryClientProvider client={client}>
      <Host />
    </QueryClientProvider>,
  )
}

describe('ComponentsView Recovered validation', () => {
  it('shows per repo the kappa with two decimals and the date, or niet gevalideerd without a kappa', async () => {
    renderWithValidation([
      { repo: 'acme/rocket', kappa: 0.6789, date: '2026-04-04', labeled: 40, total: 40 },
      // A partly labelled sample has a date but no kappa: not validated.
      { repo: 'acme/anvil', kappa: null, date: '2026-04-01', labeled: 1, total: 40 },
    ])
    expect(await screen.findByText('Recovered (acme/rocket): κ 0.68, 2026-04-04')).toBeTruthy()
    expect(screen.getByText('Recovered (acme/anvil): niet gevalideerd')).toBeTruthy()
    expect(screen.queryByText('Recovered: niet gevalideerd')).toBeNull()
  })

  it('shows a kappa of zero as a measured kappa', async () => {
    renderWithValidation([{ repo: 'acme/rocket', kappa: 0, date: '2026-04-04', labeled: 40, total: 40 }])
    expect(await screen.findByText('Recovered (acme/rocket): κ 0.00, 2026-04-04')).toBeTruthy()
  })

  it('says niet gevalideerd when there is no validation entry', async () => {
    renderWithValidation([])
    expect(await screen.findByText('Recovered: niet gevalideerd')).toBeTruthy()
  })
})
