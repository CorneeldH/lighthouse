// Screenshots of the milestone colours on Priorities as evidence (#1149), with one served repo and
// with several. The Intent tab shows one repo at a time, so each served repo gets its own image.
// The API is mocked with invented repos; no real data.
import { expect, test } from './fixtures.ts'
import { setTheme } from './design-checks.ts'
import { openView, TAB_HASH } from './regions.ts'

const REPOS = {
  one: { 'demo/orchard': [3, 4, 5, 9, 10, 11, 12] },
  many: { 'demo/orchard': [3, 4, 5], 'demo/harbour': [1, 2, 3, 4], 'demo/lantern': [7, 8, 9] },
}

function priorities(repos: Record<string, number[]>) {
  return {
    repos: Object.entries(repos).map(([slug, numbers]) => ({
      slug,
      issues: numbers.map((n) => ({
        number: 100 + n,
        title: `Task for milestone ${n}`,
        url: `https://forge.example/${slug}/${100 + n}`,
        status: 'To do',
        labels: [],
        open_question: false,
        open_pr: false,
        blocked_by: null,
        milestone: { number: n, state: 'open', title: `${slug.split('/')[1]} ${n}`, url: `https://forge.example/${slug}/m${n}` },
      })),
      milestones: numbers.map((n) => ({
        number: n, title: `${slug.split('/')[1]} ${n}`, description: '', done: 0, open: 1, url: `https://forge.example/${slug}/m${n}`, closed: [],
      })),
    })),
    runs: [],
    waiting: [],
    sources: Object.keys(repos).map((slug) => ({ slug, state: 'ready', refreshing: false })),
  }
}

export function milestoneColorsShot(count: keyof typeof REPOS, theme: 'light' | 'dark'): void {
  test(`milestone colours: ${count} repo(s) in ${theme}`, async ({ page, lighthouse }) => {
    const url = await lighthouse.start({ token: true, cache: 'fresh' })
    await page.route('**/api/priorities*', (route) => route.fulfill({ json: priorities(REPOS[count]) }))
    await page.setViewportSize({ width: 1366, height: 900 })
    await setTheme(page, theme)
    await page.goto(`${url}/${TAB_HASH.intent}`)
    await expect(page.locator('html')).toHaveAttribute('data-theme', theme)
    await openView(page, 'milestones-priority')
    const region = page.getByRole('region', { name: 'Priorities', exact: true })
    for (const [slug, numbers] of Object.entries<number[]>(REPOS[count])) {
      const name = slug.split('/')[1]
      await page.getByRole('combobox', { name: 'Repo', exact: true }).selectOption(slug)
      await expect(page.getByText(`${name} ${numbers[0]}`).first()).toBeVisible()
      await region.screenshot({ path: `test-results/milestone-colors-${count}-${theme}-${name}.png` })
    }
  })
}
