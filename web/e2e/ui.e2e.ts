import type { FakeIssue } from './fake-github.ts'
import { expect, PLANNED, test } from './fixtures.ts'
import { ERROR_TEXT_FAILURE, expectPresent, expectRegions, openStripBlock, TAB_HASH, type TabName } from './regions.ts'
import { mockDirection } from './direction-fixture.ts'
import { mockSteer, openSteerEntries } from './steer-fixture.ts'

// Real protocol headers, so the test also exercises the classification in the server.
const QUESTION_AB = '🤖 Vraag · fase plan\n\nKies A of B?'
const QUESTION_CD = '🤖 Vraag · fase plan\n\nKies C of D?'
const RETURNED = '🤖 Teruggegeven\nreden: geen worktree'

// The returned issue carries a needs label: without one it waits on nobody and stays off the Inbox.
const FULL: FakeIssue[] = [
  { number: 11, title: 'First question', comments: [QUESTION_AB] },
  { number: 12, title: 'Second question', comments: [QUESTION_CD] },
  { number: 13, title: 'Handed back', comments: [RETURNED], labels: ['needs-action'] },
]

const STACKS = ['Needs action now', 'Needs session now']

test('full: the stacks and the usage windows', async ({ page, github, lighthouse }) => {
  github.set({ issues: FULL })
  await page.goto(await lighthouse.start({ token: true, cache: 'fresh' }))
  await expect(page).toHaveTitle('lighthouse · Inbox')
  await expect(page.getByRole('region', { name: 'Inbox' })).toBeVisible()

  const action = page.getByRole('region', { name: 'Needs action now' })
  const first = action.getByRole('listitem').filter({ hasText: 'test/repo#11' })
  await expect(first.getByRole('link', { name: 'First question' })).toHaveAttribute(
    'href',
    '/api/latest-comment?repo=test%2Frepo&issue=11',
  )
  await expect(first.getByText('Kies A of B?')).toBeVisible()
  await expect(first.getByRole('link', { name: 'answer' })).toHaveAttribute(
    'href',
    'https://github.com/test/repo/issues/11#issuecomment-1101',
  )
  const second = action.getByRole('listitem').filter({ hasText: 'test/repo#12' })
  await expect(second.getByRole('link', { name: 'Second question' })).toHaveAttribute(
    'href',
    '/api/latest-comment?repo=test%2Frepo&issue=12',
  )
  await expect(second.getByText('Kies C of D?')).toBeVisible()

  const handedBack = action.getByRole('listitem').filter({ hasText: 'test/repo#13' })
  await expect(handedBack.getByRole('link', { name: 'Handed back' })).toHaveAttribute(
    'href',
    '/api/latest-comment?repo=test%2Frepo&issue=13',
  )
  await expect(handedBack.getByText('returned: geen worktree')).toBeVisible()
  await expect(page.getByRole('region', { name: 'Needs session now' })).toContainText('Nothing needs a session.')

  const claudeSession = page.getByRole('group', { name: 'Claude session' })
  await expect(claudeSession).toContainText('42%')
  await expect(claudeSession).toContainText('resets')
  await expect(page.getByRole('group', { name: 'Claude week' })).toContainText('73%')
  const codexSession = page.getByRole('group', { name: 'Codex session' })
  await expect(codexSession).toContainText('not measurable')
  await expect(codexSession).not.toContainText(/%/)
})

test('#controller, the old name of the landing tab, lands on the Inbox', async ({ page, github, lighthouse }) => {
  github.set({ issues: [] })
  await page.goto(`${await lighthouse.start({ token: true, cache: 'fresh' })}/#controller`)
  await expect(page.getByRole('tab', { name: 'Inbox' })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('region', { name: 'Needs action now' })).toBeVisible()
})

