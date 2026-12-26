import { afterEach, describe, expect, it, vi } from 'vitest'
import { loadPrefs, savePrefs } from './prefs'

afterEach(() => {
  vi.restoreAllMocks()
  localStorage.clear()
})

describe('prefs', () => {
  it('returns the defaults when nothing is stored', () => {
    expect(loadPrefs()).toEqual({ view: 'deps', repos: null, msOrder: 'computed', depsOrder: 'prio', hiddenMilestones: [], waits: null, blockOrder: 'state', backlogOpen: false })
  })

  it('round-trips view and repos', () => {
    savePrefs({ view: 'milestones', repos: ['a/x'], msOrder: 'priority', depsOrder: 'prio', hiddenMilestones: [], waits: null, blockOrder: 'state', backlogOpen: false })
    expect(loadPrefs()).toEqual({ view: 'milestones', repos: ['a/x'], msOrder: 'priority', depsOrder: 'prio', hiddenMilestones: [], waits: null, blockOrder: 'state', backlogOpen: false })
  })

  it('falls back to the defaults on garbage or an unknown view', () => {
    localStorage.setItem('lighthouse.priorities', '{nope')
    expect(loadPrefs()).toEqual({ view: 'deps', repos: null, msOrder: 'computed', depsOrder: 'prio', hiddenMilestones: [], waits: null, blockOrder: 'state', backlogOpen: false })
    localStorage.setItem('lighthouse.priorities', JSON.stringify({ view: 'zzz', repos: 'x' }))
    expect(loadPrefs()).toEqual({ view: 'deps', repos: null, msOrder: 'computed', depsOrder: 'prio', hiddenMilestones: [], waits: null, blockOrder: 'state', backlogOpen: false })
  })

  it('falls back to computed for an unknown msOrder and keeps a valid view', () => {
    localStorage.setItem('lighthouse.priorities', JSON.stringify({ view: 'milestones', msOrder: 'zzz' }))
    expect(loadPrefs()).toEqual({ view: 'milestones', repos: null, msOrder: 'computed', depsOrder: 'prio', hiddenMilestones: [], waits: null, blockOrder: 'state', backlogOpen: false })
  })

  it('keeps a stored Waits set from before dated, and accepts dated', () => {
    localStorage.setItem('lighthouse.priorities', JSON.stringify({ waits: ['none', 'external'] }))
    expect(loadPrefs().waits).toEqual(['none', 'external'])
    localStorage.setItem('lighthouse.priorities', JSON.stringify({ waits: ['dated'] }))
    expect(loadPrefs().waits).toEqual(['dated'])
  })

  it('does not throw when localStorage throws', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('denied')
    })
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('denied')
    })
    expect(loadPrefs()).toEqual({ view: 'deps', repos: null, msOrder: 'computed', depsOrder: 'prio', hiddenMilestones: [], waits: null, blockOrder: 'state', backlogOpen: false })
    expect(() => savePrefs({ view: 'milestones', repos: null, msOrder: 'computed', depsOrder: 'prio', hiddenMilestones: [], waits: null, blockOrder: 'state', backlogOpen: false })).not.toThrow()
  })

  it('opens Milestones, which holds the backlog, for a stored view of the old Backlog tab', () => {
    for (const view of ['unassigned', 'backlog']) {
      localStorage.setItem('lighthouse.priorities', JSON.stringify({ view }))
      expect(loadPrefs().view).toBe('milestones')
    }
  })

  it('depsOrder staat standaard op prio', () => {
    expect(loadPrefs().depsOrder).toBe('prio')
  })

  it('een opgeslagen weight of crossings wordt teruggelezen', () => {
    for (const depsOrder of ['weight', 'crossings'] as const) {
      savePrefs({ view: 'deps', repos: null, msOrder: 'computed', depsOrder, hiddenMilestones: [], waits: null, blockOrder: 'state', backlogOpen: false })
      expect(loadPrefs().depsOrder).toBe(depsOrder)
    }
  })

  it('een onbekende waarde valt terug op prio', () => {
    for (const bad of ['zzz', 3, null, ['weight']]) {
      localStorage.setItem('lighthouse.priorities', JSON.stringify({ view: 'deps', depsOrder: bad }))
      expect(loadPrefs().depsOrder).toBe('prio')
    }
  })

  it('een kapotte of geblokkeerde localStorage geeft prio', () => {
    localStorage.setItem('lighthouse.priorities', '{nope')
    expect(loadPrefs().depsOrder).toBe('prio')
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('denied')
    })
    expect(loadPrefs().depsOrder).toBe('prio')
  })

  it('keeps a stored view "status"', () => {
    localStorage.setItem('lighthouse.priorities', JSON.stringify({ view: 'status' }))
    expect(loadPrefs().view).toBe('status')
  })

  it('defaults the hidden milestones to none', () => {
    expect(loadPrefs().hiddenMilestones).toEqual([])
  })

  it('loads stored hidden milestones', () => {
    savePrefs({ ...loadPrefs(), view: 'status', hiddenMilestones: ['a/x#1'] })
    expect(loadPrefs().hiddenMilestones).toEqual(['a/x#1'])
  })

  it('still reads a stored hiddenMilestones list', () => {
    localStorage.setItem('lighthouse.priorities', JSON.stringify({ view: 'deps', hiddenMilestones: ['a/x#m1', 'backlog'] }))
    expect(loadPrefs().hiddenMilestones).toEqual(['a/x#m1', 'backlog'])
  })

  it('ignores the old milestones field and drops it on the next save', () => {
    localStorage.setItem('lighthouse.priorities', JSON.stringify({ view: 'status', milestones: ['a/x#1'] }))
    const p = loadPrefs()
    expect(p.hiddenMilestones).toEqual([])
    expect('milestones' in p).toBe(false)
    savePrefs(p)
    expect(JSON.parse(localStorage.getItem('lighthouse.priorities') ?? '{}')).not.toHaveProperty('milestones')
  })

  it('loads a stored Waits filter and ignores an unknown kind', () => {
    savePrefs({ view: 'status', repos: null, msOrder: 'computed', depsOrder: 'prio', hiddenMilestones: [], waits: ['external'], blockOrder: 'state', backlogOpen: false })
    expect(loadPrefs().waits).toEqual(['external'])
    for (const bad of ['none', ['later'], [1]]) {
      localStorage.setItem('lighthouse.priorities', JSON.stringify({ waits: bad }))
      expect(loadPrefs().waits).toBeNull()
    }
  })

  it('ignores hidden milestones that are not a string array', () => {
    for (const bad of ['x', 3, [1], ['a', 2]]) {
      localStorage.setItem('lighthouse.priorities', JSON.stringify({ hiddenMilestones: bad }))
      expect(loadPrefs().hiddenMilestones).toEqual([])
    }
  })

  it('round-trips the block order and the unfolded backlog, and ignores an unknown value', () => {
    savePrefs({ ...loadPrefs(), blockOrder: 'number', backlogOpen: true })
    expect(loadPrefs()).toMatchObject({ blockOrder: 'number', backlogOpen: true })
    localStorage.setItem('lighthouse.priorities', JSON.stringify({ blockOrder: 'zzz', backlogOpen: 'yes' }))
    expect(loadPrefs()).toMatchObject({ blockOrder: 'state', backlogOpen: false })
  })
})
