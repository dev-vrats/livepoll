import { useEffect, useState } from 'react'
import { api } from '../api/client'

// Connects to the poll SSE stream and relies on EventSource auto-reconnect when the connection drops.
export function usePollStream(pollId, enabled = true) {
  const [poll, setPoll] = useState(null)
  const [connectionState, setConnectionState] = useState(enabled ? 'connecting' : 'idle')

  useEffect(() => {
    if (!enabled || !pollId || typeof EventSource === 'undefined') {
      return undefined
    }

    setConnectionState('connecting')
    const source = new EventSource(api.streamUrl(pollId), { withCredentials: true })

    const handleUpdate = (event) => {
      try {
        const nextPoll = JSON.parse(event.data)
        setPoll(nextPoll)
        setConnectionState('live')
      } catch {
        // Ignore malformed payloads instead of crashing the stream listener.
      }
    }

    source.addEventListener('open', () => {
      setConnectionState('live')
    })

    source.addEventListener('update', handleUpdate)

    source.addEventListener('error', () => {
      // Browser EventSource automatically retries; reflect that clearly in the indicator.
      setConnectionState('reconnecting')
    })

    return () => {
      source.removeEventListener('update', handleUpdate)
      source.close()
    }
  }, [pollId, enabled])

  return { streamPoll: poll, connectionState }
}
