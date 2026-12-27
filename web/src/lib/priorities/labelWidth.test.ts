import { describe, expect, it } from 'vitest'
import { minLabelWidth, SIGN_EXTRA } from './labelWidth'

// Widths measured in Chromium with Geist: the pill of needs_action is 7 px per digit plus 8, the
// extra bold chip of needs_session 8 px per digit plus 4. The wider of the two wins, never below 28.
describe('minLabelWidth', () => {
  it.each([
    [[7], 28],
    [[413, 7], 29],
    [[1151, 7], 36],
    [[11111, 7], 44],
  ])('needs room for the longest number (%s)', (nrs, width) => {
    expect(minLabelWidth(nrs.map((nr) => ({ nr })))).toBe(width)
  })

  it('keeps the floor for a row without blocks', () => {
    expect(minLabelWidth([])).toBe(28)
  })

  // A blocked block gets room for its sign next to the number: 20 px more.
  it.each([
    [[413, 7], 49],
    [[1151, 7], 56],
  ])('adds room for the sign of a blocked block (%s)', (nrs, width) => {
    expect(SIGN_EXTRA).toBe(20)
    expect(minLabelWidth(nrs.map((nr) => ({ nr })), true)).toBe(width)
  })
})
