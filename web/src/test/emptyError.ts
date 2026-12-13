import { expect } from 'vitest'
import { within } from '@testing-library/react'

// Test helpers for UI-16: a region is never blank. Empty says what belongs here and the next
// step; an error says what went wrong and the next step, never only "Something went wrong".
export interface StateText {
  // The thing that is empty, or the cause of the error.
  what: RegExp
  // The next step the reader can take.
  next: RegExp
}

const GENERIC = /^\s*(something went wrong|error|failed|unavailable)\.?\s*$/i

export function expectEmptyState(ui: HTMLElement, { what, next }: StateText): void {
  const text = ui.textContent ?? ''
  expect(text, '[UI-16] empty state names what belongs here').toMatch(what)
  expect(text, '[UI-16] empty state gives the next step').toMatch(next)
}

export function expectErrorState(ui: HTMLElement, { what, next }: StateText): void {
  const alert = within(ui).getAllByRole('alert')[0] as HTMLElement
  const text = alert.textContent ?? ''
  expect(text, '[UI-16] error is not only a generic message').not.toMatch(GENERIC)
  expect(text, '[UI-16] error names the cause').toMatch(what)
  expect(text, '[UI-16] error gives the next step').toMatch(next)
}