test('#priorities, the old name of the Intent tab, lands on Intent', async ({ page, github, lighthouse }) => {
  github.set(PLANNED)
  const url = await lighthouse.start({ token: true, cache: 'fresh' })
  await mockDirection(page)
  await page.goto(`${url}/#priorities`)
  await expect(page.getByRole('tab', { name: 'Intent' })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('region', { name: 'Priorities', exact: true })).toBeVisible()
})

test('an issue link redirects to the newest comment of the issue', async ({ page, github, lighthouse }) => {
  github.set({ issues: [{ number: 11, title: 'First question', comments: ['eerste', QUESTION_AB] }] })
  await page.goto(await lighthouse.start({ token: true, cache: 'fresh' }))
  const link = page.getByRole('region', { name: 'Needs action now' }).getByRole('link', { name: 'test/repo#11' })
  const href = await link.getAttribute('href')
  expect(href).toBe('/api/latest-comment?repo=test%2Frepo&issue=11')

  const res = await page.request.get(new URL(href!, page.url()).href, { maxRedirects: 0 })
  expect(res.status()).toBe(302)
  expect(res.headers()['location']).toBe('https://github.com/test/repo/issues/11#issuecomment-1102')
})

test('empty: no issues and an old Claude cache', async ({ page, github, lighthouse }) => {
  github.set({ issues: [] })
  await page.goto(await lighthouse.start({ token: true, cache: 'old' }))

  await expect(page.getByRole('region', { name: 'Needs action now' })).toContainText('Nothing needs your action.')
  await expect(page.getByRole('region', { name: 'Needs session now' })).toContainText('Nothing needs a session.')
  // A fresh database has no tick state: the block reads it without the forge.
  await openStripBlock(page, 'Running', 'Running runs')
  await expect(page.getByRole('region', { name: 'Running runs' })).toContainText('No running runs')
  await expect(page.getByRole('group', { name: 'Claude session' })).toContainText('stale')
})

// A failing repo is no 502 any more: one line names it above the stacks, which never say that
// nothing needs you.
test('the forge answers 500: a line above the stacks names the repo and the failure', async ({ page, github, lighthouse }) => {
  github.set({ status: 500 })
  await page.goto(await lighthouse.start({ token: true, cache: 'none' }))

  await expect(page.getByRole('region', { name: 'Inbox' }).getByRole('alert')).toContainText(/^test\/repo: forge GET .*status 500/, { timeout: 10_000 })
  for (const name of STACKS) {
    await expect(page.getByRole('region', { name }).getByRole('alert')).toHaveCount(0)
    await expect(page.getByRole('region', { name })).not.toContainText('Nothing needs')
  }
  await expect(page.getByRole('group', { name: 'Claude session' })).toContainText('not measurable')
})

// A repo serve cannot open is a failed source with the reason, not a 503 of the whole Inbox.
test('no token: serve names the repo it cannot read, even when the test process has one', async ({ page, github, lighthouse }) => {
  github.set({ issues: FULL })
  const saved = { GITHUB_TOKEN: process.env.GITHUB_TOKEN, GH_TOKEN: process.env.GH_TOKEN }
  process.env.GITHUB_TOKEN = 'x'
  process.env.GH_TOKEN = 'x'
  try {
    await page.goto(await lighthouse.start({ token: false, cache: 'fresh' }))
  } finally {
    for (const [key, value] of Object.entries(saved)) {
      if (value === undefined) delete process.env[key]
      else process.env[key] = value
    }
  }

  // No retry recovers a repo serve could not open, so the line does not promise one.
  const line = page.getByRole('region', { name: 'Inbox' }).getByRole('alert')
  await expect(line).toContainText(/^test\/repo: no GitHub token: set GH_TOKEN or GITHUB_TOKEN/)
  await expect(line).not.toContainText('retries')
  for (const name of STACKS) {
    await expect(page.getByRole('region', { name })).not.toContainText('Nothing needs')
  }
})

