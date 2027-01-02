// Class: pure-logic (what the Course panel shows per answer of /api/direction). At risk: the text
// per state, the links to the documents and the note on where the text was read.
import { cleanup, render, screen, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Direction, DirectionOutputBody } from '@/api/lighthouse'
import { ApiError } from '@/lib/api'
import { useDirection } from '@/lib/queries'
import { expectEmptyState, expectErrorState } from '@/test/emptyError'
import { anchor, Course } from './Course'

vi.mock('@/lib/queries', () => ({ useDirection: vi.fn() }))

const BLOB = 'https://x/blob/abc'

const item = (id: string, text: string, line: number, target = '') => ({ id, text, line, target })

function direction(over: Partial<Direction> = {}): Direction {
  return {
    configured: true,
    commit: '9e891086160494ea32939d36a58429b7067cce76',
    branch: 'main',
    default_branch: 'main',
    dirty: false,
    on_origin: true,
    findings: [],
    strategy: {
      path: 'docs/developer/strategie.md',
      url: `${BLOB}/docs/developer/strategie.md`,
      diagnosis: { text: 'Agents schrijven de code.\nDe rest is **aandacht**.', line: 8 },
      audience: [item('', '*Kolom: taste* Corneel.', 25), item('', 'Een bevriende ontwikkelaar.', 26)],
      policy: [item('', '*Kolom: taste* Vertrouwen bouwen op [bewijs](https://x/1).', 32)],
      not_now: [item('S1', '*Kolom: intent* Productmonitoring: gebruik blijft bij het product.', 48), item('S2', 'Hosting op SDP of SRC: geen plek.', 53)],
    },
    areas: [
      {
        name: 'server',
        path: 'docs/developer/areas/server.md',
        url: `${BLOB}/docs/developer/areas/server.md`,
        crux: { text: 'De waarheid snel tonen. Een snelle pagina is verleidelijk.', line: 5 },
        policy: [item('', '*Kolom: intent* Een fout gaat vóór oude data.', 14)],
        not_now: [item('N1', 'Een tweede database naast SQLite.', 40)],
      },
    ],
    ...over,
  }
}

function show(state: { body?: Partial<DirectionOutputBody>; error?: unknown; pending?: boolean }): HTMLElement {
  const data = state.body === undefined ? undefined : { repo: 'a/x', available: true, reason: '', direction: direction(), ...state.body }
  vi.mocked(useDirection).mockReturnValue({ data, error: state.error ?? null, isPending: state.pending ?? false } as unknown as ReturnType<typeof useDirection>)
  render(<Course repo="a/x" />)
  return screen.getByRole('region', { name: 'Course' })
}

beforeEach(() => vi.mocked(useDirection).mockReset())
afterEach(cleanup)

const hrefs = (el: HTMLElement) => within(el).queryAllByRole('link').map((a) => a.getAttribute('href'))
const source = (state: Partial<Direction>) => within(show({ body: { direction: direction(state) } })).getByTestId('course-source').textContent

describe('anchor', () => {
  it('puts the line behind the url, and gives null without a url', () => {
    expect(anchor('https://x/blob/abc/f.md', 12)).toBe('https://x/blob/abc/f.md#L12')
    expect(anchor('', 12)).toBeNull()
    expect(anchor('https://x/blob/abc/f.md', 0)).toBe('https://x/blob/abc/f.md')
  })
})

