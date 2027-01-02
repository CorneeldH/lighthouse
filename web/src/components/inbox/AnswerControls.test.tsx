import { QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { InboxItem } from '@/lib/api'
import { newQueryClient, queryKeys } from '@/lib/queries'
import { AnswerControls } from './AnswerControls'

const clients: ReturnType<typeof newQueryClient>[] = []

afterEach(() => {
  cleanup()
  clients.splice(0).forEach((c) => c.clear())
  vi.unstubAllGlobals()
})

const ANSWER_URL = '/api/inbox/answer'
const DONE_URL = '/api/inbox/done'
const SEND = 'Verstuur antwoord'
const DONE = 'Gedaan'
const CONFIRM = 'Bevestig'

const item: InboxItem = {
  repo: 'o/r',
  number: 7,
  title: 'Pick',
  url: 'https://github.com/o/r/issues/7',
  question: 'A or B?',
  question_id: 80,
  need: 'decide',
  answer_url: 'https://github.com/o/r/issues/7#reply',
  returned: '',
  blocked: false,
  has_milestone: false,
  blocked_by: [],
  prio_weight: 0,
  options: [['A', 'B']],
}

const json = (body: unknown, status: number) =>
  Promise.resolve(
    new Response(JSON.stringify(body), {
      status,
      headers: { 'Content-Type': status === 200 ? 'application/json' : 'application/problem+json' },
    }),
  )

// Answers every POST with `status` and `body`; `hold` keeps the answer back, so the request stays in flight.
function stubPost(status = 200, body: unknown = { posted: true, url: 'https://x/c' }, hold = false) {
  const fetch = vi.fn().mockImplementation(() => (hold ? new Promise<Response>(() => {}) : json(body, status)))
  vi.stubGlobal('fetch', fetch)
  return fetch
}

// The URL and the parsed body of every request sent.
function posts(fetch: ReturnType<typeof vi.fn>): Array<{ url: string; body: Record<string, unknown> }> {
  return fetch.mock.calls.map(([url, init]) => ({ url: url as string, body: JSON.parse((init as RequestInit).body as string) as Record<string, unknown> }))
}

function renderControls(it: InboxItem, enabled = true) {
  const client = newQueryClient()
  clients.push(client)
  render(
    <QueryClientProvider client={client}>
      <AnswerControls item={it} enabled={enabled} />
    </QueryClientProvider>,
  )
  return client
}

const button = (name: string) => screen.getByRole('button', { name })

describe('AnswerControls', () => {
  it('a question with options gets a button per option and no text field', () => {
    stubPost()
    renderControls(item)
    expect(button('A')).toBeTruthy()
    expect(button('B')).toBeTruthy()
    expect(screen.queryByRole('textbox')).toBeNull()
  })

  it('a click on an option of a single sub-question sends that choice', async () => {
    const fetch = stubPost()
    renderControls(item)
    fireEvent.click(button('B'))
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(1))
    expect(posts(fetch)[0]).toEqual({ url: ANSWER_URL, body: { repo: 'o/r', issue: 7, question_id: 80, choice: [1] } })
  })

  it('a question without options gets a text field whose text is sent', async () => {
    const fetch = stubPost()
    renderControls({ ...item, options: [] })
    expect(button(SEND).hasAttribute('disabled')).toBe(true)
    fireEvent.change(screen.getByRole('textbox', { name: 'Antwoord' }), { target: { value: 'take A' } })
    fireEvent.click(button(SEND))
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(1))
    expect(posts(fetch)[0]?.body).toEqual({ repo: 'o/r', issue: 7, question_id: 80, free: 'take A' })
  })

  it('more sub-questions: one pick per sub-question, then the send button sends them all', async () => {
    const fetch = stubPost()
    renderControls({ ...item, options: [['A', 'B'], ['X', 'Y']] })
    expect(button(SEND).hasAttribute('disabled')).toBe(true)
    fireEvent.click(button('A'))
    expect(fetch).not.toHaveBeenCalled()
    expect(button('A').getAttribute('aria-pressed')).toBe('true')
    expect(button(SEND).hasAttribute('disabled')).toBe(true)
    fireEvent.click(button('Y'))
    fireEvent.click(button(SEND))
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(1))
    expect(posts(fetch)[0]?.body.choice).toEqual([0, 1])
  })

  it('a sub-question without options next to one with options points to the forge and sends nothing', () => {
    const fetch = stubPost()
    renderControls({ ...item, options: [['A', 'B'], []] })
    expect(screen.queryByRole('button', { name: SEND })).toBeNull()
    expect(screen.getByRole('status').textContent).toMatch(/Deelvraag 2 heeft geen opties/)
    expect(fetch).not.toHaveBeenCalled()
  })

  it('more sub-questions with rights at stake: the send arms the choices, the confirmation sends them', async () => {
    const fetch = stubPost()
    renderControls({ ...item, options: [['A', 'B'], ['X', 'Y']], confirm: { sha: 'abc1234', pr: 12 } })
    fireEvent.click(button('B'))
    fireEvent.click(button('X'))
    fireEvent.click(button(SEND))
    expect(fetch).not.toHaveBeenCalled()
    fireEvent.click(button(CONFIRM))
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(1))
    expect(posts(fetch)[0]?.body).toEqual({ repo: 'o/r', issue: 7, question_id: 80, choice: [1, 0], confirm: true })
  })

  it('an answer that grants rights sends nothing on the first click and confirm: true on the second', async () => {
    const fetch = stubPost()
    renderControls({ ...item, options: [['push', 'stop']], confirm: { sha: 'abc1234def5678', pr: 12 } })
    fireEvent.click(button('push'))
    expect(fetch).not.toHaveBeenCalled()
    const ask = screen.getByRole('group', { name: 'Bevestigen' })
    expect(ask.textContent).toMatch(/o\/r#7/)
    expect(ask.textContent).toMatch(/abc1234def5678/)
    expect(ask.textContent).toMatch(/PR #12/)
    fireEvent.click(button(CONFIRM))
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(1))
    expect(posts(fetch)[0]?.body).toEqual({ repo: 'o/r', issue: 7, question_id: 80, choice: [0], confirm: true })
  })

  it('cancelling the confirmation sends nothing and brings the options back', () => {
    const fetch = stubPost()
    renderControls({ ...item, confirm: { sha: 'abc', pr: 0 } })
    fireEvent.click(button('A'))
    fireEvent.click(button('Annuleer'))
    expect(screen.queryByRole('group', { name: 'Bevestigen' })).toBeNull()
    expect(button('A')).toBeTruthy()
    expect(fetch).not.toHaveBeenCalled()
  })

  it('a needs_action without an open question gets only a Gedaan button, which reports it done', async () => {
    const fetch = stubPost()
    renderControls({ ...item, question: '', question_id: 0, need: '', options: [] })
    expect(screen.queryByRole('textbox')).toBeNull()
    expect(screen.getAllByRole('button')).toHaveLength(1)
    fireEvent.click(button(DONE))
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(1))
    expect(posts(fetch)[0]).toEqual({ url: DONE_URL, body: { repo: 'o/r', issue: 7, question_id: 0 } })
  })

  it('an open need: do question without rights also gets Gedaan, with its question id', async () => {
    const fetch = stubPost()
    renderControls({ ...item, need: 'do' })
    fireEvent.click(button(DONE))
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(1))
    expect(posts(fetch)[0]).toEqual({ url: DONE_URL, body: { repo: 'o/r', issue: 7, question_id: 80 } })
  })

  it.each([
    ['a need: do question that grants rights', { need: 'do', confirm: { sha: 'abc', pr: 1 } }],
    ['a decide question', { need: 'decide' }],
  ])('%s gets no Gedaan button', (_n, extra) => {
    stubPost()
    renderControls({ ...item, ...extra })
    expect(screen.queryByRole('button', { name: DONE })).toBeNull()
  })

  it('without a role every button and the text field are disabled', () => {
    stubPost()
    renderControls({ ...item, options: [], need: 'do' }, false)
    expect(screen.getByRole('textbox', { name: 'Antwoord' }).hasAttribute('disabled')).toBe(true)
    for (const b of screen.getAllByRole('button')) expect(b.hasAttribute('disabled')).toBe(true)
  })

  it('[UI-16] the reason of a 422 is on screen', async () => {
    stubPost(422, { title: 'Unprocessable Entity', status: 422, detail: 'het antwoord past niet bij de Vraag op #7' })
    renderControls(item)
    fireEvent.click(button('A'))
    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toMatch(/het antwoord past niet bij de Vraag op #7/)
  })

  it('[UI-16] an unreachable server says so and what to do next', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')))
    renderControls(item)
    fireEvent.click(button('A'))
    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toMatch(/lighthouse serve/)
  })

  it('disables the buttons while a request is in flight and sends one request for a double click', async () => {
    const fetch = stubPost(200, {}, true)
    renderControls({ ...item, need: 'do' })
    fireEvent.click(button('A'))
    fireEvent.click(button('A'))
    await waitFor(() => expect(button('A').hasAttribute('disabled')).toBe(true))
    expect(button(DONE).hasAttribute('disabled')).toBe(true)
    expect(fetch).toHaveBeenCalledTimes(1)
  })

  it.each([
    ['a new question id', { question_id: 81 }],
    ['new options', { options: [['push', 'stop', 'wait']] }],
    ['a new commit to grant rights on', { confirm: { sha: 'fff999', pr: 12 } }],
  ])('an armed answer is dropped when the question changes to %s', async (_n, change) => {
    const fetch = stubPost()
    const old = { ...item, options: [['push', 'stop']], confirm: { sha: 'abc1234', pr: 12 } }
    const client = newQueryClient()
    clients.push(client)
    const view = (it: InboxItem) => (
      <QueryClientProvider client={client}>
        <AnswerControls item={it} enabled />
      </QueryClientProvider>
    )
    const { rerender } = render(view(old))
    fireEvent.click(button('stop'))
    expect(screen.getByRole('group', { name: 'Bevestigen' })).toBeTruthy()
    rerender(view({ ...old, ...change }))
    expect(screen.queryByRole('group', { name: 'Bevestigen' })).toBeNull()
    fireEvent.click(button('push'))
    fireEvent.click(button(CONFIRM))
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(1))
    expect(posts(fetch)[0]?.body.choice).toEqual([0])
  })

  it('half-picked sub-questions and free text are dropped when the question changes', () => {
    stubPost()
    const client = newQueryClient()
    clients.push(client)
    const view = (it: InboxItem) => (
      <QueryClientProvider client={client}>
        <AnswerControls item={it} enabled />
      </QueryClientProvider>
    )
    const multi = { ...item, options: [['A', 'B'], ['X', 'Y']] }
    const { rerender } = render(view(multi))
    fireEvent.click(button('B'))
    rerender(view({ ...multi, question_id: 81 }))
    expect(button('B').getAttribute('aria-pressed')).toBe('false')
    const free = { ...item, options: [] }
    rerender(view(free))
    fireEvent.change(screen.getByRole('textbox', { name: 'Antwoord' }), { target: { value: 'old' } })
    rerender(view({ ...free, question_id: 82 }))
    expect((screen.getByRole('textbox', { name: 'Antwoord' }) as HTMLTextAreaElement).value).toBe('')
  })

  it('two options with the same text both render as buttons', () => {
    stubPost()
    renderControls({ ...item, options: [['ja', 'ja']] })
    expect(screen.getAllByRole('button', { name: 'ja' })).toHaveLength(2)
  })

  it('refreshes the inbox after a landed answer', async () => {
    stubPost()
    const client = renderControls(item)
    const invalidate = vi.spyOn(client, 'invalidateQueries')
    fireEvent.click(button('A'))
    await waitFor(() => expect(invalidate).toHaveBeenCalledWith({ queryKey: queryKeys.inbox }))
  })
})