test('refresh: a new question appears without a reload', async ({ page, github, lighthouse }) => {
  github.set({ issues: [] })
  await page.goto(await lighthouse.start({ token: true, cache: 'fresh' }))
  const action = page.getByRole('region', { name: 'Needs action now' })
  await expect(action).toContainText('Nothing needs your action.')
  // A reload or navigation would drop this property.
  await page.evaluate(() => {
    ;(globalThis as unknown as Record<string, unknown>).e2eSamePage = true
  })

  github.set({ issues: [FULL[0]] })
  // Refresh reads the overview serve rebuilds in the background: click until that rebuild is in.
  await expect(async () => {
    await page.getByRole('button', { name: 'Refresh' }).click()
    await expect(action.getByText('Kies A of B?')).toBeVisible({ timeout: 500 })
  }).toPass()
  expect(await page.evaluate(() => (globalThis as unknown as Record<string, unknown>).e2eSamePage)).toBe(true)
})

// The last good stack stays after a failed refresh, under a line with the failure and the time of
// that data, so it never reads as current.
test('a failed refresh keeps the last good stack under a line with the time of its data', async ({ page, github, lighthouse }) => {
  github.set({ issues: FULL })
  await page.goto(await lighthouse.start({ token: true, cache: 'fresh' }))
  const action = page.getByRole('region', { name: 'Needs action now' })
  await expect(action.getByText('Kies A of B?')).toBeVisible()

  github.set({ status: 500 })
  // As above: click until the failed background rebuild reaches the page.
  await expect(async () => {
    await page.getByRole('button', { name: 'Refresh' }).click()
    await expect(page.getByRole('region', { name: 'Inbox' }).getByRole('alert')).toContainText(/^test\/repo: refresh failed, showing data from \d\d:\d\d\./, { timeout: 500 })
  }).toPass()
  await expect(action.getByText('Kies A of B?')).toBeVisible()
})

// The colours of each theme are measured by design.e2e.ts and the token tests; here only the choice.
test('the theme toggle forces dark or light and keeps the choice', async ({ page, github, lighthouse }) => {
  github.set({ issues: [] })
  const url = await lighthouse.start({ token: true, cache: 'fresh' })
  const html = page.locator('html')
  const theme = page.getByRole('group', { name: 'Theme' })

  // Dark forced on a light system.
  await page.emulateMedia({ colorScheme: 'light' })
  await page.goto(url)
  await theme.getByRole('button', { name: 'Dark' }).click()
  await expect(html).toHaveAttribute('data-theme', 'dark')
  await page.reload()
  await expect(theme.getByRole('button', { name: 'Dark' })).toHaveAttribute('aria-pressed', 'true')
  await expect(html).toHaveAttribute('data-theme', 'dark')

  // Light forced on a dark system.
  await page.emulateMedia({ colorScheme: 'dark' })
  await theme.getByRole('button', { name: 'Light' }).click()
  await expect(html).toHaveAttribute('data-theme', 'light')
  await page.reload()
  await expect(theme.getByRole('button', { name: 'Light' })).toHaveAttribute('aria-pressed', 'true')
  await expect(html).toHaveAttribute('data-theme', 'light')

  // Back to System: no forced theme.
  await theme.getByRole('button', { name: 'System' }).click()
  await expect(html).not.toHaveAttribute('data-theme', /.+/)
})

// The trajectory internal/telemetry/report/e2efixture writes: one review, one finding, one recovery.
const FIXTURE_REPO = 'test/telemetry'
const CORRELATION = 'Observed, not caused: reviews run more often on hard issues.'

