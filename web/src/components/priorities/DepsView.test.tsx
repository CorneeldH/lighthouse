import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import type { ComponentProps } from 'react'
import { parseQuery } from '@/lib/searchMatch'
import { afterEach, describe, expect, it } from 'vitest'
import type { Issue, Repo, Run } from '@/api/lighthouse'
import { buildGraph, milestoneKey } from '@/lib/priorities/derive'
import { assignColors } from '@/lib/priorities/palette'
import { DepsView } from './DepsView'
import type { DepsOrder } from './layout'

afterEach(cleanup)

const iss = (number: number, by: Array<[string, number]> = [], extra: Partial<Issue> = {}): Issue => ({
  number,
  title: `title-${number}`,
  url: `https://forge/${number}`,
  status: 'To do',
  label_names: [],
  labels: [],
  open_question: false,
  open_pr: false,
  question_need: '',
  prio_weight: 0,
  factor: 0,
  blocked_by: by.length ? by.map(([repo, issue]) => ({ repo, issue })) : null,
  ...extra,
})
const repo = (slug: string, issues: Issue[]): Repo => ({ search_url: '', slug, issues, milestones: [] })

function view(
  repos: Repo[],
  selected: string[],
  runs: Run[] = [],
  depsOrder?: DepsOrder,
  milestoneFilter: ReadonlySet<string> | null = null,
) {
  const graph = buildGraph(repos, runs)
  const nodes = [...graph.nodes.values()].filter((n) => selected.includes(n.repo))
  const colors = assignColors(
    nodes.flatMap((n) => (n.milestone ? [{ repo: n.repo, number: n.milestone.number }] : [])),
    repos.map((r) => r.slug),
  )
  const sel = new Set(selected)
  const result = render(
    <DepsView graph={graph} repos={repos} selected={sel} colors={colors} depsOrder={depsOrder} milestoneFilter={milestoneFilter} />,
  )
  return { ...result, graph, colors, selected: sel }
}
const node = (key: string) => screen.getByTestId(`node-${key}`)
const ext = (key: string) => screen.getByTestId(`blocked-external-${key}`)
const extButton = () => screen.getByRole('button', { name: /^Blocked external \(\d+\)$/ })
const openExt = () => fireEvent.click(extButton())
const BLOCKED_EXT: Partial<Issue> = { labels: ['blocked_external'] }

const A = 'a/x'
const CHAIN = [repo(A, [iss(1), iss(2, [[A, 1]]), iss(3, [[A, 1]]), iss(4, [[A, 2], [A, 3]]), iss(5)])]

