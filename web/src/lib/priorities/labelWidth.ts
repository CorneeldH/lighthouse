// Below this width a block shows no number; the hover title stays.
const FLOOR = 28

// Measured in Chromium with Geist (digit 8, the widest): the pill of needs_action (`text-2xs
// font-bold px-1`) is 7 px per digit plus 8, the chip of needs_session (`text-xs font-extrabold
// px-0.5`) 8 px per digit plus 4. A block shows its number only when the widest chip fits.
const PILL = { perDigit: 7, base: 8 }
const SESSION = { perDigit: 8, base: 4 }

// Extra room a blocked block gets next to its number, for the clock and the halves of its sign.
export const SIGN_EXTRA = 20

// The width a block needs to show the longest number of the row in full; a blocked block
// (blocked) also needs SIGN_EXTRA for its sign.
export function minLabelWidth(blocks: { nr: number }[], blocked = false): number {
  const digits = Math.max(0, ...blocks.map((b) => String(b.nr).length))
  const chip = (c: { perDigit: number; base: number }) => c.perDigit * digits + c.base
  return Math.max(FLOOR, chip(PILL), chip(SESSION)) + (blocked ? SIGN_EXTRA : 0)
}
