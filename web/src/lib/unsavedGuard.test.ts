// Class: pure-logic (a hook on window events). At risk: the beforeunload handler that stays after
// the form is clean, a missing handler while dirty, and a tab switch that asks while clean or not
// while dirty.
import { cleanup, renderHook } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { confirmTabSwitch, UNSAVED_TEXT, useUnsavedGuard } from './unsavedGuard'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

function unload(): Event {
  const e = new Event('beforeunload', { cancelable: true })
  window.dispatchEvent(e)
  return e
}

describe('useUnsavedGuard', () => {
  it('beforeunload handler set when dirty and removed when clean', () => {
    const { rerender, unmount } = renderHook(({ dirty }) => useUnsavedGuard(dirty), { initialProps: { dirty: false } })
    expect(unload().defaultPrevented).toBe(false)
    rerender({ dirty: true })
    expect(unload().defaultPrevented).toBe(true)
    rerender({ dirty: false })
    expect(unload().defaultPrevented).toBe(false)
    rerender({ dirty: true })
    unmount()
    expect(unload().defaultPrevented).toBe(false)
  })

  it('a tab switch asks only while dirty, and follows the answer', () => {
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
    const { rerender } = renderHook(({ dirty }) => useUnsavedGuard(dirty), { initialProps: { dirty: false } })
    expect(confirmTabSwitch()).toBe(true)
    expect(confirm).not.toHaveBeenCalled()
    rerender({ dirty: true })
    expect(confirmTabSwitch()).toBe(false)
    expect(confirm).toHaveBeenCalledWith(UNSAVED_TEXT)
    confirm.mockReturnValue(true)
    expect(confirmTabSwitch()).toBe(true)
    rerender({ dirty: false })
    confirm.mockClear()
    expect(confirmTabSwitch()).toBe(true)
    expect(confirm).not.toHaveBeenCalled()
  })
})