test('telemetry: tab shows components, timeline, trajectories and coverage', async ({ page, github, lighthouse }) => {
  github.set({ issues: [] })
  await page.goto(`${await lighthouse.start({ token: true, cache: 'fresh', telemetry: true })}/#telemetry`)
  await expect(page.getByRole('tab', { name: 'Telemetry' })).toHaveAttribute('aria-selected', 'true')
  for (const name of ['Components', 'Timeline', 'Trajectories', 'Coverage']) {
    await expect(page.getByRole('region', { name, exact: true })).toBeVisible()
  }

  const planReview = page.getByRole('region', { name: 'plan_review', exact: true })
  await expect(planReview).toContainText(CORRELATION)
  // The one trajectory has a plan review: it is in the "with" group with one review that found something.
  // The row header also carries the group size, so match "with" as a whole word ("without" is the other group).
  const withRow = planReview.getByRole('row').filter({ has: page.getByRole('rowheader', { name: /^with\b/ }) })
  await expect(withRow).toContainText('100%')
  await expect(withRow).toContainText('1 trajectories · 1 reviews')
  await expect(planReview).toContainText('with: 1 findings (major 1), 0 left open, 0 undecided')
  // Review costs are not measured in the block itself, not only in Coverage.
  await expect(planReview).toContainText('not measured — review costs are not recorded')
  await expect(planReview.getByTitle('Comparison label')).toHaveText('correlation')
  // A block without a comparison has no label badge, only its reason.
  const taskReview = page.getByRole('region', { name: 'task_review', exact: true })
  await expect(taskReview).toContainText('not measured')
  await expect(taskReview.getByTitle('Comparison label')).toHaveCount(0)

  const coverage = page.getByRole('region', { name: 'Coverage', exact: true })
  const reviewCosts = coverage.getByRole('listitem').filter({ hasText: 'review costs: not recorded' })
  await expect(reviewCosts).toContainText('not measured')

  const trajectories = page.getByRole('region', { name: 'Trajectories', exact: true })
  await expect(trajectories.getByRole('link', { name: FIXTURE_REPO })).toBeVisible()
})

