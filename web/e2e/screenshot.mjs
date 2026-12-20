// Screenshot of the running UI for the README and the DoD.
// Usage: node e2e/screenshot.mjs [url] [out] [tab] [--theme light|dark] [--width <px>]
// Convention for out: ../docs/images/ui-<tab>-<theme>.png
// tab is controller (the default), priorities, telemetry or steer; --theme forces data-theme (default: the system's); --width sets the viewport width (default 1280, height 800); telemetry opens #telemetry, waits for its regions and
// keeps only the Components and Timeline regions in the picture.
import { mkdirSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from '@playwright/test'

const args = process.argv.slice(2)
let theme = null
const t = args.indexOf('--theme')
if (t >= 0) {
  theme = args[t + 1]
  args.splice(t, 2)
  if (theme !== 'light' && theme !== 'dark') {
    console.error(`unknown theme ${theme}: want light or dark`)
    process.exit(2)
  }
}
let width = 1280
const w = args.indexOf('--width')
if (w >= 0) {
  width = Number(args[w + 1])
  args.splice(w, 2)
  if (!Number.isInteger(width) || width < 320) {
    console.error('bad --width: want a whole number of pixels, at least 320')
    process.exit(2)
  }
}
const url = args[0] ?? 'http://127.0.0.1:8127'
// A relative output path resolves against web/, never against the cwd.
const webDir = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const out = resolve(webDir, args[1] ?? '../docs/images/ui-controller-light.png')
const tab = args[2] ?? 'controller'
const REGIONS = {
  priorities: ['Priorities'],
  controller: ['Usage', 'Running runs', 'Open questions', 'Returned'],
  telemetry: ['Components', 'Timeline', 'Trajectories', 'Coverage'],
  steer: ['Steer'],
}
if (!Object.hasOwn(REGIONS, tab)) {
  console.error(`unknown tab ${tab}: want controller, priorities, telemetry or steer`)
  process.exit(2)
}
// The regions a telemetry screenshot keeps; the long trajectory list and coverage stay out.
const CROP = { telemetry: ['Components', 'Timeline'], steer: ['Steer'] }
const target = tab === 'controller' ? url : `${url.replace(/#.*$/, '')}#${tab}`

const browser = await chromium.launch()
try {
  const page = await browser.newPage({ viewport: { width, height: 800 } })
  if (theme) {
    await page.addInitScript((value) => {
      try { localStorage.setItem('lighthouse.theme', value) } catch {}
      document.documentElement.dataset.theme = value
    }, theme)
  }
  await page.goto(target, { timeout: 30_000 })
  for (const name of REGIONS[tab]) {
    await page.getByRole('region', { name, exact: true }).waitFor({ state: 'visible', timeout: 30_000 })
  }
  await page.getByText('Loading…').first().waitFor({ state: 'detached', timeout: 30_000 }).catch(() => {})
  if ((await page.getByText('Loading…').count()) > 0) throw new Error('still loading')
  if (tab === 'steer') {
    // Open the entries of the first row that has any, so the picture shows the lines too; a repo
    // without entries keeps the table closed. Only after loading: the buttons come with the report.
    const show = page.getByRole('region', { name: 'Steer table', exact: true }).getByRole('button', { name: /^▸ show / }).first()
    if ((await show.count()) > 0) await show.click({ timeout: 30_000 })
  }
  mkdirSync(dirname(out), { recursive: true })
  if (CROP[tab]) {
    // A click above may have scrolled; the region boxes are viewport-relative.
    await page.evaluate(() => window.scrollTo(0, 0))
    const boxes = []
    for (const name of CROP[tab]) {
      const box = await page.getByRole('region', { name, exact: true }).boundingBox()
      if (!box) throw new Error(`region ${name} has no box`)
      boxes.push(box)
    }
    const margin = 16
    const top = Math.max(0, Math.min(...boxes.map((b) => b.y)) - margin)
    const bottom = Math.max(...boxes.map((b) => b.y + b.height)) + margin
    const left = Math.max(0, Math.min(...boxes.map((b) => b.x)) - margin)
    const right = Math.max(...boxes.map((b) => b.x + b.width)) + margin
    await page.screenshot({ path: out, fullPage: true, clip: { x: left, y: top, width: right - left, height: bottom - top } })
  } else {
    await page.screenshot({ path: out, fullPage: true })
  }
  console.log(`wrote ${out}`)
} catch (err) {
  console.error(`screenshot failed for ${target}: ${err instanceof Error ? err.message : err}`)
  process.exitCode = 1
} finally {
  await browser.close()
}
