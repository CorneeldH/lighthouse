// Milestone palette: the eight data colours of tokens.css (--data-1 … --data-8). The milestone name
// next to each swatch is the legend (UI-21).
export const PALETTE: readonly string[] = [
  'var(--data-1)',
  'var(--data-2)',
  'var(--data-3)',
  'var(--data-4)',
  'var(--data-5)',
  'var(--data-6)',
  'var(--data-7)',
  'var(--data-8)',
]

// "No milestone" is no series: it takes the neutral mark and is never one of the palette colours.
export const NO_MILESTONE_COLOR = 'var(--neutral-mark)'

// Colours go by (repo, number) order, not by input order; the palette repeats when exhausted.
// Key: "<repo>#m<nr>".
export function assignColors(
  milestones: Array<{ repo: string; number: number }>,
): Map<string, string> {
  const sorted = [...milestones].sort(
    (a, b) => (a.repo < b.repo ? -1 : a.repo > b.repo ? 1 : 0) || a.number - b.number,
  )
  const out = new Map<string, string>()
  for (const m of sorted) {
    const key = `${m.repo}#m${m.number}`
    if (!out.has(key)) out.set(key, PALETTE[out.size % PALETTE.length])
  }
  return out
}
