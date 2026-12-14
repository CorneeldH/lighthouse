import { execSync } from 'node:child_process'
import { mkdirSync, writeFileSync } from 'node:fs'
import { resolve } from 'node:path'
import type { Plugin } from 'vite'

// The stamp the Go side reads (internal/web/stamp.go: Stamp).
export interface UiStamp {
  webCommit: string
  head: string
  root: string
  dirty: boolean
}

type Run = (cmd: string) => string

const out = (s: string): string => s.trim()

// buildStamp records which commit of web/ the build comes from. Every git call runs with
// -C <root>, the checkout root, because vite runs with cwd web/. Without git it returns an
// empty, dirty stamp, which the Go side reads as "unknown".
export function buildStamp(run: Run): UiStamp {
  try {
    const root = out(run('git rev-parse --show-toplevel'))
    const git = `git -C ${root}`
    return {
      webCommit: out(run(`${git} log -1 --format=%H -- web/`)),
      head: out(run(`${git} rev-parse HEAD`)),
      root,
      dirty: out(run(`${git} status --porcelain -- web/`)) !== '',
    }
  } catch {
    return { webCommit: '', head: '', root: '', dirty: true }
  }
}

// Release builds run in CI, where dist is committed and rebuilt to check it is clean: a stamp
// with head and root would differ between those builds, so CI writes none.
export function shouldStamp(env: Record<string, string | undefined>): boolean {
  return !env.CI
}

// uiStamp writes ui-build.json into the output directory after the bundle is written,
// so emptyOutDir does not remove it.
export function uiStamp(): Plugin {
  let outDir = ''
  return {
    name: 'lighthouse-ui-stamp',
    apply: 'build',
    configResolved(config) {
      outDir = resolve(config.root, config.build.outDir)
    },
    closeBundle() {
      if (!shouldStamp(process.env)) return
      const run: Run = (cmd) => execSync(cmd, { encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] })
      const stamp = buildStamp(run)
      mkdirSync(outDir, { recursive: true })
      writeFileSync(resolve(outDir, 'ui-build.json'), `${JSON.stringify(stamp)}\n`)
    },
  }
}