test('telemetry: a trajectory row opens its detail and back', async ({ page, github, lighthouse }) => {
  github.set({ issues: [] })
  await page.goto(`${await lighthouse.start({ token: true, cache: 'fresh', telemetry: true })}/#telemetry`)
  await expect(page.getByRole('region', { name: 'plan_review', exact: true })).toContainText(CORRELATION)
  const coverage = page.getByRole('region', { name: 'Coverage', exact: true })
  await expect(coverage.getByRole('listitem').filter({ hasText: 'review costs: not recorded' })).toContainText(
    'not measured',
  )

  await page.getByRole('region', { name: 'Trajectories', exact: true }).getByRole('link', { name: FIXTURE_REPO }).click()
  await expect(page).toHaveURL(/#telemetry\/trajectory\/\d+$/)
  await expect(page.getByRole('heading', { name: `${FIXTURE_REPO} #7` })).toBeVisible()
  const reviews = page.getByRole('region', { name: 'Reviews', exact: true })
  await expect(reviews).toContainText('plan_review')
  await expect(reviews).toContainText('1 findings')
  await expect(page.getByRole('region', { name: 'Recovery', exact: true })).toContainText('PR #70 · recovered')

  await page.getByRole('button', { name: 'Back to overview' }).click()
  await expect(page).toHaveURL(/#telemetry$/)
  await expect(page.getByRole('region', { name: 'plan_review', exact: true })).toContainText(CORRELATION)
})

// Every tab, with the forge and the database seeded, shows its regions and no error message.

for (const tab of Object.keys(TAB_HASH) as TabName[]) {
  test(`every tab shows its content: ${tab}`, async ({ page, github, lighthouse }) => {
    github.set(PLANNED)
    const url = await lighthouse.start({ token: true, cache: 'fresh', telemetry: true })
    await mockSteer(page)
    await mockDirection(page)
    await page.goto(`${url}/${TAB_HASH[tab]}`)
    await expectRegions(page, tab, 10_000)
  })
}

// Steer from a filled report (steer-fixture.ts): every state of the log column and the entries.
test('steer: shows the log of every machine and opens the entries', async ({ page, github, lighthouse }) => {
  github.set(PLANNED)
  const url = await lighthouse.start({ token: true, cache: 'fresh' })
  await mockSteer(page)
  await page.goto(`${url}/${TAB_HASH.steer}`)
  await expectRegions(page, 'steer', 10_000)
  const machines = page.getByRole('list', { name: 'Machines' })
  await expect(machines).toContainText('ghost · never sent')
  await expect(machines).toContainText('mac · last sent 9 days ago ⚠')
  const table = page.getByRole('table', { name: 'Components' })
  const row = (name: string) => table.getByRole('row').filter({ has: page.getByRole('rowheader', { name, exact: true }) })
  await expect(row('commit-test-gate')).toContainText('on (here)')
  await expect(row('commit-test-gate')).toContainText('laptop 7 · last sent 2h ago')
  await expect(row('md-link-check')).toContainText('laptop no lines')
  await expect(row('md-link-check')).toContainText('mac 5 · last sent 9 days ago ⚠')
  await expect(row('labels')).toContainText('not measured')
  await expect(row('run.sh').getByRole('cell').nth(2)).toHaveText('—')
  await openSteerEntries(page)
  await expect(page.getByRole('button', { name: '▾ hide 14 entries' })).toHaveAttribute('aria-expanded', 'true')
  await expect(page.getByRole('table', { name: 'Entries of md-link-check' })).toContainText('dead link in docs/guide.md')
})

// Every issue state of Priorities, scoped to the status card of each seeded issue (the legend always lists every state).
test('priorities: shows every issue state', async ({ page, github, lighthouse }) => {
  github.set(PLANNED)
  const url = await lighthouse.start({ token: true, cache: 'fresh', telemetry: true })
  await mockDirection(page)
  await page.goto(`${url}/#intent`)
  await page.getByRole('group', { name: 'View', exact: true }).getByRole('button', { name: /^Status/ }).click()
  const expected: Array<[number, string]> = [
    [21, 'ready'],
    [24, 'ready'],
    [25, 'needs_session'],
    [26, 'needs_action'],
    [27, 'needs_session'],
    [28, 'ready'],
    [29, 'needs_action'],
    [31, 'active'],
    [23, 'done'],
  ]
  for (const [nr, state] of expected) {
    const card = page.locator(`[data-testid="status-card"][data-number="${nr}"] [data-state]`)
    await expect(card, `issue ${nr}`).toHaveAttribute('data-state', state)
  }
})

// [UI-20] A block clips its content (overflow-hidden), so the clipped-text detector cannot see a
// number cut off inside it: the widths of the blocks come from font metrics (labelWidth), and the
// widest chips are a four-digit number in the pill of needs action and in the extra bold of needs
// session. The fixture has both, in the milestone bar, the outside column and the Backlog, and a
// five-digit number in the Backlog.
test('milestones: no block cuts off its number', async ({ page, github, lighthouse }) => {
  github.set(PLANNED)
  const url = await lighthouse.start({ token: true, cache: 'fresh', telemetry: true })
  await mockDirection(page)
  await page.goto(`${url}/#intent`)
  await page.getByRole('group', { name: 'View', exact: true }).getByRole('button', { name: /^Milestones/ }).click()
  await page.getByTestId('backlog').getByRole('button', { name: /Backlog/ }).click()
  await expect(page.getByTestId('backlog-blocks')).toBeVisible()
  for (const width of [1280, 320]) {
    await page.setViewportSize({ width, height: 800 })
    await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))))
    const blocks = page.locator('[data-testid="view-milestones"] :is([data-testid="block"], [data-testid="outside"])')
    const clipped = await blocks.evaluateAll((els) =>
      els.flatMap((el) => {
        const chip = el.querySelector('span')
        if (chip === null) return []
        const b = el.getBoundingClientRect()
        const c = chip.getBoundingClientRect()
        const inside = c.left >= b.left - 0.5 && c.right <= b.right + 0.5 && c.top >= b.top - 0.5 && c.bottom <= b.bottom + 0.5
        return el.scrollWidth <= el.clientWidth && inside ? [] : [`${chip.textContent} (${el.getAttribute('data-state')})`]
      }),
    )
    const numbers = await blocks.evaluateAll((els) => els.map((el) => el.querySelector('span')?.textContent))
    // At 320 px the bar may drop its numbers; the outside column and the Backlog keep theirs.
    const shown = width === 320 ? ['1151', '1152', '12345'] : ['1151', '1152', '1153', '1154', '12345']
    for (const nr of shown) expect(numbers, `issue ${nr} shows its number at ${width} px`).toContain(nr)
    expect(clipped, `[UI-20] a block cuts off its number at ${width} px`).toEqual([])
  }
})

