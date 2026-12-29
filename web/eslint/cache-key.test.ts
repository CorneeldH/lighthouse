/// <reference types="node" />
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { ESLint } from 'eslint'
import { afterEach, beforeEach, expect, it } from 'vitest'
import { cacheKey } from './cache-key.js'

let dir: string
let files: string[]

beforeEach(() => {
  dir = mkdtempSync(join(tmpdir(), 'cache-key-'))
  files = [join(dir, 'plugin.js'), join(dir, 'lock.json')]
  for (const file of files) writeFileSync(file, 'before')
})
afterEach(() => rmSync(dir, { recursive: true }))

it('gives the same key for unchanged files', () => {
  expect(cacheKey(files)).toBe(cacheKey(files))
})

it.each([0, 1])('gives another key when file %i changes', (index) => {
  const before = cacheKey(files)
  writeFileSync(files[index], 'after')
  expect(cacheKey(files)).not.toBe(before)
})

it('puts the local plugin and the lockfile in the ESLint config', async () => {
  const config = await new ESLint({ cwd: process.cwd() }).calculateConfigForFile('src/x.tsx')
  expect(config.settings.lintCacheKey).toBe(cacheKey(['eslint/ui-design.js', 'package-lock.json']))
})
