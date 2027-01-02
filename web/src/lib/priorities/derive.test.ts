import cases from '../../../../tests/pack/fixtures/issue-state/cases.json'
import { describe, expect, it } from 'vitest'
import type { Issue, Repo, Run, Waiting } from '../../api/lighthouse'
import { showsSign } from './highlight'
import {
  backlogBlocks,
  buildGraph,
  issueState,
  isShaping,
  isUphill,
  milestoneRows,
  placeInRepo,
  priorityOrder,
  MILESTONE_FILTER_BACKLOG,
  milestoneKey,
  sortMilestoneRows,
  statusBoard,
  stuckKeys,
  depsSplit,
  doneBlocksOf,
  hasVisibleMatch,
  searchTotals,
  toBlock,
} from './derive'
import { parseQuery } from '../searchMatch'
import type { SearchDoc } from '../searchMatch'

const R = 'a/x'
const iss = (
  number: number,
  by: Array<[string, number]> = [],
  extra: Partial<Issue> = {},
): Issue => ({
  number,
  title: `t${number}`,
  url: `u${number}`,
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
const repo = (slug: string, issues: Issue[], milestones: Repo['milestones'] = []): Repo => ({
  search_url: '',
  slug,
  issues,
  milestones,
})
const n = (g: ReturnType<typeof buildGraph>, key: string) => {
  const node = g.nodes.get(key)
  if (!node) throw new Error(`missing ${key}`)
  return node
}

describe('buildGraph weight, factor and prioWeight', () => {
  it('weight: A met vijf issues op 1 stap is 5, B met twee op 1 en twee op 2 stappen is 6', () => {
    const a = [iss(2, [[R, 1]]), iss(3, [[R, 1]]), iss(4, [[R, 1]]), iss(5, [[R, 1]]), iss(6, [[R, 1]])]
    const g = buildGraph([repo(R, [iss(1), ...a])], [])
    expect(n(g, `${R}#1`).weight).toBe(5)

    const h = buildGraph(
      [
        repo(R, [
          iss(10),
          iss(11, [[R, 10]]),
          iss(12, [[R, 10]]),
          iss(13, [[R, 11]]),
          iss(14, [[R, 12]]),
        ]),
      ],
      [],
    )
    expect(n(h, `${R}#10`).weight).toBe(6)
  })

  it('weight: A→B→C geeft A = 3 (B op 1, C op 2, ook als C ook direct op A wacht)', () => {
    const g = buildGraph(
      [repo(R, [iss(1), iss(2, [[R, 1]]), iss(3, [[R, 2], [R, 1]])])],
      [],
    )
    expect(n(g, `${R}#1`).weight).toBe(3)
    expect(n(g, `${R}#2`).weight).toBe(1)
    expect(n(g, `${R}#3`).weight).toBe(0)
  })

  it('weight: een cyclus telt als één groep', () => {
    const g = buildGraph(
      [repo(R, [iss(1, [[R, 2]]), iss(2, [[R, 1]]), iss(3, [[R, 2]]), iss(4), ])],
      [],
    )
    expect(n(g, `${R}#1`).weight).toBe(1)
    expect(n(g, `${R}#2`).weight).toBe(1)

    // P (4) wacht op cyclus X↔Y (1,2): beide leden tellen
    const p = buildGraph(
      [repo(R, [iss(1, [[R, 2]]), iss(2, [[R, 1]]), iss(4, [[R, 1]])])],
      [],
    )
    expect(n(p, `${R}#1`).weight).toBe(1)
    // blocker P=5 met cyclus erachter: P = 2
    const q = buildGraph(
      [repo(R, [iss(5), iss(1, [[R, 2], [R, 5]]), iss(2, [[R, 1]])])],
      [],
    )
    expect(n(q, `${R}#5`).weight).toBe(2)
  })

  it('weight: een externe blokkerende knoop met twee wachtende issues op 1 stap heeft weight 2, factor 0 en prioWeight 0', () => {
    const g = buildGraph([repo(R, [iss(1, [['z/q', 9]]), iss(2, [['z/q', 9]])])], [])
    expect(n(g, 'z/q#9')).toMatchObject({ weight: 2, factor: 0, prioWeight: 0 })
  })

  it('factor en prioWeight komen uit issue.factor en issue.prio_weight zonder herberekening', () => {
    const g = buildGraph([repo(R, [iss(1, [], { prio_weight: 10, factor: 3 }), iss(2, [[R, 1]])])], [])
    expect(n(g, `${R}#1`)).toMatchObject({ prioWeight: 10, factor: 3 })
  })
})

describe('buildGraph wait and waits', () => {
  const wait = (issue: Issue, others: Issue[] = []) => {
    const g = buildGraph([repo(R, [...others, issue])], [])
    const node = n(g, `${R}#${issue.number}`)
    return { wait: node.wait, waits: node.waits }
  }
  it('names the lowest open blocker', () => {
    expect(wait(iss(9, [[R, 5], [R, 3]]), [iss(5), iss(3)])).toEqual({ wait: 'issue', waits: 'waits on 3' })
  })
  it('waits on external for blocked_external alone', () => {
    expect(wait(iss(9, [], { labels: ['blocked_external'] }))).toEqual({ wait: 'external', waits: 'waits on external' })
  })
  it('waits on issue for a blocked_issue label without a relation', () => {
    expect(wait(iss(9, [], { labels: ['blocked_issue'] }))).toEqual({ wait: 'issue', waits: 'waits on issue' })
  })
  it('waits on nothing without a blockade', () => {
    expect(wait(iss(9))).toEqual({ wait: 'none', waits: null })
  })
})

describe('buildGraph', () => {
  it('chain A->B->C has depth 0,1,2 and waiting 2,1,0', () => {
    const g = buildGraph([repo(R, [iss(1), iss(2, [[R, 1]]), iss(3, [[R, 2]])])], [])
    expect([1, 2, 3].map((i) => n(g, `${R}#${i}`).depth)).toEqual([0, 1, 2])
    expect([1, 2, 3].map((i) => n(g, `${R}#${i}`).waiting)).toEqual([2, 1, 0])
  })

  it('diamond counts the shared leaf once', () => {
    const g = buildGraph(
      [repo(R, [iss(1), iss(2, [[R, 1]]), iss(3, [[R, 1]]), iss(4, [[R, 2], [R, 3]])])],
      [],
    )
    expect(n(g, `${R}#1`).waiting).toBe(3)
    expect(n(g, `${R}#4`).depth).toBe(2)
  })

  it('cycle terminates; members share component and depth, do not count each other', () => {
    const g = buildGraph(
      [repo(R, [iss(1, [[R, 2]]), iss(2, [[R, 1]]), iss(3, [[R, 2]])])],
      [],
    )
    const a = n(g, `${R}#1`)
    const b = n(g, `${R}#2`)
    expect(a.cycle && b.cycle).toBe(true)
    expect(n(g, `${R}#3`).cycle).toBe(false)
    expect(a.component).toBe(b.component)
    expect(a.depth).toBe(b.depth)
    expect(a.waiting).toBe(1)
    expect(b.waiting).toBe(1)
    expect(n(g, `${R}#3`).depth).toBe(a.depth + 1)
  })

  it('counts every member of a downstream cycle component', () => {
    const g = buildGraph(
      [repo(R, [iss(1), iss(2, [[R, 1], [R, 3]]), iss(3, [[R, 2]])])],
      [],
    )
    expect(n(g, `${R}#1`).waiting).toBe(2)
  })

  it('self-loop is a cycle, terminates, and counts nobody extra', () => {
    const g = buildGraph([repo(R, [iss(1, [[R, 1]]), iss(2, [[R, 1]])])], [])
    expect(n(g, `${R}#1`)).toMatchObject({ cycle: true, depth: 0, waiting: 1 })
    expect(n(g, `${R}#2`)).toMatchObject({ cycle: false, depth: 1, waiting: 0 })
  })

  it('cross-repo cycle behaves the same', () => {
    const g = buildGraph(
      [repo('a/x', [iss(1, [['b/y', 1]])]), repo('b/y', [iss(1, [['a/x', 1]])])],
      [],
    )
    expect(n(g, 'a/x#1').cycle).toBe(true)
    expect(n(g, 'a/x#1').component).toBe(n(g, 'b/y#1').component)
    expect(n(g, 'a/x#1').waiting).toBe(0)
  })

  it('survives a long chain without recursion', () => {
    const issues = [iss(1)]
    for (let i = 2; i <= 3000; i++) issues.push(iss(i, [[R, i - 1]]))
    const g = buildGraph([repo(R, issues)], [])
    expect(n(g, `${R}#3000`).depth).toBe(2999)
  })

  it('external blocker is a titleless external node', () => {
    const g = buildGraph([repo(R, [iss(1, [['z/q', 9]])])], [])
    const ext = n(g, 'z/q#9')
    expect(ext.external).toBe(true)
    expect(ext.title).toBe('')
    expect(n(g, `${R}#1`).depth).toBeGreaterThanOrEqual(1)
    expect(g.edges).toEqual([{ from: 'z/q#9', to: `${R}#1` }])
  })

  it('an issue without blocked_by has depth 0', () => {
    const g = buildGraph([repo(R, [iss(1)])], [])
    expect(n(g, `${R}#1`).depth).toBe(0)
    expect(g.edges).toEqual([])
  })

  it('marks active and uphill from runs', () => {
    const runs: Run[] = [{ repo: R, issue: 1, state: 'open', phase: 'spec-review' }]
    const g = buildGraph([repo(R, [iss(1), iss(2)])], runs)
    expect(n(g, `${R}#1`)).toMatchObject({ active: true, uphill: true })
    expect(n(g, `${R}#2`)).toMatchObject({ active: false, uphill: false })
  })

  describe('runner', () => {
    const run = (state: Run['state']): Run[] => [{ repo: R, issue: 1, state, phase: 'implement' }]
    it('marks a live run as controller', () => {
      for (const state of ['open', 'parked'] as const) {
        const g = buildGraph([repo(R, [iss(1)])], run(state))
        expect(n(g, `${R}#1`).runner).toBe('controller')
      }
    })
    it('marks status Controller as controller', () => {
      const g = buildGraph([repo(R, [iss(1, [], { status: 'Controller' })])], [])
      expect(n(g, `${R}#1`)).toMatchObject({ runner: 'controller', controller: true, state: 'ready', active: false })
    })
    it('gives Controller with needs_session or needs_action no runner (controller is false there)', () => {
      for (const label of ['needs_session', 'needs_action']) {
        const g = buildGraph([repo(R, [iss(1, [], { status: 'Controller', labels: [label] })])], [])
        expect(n(g, `${R}#1`)).toMatchObject({ runner: null, controller: false })
      }
    })
    it('takes open_pr: Controller with only an open PR is active and a controller issue', () => {
      const g = buildGraph([repo(R, [iss(1, [], { status: 'Controller', open_pr: true }), iss(2, [], { status: 'Controller' })])], [])
      expect(n(g, `${R}#1`)).toMatchObject({ state: 'active', controller: true, runner: 'controller' })
      expect(n(g, `${R}#2`)).toMatchObject({ state: 'ready', controller: true })
    })
    it('takes the waiting list of its own repo: a waiting issue is ready and a controller issue', () => {
      const wait = (repoSlug: string): Waiting[] => [{ repo: repoSlug, issue: 1, on: 'issue', numbers: [9] }]
      const own = buildGraph([repo(R, [iss(1)])], [], wait(R))
      expect(n(own, `${R}#1`)).toMatchObject({ state: 'ready', controller: true, runner: 'controller' })
      const other = buildGraph([repo(R, [iss(1)])], [], wait('b/y'))
      expect(n(other, `${R}#1`)).toMatchObject({ controller: false, runner: null })
    })
    it('marks In progress without a run as interactive', () => {
      const g = buildGraph([repo(R, [iss(1, [], { status: 'In progress' })])], [])
      expect(n(g, `${R}#1`).runner).toBe('interactive')
    })
    it('lets a live run win over status In progress', () => {
      const g = buildGraph([repo(R, [iss(1, [], { status: 'In progress' })])], run('open'))
      expect(n(g, `${R}#1`).runner).toBe('controller')
    })
    it('gives a to-do issue and an external node no runner', () => {
      const g = buildGraph([repo(R, [iss(1, [['z/q', 9]])])], [])
      expect(n(g, `${R}#1`).runner).toBeNull()
      expect(n(g, 'z/q#9').runner).toBeNull()
    })
    it('keeps the runner on a needs_session or needs_action issue with a live run', () => {
      for (const label of ['needs_session', 'needs_action'] as const) {
        const g = buildGraph([repo(R, [iss(1, [], { labels: [label] })])], run('open'))
        expect(n(g, `${R}#1`)).toMatchObject({ state: label, runner: 'controller' })
      }
    })
  })
})

interface StateCase {
  name: string
  closed?: boolean
  labels?: string[]
  status?: string
  run?: string
  blockers?: Array<{ issue: number; state: string }>
  open_question?: boolean
  question_need?: string
  open_pr?: boolean
  waiting?: boolean
  want: { state: string; blocked: boolean; controller: boolean }
}

describe('issueState follows the shared state fixture', () => {
  const openCases = (cases as StateCase[]).filter((c) => !c.closed)
  it.each(openCases)('$name', (c) => {
    const open = (c.blockers ?? []).filter((b) => b.state === 'OPEN')
    const issue = iss(1, [], {
      status: c.status ?? '',
      labels: c.labels ?? [],
      open_question: c.open_question ?? false,
      question_need: c.question_need ?? '',
      blocked_by: open.length > 0 ? open.map((b) => ({ repo: R, issue: b.issue })) : null,
    })
    const runs: Run[] = c.run ? [{ repo: R, issue: 1, state: c.run, phase: 'sdd' }] : []
    const waiting = new Set<number>(c.waiting ? [1] : [])
    expect(issueState(issue, runs, R, waiting, c.open_pr ?? false)).toEqual(c.want)
  })
})

describe('issueState / isUphill', () => {
  const run = (state: string, phase: string): Run => ({ repo: R, issue: 1, state, phase })
  it('a done run does not make an issue active', () => {
    expect(issueState(iss(1), [run('done', 'sdd')], R, new Set(), false).state).toBe('ready')
  })
  it('a run of another issue does not make an issue active', () => {
    const other: Run = { repo: R, issue: 2, state: 'open', phase: 'sdd' }
    expect(issueState(iss(1), [other], R, new Set(), false).state).toBe('ready')
  })
  it('unknown phase is downhill, spec-review is uphill', () => {
    expect(isUphill(undefined)).toBe(false)
    expect(isUphill(run('open', 'onbekend'))).toBe(false)
    expect(isUphill(run('open', 'spec-review'))).toBe(true)
  })
})

describe('isShaping', () => {
  it.each(['Status: shaping', '  status: SHAPING  ', 'intro\nStatus: shaping\nrest'])(
    'true for %j',
    (d) => expect(isShaping(d, 3)).toBe(true),
  )
  it.each(['Status: shaping up', 'status: shaped'])('false for %j', (d) =>
    expect(isShaping(d, 3)).toBe(false),
  )
  it('empty milestone always shaping', () => {
    expect(isShaping('', 0)).toBe(true)
    expect(isShaping('', 3)).toBe(false)
  })
})

describe('milestoneRows', () => {
  const m = (number: number, done: number, open = 99, description = '') => ({
    number,
    title: `M${number}`,
    done,
    open,
    description,
    url: `u-m${number}`,
    closed: [],
  })
  const ref = (number: number) => ({ number, title: `M${number}`, state: 'open', url: `u-m${number}` })

  it('percent is done/(done+delivered open); search Open is ignored', () => {
    const rs = [repo(R, [iss(1, [], { milestone: ref(1) }), iss(2, [], { milestone: ref(1) })], [m(1, 2)])]
    const [row] = milestoneRows(rs, buildGraph(rs, []))
    expect(row).toMatchObject({ open: 2, done: 2, total: 4, percent: 0.5, empty: false })
  })

  it('takes the url from the Milestone of repo.milestones, also without issues', () => {
    const rs = [repo(R, [], [m(1, 0)])]
    const [row] = milestoneRows(rs, buildGraph(rs, []))
    expect(row.url).toBe('u-m1')
  })

  it('outside holds transitive external blockers, two layers deep, not own issues', () => {
    const rs = [
      repo(
        R,
        [
          iss(1, [[R, 2]], { milestone: ref(1) }),
          iss(2, [[R, 3]]),
          iss(3, [['z/q', 9]]),
          iss(4, [], { milestone: ref(1) }),
        ],
        [m(1, 0)],
      ),
    ]
    const [row] = milestoneRows(rs, buildGraph(rs, []))
    expect(row.outside.map((x) => x.key)).toEqual([`${R}#2`, `${R}#3`, 'z/q#9'])
    expect(row.blocks.filter((b) => b.repo === R).map((b) => b.nr)).toEqual([4, 1])
  })

  it('blocks keep a cycle together by number and put a blocker before what it blocks', () => {
    const rs = [
      repo(
        R,
        [
          iss(5, [[R, 7]], { milestone: ref(1) }),
          iss(6, [], { milestone: ref(1) }),
          iss(7, [[R, 5]], { milestone: ref(1) }),
          iss(8, [[R, 6]], { milestone: ref(1) }),
        ],
        [m(1, 0)],
      ),
    ]
    const [row] = milestoneRows(rs, buildGraph(rs, []))
    const nums = row.blocks.map((b) => b.nr)
    expect(nums.indexOf(6)).toBeLessThan(nums.indexOf(8))
    expect(Math.abs(nums.indexOf(5) - nums.indexOf(7))).toBe(1)
    expect(nums.indexOf(5)).toBeLessThan(nums.indexOf(7))
  })

  it('gives an In progress issue the active state and a plain one ready', () => {
    const rs = [
      repo(R, [iss(1, [], { milestone: ref(1), status: 'In progress' }), iss(2, [], { milestone: ref(1) })], [m(1, 0)]),
    ]
    const [row] = milestoneRows(rs, buildGraph(rs, []))
    expect(row.blocks.map((b) => [b.nr, b.state])).toEqual([[1, 'active'], [2, 'ready']])
  })

  it('empty milestone (also only not-planned) is shaping with percent 0', () => {
    const rs = [repo(R, [], [m(1, 0, 0)])]
    const [row] = milestoneRows(rs, buildGraph(rs, []))
    expect(row).toMatchObject({ empty: true, percent: 0, shaping: true })
  })

  it('shaping marker on a milestone with issues', () => {
    const rs = [repo(R, [iss(1, [], { milestone: ref(1) })], [m(1, 1, 1, 'Status: shaping')])]
    const [row] = milestoneRows(rs, buildGraph(rs, []))
    expect(row.shaping).toBe(true)
  })

  it('sortMilestoneRows puts a shaped milestone above one marked shaping (same flag as the border)', () => {
    const rs = [
      repo(
        R,
        [iss(1, [], { milestone: ref(1) }), iss(2, [], { milestone: ref(2) })],
        [m(1, 5, 1, 'Status: shaping'), m(2, 0, 1)],
      ),
    ]
    const rows = milestoneRows(rs, buildGraph(rs, []))
    expect(sortMilestoneRows(rows).map((r) => r.number)).toEqual([2, 1])
  })
})

describe('milestoneRows blocks', () => {
  const ref = { number: 1, title: 'M1', state: 'open', url: 'u-m1' }
  const closed = [
    { number: 30, title: 'c30', url: 'u30' },
    { number: 20, title: 'c20', url: 'u20' },
  ]
  const ms = (extra: Partial<NonNullable<Repo['milestones']>[number]> = {}) => ({
    number: 1,
    title: 'M1',
    done: 2,
    open: 99,
    description: '',
    url: 'u-m1',
    closed,
    ...extra,
  })
  const mk = (issues: Issue[], milestone = ms()) => {
    const rs = [repo(R, issues, [milestone])]
    return milestoneRows(rs, buildGraph(rs, []))[0]
  }

  it('groups done, needs_action, active, ready (without a cross first), needs_session in that order, by work order inside a group', () => {
    const row = mk([
      iss(1, [[R, 9]], { milestone: ref }),
      iss(7, [], { milestone: ref, labels: ['blocked_external'] }),
      iss(2, [], { milestone: ref, labels: ['needs_session'] }),
      iss(3, [], { milestone: ref }),
      iss(4, [], { milestone: ref, status: 'In progress', labels: ['needs_action'] }),
      iss(5, [[R, 3]], { milestone: ref }),
      iss(6, [], { milestone: ref, status: 'In progress' }),
      iss(9, [], { milestone: ref }),
    ])
    expect(row.blocks.map((b) => [b.nr, b.state])).toEqual([
      [20, 'done'],
      [30, 'done'],
      [4, 'needs_action'],
      [6, 'active'],
      [3, 'ready'],
      [9, 'ready'],
      [7, 'ready'],
      [1, 'ready'],
      [5, 'ready'],
      [2, 'needs_session'],
    ])
    expect(row.blocks.filter((b) => b.state === 'ready').map((b) => b.blocked)).toEqual([
      false,
      false,
      true,
      true,
      true,
    ])
    expect(row.blocks[0]).toEqual({
      nr: 20,
      repo: R,
      title: 'c20',
      url: 'u20',
      state: 'done',
      blocked: false,
      blockedIssue: false,
      blockedExternal: false,
      controller: false,
      waits: null,
      dated: false,
      doc: { repo: R, number: 20, title: 'c20', milestone: 'M1', labels: [] },
    })
  })

  it('gives a needs_action block with a blocked_external label the blockade sign, an open blocker alone not', () => {
    const row = mk([
      iss(1, [], { milestone: ref, labels: ['needs_action', 'blocked_external'] }),
      iss(2, [[R, 9]], { milestone: ref, labels: ['needs_action'] }),
    ])
    const b = (nr: number) => row.blocks.find((x) => x.nr === nr)
    expect(b(1)).toMatchObject({ state: 'needs_action', blocked: true, blockedExternal: true })
    expect(showsSign(b(1)!)).toEqual({ left: false, right: true, clock: false })
    expect(b(2)).toMatchObject({ state: 'needs_action', blocked: false, blockedIssue: false })
    expect(showsSign(b(2)!)).toEqual({ left: false, right: false, clock: false })
  })

  it('orders a group by dependency depth before number', () => {
    const row = mk([
      iss(1, [[R, 5]], { milestone: ref, labels: ['needs_session'] }),
      iss(5, [], { milestone: ref, labels: ['needs_session'] }),
    ])
    expect(row.blocks.filter((b) => b.state === 'needs_session').map((b) => b.nr)).toEqual([5, 1])
  })

  it('an outside blocker without issue data is in outside, not in blocks', () => {
    const row = mk([iss(1, [['z/q', 7]], { milestone: ref })])
    expect(row.blocks.filter((b) => b.state !== 'done').map((b) => b.nr)).toEqual([1])
    expect(row.outside).toMatchObject([{ repo: 'z/q', number: 7, external: true }])
  })

  it('no milestone issues and no closed gives shaping with percent 0, not NaN', () => {
    const row = mk([], ms({ done: 0, closed: null }))
    expect(row).toMatchObject({ blocks: [], shaping: true, percent: 0 })
  })
})

describe('sortMilestoneRows', () => {
  const row = (number: number, open: number, done: number, shaping: boolean, repo = R) =>
    ({
      repo,
      number,
      open,
      done,
      total: open + done,
      shaping,
      empty: open === 0 && done === 0,
      percent: open + done === 0 ? 0 : done / (open + done),
    }) as Parameters<typeof sortMilestoneRows>[0][number]

  it('one milestone per group, inserted in reverse, comes back as groups 1 to 4', () => {
    const shaped = row(1, 1, 3, false)
    const withDone = row(2, 2, 1, true)
    const noneDone = row(3, 4, 0, true)
    const empty = row(4, 0, 0, true)
    const sorted = sortMilestoneRows([empty, noneDone, withDone, shaped])
    expect(sorted.map((r) => r.number)).toEqual([1, 2, 3, 4])
  })

  it('group 1: highest percent first, equal percent fewest open first', () => {
    const sorted = sortMilestoneRows([row(1, 4, 4, false), row(2, 2, 2, false), row(3, 1, 9, false), row(4, 5, 5, false)])
    expect(sorted.map((r) => r.number)).toEqual([3, 2, 1, 4])
  })

  it('group 2: most finished first', () => {
    const sorted = sortMilestoneRows([row(1, 9, 1, true), row(2, 0, 5, true), row(3, 1, 3, true)])
    expect(sorted.map((r) => r.number)).toEqual([2, 3, 1])
  })

  it('group 3: most issues first', () => {
    const sorted = sortMilestoneRows([row(1, 1, 0, true), row(2, 6, 0, true), row(3, 3, 0, true)])
    expect(sorted.map((r) => r.number)).toEqual([2, 3, 1])
  })

  it('ties end on repo, then number', () => {
    const sorted = sortMilestoneRows([row(2, 0, 0, true, 'b/x'), row(9, 0, 0, true, 'a/x'), row(1, 0, 0, true, 'b/x')])
    expect(sorted.map((r) => `${r.repo}#${r.number}`)).toEqual(['a/x#9', 'b/x#1', 'b/x#2'])
  })
})

describe('dated', () => {
  const wait = { form: 'until', date: '2027-01-13' }

  it('sets dated on the node of an issue with a wait date, and on its block', () => {
    const rs = [repo(R, [iss(1, [], { labels: ['blocked_external'], wait }), iss(2, [], { labels: ['blocked_external'] })])]
    const g = buildGraph(rs, [])
    expect([n(g, `${R}#1`).dated, n(g, `${R}#2`).dated]).toEqual([true, false])
    const blocks = backlogBlocks(g, new Set([R])).map((b) => [b.nr, b.dated]).sort((a, b) => Number(a[0]) - Number(b[0]))
    expect(blocks).toEqual([[1, true], [2, false]])
  })

  it('sets dated on a block of a milestone bar', () => {
    const ref = { number: 1, title: 'M1', state: 'open', url: 'u-m1' }
    const rs = [repo(R, [iss(1, [], { milestone: ref, labels: ['blocked_external'], wait }), iss(2, [], { milestone: ref })], [{ number: 1, title: 'M1', done: 0, open: 2, description: '', url: 'u-m1', closed: [] }])]
    const [row] = milestoneRows(rs, buildGraph(rs, []))
    expect(row.blocks.map((b) => [b.nr, b.dated]).sort((a, b) => Number(a[0]) - Number(b[0]))).toEqual([[1, true], [2, false]])
  })
})

describe('backlogBlocks', () => {
  const ms = (number: number, state: string) => ({ milestone: { number, title: `M${number}`, state, url: `u-m${number}` } })

  it('holds the open issues without an open milestone, and names a closed one', () => {
    const rs = [repo(R, [iss(10), iss(30, [], ms(2, 'closed')), iss(40, [], ms(3, 'open')), iss(50, [['z/q', 7]])])]
    const blocks = backlogBlocks(buildGraph(rs, []), new Set([R]))
    expect(blocks.map((b) => [b.nr, b.closedMilestone])).toEqual([[10, null], [30, 'M2'], [50, null]])
  })

  it('groups by state like a milestone bar, with blocked last in to do', () => {
    const rs = [
      repo(R, [
        iss(1, [[R, 9]]),
        iss(2, [], { labels: ['needs_session'] }),
        iss(3, [], { status: 'In progress' }),
        iss(4, [], { labels: ['needs_action'] }),
        iss(9),
      ]),
    ]
    expect(backlogBlocks(buildGraph(rs, []), new Set([R])).map((b) => b.nr)).toEqual([4, 3, 9, 1, 2])
  })

  it('leaves out a repo that is not selected', () => {
    const rs = [repo(R, [iss(1)]), repo('b/y', [iss(2)])]
    expect(backlogBlocks(buildGraph(rs, []), new Set(['b/y'])).map((b) => b.nr)).toEqual([2])
  })
})

describe('milestone rank and priority order', () => {
  const mrow = (repo: string, number: number, rank: number | null) =>
    ({ repo, number, rank }) as Parameters<typeof priorityOrder>[0][number]
  const ids = (rows: Array<{ repo: string; number: number }>) => rows.map((r) => `${r.repo}${r.number}`)

  it('puts place 1 of every repo first, then place 2, with unranked below', () => {
    // Input is in computed order.
    const rows = [
      mrow('A', 10, 2),
      mrow('B', 20, null),
      mrow('A', 11, 1),
      mrow('B', 21, 1),
      mrow('A', 12, null),
    ]
    expect(ids(priorityOrder(rows))).toEqual(['A11', 'B21', 'A10', 'B20', 'A12'])
  })

  it('keeps computed order for equal ranks within a repo', () => {
    const rows = [mrow('A', 3, 1), mrow('A', 1, 1), mrow('A', 2, 1)]
    expect(ids(priorityOrder(rows))).toEqual(['A3', 'A1', 'A2'])
  })

  it('does not mutate its input', () => {
    const rows = [mrow('A', 1, 2), mrow('A', 2, 1)]
    priorityOrder(rows)
    expect(ids(rows)).toEqual(['A1', 'A2'])
  })

  it('placeInRepo counts ranked milestones of that repo only', () => {
    const rows = [mrow('A', 1, 5), mrow('B', 2, 1), mrow('A', 3, 2), mrow('A', 4, null)]
    expect(placeInRepo(rows, 'A', 3)).toBe(1)
    expect(placeInRepo(rows, 'A', 1)).toBe(2)
    expect(placeInRepo(rows, 'B', 2)).toBe(1)
    expect(placeInRepo(rows, 'A', 4)).toBeNull()
    expect(placeInRepo(rows, 'A', 99)).toBeNull()
  })

  it('milestoneRows reads the rank from the description', () => {
    const repos = [
      repo(R, [], [
        { number: 1, title: 'one', open: 0, done: 0, closed: null, description: 'x\nPriority: 4', url: 'u1' },
        { number: 2, title: 'two', open: 0, done: 0, closed: null, description: 'none', url: 'u2' },
      ]),
    ]
    const rows = milestoneRows(repos, buildGraph(repos, []))
    expect(rows.map((r) => r.rank)).toEqual([4, null])
  })
})

describe('statusBoard', () => {
  const ms = (number: number, closed: Array<[number, string]> = []) => ({
    number,
    title: `M${number}`,
    description: '',
    done: closed.length,
    open: 0,
    url: `u-m${number}`,
    closed: closed.map(([nr, title]) => ({ number: nr, title, url: `u${nr}` })),
  })
  const open3 = { number: 3, title: 'M3', state: 'open', url: 'u-m3' }
  const open4 = { number: 4, title: 'M4', state: 'open', url: 'u-m4' }
  const setup = () => {
    const rs = [
      repo(
        R,
        [
          iss(1, [], { milestone: open3, prio_weight: 5 }),
          iss(2, [], { milestone: open3, prio_weight: 5 }),
          iss(3, [], { milestone: open3, prio_weight: 9 }),
          iss(4, [], { milestone: open4 }),
          iss(5),
          iss(6, [], { milestone: { number: 2, title: 'Old', state: 'Closed', url: 'u-m2' } }),
          iss(7, [[R, 5]], { milestone: open3 }),
        ],
        [ms(3, [[20, 'd20'], [30, 'd30']]), ms(4, [[25, 'd25']])],
      ),
    ]
    return { rs, g: buildGraph(rs, []) }
  }
  const nums = (b: ReturnType<typeof statusBoard>, state: string) =>
    b.columns.find((c) => c.state === state)?.cards.map((c) => c.number)

  it('has five columns in fixed order and sorts by prioWeight desc then number asc', () => {
    const { rs, g } = setup()
    const b = statusBoard(rs, g, null)
    expect(b.columns.map((c) => c.state)).toEqual([
      'needs_session',
      'ready',
      'active',
      'needs_action',
      'done',
    ])
    expect(nums(b, 'ready')).toEqual([3, 1, 2, 4, 5, 6, 7])
    expect(b.open).toBe(7)
  })

  it('puts a blocked issue in its own column with the cross and what it waits on', () => {
    const { rs, g } = setup()
    const card = (b: ReturnType<typeof statusBoard>, nr: number) =>
      b.columns.flatMap((c) => c.cards).find((c) => c.number === nr)
    const b = statusBoard(rs, g, null)
    expect(card(b, 7)).toMatchObject({ state: 'ready', blocked: true, waits: 'waits on 5' })
    expect(card(b, 5)).toMatchObject({ blocked: false, waits: null })

    const rs2 = [
      repo(R, [
        iss(1, [], { labels: ['blocked_external'] }),
        iss(2, [], { labels: ['blocked_issue'] }),
        iss(3, [], { labels: ['blocked_issue', 'blocked_external'] }),
        iss(4, [], { labels: ['needs_session', 'blocked_external'] }),
        iss(5, [], { labels: ['needs_action'] }),
        iss(6, [[R, 5], [R, 2]], { labels: ['needs_action'] }),
        iss(7, [[R, 5], [R, 2]]),
      ]),
    ]
    const b2 = statusBoard(rs2, buildGraph(rs2, []), null)
    expect(card(b2, 1)?.waits).toBe('waits on external')
    expect(card(b2, 2)?.waits).toBe('waits on issue')
    expect(card(b2, 3)?.waits).toBe('waits on issue')
    expect(card(b2, 4)).toMatchObject({ state: 'needs_session', blocked: true, waits: 'waits on external' })
    expect(card(b2, 5)).toMatchObject({ state: 'needs_action', blocked: false, waits: null })
    // needs_action shows without a blockade flag, also with an open blocker.
    expect(card(b2, 6)).toMatchObject({ state: 'needs_action', blocked: false, waits: null })
    // Without needs_action the same blockers name the lowest open one.
    expect(card(b2, 7)).toMatchObject({ state: 'ready', blocked: true, waits: 'waits on 2' })
  })

  it('sinks blocked_external in to do, keeps a Controller issue without run or PR in to do and keeps needs_session apart from needs_action', () => {
    const rs = [
      repo(R, [
        iss(1, [], { labels: ['blocked_external'], prio_weight: 9 }),
        iss(2),
        iss(3, [], { status: 'Controller', prio_weight: 9 }),
        iss(4, [], { status: 'In progress' }),
        iss(5, [], { labels: ['needs_session'], prio_weight: 9 }),
        iss(6, [], { open_question: true, question_need: 'decide' }),
        iss(7, [], { labels: ['needs_session'], open_question: true, question_need: 'decide' }),
      ]),
    ]
    const b = statusBoard(rs, buildGraph(rs, []), null)
    expect(nums(b, 'ready')).toEqual([3, 2, 1])
    expect(nums(b, 'active')).toEqual([4])
    // An open question of any kind is a Doen item; needs_session alone stays shaping.
    expect(nums(b, 'needs_action')).toEqual([6, 7])
    expect(nums(b, 'needs_session')).toEqual([5])
  })

  it('sorts not waiting first, then waits on issue, then waits on external, before the weight', () => {
    const rs = [
      repo(R, [
        iss(1, [], { labels: ['blocked_external'], prio_weight: 9 }),
        iss(2, [], { labels: ['blocked_issue'], prio_weight: 5 }),
        iss(3),
        iss(4, [[R, 3]]),
        iss(5, [], { labels: ['needs_session', 'blocked_external'], prio_weight: 9 }),
        iss(6, [], { labels: ['needs_session'] }),
      ]),
    ]
    const b = statusBoard(rs, buildGraph(rs, []), null)
    expect(nums(b, 'ready')).toEqual([3, 2, 4, 1])
    expect(nums(b, 'needs_session')).toEqual([6, 5])
    const wait = (nr: number) => b.columns.flatMap((c) => c.cards).find((c) => c.number === nr)?.wait
    expect([1, 2, 3, 4].map(wait)).toEqual(['external', 'issue', 'none', 'issue'])
  })

  it('names a dated blockade by its date, also with an open blocker, and keeps external without one', () => {
    const until = { form: 'until', date: '2027-01-13' }
    const rs = [
      repo(R, [
        iss(1, [], { labels: ['blocked_external'], wait: until }),
        iss(2, [], { labels: ['blocked_external'], wait: { form: 'check_on', date: '2027-01-13' } }),
        iss(3, [], { labels: ['blocked_external'] }),
        iss(4, [[R, 3]], { labels: ['blocked_external', 'blocked_issue'], wait: until }),
      ]),
    ]
    const b = statusBoard(rs, buildGraph(rs, []), null)
    const card = (nr: number) => b.columns.flatMap((c) => c.cards).find((c) => c.number === nr)
    expect(card(1)).toMatchObject({ wait: 'dated', waits: 'waits until 2027-01-13', dated: true, waitForm: 'until' })
    expect(card(2)).toMatchObject({ wait: 'dated', waits: 'check on 2027-01-13', dated: true, waitForm: 'check_on' })
    expect(card(3)).toMatchObject({ wait: 'external', waits: 'waits on external', dated: false, waitForm: null })
    expect(card(4)).toMatchObject({ wait: 'dated', waits: 'waits until 2027-01-13' })
    // Dated sorts after external inside a column.
    expect(nums(b, 'ready')).toEqual([3, 1, 2, 4])
  })

  it('leaves a dated card out of a filter without dated, also with external on', () => {
    const rs = [repo(R, [iss(1, [], { labels: ['blocked_external'], wait: { form: 'until', date: '2027-01-13' } }), iss(2, [], { labels: ['blocked_external'] })])]
    const g = buildGraph(rs, [])
    expect(nums(statusBoard(rs, g, null, new Set(['external'])), 'ready')).toEqual([2])
    expect(nums(statusBoard(rs, g, null, new Set(['dated'])), 'ready')).toEqual([1])
  })

  it('filters on what a card waits on and counts only the cards shown', () => {
    const { rs, g } = setup()
    const b = statusBoard(rs, g, null, new Set(['issue']))
    expect(nums(b, 'ready')).toEqual([7])
    expect(nums(b, 'done')).toEqual([])
    expect(b.open).toBe(1)
    const all = statusBoard(rs, g, null, new Set(['none', 'issue', 'external', 'dated']))
    expect(all.columns).toEqual(statusBoard(rs, g, null).columns)
  })

  it('needs_action column: open question sorts before label-only', () => {
    const rs = [
      repo(R, [
        iss(1, [], { labels: ['needs_action'] }),
        iss(2, [], { open_question: true, question_need: 'do' }),
      ]),
    ]
    const b = statusBoard(rs, buildGraph(rs, []), null)
    expect(nums(b, 'needs_action')).toEqual([2, 1])
  })

  it('needs_session column has no tier: an equal weight sorts on number', () => {
    const rs = [
      repo(R, [
        iss(1, [], { labels: ['needs_session'] }),
        iss(2, [], { labels: ['needs_session'], open_question: true, question_need: 'decide' }),
        iss(3, [], { labels: ['needs_session'] }),
      ]),
    ]
    const b = statusBoard(rs, buildGraph(rs, []), null)
    expect(nums(b, 'needs_session')).toEqual([1, 3])
    expect(nums(b, 'needs_action')).toEqual([2])
  })

  it('puts no-milestone and closed-milestone issues under backlog with milestone null', () => {
    const { rs, g } = setup()
    const b = statusBoard(rs, g, new Set([MILESTONE_FILTER_BACKLOG]))
    expect(nums(b, 'ready')).toEqual([5, 6])
    expect(b.columns.flatMap((c) => c.cards).every((c) => c.milestone === null)).toBe(true)
    expect(nums(b, 'done')).toEqual([])
  })

  it('filters on a milestone key, ignores unknown keys, and done follows the filter', () => {
    const { rs, g } = setup()
    const f = statusBoard(rs, g, new Set([milestoneKey(R, 3)]))
    expect(nums(f, 'ready')).toEqual([3, 1, 2, 7])
    expect(nums(f, 'done')).toEqual([30, 20])
    expect(f.open).toBe(4)
    const f2 = statusBoard(rs, g, new Set([milestoneKey(R, 3), milestoneKey(R, 99)]))
    expect(f2.columns).toEqual(f.columns)
    const d = f.columns[4].cards[0]
    expect(d).toMatchObject({ state: 'done', runner: null, blocked: false, waits: null, wait: 'none', milestone: { number: 3 } })
  })

  it('lists done newest first across milestones without counting them in open', () => {
    const { rs, g } = setup()
    const b = statusBoard(rs, g, null)
    expect(nums(b, 'done')).toEqual([30, 25, 20])
    expect(b.open).toBe(7)
  })
})

describe('buildGraph characterization', () => {
  it('buildGraph: diamant geeft vaste depth, waiting en weight', () => {
    // A -> B, A -> C, B -> D, C -> D (an edge runs from blocker to blocked issue).
    const rs = [
      repo(R, [iss(1), iss(2, [[R, 1]]), iss(3, [[R, 1]]), iss(4, [[R, 2], [R, 3]])]),
    ]
    const g = buildGraph(rs, [])
    const pick = (nr: number) => {
      const { depth, waiting, weight } = n(g, `${R}#${nr}`)
      return { depth, waiting, weight }
    }
    expect(pick(1)).toEqual({ depth: 0, waiting: 3, weight: 4 })
    expect(pick(2)).toEqual({ depth: 1, waiting: 1, weight: 1 })
    expect(pick(3)).toEqual({ depth: 1, waiting: 1, weight: 1 })
    expect(pick(4)).toEqual({ depth: 2, waiting: 0, weight: 0 })
  })
})

describe('milestoneRows characterization', () => {
  it('milestoneRows: ongeblokkeerde rijen staan vóór geblokkeerde', () => {
    const ref = { number: 1, title: 'M1', state: 'open', url: 'u-m1' }
    const m = { number: 1, title: 'M1', done: 0, open: 99, description: '', url: 'u-m1', closed: [] }
    // #1 is blocked and sorts first by number at equal depth; #2 and #3 are unblocked.
    const rs = [
      repo(
        R,
        [
          iss(1, [], { milestone: ref, labels: ['blocked_external'] }),
          iss(2, [], { milestone: ref }),
          iss(3, [], { milestone: ref }),
        ],
        [m],
      ),
    ]
    const [row] = milestoneRows(rs, buildGraph(rs, []))
    const ready = row.blocks.filter((b) => b.state === 'ready')
    expect(ready.map((b) => [b.nr, b.blocked])).toEqual([
      [2, false],
      [3, false],
      [1, true],
    ])
  })
})

describe('stuckKeys and depsSplit', () => {
  const EXT = { labels: ['blocked_external'] }
  const mstone = (number: number, state: string) => ({ milestone: { number, title: `M${number}`, state, url: `u-m${number}` } })
  const k = (nr: number) => `${R}#${nr}`
  const split = (rs: Repo[], sel: ReadonlySet<string> = new Set([R]), f: ReadonlySet<string> | null = null) => {
    const s = depsSplit(rs, buildGraph(rs, []), sel, f)
    return { ready: s.ready.map((x) => x.number).sort((a, b) => a - b), stuck: s.stuck.map((x) => x.number).sort((a, b) => a - b) }
  }

  it('stuckKeys marks an issue that carries blocked_external', () => {
    const rs = [repo(R, [iss(1, [], EXT), iss(2)])]
    expect([...stuckKeys(rs, buildGraph(rs, []))]).toEqual([k(1)])
  })

  it('stuckKeys marks every issue that waits on a stuck issue, directly or through a chain', () => {
    const rs = [repo(R, [iss(1, [], EXT), iss(2, [[R, 1]]), iss(3, [[R, 2]]), iss(4)])]
    expect([...stuckKeys(rs, buildGraph(rs, []))].sort()).toEqual([k(1), k(2), k(3)])
  })

  it('stuckKeys does not mark the ordinary blocker of a stuck issue', () => {
    const rs = [repo(R, [iss(1), iss(2, [], EXT), iss(3, [[R, 1], [R, 2]])])]
    const set = stuckKeys(rs, buildGraph(rs, []))
    expect(set.has(k(1))).toBe(false)
    expect(set.has(k(3))).toBe(true)
  })

  it('stuckKeys ends on a cycle that holds a blocked_external issue', () => {
    const rs = [repo(R, [iss(1, [[R, 2]], EXT), iss(2, [[R, 1]])])]
    expect([...stuckKeys(rs, buildGraph(rs, []))].sort()).toEqual([k(1), k(2)])
  })

  it('depsSplit puts a loose issue without relation in ready', () => {
    expect(split([repo(R, [iss(1)])])).toEqual({ ready: [1], stuck: [] })
  })

  it('depsSplit puts an active issue and an issue nothing waits on in ready', () => {
    const rs = [repo(R, [iss(1, [], { labels: ['needs_session'] }), iss(2, [[R, 1]]), iss(3)])]
    expect(split(rs)).toEqual({ ready: [1, 2, 3], stuck: [] })
  })

  it('depsSplit keeps a blocked_issue label without relation in ready', () => {
    expect(split([repo(R, [iss(1, [], { labels: ['blocked_issue'] })])])).toEqual({ ready: [1], stuck: [] })
  })

  it('depsSplit puts a blocked_external issue that also waits on an ordinary issue in stuck only', () => {
    const rs = [repo(R, [iss(1), iss(2, [[R, 1]], EXT)])]
    expect(split(rs)).toEqual({ ready: [1], stuck: [2] })
  })

  it('depsSplit puts an issue that waits on an ordinary and a stuck issue in stuck only', () => {
    const rs = [repo(R, [iss(1), iss(2, [], EXT), iss(3, [[R, 1], [R, 2]])])]
    expect(split(rs)).toEqual({ ready: [1], stuck: [2, 3] })
  })

  it('depsSplit leaves a stuck issue in stuck when its blocker falls outside the milestone filter', () => {
    const rs = [repo(R, [iss(1, [], { ...EXT, ...mstone(1, 'open') }), iss(2, [[R, 1]], mstone(2, 'open'))])]
    expect(split(rs, new Set([R]), new Set([milestoneKey(R, 2)]))).toEqual({ ready: [], stuck: [2] })
  })

  it('depsSplit counts an issue without milestone only when the backlog key is on', () => {
    const rs = [repo(R, [iss(1), iss(2, [], mstone(1, 'open'))])]
    expect(split(rs, new Set([R]), new Set([MILESTONE_FILTER_BACKLOG]))).toEqual({ ready: [1], stuck: [] })
    expect(split(rs, new Set([R]), new Set([milestoneKey(R, 1)]))).toEqual({ ready: [2], stuck: [] })
  })

  it('depsSplit lets a repo outside selected out of both lists', () => {
    const rs = [repo(R, [iss(1), iss(2, [], EXT)]), repo('b/y', [iss(1), iss(2, [], EXT)])]
    const s = depsSplit(rs, buildGraph(rs, []), new Set([R]))
    expect([...s.ready, ...s.stuck].every((x) => x.repo === R)).toBe(true)
    expect(s.ready.length + s.stuck.length).toBe(2)
  })

  it('depsSplit counts an issue in a closed milestone as backlog, in ready or stuck', () => {
    const rs = [repo(R, [iss(1, [], mstone(1, 'closed')), iss(2, [], { ...EXT, ...mstone(1, 'closed') })])]
    expect(split(rs, new Set([R]), new Set([MILESTONE_FILTER_BACKLOG]))).toEqual({ ready: [1], stuck: [2] })
    expect(split(rs, new Set([R]), new Set([milestoneKey(R, 1)]))).toEqual({ ready: [], stuck: [] })
  })
})

describe('blockade kinds', () => {
  const kinds = (extra: Partial<Issue>, by: Array<[string, number]> = []) => {
    const g = buildGraph([repo(R, [iss(1, by, extra), iss(2)])], [])
    return n(g, `${R}#1`)
  }

  it('derives blockedIssue from the label', () => {
    const node = kinds({ labels: ['blocked_issue'] })
    expect([node.blockedIssue, node.blockedExternal]).toEqual([true, false])
  })

  it('derives blockedExternal from the label', () => {
    const node = kinds({ labels: ['blocked_external'] })
    expect([node.blockedIssue, node.blockedExternal]).toEqual([false, true])
  })

  it('sets both with both labels', () => {
    const node = kinds({ labels: ['blocked_issue', 'blocked_external'] })
    expect([node.blockedIssue, node.blockedExternal]).toEqual([true, true])
  })

  it('sets blockedIssue on an open blocker without a label', () => {
    const g = buildGraph([repo(R, [iss(1), iss(2, [[R, 1]])])], [])
    expect([n(g, `${R}#2`).blockedIssue, n(g, `${R}#2`).blockedExternal]).toEqual([true, false])
  })

  it('sets blockedExternal and dated on a dated blockade, wait unchanged', () => {
    const node = kinds({ labels: ['blocked_external'], wait: { form: 'until', date: '2027-01-13' } })
    expect([node.blockedExternal, node.dated, node.wait]).toEqual([true, true, 'dated'])
  })

  it('keeps external false in view and true on a placeholder', () => {
    const g = buildGraph([repo(R, [iss(1, [['b/y', 9]])])], [])
    expect(n(g, `${R}#1`).external).toBe(false)
    expect(n(g, 'b/y#9').external).toBe(true)
  })

  it('keeps the raw flags on needs_action', () => {
    const node = kinds({ labels: ['needs_action', 'blocked_external'] })
    expect([node.state, node.blockedExternal]).toEqual(['needs_action', true])
  })

  it('carries the flags to blocks and status cards', () => {
    const rs = [repo(R, [iss(1, [], { labels: ['blocked_issue'] })])]
    const [b] = backlogBlocks(buildGraph(rs, []), new Set([R]))
    expect([b.blockedIssue, b.blockedExternal]).toEqual([true, false])
  })
})

describe('search doc and filters', () => {
  const ref = { number: 1, title: 'M1', state: 'open', url: 'u-m1' }
  const closedRef = { number: 2, title: 'Old', state: 'closed', url: 'u-m2' }
  const q = parseQuery

  it('toBlock of an open node carries milestone title and label names in doc', () => {
    const g = buildGraph([repo(R, [iss(1, [], { milestone: ref, label_names: ['bug'] })])], [])
    expect(toBlock(n(g, `${R}#1`)).doc).toEqual({
      repo: R,
      number: 1,
      title: 't1',
      milestone: 'M1',
      labels: ['bug'],
    })
  })

  it('doneBlocksOf carries number, title, repo and milestone title, no labels', () => {
    const closed = [{ number: 9, title: 'gone', url: 'u9' }]
    const m = { number: 1, title: 'M1', done: 1, open: 0, description: '', url: 'u', closed }
    expect(doneBlocksOf(m, R)[0].doc).toEqual({
      repo: R,
      number: 9,
      title: 'gone',
      milestone: 'M1',
      labels: [],
    })
  })

  it('backlogBlocks keeps only hits, also a block of a closed milestone by number', () => {
    const rs = [
      repo(R, [iss(10), iss(30, [], { milestone: closedRef }), iss(50, [], { label_names: ['Bug'] })]),
    ]
    const g = buildGraph(rs, [])
    const nrs = (s: string) => backlogBlocks(g, new Set([R]), q(s)).map((b) => b.nr)
    expect(nrs('30')).toEqual([30])
    expect(nrs('bug')).toEqual([50])
    expect(nrs('old')).toEqual([30])
    expect(nrs('zzz')).toEqual([])
    expect(nrs('')).toEqual([10, 30, 50])
  })

  describe('statusBoard', () => {
    const closed = [
      { number: 20, title: 'alpha done', url: 'u20' },
      { number: 21, title: 'beta done', url: 'u21' },
    ]
    const m = { number: 1, title: 'M1', done: 2, open: 0, description: '', url: 'u-m1', closed }
    const rs = [
      repo(
        R,
        [iss(1, [], { title: 'fix 20' }), iss(2), iss(3, [], { title: 'alpha' }), iss(20, [], { title: 'other' })],
        [m],
      ),
    ]
    const g = buildGraph(rs, [])
    const nums = (b: ReturnType<typeof statusBoard>, state: string) =>
      b.columns.find((c) => c.state === state)?.cards.map((c) => c.number)
    const board = (s: string) => statusBoard(rs, g, null, null, q(s))

    it('filters open and closed cards; a closed hit stays in done', () => {
      expect(nums(board('alpha'), 'done')).toEqual([20])
      expect(nums(board('alpha'), 'ready')).toEqual([3])
      expect(nums(board('21'), 'done')).toEqual([21])
      expect(nums(board('21'), 'ready')).toEqual([])
    })

    it('puts a number hit first in its column, then the existing order', () => {
      expect(nums(statusBoard(rs, g, null), 'ready')).toEqual([1, 2, 3, 20])
      expect(nums(board('20'), 'ready')).toEqual([20, 1])
    })

    it('without a term leaves the columns identical and open as the button count', () => {
      expect(board('  ').columns).toEqual(statusBoard(rs, g, null).columns)
      expect(statusBoard(rs, g, null).open).toBe(4)
      expect(board('alpha').open).toBe(1)
    })
  })

  describe('searchTotals and hasVisibleMatch', () => {
    const d = (number: number, title = 't'): SearchDoc => ({
      repo: R,
      number,
      title,
      milestone: null,
      labels: [],
    })
    const docs = [d(123), d(4, 'x'), d(5, 'x')]

    it('counts found of total over the docs given, a closed one included', () => {
      expect(searchTotals('milestones', docs, q('123'))).toEqual({ found: 1, total: 3 })
      expect(searchTotals('status', docs, q('x'))).toEqual({ found: 2, total: 3 })
      expect(searchTotals('deps', docs, q(''))).toEqual({ found: 3, total: 3 })
    })

    it('hasVisibleMatch is true on a hit, false on none, true without a term', () => {
      expect(hasVisibleMatch('deps', docs, q('123'))).toBe(true)
      expect(hasVisibleMatch('deps', docs, q('nope'))).toBe(false)
      expect(hasVisibleMatch('deps', [], q(''))).toBe(true)
      expect(hasVisibleMatch('deps', [], q('a'))).toBe(false)
    })
  })
})
