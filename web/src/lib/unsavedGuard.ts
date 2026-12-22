import { useEffect } from 'react'

export const UNSAVED_TEXT = 'A setting you edited is not saved. Leave without saving?'

// The number of mounted guards that are dirty; a tab switch asks only while one is.
let dirtyGuards = 0

function onBeforeUnload(e: BeforeUnloadEvent): void {
  e.preventDefault()
  // Older browsers show the prompt only when returnValue is set.
  e.returnValue = ''
}

// While dirty, closing or reloading the page asks first (beforeunload), and confirmTabSwitch
// asks before the tab bar leaves the tab. The edited value itself lives in the caller's form state.
export function useUnsavedGuard(dirty: boolean): void {
  useEffect(() => {
    if (!dirty) return
    dirtyGuards++
    window.addEventListener('beforeunload', onBeforeUnload)
    return () => {
      dirtyGuards--
      window.removeEventListener('beforeunload', onBeforeUnload)
    }
  }, [dirty])
}

// True when the tab may switch: nothing is dirty, or the reader confirms leaving.
export function confirmTabSwitch(): boolean {
  return dirtyGuards === 0 || window.confirm(UNSAVED_TEXT)
}
