import { expect, type Page } from '@playwright/test'

// The e2e serve has no checkout, so /api/direction would only answer "not available". This route
// answers with a filled direction instead, so the suites measure the Course panel in full: a
// strategy with ids, two areas, two findings and the notes on the text that was read.
export const DIRECTION_REPO = 'test/repo'

const COMMIT = '9e891086160494ea32939d36a58429b7067cce76'
const BLOB = `https://github.com/test/repo/blob/${COMMIT}/docs/developer`

const item = (id: string, text: string, line: number) => ({ id, text, line, target: '' })

function directionBody(): unknown {
  return {
    repo: DIRECTION_REPO,
    available: true,
    reason: '',
    direction: {
      configured: true,
      commit: COMMIT,
      branch: 'main',
      default_branch: 'main',
      dirty: true,
      on_origin: false,
      findings: ['docs/developer/strategy.md:48: S2 has no column', 'docs/developer/areas/web.md:5: the crux is empty'],
      strategy: {
        path: 'docs/developer/strategy.md',
        url: `${BLOB}/strategy.md`,
        diagnosis: {
          text: 'Agents write the code, so the scarce thing is the attention of the person who steers them and reads what they made.\n\n- **intent**: knowing what you want;\n- taste.',
          line: 8,
        },
        audience: [item('', '*Column: taste* The maintainer.', 25), item('', 'A befriended developer who runs one repo.', 26)],
        policy: [item('', '*Column: taste* Build trust on [evidence](https://github.com/test/repo/issues/21).', 32)],
        not_now: [
          item('S1', '*Column: intent* Product monitoring: usage stays with the product.', 48),
          item('S2', 'Hosting for other teams: no place for it yet.', 53),
        ],
      },
      areas: [
        {
          name: 'server',
          path: 'docs/developer/areas/server.md',
          url: `${BLOB}/areas/server.md`,
          crux: { text: 'Show the truth fast. A fast page is tempting.', line: 5 },
          policy: [item('', '*Column: intent* An error goes before old data.', 14)],
          not_now: [item('N1', 'A second database beside SQLite.', 40)],
        },
        {
          name: 'web',
          path: 'docs/developer/areas/web.md',
          url: `${BLOB}/areas/web.md`,
          crux: { text: '', line: 0 },
          policy: [],
          not_now: [],
        },
      ],
    },
  }
}

// Routes /api/direction of page to the filled direction.
export async function mockDirection(page: Page): Promise<void> {
  await page.route('**/api/direction?*', (route) => route.fulfill({ json: directionBody() }))
}

// Opens every folded part of the Course panel (diagnosis, policy, not now, both areas), so the
// checks also see the text inside.
export async function openCourseDetails(page: Page): Promise<void> {
  const course = page.getByRole('region', { name: 'Course', exact: true })
  await expect(course.locator('summary')).toHaveCount(5)
  for (const summary of await course.locator('summary').all()) await summary.click()
  await expect(course.locator('details[open]')).toHaveCount(5)
}
