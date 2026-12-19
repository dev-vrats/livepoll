import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import { api, getStoredToken, setStoredToken } from '../api/client'

const AuthContext = createContext(null)

export function AuthProvider({ children }) {
  const [token, setToken] = useState(() => getStoredToken())
  const [user, setUser] = useState(null)
  const [loading, setLoading] = useState(() => Boolean(getStoredToken()))

  useEffect(() => {
    let active = true
    const currentToken = getStoredToken()
    if (!currentToken) {
      setLoading(false)
      return undefined
    }

    api
      .me(currentToken)
      .then((data) => {
        if (!active) return
        setUser(data.user)
        setToken(currentToken)
      })
      .catch(() => {
        if (!active) return
        setStoredToken('')
        setToken('')
        setUser(null)
      })
      .finally(() => {
        if (active) setLoading(false)
      })

    return () => {
      active = false
    }
  }, [])

  const applySession = useCallback((data) => {
    setStoredToken(data.token)
    setToken(data.token)
    setUser(data.user)
    return data.user
  }, [])

  const signup = useCallback(
    async (email, password) => {
      const data = await api.signup(email, password)
      return applySession(data)
    },
    [applySession],
  )

  const login = useCallback(
    async (email, password) => {
      const data = await api.login(email, password)
      return applySession(data)
    },
    [applySession],
  )

  const logout = useCallback(() => {
    setStoredToken('')
    setToken('')
    setUser(null)
  }, [])

  const value = useMemo(
    () => ({ user, token, loading, signup, login, logout }),
    [user, token, loading, signup, login, logout],
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

// eslint-disable-next-line react-refresh/only-export-components
export function useAuth() {
  const ctx = useContext(AuthContext)
  if (!ctx) {
    throw new Error('useAuth must be used inside AuthProvider')
  }
  return ctx
}
