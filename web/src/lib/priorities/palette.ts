// Milestone colours: the ms tokens of tokens.css, 4 families x 3 tints. The rule: the family is the
// repo (its place in the fixed repo order), the tint is the milestone number; priority plays no
// part. A colour depends only on the milestone and that order, never on the other milestones or
// on the filter. The milestone name next to each swatch is the legend (UI-21).
export const FAMILIES = 4
export const TINTS = 3

// A literal table: a composed token name would escape the token scan in tokens.test.ts.
const MS_VARS: readonly (readonly string[])[] = [
  ['var(--ms-1-1)', 'var(--ms-1-2)', 'var(--ms-1-3)'],
  ['var(--ms-2-1)', 'var(--ms-2-2)', 'var(--ms-2-3)'],
  ['var(--ms-3-1)', 'var(--ms-3-2)', 'var(--ms-3-3)'],
  ['var(--ms-4-1)', 'var(--ms-4-2)', 'var(--ms-4-3)'],
]

// "No milestone" is no series: it takes the neutral mark and is never one of the palette colours.
export const NO_MILESTONE_COLOR = 'var(--neutral-mark)'

// Place of a repo in the fixed order; a repo outside it gets a stable hash of its slug.
function slot(repo: string, repoOrder: readonly string[]): number {
  const i = repoOrder.indexOf(repo)
  if (i >= 0) return i
  let sum = 0
  for (let k = 0; k < repo.length; k++) sum += repo.charCodeAt(k)
  return sum
}

// Key: "<repo>#m<nr>".
export function assignColors(
  milestones: Array<{ repo: string; number: number }>,
  repoOrder: readonly string[],
): Map<string, string> {
  const out = new Map<string, string>()
  for (const m of milestones) {
    const family = slot(m.repo, repoOrder) % FAMILIES
    const tint = Math.abs(m.number) % TINTS
    out.set(`${m.repo}#m${m.number}`, MS_VARS[family][tint])
  }
  return out
}
