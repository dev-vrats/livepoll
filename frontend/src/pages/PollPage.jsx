import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { api } from '../api/client'
import { ResultBars } from '../components/ResultBars'
import { ShareControls } from '../components/ShareControls'
import { useAuth } from '../context/AuthContext'
import { usePollStream } from '../hooks/usePollStream'
import { formatVoteCount } from '../lib/results'

function LiveIndicator({ state }) {
  const isLive = state === 'live'
  const label = isLive ? 'Live' : state === 'connecting' ? 'Connecting' : 'Reconnecting'
  const dotClass = isLive ? 'bg-success' : 'bg-muted'

  return (
    <span className="inline-flex items-center gap-1.5 text-xs font-medium text-muted" role="status">
      <span className={`h-2 w-2 rounded-full ${dotClass}`} aria-hidden="true" />
      <span>{label}</span>
    </span>
  )
}

export function PollPage() {
  const { id } = useParams()
  const { user } = useAuth()
  const [initialPoll, setInitialPoll] = useState(null)
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState('')
  const [selectedOptionId, setSelectedOptionId] = useState('')
  const [votedOptionId, setVotedOptionId] = useState('')
  const [alreadyVoted, setAlreadyVoted] = useState(false)
  const [voteError, setVoteError] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [closing, setClosing] = useState(false)
  const [localPoll, setLocalPoll] = useState(null)

  useEffect(() => {
    let active = true
    setLoading(true)
    setLoadError('')
    setInitialPoll(null)
    setLocalPoll(null)
    setAlreadyVoted(false)
    setVotedOptionId('')
    setSelectedOptionId('')
    setVoteError('')

    api
      .getPoll(id)
      .then((data) => {
        if (active) setInitialPoll(data.poll)
      })
      .catch((err) => {
        if (active) setLoadError(err.message)
      })
      .finally(() => {
        if (active) setLoading(false)
      })

    return () => {
      active = false
    }
  }, [id])

  const { streamPoll, connectionState } = usePollStream(id, Boolean(initialPoll))
  let poll = localPoll || initialPoll
  if (streamPoll) {
    if (!poll || streamPoll.totalVotes >= poll.totalVotes || streamPoll.status === 'closed') {
      poll = streamPoll
    }
  }

  const handleVote = async (event) => {
    event.preventDefault()
    if (!selectedOptionId) {
      setVoteError('Select an option before voting.')
      return
    }

    setSubmitting(true)
    setVoteError('')
    try {
      const data = await api.votePoll(id, selectedOptionId)
      setLocalPoll(data.poll)
      setVotedOptionId(selectedOptionId)
      setAlreadyVoted(true)
    } catch (err) {
      if (err.code === 'already_voted') {
        setAlreadyVoted(true)
        setVoteError("You've already voted on this poll.")
      } else if (err.code === 'poll_closed') {
        setLocalPoll((prev) => ({ ...(prev || poll), status: 'closed' }))
        setVoteError('This poll is closed and no longer accepting votes.')
      } else {
        setVoteError(err.message)
      }
    } finally {
      setSubmitting(false)
    }
  }

  const handleClosePoll = async () => {
    setClosing(true)
    setVoteError('')
    try {
      const data = await api.closePoll(id)
      setLocalPoll(data.poll)
    } catch (err) {
      setVoteError(err.message)
    } finally {
      setClosing(false)
    }
  }

  if (loading) {
    return (
      <p className="text-sm text-muted" role="status">
        Loading poll...
      </p>
    )
  }

  if (loadError || !poll) {
    return (
      <section className="max-w-lg space-y-4">
        <h1 className="font-serif text-3xl font-medium text-ink">Poll unavailable</h1>
        <p className="text-sm text-muted">{loadError || 'This poll could not be found.'}</p>
        <Link to="/" className="inline-block text-sm text-ink underline underline-offset-4 hover:text-muted">
          Go home
        </Link>
      </section>
    )
  }

  const isClosed = poll.status === 'closed'
  const isOwner = Boolean(user && user.id === poll.ownerId)
  const showResults = alreadyVoted || isClosed
  const pollUrl = window.location.href

  return (
    <article className="max-w-xl space-y-8">
      <header className="space-y-4 border-b border-line pb-6">
        <div className="flex flex-wrap items-center gap-3 text-xs text-muted">
          <span className={isClosed ? 'font-medium text-muted' : 'font-medium text-success'}>
            {isClosed ? 'Closed' : 'Open'}
          </span>
          <span aria-hidden="true">·</span>
          <span className="tabular-nums">{formatVoteCount(poll.totalVotes)}</span>
          {!isClosed && (
            <>
              <span aria-hidden="true">·</span>
              <LiveIndicator state={connectionState} />
            </>
          )}
        </div>

        <h1 className="font-serif text-3xl font-medium leading-tight tracking-tight text-ink sm:text-[2.1rem]">
          {poll.title}
        </h1>

        <ShareControls pollUrl={pollUrl} title={poll.title} />
      </header>

      {voteError && (
        <div
          role={alreadyVoted ? 'status' : 'alert'}
          className={`rounded-[4px] border px-3.5 py-2.5 text-sm ${
            alreadyVoted ? 'border-line bg-surface text-ink' : 'border-accent/40 bg-surface text-accent'
          }`}
        >
          {voteError}
        </div>
      )}

      {showResults ? (
        <section className="space-y-5" aria-label="Live results">
          {votedOptionId && !voteError && (
            <p className="text-sm font-medium text-success" role="status">
              Your vote has been recorded.
            </p>
          )}
          {isClosed && !voteError && (
            <p className="text-sm text-muted">This poll is closed. Final results are shown below.</p>
          )}
          <ResultBars options={poll.options} totalVotes={poll.totalVotes} selectedOptionId={votedOptionId} />
        </section>
      ) : (
        <form onSubmit={handleVote} className="space-y-5">
          <fieldset className="space-y-2.5">
            <legend className="sr-only">Choose an option</legend>
            {poll.options.map((option) => {
              const checked = selectedOptionId === option.id
              return (
                <label
                  key={option.id}
                  className={`flex min-h-[52px] cursor-pointer items-center gap-3.5 rounded-[6px] border px-4 py-3 text-sm transition-colors has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-accent ${
                    checked ? 'border-ink bg-surface' : 'border-line bg-surface hover:border-ink/40'
                  }`}
                >
                  <input
                    type="radio"
                    name="option"
                    value={option.id}
                    checked={checked}
                    onChange={() => {
                      setSelectedOptionId(option.id)
                      if (voteError) setVoteError('')
                    }}
                    className="sr-only"
                  />
                  <span
                    className={`flex h-4 w-4 shrink-0 items-center justify-center rounded-full border ${
                      checked ? 'border-accent' : 'border-muted/60'
                    }`}
                    aria-hidden="true"
                  >
                    {checked && <span className="h-2 w-2 rounded-full bg-accent" />}
                  </span>
                  <span className="font-medium text-ink">{option.text}</span>
                </label>
              )
            })}
          </fieldset>

          <button
            type="submit"
            disabled={submitting}
            className="w-full cursor-pointer rounded-[4px] bg-accent px-5 py-2.5 text-sm font-medium text-white transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60 sm:w-auto"
          >
            {submitting ? 'Submitting vote...' : 'Vote'}
          </button>
        </form>
      )}

      {isOwner && !isClosed && (
        <div className="border-t border-line pt-5">
          <button
            type="button"
            disabled={closing}
            onClick={handleClosePoll}
            className="cursor-pointer rounded-[4px] border border-line bg-surface px-3.5 py-1.5 text-xs font-medium text-ink hover:border-ink/40 disabled:opacity-50"
          >
            {closing ? 'Closing...' : 'Close poll'}
          </button>
        </div>
      )}
    </article>
  )
}
