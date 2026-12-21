// Class: pure-logic (the render of get-settings and the form state around one edit). At risk: a
// proposed value that replaces the active one instead of standing beside it, a list or table
// row that offers an edit, a token path shown on a row that is not a path, Make PR enabled
// while the pack differs, a hidden reason of an unavailable repo, a dirty field lost on a tab
// switch, a host.toml save that does not mention the restart, Make PR offered on a merged or
// closed PR (the server refuses it), a Discard that ignores the confirmation, and a dirty edit
// replaced by Edit on another row without asking.
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Settings } from '@/api/lighthouse'
import { Tabs, useHashTab } from '@/components/Tabs'
import { newQueryClient } from '@/lib/queries'
import { branch, HOST_ROWS, json, LIST_CLI, NO_CHECKOUT, PACK_REASON, settings, stubSettingsFetch } from '@/test/settings'
import { expectErrorState } from '@/test/emptyError'
import { SettingsPanel } from './SettingsPanel'

const DISCARD_URL = '/api/settings/discard'

let client: QueryClient | undefined

afterEach(() => {
  cleanup()
  client?.clear()
  client = undefined
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  window.location.hash = ''
})

function TabHarness() {
  const [tab, setTab] = useHashTab()
  return <Tabs active={tab} onChange={setTab} />
}

function mount(withTabs = false) {
  client = newQueryClient()
  return render(
    <QueryClientProvider client={client}>
      {withTabs && <TabHarness />}
      <SettingsPanel repo="o/a" />
    </QueryClientProvider>,
  )
}

function show(opts: Parameters<typeof stubSettingsFetch>[0] = {}, withTabs = false) {
  const fetchMock = stubSettingsFetch(opts)
  mount(withTabs)
  return { fetchMock }
}

async function rowOf(key: string): Promise<HTMLElement> {
  const header = await screen.findByRole('rowheader', { name: key })
  return header.closest('tbody') as HTMLElement
}

function only(s: Settings) {
  return { get: () => s }
}

