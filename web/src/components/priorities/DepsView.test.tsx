import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import type { Issue, Repo, Run } from '@/api/lighthouse'
import { buildGraph } from '@/lib/priorities/derive'
import { assignColors } from '@/lib/priorities/palette'
import { DepsView } from './DepsView'
import type { DepsOrder } from './layout'

afterEach(cleanup)

const iss = (number: number, by: Array<[string, number]> = [], extra: Partial<Issue> = {}): Issue => ({
  number,
  title: `title-${number}`,
  url: `https://forge/${number}`,
  status: 'To do',
  labels: [],
  open_question: false,
  question_need: '',
  prio_weight: 0,
  factor: 0,
  blocked_by: by.length ? by.map(([repo, issue]) => ({ repo, issue })) : null,
  ...extra,
})
const repo = (slug: string, issues: Issue[]): Repo => ({ slug, issues, milestones: [] })

function view(repos: Repo[], selected: string[], runs: Run[] = [], depsOrder?: DepsOrder) {
  const graph = buildGraph(repos, runs)
  const nodes = [...graph.nodes.values()].filter((n) => selected.includes(n.repo))
  const colors = assignColors(
    nodes.flatMap((n) => (n.milestone ? [{ repo: n.repo, number: n.milestone.number }] : [])),
  )
  const sel = new Set(selected)
  const result = render(<DepsView graph={graph} repos={repos} selected={sel} colors={colors} depsOrder={depsOrder} />)
  return { ...result, graph, colors, selected: sel }
}
const node = (key: string) => screen.getByTestId(`node-${key}`)
const ext = (key: string) => screen.getByTestId(`blocked-external-${key}`)
const BLOCKED_EXT: Partial<Issue> = { labels: ['blocked_external'] }

const A = 'a/x'
const CHAIN = [repo(A, [iss(1), iss(2, [[A, 1]]), iss(3, [[A, 1]]), iss(4, [[A, 2], [A, 3]]), iss(5)])]

