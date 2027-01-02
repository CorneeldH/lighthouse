import { createServer, type ServerResponse } from 'node:http'
import type { AddressInfo } from 'node:net'

// A fake GitHub REST API: the endpoints internal/forge/github.go reads (the issue list, comments,
// milestones and blocked_by lists the Priorities tab needs), for repo test/repo.

export interface FakeIssue {
  number: number
  title: string
  comments: string[] // comment bodies, oldest first
  milestone?: number // number of a milestone in the scenario
  blockedBy?: number[] // issues of test/repo that block this one
  closed?: boolean // closed as completed; listed only under state=closed
  labels?: string[] // label names as serve reads them in the e2e (repoconfig.DefaultLabels: needs-session, needs-action, blocked-issue, blocked-external)
}

export interface FakeMilestone {
  number: number
  title: string
  description: string
}

// Either the issues (and open milestones), or a status every request gets.
export type Scenario = { issues: FakeIssue[]; milestones?: FakeMilestone[] } | { status: number }

export interface FakeGitHub {
  url: string
  set(s: Scenario): void
  close(): Promise<void>
}

// The token the fixture gives serve; any other answers 401, as GitHub does.
export const FAKE_TOKEN = 'test'

const COMMENTS_PATH = /^\/repos\/test\/repo\/issues\/(\d+)\/comments$/
const BLOCKED_BY_PATH = /^\/repos\/test\/repo\/issues\/(\d+)\/dependencies\/blocked_by$/

function milestoneURL(n: number): string {
  return `https://github.com/test/repo/milestone/${n}`
}

function issueURL(n: number): string {
  return `https://github.com/test/repo/issues/${n}`
}

// GitHub's timestamp form, without milliseconds; later comments and higher numbers are later.
function createdAt(n: number, i: number): string {
  return new Date(Date.UTC(2026, 9, 27, 10) + n * 60_000 + i * 1_000).toISOString().replace(/\.\d{3}Z$/, 'Z')
}

function milestoneItem(m: FakeMilestone, state: 'open' | 'closed') {
  return { number: m.number, title: m.title, description: m.description, state, html_url: milestoneURL(m.number) }
}

// An issue of the list endpoints, with its milestone and the count that tells whether blockers exist.
function issueItem(issue: FakeIssue, milestones: FakeMilestone[]) {
  const milestone = milestones.find((m) => m.number === issue.milestone)
  return {
    number: issue.number,
    title: issue.title,
    html_url: issueURL(issue.number),
    comments: issue.comments.length,
    state: issue.closed ? 'closed' : 'open',
    state_reason: issue.closed ? 'completed' : null,
    closed_at: issue.closed ? '2026-10-27T10:00:00Z' : null,
    labels: (issue.labels ?? []).map((name) => ({ name })),
    milestone: milestone ? milestoneItem(milestone, 'open') : null,
    issue_dependencies_summary: { total_blocked_by: issue.blockedBy?.length ?? 0 },
  }
}

function send(res: ServerResponse, status: number, body: unknown): void {
  res.writeHead(status, { 'Content-Type': 'application/json' })
  res.end(JSON.stringify(body))
}

type Content = Extract<Scenario, { issues: FakeIssue[] }>

// The JSON body of a GET path, or null for a path the fake does not know.
function route(url: URL, { issues, milestones = [] }: Content): unknown {
  const path = url.pathname
  if (path === '/repos/test/repo/issues') {
    const closed = url.searchParams.get('state') === 'closed'
    const milestone = url.searchParams.get('milestone')
    return issues
      .filter((issue) => Boolean(issue.closed) === closed)
      .filter((issue) => milestone === null || String(issue.milestone) === milestone)
      .map((issue) => issueItem(issue, milestones))
  }
  // The one author of the comments has write access, so a wait marker of his counts.
  if (path === '/repos/test/repo/collaborators/maintainer/permission') return { role_name: 'write' }
  if (path === '/repos/test/repo/milestones') return milestones.map((m) => milestoneItem(m, 'open'))
  const blocked = BLOCKED_BY_PATH.exec(path)
  const blockedIssue = blocked && issues.find((it) => it.number === Number(blocked[1]))
  if (blockedIssue) {
    return (blockedIssue.blockedBy ?? []).map((n) => ({
      number: n,
      state: issues.find((it) => it.number === n)?.closed ? 'closed' : 'open',
      repository_url: 'https://api.github.com/repos/test/repo',
    }))
  }
  const match = COMMENTS_PATH.exec(path)
  const issue = match && issues.find((it) => it.number === Number(match[1]))
  if (!issue) return null
  return issue.comments.map((body, i) => ({
    body,
    created_at: createdAt(issue.number, i),
    html_url: `${issueURL(issue.number)}#issuecomment-${issue.number}0${i + 1}`,
    reactions: { rocket: 0 },
    user: { login: 'maintainer' },
  }))
}

export async function startFakeGitHub(): Promise<FakeGitHub> {
  let scenario: Scenario = { issues: [] }

  const server = createServer((req, res) => {
    if ('status' in scenario) {
      send(res, scenario.status, { message: `fake status ${scenario.status}` })
      return
    }
    if (req.method !== 'GET') {
      send(res, 405, { message: 'only GET' })
      return
    }
    if (req.headers.authorization !== `Bearer ${FAKE_TOKEN}`) {
      send(res, 401, { message: 'Bad credentials' })
      return
    }
    const body = route(new URL(req.url ?? '/', 'http://fake'), scenario)
    if (body !== null) {
      send(res, 200, body)
      return
    }
    send(res, 404, { message: 'Not Found' })
  })

  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve))
  const { port } = server.address() as AddressInfo
  return {
    url: `http://127.0.0.1:${port}`,
    set(s) {
      scenario = s
    },
    close() {
      server.closeAllConnections()
      return new Promise((resolve, reject) => server.close((err) => (err ? reject(err) : resolve())))
    },
  }
}
