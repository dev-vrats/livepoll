import { Link } from 'react-router-dom'

export function NotFoundPage() {
  return (
    <section className="max-w-lg space-y-4 py-8">
      <h1 className="font-serif text-3xl font-medium text-ink">Page not found</h1>
      <p className="text-sm text-muted">The page you are looking for does not exist.</p>
      <Link to="/" className="inline-block text-sm font-medium text-ink underline underline-offset-4 hover:text-muted">
        Back to home
      </Link>
    </section>
  )
}
