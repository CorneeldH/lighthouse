// The Content-Security-Policy of the index page (internal/server/csp.go) against the real binary:
// no tab, no floating menu and no forced theme may trip it. A violation shows in the console
// ("... violates the following Content Security Policy directive ...") and as a
// securitypolicyviolation event; a page error counts as well.
import type { Page } from '@playwright/test'
import type { Scenario } from './fake-github.ts'
import { expect, PLANNED, test } from './fixtures.ts'
import { expectRegions, openView, TAB_HASH, type TabName } from './regions.ts'
import { mockSteer } from './steer-fixture.ts'

declare global {
  interface Window {
    __csp?: string[]
  }
}

// Collects every CSP violation and page error of page from now on. The init script records the
// securitypolicyviolation events in window.__csp before any script of the page runs.
async function watchViolations(page: Page): Promise<() => Promise<string[]>> {
  const seen: string[] = []
  page.on('console', (msg) => {
    if (msg.text().includes('Content Security Policy')) seen.push(`console: ${msg.text()}`)
  })
  page.on('pageerror', (err) => seen.push(`pageerror: ${err.message}`))
  await page.addInitScript(() => {
    window.__csp = []
    document.addEventListener('securitypolicyviolation', (e) => {
      window.__csp?.push(`${e.violatedDirective} blocked ${e.blockedURI || 'inline'} (${e.sourceFile}:${e.lineNumber})`)
    })
  })
  return async () => [...seen, ...(await page.evaluate(() => window.__csp ?? [])).map((v) => `event: ${v}`)]
}

for (const tab of Object.keys(TAB_HASH) as TabName[]) {
  test(`csp: tab ${tab} renders without a violation`, async ({ page, github, lighthouse }) => {
    github.set(PLANNED)
    const url = await lighthouse.start({ token: true, cache: 'fresh', telemetry: true })
    await mockSteer(page)
    const violations = await watchViolations(page)
    const response = await page.goto(`${url}/${TAB_HASH[tab]}`)
    expect(response?.headers()['content-security-policy']).toContain("default-src 'self'")
    await expectRegions(page, tab, 10_000)
    expect(await violations()).toEqual([])
  })
}

// The only dropdown menu of the UI: the milestone filter past five options (filter.tsx), whose
// popup is where a component library would inject styles.
const MANY_MILESTONES: Scenario = {
  ...PLANNED,
  milestones: [1, 2, 3, 4, 5, 6].map((number) => ({ number, title: `Milestone ${number}`, description: '' })),
}

test('csp: the milestone dropdown opens without a violation', async ({ page, github, lighthouse }) => {
  github.set(MANY_MILESTONES)
  const url = await lighthouse.start({ token: true, cache: 'fresh', telemetry: true })
  const violations = await watchViolations(page)
  await page.goto(`${url}/${TAB_HASH.priorities}`)
  await openView(page, 'status')
  await page.getByRole('button', { name: 'Milestone filter All (7)' }).click()
  await expect(page.getByRole('menu')).toBeVisible()
  expect(await violations()).toEqual([])
})

// The inline theme script of index.html runs under its hash. ThemeToggle applies the theme again in
// a useEffect, so data-theme alone does not prove it: the empty violation list does.
for (const theme of ['dark', 'light'] as const) {
  test(`csp: the inline theme script applies a forced ${theme} theme`, async ({ page, github, lighthouse }) => {
    github.set(PLANNED)
    const url = await lighthouse.start({ token: true, cache: 'fresh' })
    await page.addInitScript((t) => localStorage.setItem('lighthouse.theme', t), theme)
    const violations = await watchViolations(page)
    await page.goto(url, { waitUntil: 'domcontentloaded' })
    expect(await page.evaluate(() => document.documentElement.dataset.theme)).toBe(theme)
    await expectRegions(page, 'inbox', 10_000)
    expect(await violations()).toEqual([])
  })
}

test('csp: /api/docs is gone', async ({ page, github, lighthouse }) => {
  github.set(PLANNED)
  const url = await lighthouse.start({ token: true, cache: 'fresh' })
  const response = await page.request.get(`${url}/api/docs`)
  expect(response.status()).toBe(404)
})
