import { Link, Navigate } from 'react-router-dom'
import { useAuth } from '../context/AuthContext'

export function LandingPage() {
  const { user, loading } = useAuth()

  if (!loading && user) {
    return <Navigate to="/dashboard" replace />
  }

  return (
    <section className="max-w-xl py-8 sm:py-16">
      <h1 className="font-serif text-3xl font-medium leading-tight tracking-tight text-ink sm:text-4xl">
        Create a poll, share the link, and watch votes update live.
      </h1>
      <p className="mt-4 text-base leading-relaxed text-muted">
        No account needed to vote. Results update in real time without refreshing the page.
      </p>

      <div className="mt-8 flex flex-wrap items-center gap-4">
        <Link
          to="/signup"
          className="rounded-[4px] bg-accent px-4 py-2.5 text-sm font-medium text-white transition-opacity hover:opacity-90"
        >
          Create a poll
        </Link>
        <Link to="/login" className="text-sm font-medium text-ink underline underline-offset-4 hover:text-muted">
          Sign in
        </Link>
      </div>
    </section>
  )
}
