import { Component, type ReactNode } from 'react'

type Props = { children: ReactNode }
type State = { hasError: boolean; error: unknown }

function describeError(error: unknown): string {
  try {
    return error instanceof Error ? error.message : String(error)
  } catch {
    return 'Unknown error.'
  }
}

export class TabErrorBoundary extends Component<Props, State> {
  state: State = { hasError: false, error: null }

  static getDerivedStateFromError(error: unknown): { hasError: true; error: unknown } {
    return { hasError: true, error }
  }

  render(): ReactNode {
    if (!this.state.hasError) {
      return this.props.children
    }
    const { error } = this.state
    const message = describeError(error)
    return (
      <div role="alert" className="text-sm font-medium text-destructive">
        {message} Reload the page to try again. See the browser console for the stack trace.
      </div>
    )
  }
}
