import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { useUnsavedGuard } from '@/lib/unsavedGuard'
import { Tabs, telemetryRoute, useHashTab } from './Tabs'

function DirtyForm() {
  useUnsavedGuard(true)
  return null
}

function Harness() {
  const [tab, setTab] = useHashTab()
  return <Tabs active={tab} onChange={setTab} />
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  window.location.hash = ''
})

describe('Tabs', () => {
  it('#priorities activates that tab and a click on Inbox resets the hash', () => {
    window.location.hash = '#priorities'
    render(<Harness />)
    expect(screen.getByRole('tab', { name: 'Intent' }).getAttribute('aria-selected')).toBe('true')
    fireEvent.click(screen.getByRole('tab', { name: 'Inbox' }))
    expect(screen.getByRole('tab', { name: 'Inbox' }).getAttribute('aria-selected')).toBe('true')
    expect(window.location.hash).not.toBe('#priorities')
  })

  it.each(['#intent', '#priorities'])('%s opens the Intent tab, and a click on it sets #intent', (hash) => {
    window.location.hash = hash
    render(<Harness />)
    expect(screen.getByRole('tab', { name: 'Intent' }).getAttribute('aria-selected')).toBe('true')
    fireEvent.click(screen.getByRole('tab', { name: 'Inbox' }))
    fireEvent.click(screen.getByRole('tab', { name: 'Intent' }))
    expect(window.location.hash).toBe('#intent')
  })

  it('an unknown hash falls back to Inbox', () => {
    window.location.hash = '#bogus'
    render(<Harness />)
    expect(screen.getByRole('tab', { name: 'Inbox' }).getAttribute('aria-selected')).toBe('true')
    expect(screen.getByRole('tab', { name: 'Intent' }).getAttribute('aria-selected')).toBe('false')
  })

  it.each(['#controller', ''])('hash %j activates Inbox', (hash) => {
    window.location.hash = hash
    render(<Harness />)
    expect(screen.getByRole('tab', { name: 'Inbox' }).getAttribute('aria-selected')).toBe('true')
  })

  it('a click on Inbox leaves an empty hash', () => {
    window.location.hash = '#steer'
    render(<Harness />)
    fireEvent.click(screen.getByRole('tab', { name: 'Inbox' }))
    expect(window.location.hash).toBe('')
  })

  it('follows hashchange', () => {
    render(<Harness />)
    act(() => {
      window.location.hash = '#priorities'
      window.dispatchEvent(new HashChangeEvent('hashchange'))
    })
    expect(screen.getByRole('tab', { name: 'Intent' }).getAttribute('aria-selected')).toBe('true')
  })

  it('shows four tabs in the order Inbox, Intent, Telemetry, Steer', () => {
    render(<Harness />)
    expect(screen.getAllByRole('tab').map((t) => t.textContent)).toEqual(['Inbox', 'Intent', 'Telemetry', 'Steer'])
  })

  it.each(['#telemetry', '#telemetry/trajectory/7'])('%s opens the Telemetry tab', (hash) => {
    window.location.hash = hash
    render(<Harness />)
    expect(screen.getByRole('tab', { name: 'Telemetry' }).getAttribute('aria-selected')).toBe('true')
  })

  it('#steer opens the Steer tab and a click sets the hash', () => {
    window.location.hash = '#steer'
    render(<Harness />)
    expect(screen.getByRole('tab', { name: 'Steer' }).getAttribute('aria-selected')).toBe('true')
    fireEvent.click(screen.getByRole('tab', { name: 'Telemetry' }))
    fireEvent.click(screen.getByRole('tab', { name: 'Steer' }))
    expect(window.location.hash).toBe('#steer')
  })

  it('#levels points to the Steer tab', () => {
    window.location.hash = '#levels'
    render(<Harness />)
    expect(screen.getByRole('tab', { name: 'Steer' }).getAttribute('aria-selected')).toBe('true')
  })

  it('a click on Telemetry sets #telemetry', () => {
    render(<Harness />)
    fireEvent.click(screen.getByRole('tab', { name: 'Telemetry' }))
    expect(window.location.hash).toBe('#telemetry')
  })

  it('telemetryRoute reads the overview and the trajectory view from the hash', () => {
    window.location.hash = '#telemetry'
    expect(telemetryRoute()).toEqual({ view: 'overview' })
    window.location.hash = '#telemetry/trajectory/7'
    expect(telemetryRoute()).toEqual({ view: 'trajectory', id: 7 })
    window.location.hash = '#telemetry/trajectory/x'
    expect(telemetryRoute()).toEqual({ view: 'overview' })
  })

  it('shows the tabs as pills with a tonal active tab', () => {
    render(<Harness />)
    const active = screen.getByRole('tab', { name: 'Inbox' })
    const idle = screen.getByRole('tab', { name: 'Intent' })
    expect(active.className).toContain('rounded-full')
    expect(active.className).toContain('bg-surface-container-high')
    expect(idle.className).not.toMatch(/(^|\s)bg-surface-container-high(\s|$)/)
    expect(idle.className).toContain('hover:bg-surface-container')
    expect(screen.getByRole('tablist').className).not.toMatch(/lh-navy|border-b/)
  })

  it('a tab switch asks first while a form is dirty, and stays when refused', () => {
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
    window.location.hash = '#steer'
    render(
      <>
        <Harness />
        <DirtyForm />
      </>,
    )
    fireEvent.click(screen.getByRole('tab', { name: 'Telemetry' }))
    expect(confirm).toHaveBeenCalledTimes(1)
    expect(screen.getByRole('tab', { name: 'Steer' }).getAttribute('aria-selected')).toBe('true')
    expect(window.location.hash).toBe('#steer')
  })
})
