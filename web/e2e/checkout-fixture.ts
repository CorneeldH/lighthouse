// A real checkout for serve to run in: a git repo whose HEAD is on origin/main, so the Course
// panel reads the direction documents from disk and links them.
import { execFile } from 'node:child_process'
import { mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

const HEADINGS = fileURLToPath(new URL('../../pack/core/headings.toml', import.meta.url))

const TOML = `[project]
language = "en"

[forge]
kind = "github"
repo = "test/repo"
`

const DIRECTION_TOML = `
[labels]
area_prefix = "2-area:"

[paths]
labels = "docs/labels.md"
tenets = "docs/tenets.md"
areas = "docs/areas"
strategy = "docs/strategy.md"
`

const LABELS = `| Label | Color | Meaning |
|---|---|---|
| \`2-area:core\` | \`4C1D95\` | core |
`

const STRATEGY = `# Strategy

## Diagnosis

Attention is the scarce thing.

## For whom

1. Maintainers who steer agents

## Guiding policy

- Show what needs a decision.

## Deliberately not

- **S1** A hosted service

## Deliberately open

- **O1** Pricing

## Roadmap

See the milestones.
`

const TENETS = `# Tenets

## A. Tenet that must not show on Intent over completeness

*Evidence*: [strategy](strategy.md), [core](areas/core.md)
`

const AREA = `# Core

## Crux

Keep the core small.

## Guiding policy

- One way to do one thing.

## Deliberately not

- **N1** A plugin system
`

export interface Checkout {
  dir: string
  // HEAD of the checkout, which is also origin/main.
  commit: string
  remove(): Promise<void>
}

export async function writeCheckout({ direction }: { direction: boolean }): Promise<Checkout> {
  const dir = await mkdtemp(join(tmpdir(), 'lighthouse-checkout-'))
  const files: Record<string, string> = { 'lighthouse.toml': direction ? TOML + DIRECTION_TOML : TOML }
  if (direction) {
    files['.lighthouse/headings.toml'] = await readFile(HEADINGS, 'utf8')
    files['docs/labels.md'] = LABELS
    files['docs/strategy.md'] = STRATEGY
    files['docs/tenets.md'] = TENETS
    files['docs/areas/core.md'] = AREA
  }
  for (const [path, content] of Object.entries(files)) {
    await mkdir(dirname(join(dir, path)), { recursive: true })
    await writeFile(join(dir, path), content)
  }

  // Built from scratch: no GIT_DIR, hook or signing setting of the developer reaches the fixture.
  const env = {
    PATH: process.env.PATH,
    GIT_CONFIG_GLOBAL: '/dev/null',
    GIT_CONFIG_NOSYSTEM: '1',
    GIT_AUTHOR_NAME: 'Test Author',
    GIT_AUTHOR_EMAIL: 'author@example.com',
    GIT_COMMITTER_NAME: 'Test Committer',
    GIT_COMMITTER_EMAIL: 'committer@example.com',
  }
  const git = async (...args: string[]): Promise<string> => (await promisify(execFile)('git', args, { cwd: dir, env })).stdout.trim()
  await git('init', '--quiet', '--initial-branch=main')
  await git('add', '--all')
  await git('commit', '--quiet', '--message', 'Add fixture')
  await git('update-ref', 'refs/remotes/origin/main', 'HEAD')

  return { dir, commit: await git('rev-parse', 'HEAD'), remove: () => rm(dir, { recursive: true, force: true }) }
}
