import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import type { SourceStatus } from '@/api/lighthouse'
import { SourceNotices } from './SourceNotices'

afterEach(cleanup)

// 08:14 local time, so the expected clock does not depend on the time zone of the test run.
const AT = new Date(2026, 11, 26, 8, 14).toISOString()

const src = (slug: string, state: SourceStatus['state'], extra: Partial<SourceStatus> = {}): SourceStatus => ({ slug, state, refreshing: false, ...extra })

function renderNotices(sources: SourceStatus[], requested: string[]) {
  return render(<SourceNotices sources={sources} requested={new Set(requested)} />)
}

describe('SourceNotices', () => {
  it('[UI-16] a failed repo with data names the time of that data, the error and that it retries', () => {
    renderNotices([src('o/p', 'failed', { built_at: AT, error: 'forge GET: deadline exceeded' })], ['o/p'])
    const line = screen.getByRole('alert')
    expect(line.textContent).toMatch(/^o\/p: refresh failed, showing data from 08:14\. forge GET: deadline exceeded/)
    expect(line.textContent).toMatch(/retries by itself/)
  })

  it('[UI-16] a failed repo without data shows only the error: no time, and no retry serve will not make', () => {
    renderNotices([src('o/p', 'failed', { error: 'no token' })], ['o/p'])
    expect(screen.getByRole('alert').textContent).toBe('o/p: no token.')
  })

  it('a failed repo with data but without an error never repeats refresh failed', () => {
    renderNotices([src('o/p', 'failed', { built_at: AT })], ['o/p'])
    expect(screen.getByRole('alert').textContent).toBe('o/p: refresh failed, showing data from 08:14. unknown error. The page retries by itself.')
  })

  it('names the repo once when the error already starts with it', () => {
    renderNotices([src('o/p', 'failed', { error: 'o/p: forge GET: status 500' })], ['o/p'])
    expect(screen.getByRole('alert').textContent).toBe('o/p: forge GET: status 500.')
  })

  it('[UI-27] a loading repo gets a status line', () => {
    renderNotices([src('o/p', 'loading')], ['o/p'])
    expect(screen.getByRole('status').textContent).toBe('o/p: loading…')
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('[UI-27] a refreshing repo names the time of the data it shows', () => {
    renderNotices([src('o/p', 'ready', { refreshing: true, built_at: AT })], ['o/p'])
    expect(screen.getByRole('status').textContent).toBe('o/p: refreshing, showing data from 08:14')
  })

  it('gives one line per requested repo, in the order of the sources, and none for a repo not requested', () => {
    renderNotices(
      [src('o/a', 'loading'), src('o/b', 'failed', { error: 'boom' }), src('o/c', 'loading'), src('o/d', 'ready'), src('o/e', 'off')],
      ['o/a', 'o/b', 'o/d', 'o/e'],
    )
    const lines = [...screen.queryAllByRole('status'), ...screen.queryAllByRole('alert')]
      .sort((x, y) => (x.compareDocumentPosition(y) & Node.DOCUMENT_POSITION_FOLLOWING ? -1 : 1))
      .map((l) => l.textContent?.split(':')[0])
    expect(lines).toEqual(['o/a', 'o/b'])
  })

  it('renders nothing while every requested repo is ready', () => {
    const { container } = renderNotices([src('o/a', 'ready'), src('o/b', 'failed', { error: 'boom' })], ['o/a'])
    expect(container.innerHTML).toBe('')
  })
})