describe('Course', () => {
  it('asks the direction of its repo', () => {
    show({ body: {} })
    expect(useDirection).toHaveBeenCalledWith('a/x')
  })

  it('shows the headings, the short names and the numbered audience', () => {
    const region = show({ body: {} })
    expect([...region.querySelectorAll('dt')].map((t) => t.textContent)).toEqual(['Diagnosis', 'Audience', 'Policy', 'Not now', 'Areas'])
    expect(within(region).getByTitle('Agents schrijven de code. De rest is aandacht.').tagName).toBe('SUMMARY')
    expect(within(within(region).getByTestId('course-audience')).getAllByRole('listitem').map((li) => li.textContent)).toEqual(['1 Corneel', '2 Een bevriende ontwikkelaar'])
    expect(within(region).getByText('S1 Productmonitoring · S2 Hosting op SDP of SRC').tagName).toBe('SUMMARY')
    expect(within(region).getByText('1 point').tagName).toBe('SUMMARY')
    expect(within(region).getByText('Vertrouwen bouwen op bewijs.')).toBeTruthy()
    expect(within(region).queryByText(/finding/)).toBeNull()
    expect(hrefs(region)).toEqual(expect.arrayContaining([
      `${BLOB}/docs/developer/strategie.md`,
      `${BLOB}/docs/developer/strategie.md#L8`,
      `${BLOB}/docs/developer/strategie.md#L25`,
      `${BLOB}/docs/developer/strategie.md#L32`,
      `${BLOB}/docs/developer/strategie.md#L48`,
    ]))
  })

  it('shows no column field, in no text and no title', () => {
    const region = show({ body: {} })
    expect(region.textContent).not.toContain('Kolom')
    expect([...region.querySelectorAll('[title]')].map((el) => el.getAttribute('title')).join(' ')).not.toContain('Kolom')
  })

  it('joins the hard wraps of the opened diagnosis and keeps its list and paragraphs', () => {
    const d = direction()
    const diagnosis = { text: 'Niet de code\nmaar:\n\n- **intent**: weten\n  wat je wilt;\n- taste.', line: 8 }
    const region = show({ body: { direction: { ...d, strategy: { ...d.strategy!, diagnosis } } } })
    const full = region.querySelector('summary')!.nextElementSibling!
    expect(full.textContent).toBe('Niet de code maar:\n\n- intent: weten wat je wilt;\n- taste.')
  })

  it('says so for an area without a crux, and links to its file', () => {
    const d = direction()
    const region = show({ body: { direction: { ...d, areas: [{ ...d.areas![0]!, crux: { text: '', line: 0 } }] } } })
    const area = within(region).getByText('server').closest('details') as HTMLElement
    expect(within(area).getByText('No crux filled in.')).toBeTruthy()
    expect(hrefs(area)).toEqual([`${BLOB}/docs/developer/areas/server.md`])
  })

  it('opens an area on the first sentence of its crux, its policy and what it does not do', () => {
    const area = within(show({ body: {} })).getByText('server').closest('details') as HTMLElement
    expect(area.querySelector('summary')?.textContent).toBe('server')
    expect(within(area).getByText('De waarheid snel tonen.')).toBeTruthy()
    expect(area.textContent).not.toContain('verleidelijk')
    expect(within(area).getByText('Een fout gaat vóór oude data.')).toBeTruthy()
    expect(within(area).getByText('N1').parentElement?.textContent).toBe('N1 Een tweede database naast SQLite.')
    expect(hrefs(area)).toEqual([`${BLOB}/docs/developer/areas/server.md#L5`])
  })

  it('shows the paths as text, without links, where there is no url', () => {
    const d = direction()
    const region = show({ body: { direction: { ...d, strategy: { ...d.strategy!, url: '' }, areas: [{ ...d.areas![0]!, url: '' }] } } })
    expect(hrefs(region)).toEqual([])
    expect(region.textContent).toContain('docs/developer/strategie.md')
    expect(region.textContent).toContain('docs/developer/areas/server.md')
  })

  it('names the commit the text was read at, and nothing more on a clean main', () => {
    expect(source({})).toBe('strategie.md · 9e89108')
  })

  it('compares the branch with the default branch of the repo', () => {
    expect(source({ branch: 'master', default_branch: 'master' })).toBe('strategie.md · 9e89108')
    cleanup()
    expect(source({ branch: 'main', default_branch: 'master' })).toBe('strategie.md · 9e89108 · main')
  })

  it.each([
    ['another branch', { branch: 'issue-1-x' }, 'strategie.md · 9e89108 · issue-1-x'],
    ['uncommitted changes', { dirty: true }, 'strategie.md · 9e89108 · locally modified'],
    ['a commit the forge does not have', { on_origin: false }, 'strategie.md · 9e89108 · not on origin'],
  ])('says so for %s', (_name, over, want) => {
    expect(source(over)).toBe(want)
  })

  it('says nothing about origin for a root without git, which has no commit', () => {
    expect(source({ commit: '', branch: '', on_origin: false })).toBe('strategie.md')
  })

  it.each([
    [['a.md:1: x'], '⚠ 1 finding'],
    [['a.md:1: x', 'b.md:2: y'], '⚠ 2 findings'],
  ])('counts the findings and names the command', (findings, want) => {
    const region = show({ body: { direction: direction({ findings }) } })
    expect(within(region).getByText(want)).toBeTruthy()
    expect(region.textContent).toContain('lighthouse direction check')
  })

  it('[UI-16] says how to turn the direction on when it is not configured', () => {
    const region = show({ body: { direction: direction({ configured: false, strategy: null, areas: [] }) } })
    expectEmptyState(region, { what: /no direction documents/, next: /lighthouse init --direction/ })
    expect(region.querySelector('dl')).toBeNull()
  })

  it('[UI-16] gives the reason when the direction is not available', () => {
    const region = show({ body: { available: false, reason: 'no checkout of a/x on this machine', direction: null } })
    expectEmptyState(region, { what: /no checkout of a\/x on this machine/, next: /host\.toml/ })
    expect(region.textContent).not.toContain('lighthouse init --direction')
  })

  it('[UI-16] points at serve and --repo when the checkout is another repo', () => {
    const region = show({ body: { available: false, reason: 'checkout at /src/b is o/b, not a/x', direction: null } })
    expectEmptyState(region, { what: /checkout at \/src\/b is o\/b, not a\/x/, next: /lighthouse serve.*--repo/ })
    expect(region.textContent).not.toContain('host.toml')
  })

  it('[UI-16] keeps the areas and the findings when the strategy is missing', () => {
    const region = show({ body: { direction: direction({ strategy: null, findings: ['x'] }) } })
    expectEmptyState(region, { what: /strategy is missing/, next: /paths\] strategy/ })
    expect(within(region).getByText('server')).toBeTruthy()
    expect(within(region).getByText('⚠ 1 finding')).toBeTruthy()
  })

  it('[UI-16] says so for sections and areas that are empty', () => {
    const d = direction()
    const strategy = { ...d.strategy!, diagnosis: { text: '', line: 0 }, audience: null, policy: [], not_now: [] }
    const region = show({ body: { direction: { ...d, strategy, areas: [] } } })
    expect(within(region).getAllByText('Not filled in in strategie.md.')).toHaveLength(4)
    expect(region.textContent).toContain('No areas yet')
  })

  it('[UI-16] shows the cause and the next step on an error', () => {
    const region = show({ error: new ApiError(500, 'headings.toml: line 3') })
    expectErrorState(region, { what: /Cannot read the direction: headings\.toml: line 3/, next: /reload/ })
  })

  it('says that it is loading', () => {
    expect(show({ pending: true }).textContent).toContain('Loading…')
  })
})