describe('DepsView', () => {
  it('names the columns after how many steps a node waits', () => {
    view([repo(A, [iss(1), iss(2, [[A, 1]]), iss(3, [[A, 2]]), iss(4, [[A, 1]])])], [A])
    expect(screen.getByText('Can start now')).toBeTruthy()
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

  it('marks a Controller issue without a run as active', () => {
    view([repo(A, [iss(1, [], { status: 'Controller' }), iss(2, [[A, 1]])])], [A])
    expect(node(`${A}#1`).getAttribute('data-state')).toBe('active')
    expect(within(node(`${A}#1`)).getByTestId('card-status').getAttribute('data-state')).toBe('active')
    expect(within(node(`${A}#1`)).getByTestId('card-strip').classList.contains('stripe')).toBe(false)
    expect(within(node(`${A}#1`)).queryByText('picked up')).toBeNull()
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

  it('underlines the number for needs session and needs action only, without a hash', () => {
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
    for (const k of [3, 4, 5]) {
      const n = within(node(`${A}#${k}`)).getByText(String(k))
      expect(n.getAttribute('data-underlined')).toBe('true')
      expect(n.className).toContain('underline')
      expect(n.className).toContain('decoration-act-mark')
    }
    expect(node(`${A}#5`).getAttribute('data-state')).toBe('needs_action')
    for (const k of [1, 6]) {
      const n = within(node(`${A}#${k}`)).getByText(String(k))
      expect(n.getAttribute('data-underlined')).toBeNull()
      expect(n.className).not.toContain('underline')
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
    expect(ext.querySelector('[data-underlined]')).toBeNull()
    expect(within(ext).getByText('a/y 9').className).not.toContain('underline')
    expect(ext.style.outline).toBe('')
    expect(ext.hasAttribute('data-needs-human')).toBe(false)
  })

  it('does not show a dependent that lives in a filtered-out repo', () => {
    view([repo(A, [iss(1)]), repo('a/y', [iss(5, [[A, 1]])])], [A])
    expect(screen.queryByTestId('node-a/y#5')).toBeNull()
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
    expect([1, 2, 3].map((k) => dimmed(node(`${A}#${k}`)))).toEqual(['true', 'false', 'true'])
    expect([4, 5].map((k) => dimmed(ext(`${A}#${k}`)))).toEqual(['false', 'true'])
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

  it('lists the blocked_external issues without a relation under the graph, with their count', () => {
    view([repo(A, [...(CHAIN[0].issues ?? []), iss(6, [], BLOCKED_EXT), iss(8, [], BLOCKED_EXT)])], [A])
    expect(screen.getByText('Blocked external (2)')).toBeTruthy()
    expect(ext(`${A}#6`).textContent).toContain('6title-6')
    expect(ext(`${A}#8`).textContent).toContain('8title-8')
  })

  it('shows a loose issue without blocked_external nowhere on the tab', () => {
    view([repo(A, [...(CHAIN[0].issues ?? []), iss(6, [], BLOCKED_EXT)])], [A])
    expect(screen.queryByText('title-5')).toBeNull()
    expect(screen.queryByTestId(`blocked-external-${A}#5`)).toBeNull()
  })

  it('keeps a blocked_external issue with a relation in the graph only', () => {
    view([repo(A, [iss(1), iss(2, [[A, 1]], BLOCKED_EXT), iss(3, [], BLOCKED_EXT), iss(4, [[A, 3]])])], [A])
    expect(node(`${A}#2`)).toBeTruthy()
    expect(node(`${A}#3`)).toBeTruthy()
    expect(screen.queryByTestId(`blocked-external-${A}#2`)).toBeNull()
    expect(screen.queryByTestId(`blocked-external-${A}#3`)).toBeNull()
    expect(screen.queryByText(/^Blocked external/)).toBeNull()
  })

  it('lists only the blocked_external issues of the filtered repos', () => {
    view([repo(A, [iss(1, [], BLOCKED_EXT)]), repo('a/y', [iss(9, [], BLOCKED_EXT)])], [A])
    expect(screen.getByText('Blocked external (1)')).toBeTruthy()
    expect(ext(`${A}#1`)).toBeTruthy()
    expect(screen.queryByTestId('blocked-external-a/y#9')).toBeNull()
  })

  it('orders the Blocked external cards by the chosen sort, then by number', () => {
    const repos = [
      repo(A, [
        iss(3, [], { ...BLOCKED_EXT, prio_weight: 5 }),
        iss(1, [], BLOCKED_EXT),
        iss(4, [], { ...BLOCKED_EXT, prio_weight: 5, factor: 2 }),
        iss(2, [], { ...BLOCKED_EXT, prio_weight: 9 }),
      ]),
    ]
    const order = () =>
      screen.getAllByTestId(/^blocked-external-/).map((el) => el.getAttribute('data-testid'))
    view(repos, [A], [], 'prio')
    expect(order()).toEqual([`blocked-external-${A}#2`, `blocked-external-${A}#4`, `blocked-external-${A}#3`, `blocked-external-${A}#1`])
    cleanup()
    view(repos, [A], [], 'crossings')
    expect(order()).toEqual([`blocked-external-${A}#1`, `blocked-external-${A}#2`, `blocked-external-${A}#3`, `blocked-external-${A}#4`])
  })

  it('shows a Blocked external issue as a full card with number, title, strip and size', () => {
    view([repo(A, [iss(1, [], BLOCKED_EXT)])], [A])
    const card = ext(`${A}#1`)
    expect(within(card).getByText('1')).toBeTruthy()
    expect(within(card).getByText('title-1').getAttribute('title')).toBe('title-1')
    expect(within(card).getByTestId('card-strip').style.background).not.toBe('')
    expect(card.style.width).toBe('210px')
    expect(card.style.height).toBe('38px')
  })

  it('keeps a card with a blocked_external label to do', () => {
    view([repo(A, [iss(1, [], BLOCKED_EXT)])], [A])
    const card = ext(`${A}#1`)
    expect(card.getAttribute('data-state')).toBe('ready')
    expect(within(card).getByTestId('card-status').getAttribute('data-state')).toBe('ready')
  })

  it('draws the cross in the status block of a blocked card, also for needs_session', () => {
    view([repo(A, [iss(1, [], BLOCKED_EXT), iss(2, [], { labels: ['needs_session', 'blocked_external'] }), iss(3), iss(4, [[A, 3]])])], [A])
    const cross = (el: HTMLElement) => within(el).getByTestId('card-status').querySelector('svg')
    expect(cross(ext(`${A}#1`))).not.toBeNull()
    expect(cross(ext(`${A}#2`))).not.toBeNull()
    expect(cross(node(`${A}#3`))).toBeNull()
  })

  it('positions a graph card absolutely through its inline style', () => {
    view(CHAIN, [A])
    const card = node(`${A}#1`)
    expect(card.style.position).toBe('absolute')
    expect(card.style.left).not.toBe('')
    expect(card.style.top).not.toBe('')
  })

  it('leaves a Blocked external card in the grid flow, not absolute', () => {
    view([repo(A, [iss(1, [], BLOCKED_EXT)])], [A])
    const card = ext(`${A}#1`)
    expect(card.style.position).not.toBe('absolute')
    expect(card.className.split(/\s+/)).not.toContain('absolute')
  })

  it('says so in one sentence and draws no svg without any relation', () => {
    const { container } = view([repo(A, [iss(1), iss(2)])], [A])
    expect(screen.getByText('No open dependencies between these issues.')).toBeTruthy()
    expect(container.querySelector('svg')).toBeNull()
  })

  it('draws no Blocked external heading without such issues', () => {
    view(CHAIN, [A])
    expect(screen.queryByText(/^Blocked external/)).toBeNull()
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
