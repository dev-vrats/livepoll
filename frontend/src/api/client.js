const RAW_BASE_URL = import.meta.env.VITE_API_URL || 'http://localhost:8080'
export const API_BASE_URL = RAW_BASE_URL.replace(/\/+$/, '')

const TOKEN_STORAGE_KEY = 'livepoll_token'

export function getStoredToken() {
  try {
    return window.localStorage.getItem(TOKEN_STORAGE_KEY) || ''
  } catch {
    return ''
  }
}

export function setStoredToken(token) {
  try {
    if (token) {
      window.localStorage.setItem(TOKEN_STORAGE_KEY, token)
    } else {
      window.localStorage.removeItem(TOKEN_STORAGE_KEY)
    }
  } catch {
    // Ignore storage errors in restricted browsing modes.
  }
}

export class ApiError extends Error {
  constructor(status, code, message, fields = null) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.fields = fields
  }
}

async function request(path, { method = 'GET', body, token } = {}) {
  const headers = {}
  if (body !== undefined) {
    headers['Content-Type'] = 'application/json'
  }
  const activeToken = token ?? getStoredToken()
  if (activeToken) {
    headers.Authorization = `Bearer ${activeToken}`
  }

  let response
  try {
    response = await fetch(`${API_BASE_URL}${path}`, {
      method,
      headers,
      credentials: 'include',
      body: body !== undefined ? JSON.stringify(body) : undefined,
    })
  } catch {
    throw new ApiError(0, 'network_error', 'Could not reach the server. Check your connection and try again.')
  }

  let data = null
  try {
    data = await response.json()
  } catch {
    data = null
  }

  if (!response.ok) {
    const err = data?.error || {}
    throw new ApiError(
      response.status,
      err.code || 'request_failed',
      err.message || 'Something went wrong. Please try again.',
      err.fields || null,
    )
  }

  return data
}

export const api = {
  signup: (email, password) =>
    request('/api/auth/signup', { method: 'POST', body: { email, password }, token: '' }),
  login: (email, password) =>
    request('/api/auth/login', { method: 'POST', body: { email, password }, token: '' }),
  me: (token) => request('/api/me', { token }),
  createPoll: (payload) => request('/api/polls', { method: 'POST', body: payload }),
  listMyPolls: () => request('/api/polls/mine'),
  getPoll: (id) => request(`/api/polls/${encodeURIComponent(id)}`),
  votePoll: (id, optionId) =>
    request(`/api/polls/${encodeURIComponent(id)}/vote`, { method: 'POST', body: { optionId } }),
  closePoll: (id) => request(`/api/polls/${encodeURIComponent(id)}/close`, { method: 'POST' }),
  deletePoll: (id) => request(`/api/polls/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  streamUrl: (id) => `${API_BASE_URL}/api/polls/${encodeURIComponent(id)}/stream`,
}
