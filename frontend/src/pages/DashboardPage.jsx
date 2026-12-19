import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../api/client'
import { CheckIcon, CopyIcon, ExternalLinkIcon } from '../components/Icons'
import { useAuth } from '../context/AuthContext'
import { formatVoteCount } from '../lib/results'

export function DashboardPage() {
  const { user } = useAuth()
  const [polls, setPolls] = useState([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [copiedId, setCopiedId] = useState('')
  const [busyId, setBusyId] = useState('')

  useEffect(() => {
    let active = true
    api
      .listMyPolls()
      .then((data) => {
        if (active) setPolls(data.polls || [])
      })
      .catch((err) => {
        if (active) setError(err.message)
      })
      .finally(() => {
        if (active) setLoading(false)
      })
    return () => {
      active = false
    }
  }, [])

  const copyLink = async (pollId) => {
    const url = `${window.location.origin}/polls/${pollId}`
    try {
      await navigator.clipboard.writeText(url)
      setCopiedId(pollId)
      window.setTimeout(() => setCopiedId((prev) => (prev === pollId ? '' : prev)), 2000)
    } catch {
      setError('Could not copy link automatically.')
    }
  }

  const handleClose = async (pollId) => {
    setBusyId(pollId)
    setError('')
    try {
      const data = await api.closePoll(pollId)
      setPolls((prev) => prev.map((p) => (p.id === pollId ? data.poll : p)))
    } catch (err) {
      setError(err.message)
    } finally {
      setBusyId('')
    }
  }

  const handleDelete = async (pollId) => {
    if (!window.confirm('Delete this poll and all of its votes? This cannot be undone.')) {
      return
    }
    setBusyId(pollId)
    setError('')
    try {
      await api.deletePoll(pollId)
      setPolls((prev) => prev.filter((p) => p.id !== pollId))
    } catch (err) {
      setError(err.message)
    } finally {
      setBusyId('')
    }
  }

  return (
    <section className="space-y-8">
      <div className="flex flex-wrap items-end justify-between gap-4 border-b border-line pb-5">
        <div>
          <h1 className="font-serif text-3xl font-medium tracking-tight text-ink">Your polls</h1>
          {user && <p className="mt-1 text-sm text-muted">{user.email}</p>}
        </div>
        <Link
          to="/polls/new"
          className="rounded-[4px] bg-accent px-4 py-2 text-sm font-medium text-white transition-opacity hover:opacity-90"
        >
          New poll
        </Link>
      </div>

      {error && (
        <div role="alert" className="rounded-[4px] border border-accent/40 bg-surface px-3.5 py-2.5 text-sm text-accent">
          {error}
        </div>
      )}

      {loading ? (
        <p className="text-sm text-muted" role="status">
          Loading polls...
        </p>
      ) : polls.length === 0 ? (
        <p className="text-sm text-muted">You have not created any polls yet.</p>
      ) : (
        <ul className="divide-y divide-line border-y border-line">
          {polls.map((poll) => {
            const isClosed = poll.status === 'closed'
            const isBusy = busyId === poll.id
            return (
              <li key={poll.id} className="flex flex-col gap-4 py-5 sm:flex-row sm:items-center sm:justify-between">
                <div className="min-w-0 space-y-1">
                  <Link
                    to={`/polls/${poll.id}`}
                    className="font-serif text-xl font-medium leading-snug text-ink hover:underline"
                  >
                    {poll.title}
                  </Link>
                  <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted">
                    <span className={isClosed ? 'text-muted' : 'text-success'}>
                      {isClosed ? 'Closed' : 'Open'}
                    </span>
                    <span aria-hidden="true">·</span>
                    <span className="tabular-nums">{formatVoteCount(poll.totalVotes)}</span>
                    <span aria-hidden="true">·</span>
                    <span>{new Date(poll.createdAt).toLocaleDateString()}</span>
                  </div>
                </div>

                <div className="flex flex-wrap items-center gap-2 text-xs">
                  <button
                    type="button"
                    onClick={() => copyLink(poll.id)}
                    className="inline-flex cursor-pointer items-center gap-1.5 rounded-[4px] border border-line bg-surface px-2.5 py-1.5 font-medium text-ink hover:border-ink/40"
                  >
                    {copiedId === poll.id ? (
                      <CheckIcon className="h-3.5 w-3.5 text-success" />
                    ) : (
                      <CopyIcon className="h-3.5 w-3.5 text-muted" />
                    )}
                    <span>{copiedId === poll.id ? 'Copied' : 'Copy link'}</span>
                  </button>

                  <Link
                    to={`/polls/${poll.id}`}
                    className="inline-flex items-center gap-1.5 rounded-[4px] border border-line bg-surface px-2.5 py-1.5 font-medium text-ink hover:border-ink/40"
                  >
                    <ExternalLinkIcon className="h-3.5 w-3.5 text-muted" />
                    <span>Open</span>
                  </Link>

                  {!isClosed && (
                    <button
                      type="button"
                      disabled={isBusy}
                      onClick={() => handleClose(poll.id)}
                      className="cursor-pointer rounded-[4px] border border-line bg-surface px-2.5 py-1.5 font-medium text-ink hover:border-ink/40 disabled:opacity-50"
                    >
                      Close
                    </button>
                  )}

                  <button
                    type="button"
                    disabled={isBusy}
                    onClick={() => handleDelete(poll.id)}
                    className="cursor-pointer rounded-[4px] border border-line bg-surface px-2.5 py-1.5 font-medium text-accent hover:border-accent/60 disabled:opacity-50"
                  >
                    Delete
                  </button>
                </div>
              </li>
            )
          })}
        </ul>
      )}
    </section>
  )
}