// Every run state of the Machine strip, scoped to the seeded rows (the labels are also in other regions' vocabulary).
test('inbox: the machine strip shows a run in every state', async ({ page, github, lighthouse }) => {
  github.set(PLANNED)
  const url = await lighthouse.start({ token: true, cache: 'fresh', telemetry: true })
  await page.goto(`${url}/#inbox`)
  // Nothing opens by itself: the blocks stay closed until the reader opens one.
  await expect(page.getByRole('region', { name: 'Running runs' })).toHaveCount(0)
  await openStripBlock(page, 'Running', 'Running runs')
  const running = page.getByRole('region', { name: 'Running runs' })
  const row = (nr: number) => running.getByRole('listitem').filter({ hasText: `test/repo#${nr}` })
  await expect(row(31)).toContainText('working')
  await expect(row(32)).toContainText('waiting')
  await expect(row(33)).toContainText('done · next tick decides')
  await expect(row(34)).toContainText('not measured')

  await expect(row(37).getByRole('img', { name: 'task 2 of 5 · build' })).toBeVisible()
  await expect(row(38).getByRole('img', { name: 'task 3 of 5 · review' })).toBeVisible()
  await expect(row(39).getByRole('img', { name: 'final review' })).toBeVisible()

  const scheduled = running.getByRole('listitem').filter({ hasText: 'scheduled architecture-scan' })
  await expect(scheduled.getByText('test/repo · scheduled architecture-scan')).toBeVisible()

  // One block at a time: opening Parked closes Running.
  await openStripBlock(page, 'Parked', 'Parked runs')
  await expect(running).toHaveCount(0)
  const parked = page.getByRole('region', { name: 'Parked runs' })
  await expect(parked.getByRole('listitem').filter({ hasText: 'test/repo#35' })).toContainText('Parked run')
})

// Each stack counts what a blockade keeps off it; the Milestone filter works with the keyboard alone
// and the server filters on it.
test('inbox: the blockade note per stack and the Milestone filter by keyboard', async ({ page, github, lighthouse }) => {
  const outside: FakeIssue = { number: 40, title: 'Outside any milestone', comments: [], labels: ['needs-action'] }
  github.set({ ...PLANNED, issues: [...PLANNED.issues, outside] })
  await page.goto(await lighthouse.start({ token: true, cache: 'fresh' }))
  const action = page.getByRole('region', { name: 'Needs action now', exact: true })
  const session = page.getByRole('region', { name: 'Needs session now', exact: true })
  await expect(action.getByRole('link', { name: 'Outside any milestone' })).toBeVisible()
  // 29 (needs action, blocked external) and 27 (needs session, blocked external) are kept off.
  await expect(action).toContainText('1 verborgen door een blokkade')
  await expect(session).toContainText('1 verborgen door een blokkade')
  await expect(action.getByRole('listitem').filter({ hasText: 'test/repo#29' })).toHaveCount(0)

  const milestone = page.getByRole('group', { name: 'Milestone', exact: true })
  await expect(milestone.getByRole('button', { name: 'All' })).toHaveAttribute('aria-pressed', 'true')
  const yes = page.waitForRequest((r) => new URL(r.url()).pathname === '/api/inbox' && new URL(r.url()).searchParams.get('milestone') === 'yes')
  await milestone.getByRole('button', { name: 'Yes' }).focus()
  await page.keyboard.press('Enter')
  await yes
  await expect(milestone.getByRole('button', { name: 'Yes' })).toHaveAttribute('aria-pressed', 'true')
  await expect(action.getByRole('link', { name: 'Outside any milestone' })).toHaveCount(0)
  await expect(action.getByRole('listitem').filter({ hasText: 'test/repo#26' })).toBeVisible()

  await page.keyboard.press('Tab')
  await expect(milestone.getByRole('button', { name: 'No' })).toBeFocused()
  await page.keyboard.press('Space')
  await expect(action.getByRole('link', { name: 'Outside any milestone' })).toBeVisible()
  await expect(action.getByRole('listitem').filter({ hasText: 'test/repo#26' })).toHaveCount(0)
})

