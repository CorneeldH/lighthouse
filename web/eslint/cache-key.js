// ESLint drops its cache when the config changes, but does not see a change inside a local
// plugin or an upgraded one. This hash goes into `settings`, so such a change alters the config.
import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'

export function cacheKey(files) {
  const hash = createHash('sha256')
  for (const file of files) hash.update(readFileSync(file)).update('\0')
  return hash.digest('hex')
}