describe('SettingsPanel', () => {
  it('drie lagen met toestand', async () => {
    show()
    for (const name of ['Layer: lighthouse.toml', 'Layer: component stand', 'Layer: host.toml (this machine)']) {
      expect(await screen.findByRole('table', { name })).toBeTruthy()
    }
    const level = await rowOf('level')
    expect(level.textContent).toContain('standard')
    expect(level.textContent).toMatch(/on the branch.*strict/)
    expect((await rowOf('components.md-link-check')).textContent).toMatch(/log.*PR open.*on/)
    expect((await rowOf('components.labels')).textContent).toMatch(/off.*merged.*on/)
    expect((await rowOf('controller.spec_review')).textContent).not.toMatch(/on the branch|PR open|merged/)
  })

  it('list row shows Not editable here and the command with copy button', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('navigator', { ...navigator, clipboard: { writeText } })
    show()
    const tr = await rowOf('worktree_audit.protected_refs')
    expect(tr.textContent).toContain('Not editable here')
    expect(within(tr).getByText(LIST_CLI)).toBeTruthy()
    expect(within(tr).queryByRole('button', { name: /edit/i })).toBeNull()
    fireEvent.click(within(tr).getByRole('button', { name: 'Copy command' }))
    expect(writeText).toHaveBeenCalledWith(LIST_CLI)
    expect(await within(tr).findByText('Copied')).toBeTruthy()
  })

  it('schedule row shows Edit lighthouse.toml in a PR', async () => {
    show()
    const tr = await rowOf('schedule')
    expect(tr.textContent).toContain('Edit lighthouse.toml in a PR')
    expect(within(tr).queryAllByRole('button')).toHaveLength(0)
  })

  it('forbidden host key shows reason and path only for token_file', async () => {
    show()
    const url = await rowOf('hub.url')
    expect(url.textContent).toContain('Not editable in the UI: receives a token')
    expect(url.textContent).not.toContain('path only')
    expect(within(url).queryAllByRole('button')).toHaveLength(0)
    const token = await rowOf('hub.token_file')
    expect(token.textContent).toContain('~/.config/lighthouse/hub.token')
    expect(token.textContent).toContain('path only')
  })

  it('Make PR disabled with the pack reason', async () => {
    show(only(settings({ branch: branch({ exists: true, name: 'settings/serve-x', ahead: 1, pack_ok: false, pack_reason: PACK_REASON }) })))
    const make = await screen.findByRole('button', { name: 'Make PR' })
    expect((make as HTMLButtonElement).disabled).toBe(true)
    expect(screen.getByText(PACK_REASON, { exact: false })).toBeTruthy()
    expect(screen.getByText('1 change not in a PR')).toBeTruthy()
    const level = within(await rowOf('level')).getByRole('button', { name: 'Edit level' }) as HTMLButtonElement
    expect(level.disabled).toBe(true)
    const slots = within(await rowOf('dispatch.slots')).getByRole('button', { name: 'Edit dispatch.slots' }) as HTMLButtonElement
    expect(slots.disabled).toBe(false)
  })

  it('Make PR enabled without a pack reason, and it posts the repo', async () => {
    const { fetchMock } = show({ ...only(settings({ branch: branch({ exists: true, ahead: 1 }) })), post: () => json({ number: 7, state: 'OPEN', url: 'u' }) })
    const make = (await screen.findByRole('button', { name: 'Make PR' })) as HTMLButtonElement
    expect(make.disabled).toBe(false)
    fireEvent.click(make)
    await waitFor(() => expect(fetchMock.mock.calls.some(([u]) => String(u) === '/api/settings/pr')).toBe(true))
    const call = fetchMock.mock.calls.find(([u]) => String(u) === '/api/settings/pr')
    expect(JSON.parse(String(call?.[1]?.body))).toEqual({ repo: 'o/a' })
  })

  it('an open PR is a link in the heading and hides Make PR', async () => {
    show(only(settings({ branch: branch({ exists: true, ahead: 1, pr: { number: 1102, state: 'OPEN', url: 'https://example.test/pr/1102' } }) })))
    const link = await screen.findByRole('link', { name: /PR #1102 open/ })
    expect(link.getAttribute('href')).toBe('https://example.test/pr/1102')
    expect(screen.queryByRole('button', { name: 'Make PR' })).toBeNull()
  })

  it.each(['MERGED', 'CLOSED'])('a %s PR hides Make PR, keeps Discard and says a change starts a new round', async (state) => {
    show(only(settings({ branch: branch({ exists: true, name: 'settings/serve-x', pr: { number: 9, state, url: '' } }) })))
    expect(await screen.findByRole('button', { name: 'Discard' })).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Make PR' })).toBeNull()
    expect(screen.getByText(`PR #9 is ${state.toLowerCase()}: a change starts a new round.`)).toBeTruthy()
  })

  it('Discard refused in the confirmation posts nothing', async () => {
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
    const { fetchMock } = show(only(settings({ branch: branch({ exists: true, name: 'settings/serve-x', ahead: 1 }) })))
    fireEvent.click(await screen.findByRole('button', { name: 'Discard' }))
    expect(confirm).toHaveBeenCalledWith('Discard the settings branch settings/serve-x with 1 change?')
    expect(fetchMock.mock.calls.some(([u]) => String(u) === DISCARD_URL)).toBe(false)
  })

  it('Discard accepted posts the repo and a 204 shows no error', async () => {
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    const { fetchMock } = show({ ...only(settings({ branch: branch({ exists: true, name: 'settings/serve-x', ahead: 1 }) })), post: () => new Response(null, { status: 204 }) })
    fireEvent.click(await screen.findByRole('button', { name: 'Discard' }))
    await waitFor(() => expect(fetchMock.mock.calls.some(([u]) => String(u) === DISCARD_URL)).toBe(true))
    const call = fetchMock.mock.calls.find(([u]) => String(u) === DISCARD_URL)
    expect(JSON.parse(String(call?.[1]?.body))).toEqual({ repo: 'o/a' })
    await waitFor(() => expect((screen.getByRole('button', { name: 'Discard' }) as HTMLButtonElement).disabled).toBe(false))
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('unavailable repo shows reason', async () => {
    show(only(settings({ available: false, reason: NO_CHECKOUT, rows: HOST_ROWS })))
    expect(await screen.findByText(NO_CHECKOUT)).toBeTruthy()
    expect(screen.getByRole('table', { name: 'Layer: host.toml (this machine)' })).toBeTruthy()
    expect(screen.queryByRole('table', { name: 'Layer: lighthouse.toml' })).toBeNull()
  })

  it('dirty field plus tab switch asks confirmation', async () => {
    window.location.hash = '#steer'
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
    show({}, true)
    const tr = await rowOf('dispatch.slots')
    fireEvent.click(within(tr).getByRole('button', { name: 'Edit dispatch.slots' }))
    fireEvent.change(within(tr).getByRole('spinbutton', { name: 'dispatch.slots' }), { target: { value: '3' } })
    fireEvent.click(screen.getByRole('tab', { name: 'Telemetry' }))
    expect(confirm).toHaveBeenCalled()
    expect(screen.getByRole('tab', { name: 'Steer' }).getAttribute('aria-selected')).toBe('true')
    confirm.mockReturnValue(true)
    fireEvent.click(screen.getByRole('tab', { name: 'Telemetry' }))
    expect(screen.getByRole('tab', { name: 'Telemetry' }).getAttribute('aria-selected')).toBe('true')
  })

  it('Edit on another row while one is dirty asks first, and a refusal keeps the edited value', async () => {
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
    show()
    const slots = await rowOf('dispatch.slots')
    fireEvent.click(within(slots).getByRole('button', { name: 'Edit dispatch.slots' }))
    fireEvent.change(within(slots).getByRole('spinbutton', { name: 'dispatch.slots' }), { target: { value: '3' } })
    const level = await rowOf('level')
    fireEvent.click(within(level).getByRole('button', { name: 'Edit level' }))
    expect(confirm).toHaveBeenCalledTimes(1)
    expect((within(slots).getByRole('spinbutton', { name: 'dispatch.slots' }) as HTMLInputElement).value).toBe('3')
    expect(within(level).queryByRole('combobox', { name: 'level' })).toBeNull()
    confirm.mockReturnValue(true)
    fireEvent.click(within(level).getByRole('button', { name: 'Edit level' }))
    expect(within(level).getByRole('combobox', { name: 'level' })).toBeTruthy()
    expect(within(slots).queryByRole('spinbutton', { name: 'dispatch.slots' })).toBeNull()
  })

  it('Edit on another row while one is open but unchanged does not ask', async () => {
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
    show()
    fireEvent.click(within(await rowOf('dispatch.slots')).getByRole('button', { name: 'Edit dispatch.slots' }))
    const level = await rowOf('level')
    fireEvent.click(within(level).getByRole('button', { name: 'Edit level' }))
    expect(confirm).not.toHaveBeenCalled()
    expect(within(level).getByRole('combobox', { name: 'level' })).toBeTruthy()
  })

  it('an open editor with the value unchanged is not dirty', async () => {
    window.location.hash = '#steer'
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
    show({}, true)
    fireEvent.click(within(await rowOf('dispatch.slots')).getByRole('button', { name: 'Edit dispatch.slots' }))
    fireEvent.click(screen.getByRole('tab', { name: 'Telemetry' }))
    expect(confirm).not.toHaveBeenCalled()
    expect(screen.getByRole('tab', { name: 'Telemetry' }).getAttribute('aria-selected')).toBe('true')
  })

  it('host.toml save says restart may be needed', async () => {
    const { fetchMock } = show()
    const tr = await rowOf('dispatch.slots')
    fireEvent.click(within(tr).getByRole('button', { name: 'Edit dispatch.slots' }))
    fireEvent.change(within(tr).getByRole('spinbutton', { name: 'dispatch.slots' }), { target: { value: '3' } })
    fireEvent.click(within(tr).getByRole('button', { name: 'Save' }))
    expect((await screen.findByRole('status', { name: 'Settings status' })).textContent).toMatch(/restart/)
    const call = fetchMock.mock.calls.find(([u, init]) => String(u) === '/api/settings' && init?.method === 'POST')
    expect(JSON.parse(String(call?.[1]?.body))).toEqual({ repo: 'o/a', layer: 'host.toml', key: 'dispatch.slots', value: 3 })
  })

  it('a repo save does not mention a restart', async () => {
    show()
    const tr = await rowOf('level')
    fireEvent.click(within(tr).getByRole('button', { name: 'Edit level' }))
    fireEvent.change(within(tr).getByRole('combobox', { name: 'level' }), { target: { value: 'light' } })
    fireEvent.click(within(tr).getByRole('button', { name: 'Save' }))
    expect((await screen.findByRole('status', { name: 'Settings status' })).textContent).not.toMatch(/restart/)
  })

  it('a refused save shows the reason of the server and keeps the edited value', async () => {
    show({ post: () => json({ detail: 'another round is running' }, 409) })
    const tr = await rowOf('dispatch.slots')
    fireEvent.click(within(tr).getByRole('button', { name: 'Edit dispatch.slots' }))
    fireEvent.change(within(tr).getByRole('spinbutton', { name: 'dispatch.slots' }), { target: { value: '3' } })
    fireEvent.click(within(tr).getByRole('button', { name: 'Save' }))
    expect((await screen.findByRole('alert')).textContent).toContain('another round is running')
    expect((within(tr).getByRole('spinbutton', { name: 'dispatch.slots' }) as HTMLInputElement).value).toBe('3')
  })

  it('a failed read names the cause and the next step', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(json({ detail: 'boom' }, 500)))
    const { container } = mount()
    await screen.findByRole('alert')
    expectErrorState(container, { what: /Settings unavailable: boom/, next: /reload the page/ })
  })
})