test('every tab shows its content: an error message fails the gate', async ({ page, github, lighthouse }) => {
  github.set({ status: 500 })
  const url = await lighthouse.start({ token: true, cache: 'fresh', telemetry: true })
  await page.goto(url)
  // Every region is there, so only the error text can fail the check.
  await expectPresent(page, 'inbox', 10_000)
  // A failing repo is one line above the stacks; the stacks stay and never say that nothing needs you.
  await expect(page.getByRole('region', { name: 'Inbox' }).getByRole('alert').filter({ hasText: /^test\/repo: / })).toBeVisible({ timeout: 10_000 })
  await expect(page.getByRole('region', { name: 'Needs action now' }).getByRole('alert')).toHaveCount(0)
  await expect(page.getByRole('region', { name: 'Needs action now' })).not.toContainText('Nothing needs')
  await expect(expectRegions(page, 'inbox', 1_000)).rejects.toThrow(ERROR_TEXT_FAILURE)
})

// Search in Priorities: the term sits in the address (?pq=), survives a reload, lights the matches and
// Escape peels it off before the legend choice.
test('priorities search: term in the address, reload, Escape', async ({ page, github, lighthouse }) => {
  github.set(PLANNED)
  const url = await lighthouse.start({ token: true, cache: 'fresh', telemetry: true })
  await mockDirection(page)
  await page.goto(`${url}/#intent`)
  const field = page.getByRole('searchbox', { name: 'Search' })
  const legend = page.getByRole('list', { name: 'Legend' })
  const node = (nr: number) => page.locator(`[data-testid="node-test/repo#${nr}"]`)
  await expect(node(21)).toBeVisible()
  await expect(node(21)).toHaveCSS('opacity', '1')

  await field.fill('Build the base')
  await expect.poll(() => new URL(page.url()).searchParams.get('pq')).toBe('Build the base')
  expect(new URL(page.url()).hash).toBe('#intent')
  await expect(node(21)).toHaveCSS('opacity', '1')
  await expect(node(22)).toHaveCSS('opacity', '0.25')

  await page.reload()
  await expect(field).toHaveValue('Build the base')
  await expect(node(21)).toHaveCSS('opacity', '1')
  await expect(node(22)).toHaveCSS('opacity', '0.25')

  // First Escape clears the term and leaves the legend choice; the second drops the choice.
  await legend.getByRole('button', { name: 'needs session' }).click()
  await field.focus()
  await page.keyboard.press('Escape')
  await expect(field).toHaveValue('')
  await expect.poll(() => new URL(page.url()).searchParams.has('pq')).toBe(false)
  await expect(legend.getByRole('button', { name: 'needs session' })).toHaveAttribute('aria-pressed', 'true')
  await page.keyboard.press('Escape')
  await expect(legend.getByRole('button', { name: 'needs session' })).toHaveAttribute('aria-pressed', 'false')

  // A term nothing matches replaces the view by the empty state.
  await field.fill('zzz-no-such-issue')
  await expect(page.getByText('Nothing found for "zzz-no-such-issue" in test/repo.')).toBeVisible()
  await expect(page.getByTestId('view-deps')).toHaveCount(0)
})