describe('DepsView', () => {
  it('names the first column Ready to go', () => {
    view([repo(A, [iss(1), iss(2, [[A, 1]]), iss(3, [[A, 2]]), iss(4, [[A, 1]])])], [A])
    expect(screen.getByText('Ready to go')).toBeTruthy()
    expect(screen.queryByText('Can start now')).toBeNull()
    expect(screen.getByText('Waits on 1 step')).toBeTruthy()
    expect(screen.getByText('Waits on 2 steps')).toBeTruthy()
  })

  it('shows the number bold with the title, and prefixes the repo over more than one repo', () => {
    view([repo(A, [iss(1), iss(2, [[A, 1]])]), repo('a/y', [])], [A])
    expect(within(node(`${A}#1`)).getByText('1').className).toContain('font-semibold')
    expect(within(node(`${A}#1`)).getByText('title-1')).toBeTruthy()
    cleanup()
    view([repo(A, [iss(1), iss(2, [[A, 1]])]), repo('a/y', [])], [A, 'a/y'])
    expect(within(node(`${A}#1`)).getByText(`${A} 1`)).toBeTruthy()
    expect(within(node(`${A}#1`)).queryByText(/#/)).toBeNull()
  })

  it('marks a Controller issue without a run or open PR as to do', () => {
    view([repo(A, [iss(1, [], { status: 'Controller' }), iss(2, [[A, 1]])])], [A])
    expect(node(`${A}#1`).getAttribute('data-state')).toBe('ready')
    expect(within(node(`${A}#1`)).getByTestId('card-status').getAttribute('data-state')).toBe('ready')
    expect(within(node(`${A}#1`)).getByTestId('card-strip').classList.contains('stripe')).toBe(false)
  })

  it('marks an In progress issue as active', () => {
    view([repo(A, [iss(1, [], { status: 'In progress' }), iss(2, [[A, 1]])])], [A])
    expect(node(`${A}#1`).getAttribute('data-state')).toBe('active')
    expect(within(node(`${A}#1`)).getByTestId('card-status').getAttribute('data-state')).toBe('active')
    expect(within(node(`${A}#1`)).getByTestId('card-strip').classList.contains('stripe')).toBe(false)
  })

  it('draws every state as a 14px status block before the number, with a solid strip', () => {
    view(
      [
        repo(A, [
          iss(1),
          iss(2, [[A, 1]]),
          iss(3, [], { labels: ['needs_session'] }),
          iss(4, [], { labels: ['needs_action'] }),
          iss(5, [], { status: 'In progress' }),
          iss(6, [[A, 3], [A, 4], [A, 5]]),
        ]),
      ],
      [A],
    )
    const want: Record<number, string> = { 1: 'ready', 2: 'ready', 3: 'needs_session', 4: 'needs_action', 5: 'active' }
    for (const [k, st] of Object.entries(want)) {
      const card = node(`${A}#${k}`)
      expect(card.getAttribute('data-state')).toBe(st)
      const b = within(card).getByTestId('card-status')
      expect(b.getAttribute('data-state')).toBe(st)
      expect(b.className).toContain('size-3.5')
      expect(within(card).getByTestId('card-strip').classList.contains('stripe')).toBe(false)
      expect(card.style.outline).toBe('')
      expect(card.hasAttribute('data-needs-human')).toBe(false)
      expect(within(card).queryByTestId('card-cross')).toBeNull()
    }
  })

  it('underlines no number, also not for needs session and needs action, and shows no hash', () => {
    view(
      [
        repo(A, [
          iss(1),
          iss(3, [], { labels: ['needs_session'] }),
          iss(4, [], { labels: ['needs_action'] }),
          iss(5, [], { status: 'In progress', open_question: true }),
          iss(6, [[A, 3], [A, 4], [A, 5], [A, 1]]),
        ]),
      ],
      [A],
    )
    expect(node(`${A}#3`).getAttribute('data-state')).toBe('needs_session')
    expect(node(`${A}#4`).getAttribute('data-state')).toBe('needs_action')
    expect(node(`${A}#5`).getAttribute('data-state')).toBe('needs_action')
    for (const k of [1, 3, 4, 5, 6]) {
      const n = within(node(`${A}#${k}`)).getByText(String(k))
      expect(n.className).not.toContain('underline')
      expect(n.className).not.toContain('decoration-act-mark')
    }
  })

  it('shows the waiting pill only from two waiting issues', () => {
    view([repo(A, [iss(1), iss(2, [[A, 1]]), iss(3, [[A, 1]]), iss(4, [[A, 3]])])], [A])
    // #1 has 3 waiting, #3 has 1, #2 has 0.
    expect(within(node(`${A}#1`)).getByText('3')).toBeTruthy()
    expect(within(node(`${A}#3`)).queryByTestId('card-pill')).toBeNull()
    expect(within(node(`${A}#2`)).queryByTestId('card-pill')).toBeNull()
  })

  it('the pill shows the waiting count; its title carries the weights', () => {
    view(
      [repo(A, [iss(1, [], { factor: 3, prio_weight: 10 }), iss(2, [[A, 1]]), iss(3, [[A, 1]]), iss(4, [[A, 1]])])],
      [A],
    )
    const pill = within(node(`${A}#1`)).getByTestId('card-pill')
    expect(pill.textContent).toBe('3')
    expect(pill.getAttribute('title')).toBe('3 wait · weight 3 · factor 3 · prio-weight 10')
  })

  const pillText = (el: HTMLElement) => within(el).queryByTestId('card-pill')?.textContent ?? null
  const ORDERS: DepsOrder[] = ['prio', 'weight', 'crossings']

  it('bij Prio-weight toont de kaart het prio-gewicht, en geen pil bij 0', () => {
    view([repo(A, [iss(1, [], { prio_weight: 10 }), iss(2, [[A, 1]])])], [A], [], 'prio')
    expect(pillText(node(`${A}#1`))).toBe('10')
    expect(within(node(`${A}#2`)).queryByTestId('card-pill')).toBeNull()
  })

  it('prio: a fractional prio-weight shows as a rounded whole number, also in the tooltip', () => {
    view([repo(A, [iss(1, [], { prio_weight: 2.4 }), iss(2, [[A, 1]])])], [A], [], 'prio')
    expect(pillText(node(`${A}#1`))).toBe('2')
    expect(within(node(`${A}#1`)).getByTestId('card-pill').getAttribute('title')).toContain('prio-weight 2')
    expect(within(node(`${A}#1`)).getByTestId('card-pill').getAttribute('title')).not.toContain('2.4')
  })

  it('prio: a prio-weight that rounds to 0 shows no pill', () => {
    view([repo(A, [iss(1, [], { prio_weight: 0.4 }), iss(2, [[A, 1]])])], [A], [], 'prio')
    expect(within(node(`${A}#1`)).queryByTestId('card-pill')).toBeNull()
  })

  it('bij Weight toont de kaart het gewicht, en geen pil bij 0', () => {
    view([repo(A, [iss(1), iss(2, [[A, 1]])])], [A], [], 'weight')
    expect(pillText(node(`${A}#1`))).toBe('1')
    expect(within(node(`${A}#2`)).queryByTestId('card-pill')).toBeNull()
  })

  it('bij Fewest crossings blijft de pil het aantal wachtenden vanaf 2', () => {
    view([repo(A, [iss(1), iss(2, [[A, 1]]), iss(3, [[A, 1]]), iss(4, [[A, 3]])])], [A], [], 'crossings')
    expect(pillText(node(`${A}#1`))).toBe('3')
    expect(within(node(`${A}#3`)).queryByTestId('card-pill')).toBeNull()
    expect(within(node(`${A}#2`)).queryByTestId('card-pill')).toBeNull()
  })

  it('een kaart heeft in elke stand hoogstens één pil', () => {
    for (const order of ORDERS) {
      view([repo(A, [iss(1, [], { prio_weight: 10 }), iss(2, [[A, 1]]), iss(3, [[A, 1]]), iss(4, [[A, 1]])])], [A], [], order)
      expect(within(node(`${A}#1`)).queryAllByTestId('card-pill')).toHaveLength(1)
      expect(within(node(`${A}#1`)).queryByTestId('waiting-pill')).toBeNull()
      cleanup()
    }
  })

  it('de tooltip noemt in elke stand wachtenden, gewicht, factor en prio-gewicht', () => {
    for (const order of ORDERS) {
      view(
        [repo(A, [iss(1, [], { factor: 3, prio_weight: 10 }), iss(2, [[A, 1]]), iss(3, [[A, 1]]), iss(4, [[A, 1]])])],
        [A],
        [],
        order,
      )
      const pill = within(node(`${A}#1`)).getByTestId('card-pill')
      expect(pill.getAttribute('title')).toBe('3 wait · weight 3 · factor 3 · prio-weight 10')
      cleanup()
    }
  })

  it('wisselen van sortering wisselt het getal zonder herladen', () => {
    const repos = [repo(A, [iss(1, [], { prio_weight: 10 }), iss(2, [[A, 1]]), iss(3, [[A, 1]]), iss(4, [[A, 1]])])]
    const { rerender, graph, colors, selected } = view(repos, [A], [], 'prio')
    expect(pillText(node(`${A}#1`))).toBe('10')
    rerender(<DepsView graph={graph} repos={repos} selected={selected} colors={colors} depsOrder="weight" />)
    expect(pillText(node(`${A}#1`))).toBe('3')
  })

  it('een kaart in Blocked external toont het prio-gewicht bij Prio-weight', () => {
    view([repo(A, [iss(1, [], { prio_weight: 7, labels: ['blocked_external'] })])], [A], [], 'prio')
    openExt()
    expect(pillText(ext(`${A}#1`))).toBe('7')
  })

  it('bij Weight blijft de pil bij één directe afhankelijke staan', () => {
    view([repo(A, [iss(1), iss(2, [[A, 1]])])], [A], [], 'weight')
    expect(pillText(node(`${A}#1`))).toBe('1')
  })

  it('een vreemde stand valt terug op de pil met het aantal wachtenden', () => {
    view([repo(A, [iss(1), iss(2, [[A, 1]]), iss(3, [[A, 1]]), iss(4, [[A, 1]])])], [A], [], 'bogus' as DepsOrder)
    expect(pillText(node(`${A}#1`))).toBe('3')
  })

  it('keeps a blocker in a filtered-out repo as a solid grey node, and the column of its dependent', () => {
    const other = repo('a/y', [iss(9)])
    view([repo(A, [iss(2, [['a/y', 9]]), iss(3, [[A, 2]])]), other], [A])
    const blocker = node('a/y#9')
    expect(blocker.getAttribute('data-external')).toBe('true')
    expect(blocker.className).toContain('border-outline')
    expect(blocker.className).not.toContain('border-dashed')
    // the dependent waits 1 step in the full computation, so the heading exists and "can start" holds #9 only
    expect(screen.getByText('Waits on 1 step')).toBeTruthy()
    expect(screen.getByText('Waits on 2 steps')).toBeTruthy()
    expect(node(`${A}#2`).getAttribute('data-depth')).toBe('1')
    expect(node('a/y#9').getAttribute('data-depth')).toBe('0')
  })

  it('gives a non-external card the surface and no border', () => {
    view([repo(A, [iss(1), iss(2, [[A, 1]])])], [A])
    const cls = node(`${A}#1`).className.split(/\s+/)
    expect(cls).toContain('bg-surface-raised')
    expect(cls).not.toContain('border')
    expect(cls).not.toContain('border-border')
  })

  it('keeps a card anchor free of the text-link style', () => {
    view([repo(A, [iss(1), iss(3, [], { labels: ['needs_session'] }), iss(6, [[A, 3], [A, 1]])])], [A])
    for (const k of [1, 3]) {
      const a = node(`${A}#${k}`)
      expect(a.className).not.toContain('text-link')
      expect(a.className).toContain('no-underline')
      expect(a.className).not.toContain('decoration-1')
    }
  })

  it('gives an external card a solid grey border and never a needs-human outline', () => {
    view([repo(A, [iss(2, [['a/y', 9]])]), repo('a/y', [iss(9, [], { labels: ['needs_action'] })])], [A])
    const ext = node('a/y#9')
    expect(ext.className).toContain('border-outline')
    expect(ext.className).not.toContain('border-dashed')
    expect(ext.getAttribute('data-external')).toBe('true')
    expect(within(ext).queryByTestId('card-status')).toBeNull()
    expect(within(ext).getByText('a/y 9').className).not.toContain('underline')
    expect(ext.style.outline).toBe('')
    expect(ext.hasAttribute('data-needs-human')).toBe(false)
  })

  it('does not show a dependent that lives in a filtered-out repo', () => {
    view([repo(A, [iss(1)]), repo('a/y', [iss(5, [[A, 1]])])], [A])
    expect(screen.queryByTestId('node-a/y#5')).toBeNull()
  })

  it('names no state in the tooltip of an external placeholder node', () => {
    view([repo(A, [iss(2, [['z/q', 9]])])], [A])
    fireEvent.mouseEnter(node('z/q#9'))
    const facts = screen.getByTestId('deps-tip').lastElementChild!.textContent!
    expect(facts).not.toMatch(/to do|active|needs|done/)
    expect(facts).not.toMatch(/^ · | · $/)
    fireEvent.mouseLeave(node('z/q#9'))
    fireEvent.mouseEnter(node(`${A}#2`))
    expect(screen.getByTestId('deps-tip').lastElementChild!.textContent).toBe('to do · waits on 9')
  })

  it('dims every node outside the chain on hover, and undims on leave', () => {
    view(CHAIN, [A])
    // The chain of #2 is 1 -> 2 -> 4; #3 is a sibling, on neither side of it.
    fireEvent.mouseEnter(node(`${A}#2`))
    expect(node(`${A}#3`).getAttribute('data-dimmed')).toBe('true')
    for (const k of [1, 2, 4]) expect(node(`${A}#${k}`).getAttribute('data-dimmed')).toBe('false')
    fireEvent.mouseLeave(node(`${A}#2`))
    expect(node(`${A}#3`).getAttribute('data-dimmed')).toBe('false')
  })

  it('keeps exactly the dated issues lit when dated is highlighted, in the graph and the block under it', () => {
    const wait = { form: 'until', date: '2027-01-13' }
    const repos = [repo(A, [iss(1), iss(2, [[A, 1]], { labels: ['blocked_external'], wait }), iss(3, [[A, 1]], BLOCKED_EXT), iss(4, [], { labels: ['blocked_external'], wait }), iss(5, [], BLOCKED_EXT)])]
    const graph = buildGraph(repos, [])
    render(<DepsView graph={graph} repos={repos} selected={new Set([A])} colors={new Map()} highlight="dated" />)
    const dimmed = (el: HTMLElement) => el.getAttribute('data-dimmed')
    expect(dimmed(node(`${A}#1`))).toBe('true')
    // #2 to #5 carry blocked_external or wait on it: all stuck, so in the block under the graph.
    openExt()
    expect([2, 3, 4, 5].map((k) => dimmed(ext(`${A}#${k}`)))).toEqual(['false', 'true', 'false', 'true'])
  })

  it('opens the issue at its newest comment', () => {
    view(CHAIN, [A])
    expect(node(`${A}#1`).tagName).toBe('A')
    expect(node(`${A}#1`).getAttribute('href')).toBe('/api/latest-comment?repo=a%2Fx&issue=1')
  })

  it('gives a blocker in a repo that is not served no link', () => {
    view([repo(A, [iss(2, [['a/z', 9]])])], [A])
    expect(node('a/z#9').hasAttribute('href')).toBe(false)
  })

  it('on touch the first tap lights the chain, the second opens the issue', () => {
    view(CHAIN, [A])
    const a = node(`${A}#2`)
    fireEvent.pointerDown(a, { pointerType: 'touch' })
    expect(fireEvent.click(a)).toBe(false) // default prevented: no navigation
    expect(node(`${A}#3`).getAttribute('data-dimmed')).toBe('true')
    fireEvent.pointerDown(a, { pointerType: 'touch' })
    expect(fireEvent.click(a)).toBe(true)
  })

  // Fails when: the document listener stops unpinning on a background click or Escape, or a node
  // click reaches it (no stopPropagation) and drops the pin it just set.
  describe('the touch pin', () => {
    const pin = () => {
      const a = node(`${A}#2`)
      fireEvent.pointerDown(a, { pointerType: 'touch' })
      fireEvent.click(a)
      return a
    }
    const pinned = () => node(`${A}#3`).getAttribute('data-dimmed') === 'true'

    it('drops on a click on the graph background', () => {
      view(CHAIN, [A])
      pin()
      expect(pinned()).toBe(true)
      fireEvent.click(screen.getByTestId('graph-scroll'))
      expect(pinned()).toBe(false)
    })

    it('drops on Escape', () => {
      view(CHAIN, [A])
      pin()
      fireEvent.keyDown(document, { key: 'Escape' })
      expect(pinned()).toBe(false)
    })

    it('stays on a node click', () => {
      view(CHAIN, [A])
      const a = pin()
      fireEvent.pointerDown(a, { pointerType: 'touch' })
      fireEvent.click(a)
      expect(pinned()).toBe(true)
    })
  })

  it('lists the stuck issues under the graph, with their count, once the block is open', () => {
    view([repo(A, [...(CHAIN[0].issues ?? []), iss(6, [], BLOCKED_EXT), iss(8, [], BLOCKED_EXT)])], [A])
    openExt()
    expect(screen.getByRole('button', { name: 'Blocked external (2)' })).toBeTruthy()
    expect(ext(`${A}#6`).textContent).toContain('6title-6')
    expect(ext(`${A}#8`).textContent).toContain('8title-8')
  })

  it('lists only the stuck issues of the filtered repos', () => {
    view([repo(A, [iss(1, [], BLOCKED_EXT)]), repo('a/y', [iss(9, [], BLOCKED_EXT)])], [A])
    expect(extButton().textContent).toContain('Blocked external (1)')
    openExt()
    expect(ext(`${A}#1`)).toBeTruthy()
    expect(screen.queryByTestId('blocked-external-a/y#9')).toBeNull()
  })

  it('shows a Blocked external issue as a full card with number, title, strip and size', () => {
    view([repo(A, [iss(1, [], BLOCKED_EXT)])], [A])
    openExt()
    const card = ext(`${A}#1`)
    expect(within(card).getByText('1')).toBeTruthy()
    expect(within(card).getByText('title-1').getAttribute('title')).toBe('title-1')
    expect(within(card).getByTestId('card-strip').style.background).not.toBe('')
    expect(card.style.width).toBe('210px')
    expect(card.style.height).toBe('38px')
  })

  it('keeps a card with a blocked_external label to do', () => {
    view([repo(A, [iss(1, [], BLOCKED_EXT)])], [A])
    openExt()
    const card = ext(`${A}#1`)
    expect(card.getAttribute('data-state')).toBe('ready')
    expect(within(card).getByTestId('card-status').getAttribute('data-state')).toBe('ready')
  })

  it('draws a blockade sign in the status block of a blocked card, also for needs_session', () => {
    view([repo(A, [iss(1, [], BLOCKED_EXT), iss(2, [], { labels: ['needs_session', 'blocked_external'] }), iss(3), iss(4, [[A, 3]])])], [A])
    openExt()
    const sign = (el: HTMLElement) => within(within(el).getByTestId('card-status')).queryByTestId('sign-right')
    expect(sign(ext(`${A}#1`))).not.toBeNull()
    expect(sign(ext(`${A}#2`))).not.toBeNull()
    expect(sign(node(`${A}#3`))).toBeNull()
  })

  it('shows only the clock on a dated card, with the same layout', () => {
    view([repo(A, [iss(1), iss(2, [], { labels: ['blocked_external'], wait: { form: 'until', date: '2027-01-13' } })])], [A])
    openExt()
    const dated = ext(`${A}#2`)
    expect(within(dated).getByTestId('sign-clock')).toBeTruthy()
    expect(within(dated).queryByTestId('sign-right')).toBeNull()
    expect(dated.children.length).toBe(node(`${A}#1`).children.length)
  })

  it('positions a graph card absolutely through its inline style', () => {
    view(CHAIN, [A])
    const card = node(`${A}#1`)
    expect(card.style.position).toBe('absolute')
    expect(card.style.left).not.toBe('')
    expect(card.style.top).not.toBe('')
  })

  it('shows a loose issue in Ready to go among the connected ones, in the order of the sort', () => {
    const repos = [repo(A, [iss(1, [], { prio_weight: 5 }), iss(2, [[A, 1]]), iss(3, [], { prio_weight: 9 })])]
    const top = (k: number) => Number.parseFloat(node(`${A}#${k}`).style.top)
    view(repos, [A], [], 'prio')
    expect(node(`${A}#3`).getAttribute('data-depth')).toBe('0')
    expect(node(`${A}#1`).getAttribute('data-depth')).toBe('0')
    expect(node(`${A}#3`).getAttribute('data-external')).toBe('false')
    // prio-weight 9 above 5: the loose card goes first.
    expect(top(3)).toBeLessThan(top(1))
    cleanup()
    // By weight the connected #1 (one waiting) goes first and the loose #3 (none) under it.
    view(repos, [A], [], 'weight')
    expect(top(1)).toBeLessThan(top(3))
  })

  it('shows an active issue with nothing waiting on it in Ready to go', () => {
    view([repo(A, [iss(1, [], { status: 'In progress' })])], [A])
    expect(screen.getByText('Ready to go')).toBeTruthy()
    expect(node(`${A}#1`).getAttribute('data-state')).toBe('active')
    expect(node(`${A}#1`).getAttribute('data-depth')).toBe('0')
    expect(screen.queryByText('No open issues in view.')).toBeNull()
  })

  it('shows a blocked_issue label without relation in Ready to go with the cross', () => {
    view([repo(A, [iss(1, [], { labels: ['blocked_issue'] })])], [A])
    const card = node(`${A}#1`)
    expect(card.getAttribute('data-depth')).toBe('0')
    expect(within(card).getByTestId('card-status').querySelector('svg')).not.toBeNull()
    expect(screen.queryByRole('button', { name: /^Blocked external/ })).toBeNull()
  })

  it('keeps a stuck issue out of the top graph and in Blocked external (n) with an arrow from its blocker', () => {
    const { container } = view([repo(A, [iss(1, [], BLOCKED_EXT), iss(2, [[A, 1]]), iss(3)])], [A])
    expect(extButton().textContent).toContain('Blocked external (2)')
    openExt()
    expect(screen.queryByTestId(`node-${A}#1`)).toBeNull()
    expect(screen.queryByTestId(`node-${A}#2`)).toBeNull()
    expect(ext(`${A}#1`).getAttribute('data-external')).toBe('false')
    expect(ext(`${A}#2`).getAttribute('data-external')).toBe('false')
    const below = screen.getByTestId('graph-scroll-blocked')
    expect(below.querySelector(`path[data-from="${A}#1"][data-to="${A}#2"]`)).not.toBeNull()
    expect(within(screen.getByTestId('graph-scroll')).queryByTestId(`blocked-external-${A}#1`)).toBeNull()
    expect(container.querySelectorAll(`[data-testid="graph-scroll"] path[data-from]`)).toHaveLength(0)
  })

  it('shows the ordinary blocker of a stuck issue as a grey card below and does not count it in n', () => {
    // #3 waits on the ordinary #1 and on a/y#9, which carries blocked_external in a repo not in view.
    view([repo(A, [iss(1), iss(3, [[A, 1], ['a/y', 9]])]), repo('a/y', [iss(9, [], BLOCKED_EXT)])], [A])
    expect(extButton().textContent).toContain('Blocked external (1)')
    openExt()
    expect(ext(`${A}#3`).getAttribute('data-external')).toBe('false')
    expect(ext(`${A}#1`).getAttribute('data-external')).toBe('true')
    expect(ext('a/y#9').getAttribute('data-external')).toBe('true')
    expect(screen.queryByTestId(`node-${A}#3`)).toBeNull()
    // The ordinary blocker itself can start: it stays in Ready to go, in colour.
    expect(node(`${A}#1`).getAttribute('data-external')).toBe('false')
  })

  it('shows a blocked_external issue that waits on an ordinary issue only below, with that blocker grey', () => {
    view([repo(A, [iss(1), iss(2, [[A, 1]], BLOCKED_EXT)])], [A])
    expect(extButton().textContent).toContain('Blocked external (1)')
    openExt()
    expect(screen.queryByTestId(`node-${A}#2`)).toBeNull()
    expect(ext(`${A}#2`).getAttribute('data-external')).toBe('false')
    expect(ext(`${A}#1`).getAttribute('data-external')).toBe('true')
    expect(screen.getByTestId('graph-scroll-blocked').querySelector(`path[data-from="${A}#1"][data-to="${A}#2"]`)).not.toBeNull()
  })

  it('folds Blocked external on load and opens it by mouse and by keyboard', () => {
    view([repo(A, [iss(1, [], BLOCKED_EXT)])], [A])
    const btn = extButton()
    expect(btn.tagName).toBe('BUTTON')
    expect(btn.getAttribute('type')).toBe('button')
    expect(btn.getAttribute('aria-expanded')).toBe('false')
    expect(screen.queryByTestId(`blocked-external-${A}#1`)).toBeNull()
    fireEvent.click(btn)
    expect(btn.getAttribute('aria-expanded')).toBe('true')
    expect(ext(`${A}#1`)).toBeTruthy()
    fireEvent.click(btn)
    expect(btn.getAttribute('aria-expanded')).toBe('false')
    expect(screen.queryByTestId(`blocked-external-${A}#1`)).toBeNull()
    // Keyboard: a native button takes focus, and Enter or Space on it fires its click.
    btn.focus()
    expect(document.activeElement).toBe(btn)
    fireEvent.click(document.activeElement as HTMLElement)
    expect(btn.getAttribute('aria-expanded')).toBe('true')
    expect(ext(`${A}#1`)).toBeTruthy()
  })

  it('draws no Blocked external block without stuck issues', () => {
    view(CHAIN, [A])
    expect(screen.queryByRole('button', { name: /^Blocked external/ })).toBeNull()
    expect(screen.queryByText(/^Blocked external/)).toBeNull()
    expect(screen.queryByTestId('graph-scroll-blocked')).toBeNull()
  })

  it('treats a blocker outside the milestone filter as grey and keeps its dependent below', () => {
    const m = (number: number) => ({ milestone: { number, title: `M${number}`, state: 'open', url: `https://forge/m${number}` } })
    const repos = [
      repo(A, [
        iss(1, [], m(2)),
        iss(2, [[A, 1]], m(1)),
        iss(3, [], { ...m(2), ...BLOCKED_EXT }),
        iss(4, [[A, 3]], m(1)),
      ]),
    ]
    view(repos, [A], [], undefined, new Set([milestoneKey(A, 1)]))
    // Top: #2 in colour, its blocker #1 (milestone 2, filtered out) grey and not in view itself.
    expect(node(`${A}#2`).getAttribute('data-external')).toBe('false')
    expect(node(`${A}#1`).getAttribute('data-external')).toBe('true')
    // Below: #4 is stuck on #3, which is outside the filter: #4 counts, #3 is a grey card.
    expect(extButton().textContent).toContain('Blocked external (1)')
    openExt()
    expect(ext(`${A}#4`).getAttribute('data-external')).toBe('false')
    expect(ext(`${A}#3`).getAttribute('data-external')).toBe('true')
    expect(screen.queryByTestId(`node-${A}#4`)).toBeNull()
  })

  it('shows the Blocked external column in a stuck chain as Waits on 1 step', () => {
    view([repo(A, [iss(1, [], BLOCKED_EXT), iss(2, [[A, 1]])])], [A])
    openExt()
    const below = screen.getByTestId('graph-scroll-blocked')
    expect(within(below).getByText('Blocked external')).toBeTruthy()
    expect(within(below).getByText('Waits on 1 step')).toBeTruthy()
    expect(within(below).queryByText('Ready to go')).toBeNull()
  })

  it('says so in one line when the top graph is empty but Blocked external is not', () => {
    view([repo(A, [iss(1, [], BLOCKED_EXT)])], [A])
    expect(screen.getByText('Nothing in view can start now.')).toBeTruthy()
    expect(screen.queryByTestId('graph-scroll')).toBeNull()
    expect(screen.queryByText('No open issues in view.')).toBeNull()
    expect(extButton()).toBeTruthy()
  })

  it('says so in one sentence when nothing is in view', () => {
    const { container } = view([repo(A, [])], [A])
    expect(screen.getByText('No open issues in view.')).toBeTruthy()
    expect(screen.getByText('Open an issue on the forge, or widen the repo or milestone filter.')).toBeTruthy()
    expect(container.querySelector('svg')).toBeNull()
    expect(screen.queryByRole('button', { name: /^Blocked external/ })).toBeNull()
  })

  it('lights a chain across both graphs', () => {
    // #3 waits on the ordinary #1 and on the stuck a/y#9; #2 has nothing to do with it.
    view([repo(A, [iss(1), iss(2), iss(3, [[A, 1], ['a/y', 9]])]), repo('a/y', [iss(9, [], BLOCKED_EXT)])], [A])
    openExt()
    fireEvent.mouseEnter(ext(`${A}#3`))
    expect(node(`${A}#1`).getAttribute('data-dimmed')).toBe('false')
    expect(node(`${A}#2`).getAttribute('data-dimmed')).toBe('true')
    expect(ext('a/y#9').getAttribute('data-dimmed')).toBe('false')
    fireEvent.mouseLeave(ext(`${A}#3`))
    fireEvent.mouseEnter(node(`${A}#1`))
    expect(ext(`${A}#3`).getAttribute('data-dimmed')).toBe('false')
    expect(node(`${A}#2`).getAttribute('data-dimmed')).toBe('true')
  })

  it('scrolls the graph horizontally in its own container', () => {
    view(CHAIN, [A])
    expect(screen.getByTestId('graph-scroll').className).toContain('overflow-x-auto')
  })

  it('marks the members of a cycle', () => {
    view([repo(A, [iss(1, [[A, 2]]), iss(2, [[A, 1]]), iss(3)])], [A])
    expect(node(`${A}#1`).getAttribute('data-cycle')).toBe('true')
    expect(within(node(`${A}#1`)).getByText('cycle')).toBeTruthy()
  })

  it('draws one arrow with an arrowhead per visible relation', () => {
    const { container } = view(CHAIN, [A])
    expect(container.querySelectorAll('path[data-from]')).toHaveLength(4)
    expect(container.querySelector('path[data-from]')?.getAttribute('marker-end')).toContain('url(#')
  })

  it('lets a real mouse take over from a touch pin', () => {
    view(CHAIN, [A])
    const a = node(`${A}#2`)
    fireEvent.pointerDown(a, { pointerType: 'touch' })
    fireEvent.click(a)
    expect(node(`${A}#3`).getAttribute('data-dimmed')).toBe('true')
    const other = node(`${A}#3`)
    fireEvent.pointerEnter(other, { pointerType: 'mouse' })
    fireEvent.mouseEnter(other)
    // hover now decides: the chain of #3 is 1 -> 3 -> 4, so #2 is dimmed and #3 is not
    expect(other.getAttribute('data-dimmed')).toBe('false')
    expect(a.getAttribute('data-dimmed')).toBe('true')
  })

  it('draws no arrow for a shown node whose only relation is a dependent in a filtered-out repo', () => {
    const { container } = view([repo(A, [iss(1)]), repo('a/y', [iss(5, [[A, 1]])])], [A])
    // #1 has a relation (so it is not "loose") but the dependent is hidden: node, no arrow.
    expect(screen.getByTestId(`node-${A}#1`)).toBeTruthy()
    expect(container.querySelectorAll('path[data-from]')).toHaveLength(0)
  })
})

describe('DepsView search', () => {
  // #1 and #5 carry the label ui; #5 is active, the rest to do.
  const REPOS = [repo(A, [iss(1, [], { label_names: ['ui'] }), iss(2, [[A, 1]]), iss(3, [[A, 1]]), iss(4, [[A, 2], [A, 3]]), iss(5, [], { status: 'In progress', label_names: ['ui'] })])]
  const render2 = (props: Partial<ComponentProps<typeof DepsView>>) => {
    const graph = buildGraph(REPOS, [])
    return render(<DepsView graph={graph} repos={REPOS} selected={new Set([A])} colors={new Map()} {...props} />)
  }
  const lit = () => [1, 2, 3, 4, 5].filter((k) => node(`${A}#${k}`).getAttribute('data-dimmed') === 'false')

  it('lights the issues the term finds and dims the rest', () => {
    render2({ search: parseQuery('title-2') })
    expect(lit()).toEqual([2])
  })

  it('finds on a label and on a number', () => {
    render2({ search: parseQuery('UI') })
    expect(lit()).toEqual([1, 5])
    cleanup()
    render2({ search: parseQuery('#4') })
    expect(lit()).toEqual([4])
  })

  it('lights only what both the legend choice and the term keep', () => {
    render2({ search: parseQuery('ui'), highlight: 'ready' })
    expect(lit()).toEqual([1])
  })

  it('lets a pointed-at chain go before the term', () => {
    render2({ search: parseQuery('title-5') })
    fireEvent.mouseEnter(node(`${A}#2`))
    expect(lit()).toEqual([1, 2, 4])
    fireEvent.mouseLeave(node(`${A}#2`))
    expect(lit()).toEqual([5])
  })

  it('opens Blocked external while forced, with the button off, and gives back its own fold after', () => {
    const repos = [repo(A, [iss(1, [], BLOCKED_EXT)])]
    const graph = buildGraph(repos, [])
    const at = (forceOpen: boolean) => (
      <DepsView graph={graph} repos={repos} selected={new Set([A])} colors={new Map()} forceOpen={{ backlog: false, blockedExternal: forceOpen }} />
    )
    const { rerender } = render(at(true))
    expect(extButton().getAttribute('aria-expanded')).toBe('true')
    expect((extButton() as HTMLButtonElement).disabled).toBe(true)
    expect(ext(`${A}#1`)).toBeTruthy()
    rerender(at(false))
    expect(extButton().getAttribute('aria-expanded')).toBe('false')
    expect((extButton() as HTMLButtonElement).disabled).toBe(false)
    expect(screen.queryByTestId(`blocked-external-${A}#1`)).toBeNull()
  })
})
