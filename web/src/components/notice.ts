// What a notice panel (brake faults, failed scheduled runs) shows. A notice renders nothing while
// loading or when empty, unless alwaysShow is set (the Machine strip, where the reader opened it):
// then it shows its loading and empty states. An error always shows, and hides the empty state.
export interface NoticeView<T> {
  hidden: boolean
  loading: boolean
  empty: boolean
  items: T[]
}

export function noticeView<T>(
  { data, error, isPending }: { data: T[] | undefined; error: unknown; isPending: boolean },
  alwaysShow: boolean,
): NoticeView<T> {
  const failed = error !== null && error !== undefined
  const items = data ?? []
  return {
    hidden: !alwaysShow && !failed && items.length === 0,
    loading: alwaysShow && isPending && !failed,
    empty: !failed && data !== undefined && items.length === 0,
    items,
  }
}
