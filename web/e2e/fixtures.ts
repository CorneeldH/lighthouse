import { execFile, spawn, type ChildProcess } from 'node:child_process'
import { mkdir, mkdtemp, rm, symlink, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'
import { test as base } from '@playwright/test'
import { FAKE_TOKEN, startFakeGitHub, type FakeGitHub, type Scenario } from './fake-github.ts'

export { expect } from '@playwright/test'

// Issues of the Priorities tab: milestones, a closed issue in one, blockers, a title no layout can break and an issue per state.
const LONG_TITLE = 'Unbreakable'.padEnd(120, 'x')
export const PLANNED: Extract<Scenario, { issues: unknown }> = {
  issues: [
    { number: 21, title: 'Build the base', comments: [], milestone: 1 },
    { number: 22, title: LONG_TITLE, comments: [], milestone: 1, blockedBy: [21] },
    { number: 23, title: 'Already shipped', comments: [], milestone: 1, closed: true },
    { number: 24, title: 'No milestone yet', comments: [] },
    { number: 25, title: 'Needs a session', comments: [], milestone: 1, labels: ['needs-session'] },
    { number: 26, title: LONG_TITLE, comments: [], milestone: 1, labels: ['needs-action'] },
    { number: 27, title: 'Session and external block', comments: [], milestone: 1, labels: ['needs-session', 'blocked-external'] },
    { number: 28, title: 'Blocked by an issue', comments: [], milestone: 1, labels: ['blocked-issue'] },
    { number: 29, title: 'Needs an action, with a stale external block', comments: [], milestone: 1, labels: ['needs-action', 'blocked-external'] },
    // The number of the open run seedController gives test/repo: a live run makes the issue active.
    { number: 31, title: 'Has a live run', comments: [], milestone: 1 },
    // Four-digit numbers in the widest chips (needs action in a pill, needs session in extra bold):
    // in the milestone bar, and as blockers from outside the milestone in its outside column.
    { number: 1151, title: 'Outside blocker that needs an action', comments: [], labels: ['needs-action'] },
    { number: 1152, title: 'Outside blocker that needs a session', comments: [], labels: ['needs-session'] },
    { number: 1153, title: 'Needs an action, four digits', comments: [], milestone: 1, labels: ['needs-action'], blockedBy: [1151, 1152] },
    { number: 1154, title: 'Needs a session, four digits', comments: [], milestone: 1, labels: ['needs-session'] },
    // Five digits in the Backlog, past the fixed width of its blocks.
    { number: 12345, title: 'Needs a session, five digits', comments: [], labels: ['needs-session'] },
  ],
  milestones: [{ number: 1, title: 'First milestone', description: '' }],
}

export interface StartOptions {
  // Give serve GH_TOKEN; without it the forge is not configured (503).
  token: boolean
  // The Claude usage cache: measured now, an hour ago (stale), or absent.
  cache: 'fresh' | 'old' | 'none'
  // Seed lighthouse.db with the telemetry trajectory and the Controller rows (runs, queue, brake fault) before serve starts.
  telemetry?: boolean
  // The checkout serve starts in; only then is git on its PATH.
  cwd?: string
}

export interface Lighthouse {
  // Starts lighthouse serve and returns its base URL.
  start(opts: StartOptions): Promise<string>
}

// The repository root, where `go run` finds the e2e fixture of the Telemetry and Controller tabs.
const REPO_ROOT = fileURLToPath(new URL('../..', import.meta.url))
const SEED_TIMEOUT_MS = 120_000

// linkGit puts the git of this machine, and nothing else, into dir.
async function linkGit(dir: string): Promise<void> {
  const { stdout } = await promisify(execFile)('sh', ['-c', 'command -v git'])
  await symlink(stdout.trim(), join(dir, 'git'))
}

// seedTelemetry migrates db and writes the telemetry and Controller fixture into it (internal/telemetry/report/e2efixture).
async function seedTelemetry(db: string): Promise<void> {
  await promisify(execFile)('go', ['run', './internal/telemetry/report/e2efixture', db], {
    cwd: REPO_ROOT,
    // The same build as the binary of CI (CGO_ENABLED=0), so go run reuses its cache.
    env: { ...process.env, CGO_ENABLED: '0' },
    timeout: SEED_TIMEOUT_MS,
  })
}

const LISTENING = /lighthouse: listening on (\S+)\n/
const START_TIMEOUT_MS = 10_000
const STOP_TIMEOUT_MS = 15_000

// The cache form of internal/usage/state.go: UTC, whole seconds.
function utc(ms: number): string {
  return new Date(ms).toISOString().replace(/\.\d{3}Z$/, 'Z')
}

async function writeCache(xdg: string, cache: 'fresh' | 'old'): Promise<void> {
  const now = Date.now()
  const generated = cache === 'fresh' ? now : now - 3_600_000
  const dir = join(xdg, 'lighthouse')
  await mkdir(dir, { recursive: true })
  const state = {
    schema: 1,
    generated_at: utc(generated),
    // Different values per window, so a swap shows.
    session: { pct: 42, reset_at: utc(now + 2 * 3_600_000), reset_local: '' },
    week: { pct: 73, reset_at: utc(now + 3 * 86_400_000), reset_local: '' },
  }
  await writeFile(join(dir, 'usage-window.json'), JSON.stringify(state) + '\n')
}

// listenAddress resolves with the address serve prints on stderr, or rejects when serve
// exits or stays silent.
function listenAddress(proc: ChildProcess): Promise<string> {
  return new Promise((resolve, reject) => {
    let stderr = ''
    const timer = setTimeout(
      () => reject(new Error(`no start line within ${START_TIMEOUT_MS} ms; stderr: ${stderr}`)),
      START_TIMEOUT_MS,
    )
    proc.stderr?.on('data', (chunk: Buffer) => {
      stderr += chunk.toString()
      const m = LISTENING.exec(stderr)
      if (m) {
        clearTimeout(timer)
        resolve(m[1])
      }
    })
    proc.on('exit', (code, signal) => {
      clearTimeout(timer)
      reject(new Error(`serve exited early (code ${code}, signal ${signal}); stderr: ${stderr}`))
    })
    proc.on('error', (err) => {
      clearTimeout(timer)
      reject(err)
    })
  })
}

async function stop(proc: ChildProcess): Promise<void> {
  if (proc.exitCode !== null || proc.signalCode !== null) return
  const exited = new Promise<void>((resolve) => proc.once('exit', () => resolve()))
  proc.kill('SIGTERM')
  const timer = setTimeout(() => proc.kill('SIGKILL'), STOP_TIMEOUT_MS)
  await exited
  clearTimeout(timer)
}

export const test = base.extend<{ github: FakeGitHub; lighthouse: Lighthouse }>({
  // eslint-disable-next-line no-empty-pattern -- Playwright requires the destructuring form
  github: async ({}, use) => {
    const github = await startFakeGitHub()
    await use(github)
    await github.close()
  },

  lighthouse: async ({ github }, use) => {
    const bin = process.env.LIGHTHOUSE_BIN
    if (!bin) throw new Error('set LIGHTHOUSE_BIN to a lighthouse binary built with the SPA')
    const root = await mkdtemp(join(tmpdir(), 'lighthouse-e2e-'))
    const procs: ChildProcess[] = []

    await use({
      async start({ token, cache, telemetry, cwd }) {
        const home = join(root, 'home')
        const path = join(root, 'path')
        const xdg = join(root, 'xdg')
        await mkdir(home, { recursive: true })
        await mkdir(path, { recursive: true })
        await mkdir(xdg, { recursive: true })
        if (cache !== 'none') await writeCache(xdg, cache)
        const db = join(root, 'l.db')
        if (telemetry) await seedTelemetry(db)
        if (cwd) await linkGit(path)

        // Built from scratch, never from process.env: no real token, Codex or cache leaks in.
        // An empty HOME and PATH make Codex not measurable (no app-server, no rollout logs).
        const env: Record<string, string> = { HOME: home, XDG_CACHE_HOME: xdg, PATH: path }
        if (token) env.GH_TOKEN = FAKE_TOKEN

        const proc = spawn(
          // Absolute, so a relative LIGHTHOUSE_BIN does not resolve against cwd.
          resolve(bin),
          // A short overview interval: serve rebuilds from the fake forge within a test, not after 2 minutes.
          [
            'serve',
            '--addr',
            '127.0.0.1:0',
            '--db',
            db,
            '--repo',
            'test/repo',
            '--forge-url',
            github.url,
            '--overview-interval',
            '200ms',
          ],
          { cwd, env, stdio: ['ignore', 'ignore', 'pipe'] },
        )
        procs.push(proc)
        return `http://${await listenAddress(proc)}`
      },
    })

    await Promise.all(procs.map(stop))
    await rm(root, { recursive: true, force: true })
  },
})
