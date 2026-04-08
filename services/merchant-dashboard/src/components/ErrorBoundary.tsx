import { Component, type ReactNode, type ErrorInfo } from 'react'

interface Props {
  children: ReactNode
  fallback?: ReactNode
}

interface State {
  hasError: boolean
  error: Error | null
}

// ErrorBoundary is a class component. In 2024, almost everything in React is
// written as function components with hooks — but error boundaries are one of
// the few remaining reasons you still need a class component. There's no hook
// equivalent for componentDidCatch yet.
//
// What it does: catches any JavaScript error thrown by a child component during
// rendering, and renders a fallback UI instead of crashing the entire app.
// Without it, a single unhandled error anywhere in the tree shows the user a
// blank white screen with no explanation.
//
// Use it to wrap sections of the UI, not individual components — so a crash in
// the sidebar doesn't take down the main content.
export default class ErrorBoundary extends Component<Props, State> {
  state: State = { hasError: false, error: null }

  static getDerivedStateFromError(error: Error): State {
    // Called synchronously during rendering when a descendant throws.
    // Return the new state that causes the fallback to render.
    return { hasError: true, error }
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    // Called after the error is caught. Good place to log to an error
    // monitoring service (Sentry, Datadog, etc.) in production.
    console.error('ErrorBoundary caught:', error, info.componentStack)
  }

  render() {
    if (this.state.hasError) {
      if (this.props.fallback) return this.props.fallback

      return (
        <div className="min-h-screen bg-gray-50 flex items-center justify-center">
          <div className="bg-white rounded-xl border border-red-200 p-8 max-w-md text-center">
            <div className="text-red-500 text-4xl mb-4">⚠</div>
            <h2 className="text-lg font-semibold text-gray-900 mb-2">Something went wrong</h2>
            <p className="text-sm text-gray-500 mb-4">
              {this.state.error?.message ?? 'An unexpected error occurred.'}
            </p>
            <button
              onClick={() => this.setState({ hasError: false, error: null })}
              className="text-sm bg-blue-600 text-white px-4 py-2 rounded-lg hover:bg-blue-700 transition-colors"
            >
              Try again
            </button>
          </div>
        </div>
      )
    }

    return this.props.children
  }
}
