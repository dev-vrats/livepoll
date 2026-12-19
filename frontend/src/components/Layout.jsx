import { Link, useLocation, useNavigate } from 'react-router-dom'
import { useAuth } from '../context/AuthContext'

export function Layout({ children }) {
  const { user, loading, logout } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const isLanding = !user && location.pathname === '/'

  const handleLogout = () => {
    logout()
    navigate('/')
  }

  return (
    <div className="min-h-screen bg-paper text-ink">
      <header className="border-b border-line bg-paper">
        <div className="mx-auto flex max-w-3xl items-center justify-between px-4 py-4 sm:px-6">
          <Link to={user ? '/dashboard' : '/'} className="text-base font-semibold tracking-tight text-ink">
            LivePoll
          </Link>

          {!loading && !isLanding && (
            <nav className="flex items-center gap-4 text-sm" aria-label="Primary navigation">
              {user ? (
                <>
                  <Link to="/dashboard" className="text-muted transition-colors hover:text-ink">
                    Dashboard
                  </Link>
                  <Link
                    to="/polls/new"
                    className="rounded-[4px] bg-accent px-3 py-1.5 font-medium text-white transition-opacity hover:opacity-90"
                  >
                    Create poll
                  </Link>
                  <button
                    type="button"
                    onClick={handleLogout}
                    className="cursor-pointer text-muted transition-colors hover:text-ink"
                  >
                    Sign out
                  </button>
                </>
              ) : (
                <>
                  <Link to="/login" className="text-muted transition-colors hover:text-ink">
                    Sign in
                  </Link>
                  <Link
                    to="/signup"
                    className="rounded-[4px] border border-line bg-surface px-3 py-1.5 font-medium text-ink transition-colors hover:border-ink/40"
                  >
                    Create account
                  </Link>
                </>
              )}
            </nav>
          )}
        </div>
      </header>

      <main className="mx-auto max-w-3xl px-4 py-10 sm:px-6 sm:py-14">{children}</main>
    </div>
  )
}
