import { useRef, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useAuth } from '../context/AuthContext'
import { validateSignup } from '../lib/validation'

export function SignupPage() {
  const { signup } = useAuth()
  const navigate = useNavigate()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [showPassword, setShowPassword] = useState(false)
  const [fields, setFields] = useState({})
  const [formError, setFormError] = useState('')
  const [submitting, setSubmitting] = useState(false)

  const emailRef = useRef(null)
  const passwordRef = useRef(null)

  const handleSubmit = async (event) => {
    event.preventDefault()
    setFormError('')

    const errors = validateSignup(email, password)
    setFields(errors)
    if (Object.keys(errors).length > 0) {
      if (errors.email) emailRef.current?.focus()
      else if (errors.password) passwordRef.current?.focus()
      return
    }

    setSubmitting(true)
    try {
      await signup(email, password)
      navigate('/dashboard', { replace: true })
    } catch (err) {
      if (err.fields) setFields(err.fields)
      setFormError(err.message)
      if (err.fields?.email) emailRef.current?.focus()
      else if (err.fields?.password) passwordRef.current?.focus()
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <section className="max-w-sm">
      <h1 className="font-serif text-3xl font-medium tracking-tight text-ink">Create an account</h1>
      <p className="mt-2 text-sm text-muted">You need an account to create and manage polls.</p>

      <form onSubmit={handleSubmit} noValidate className="mt-8 space-y-5">
        {formError && (
          <div role="alert" className="rounded-[4px] border border-accent/40 bg-surface px-3.5 py-2.5 text-sm text-accent">
            {formError}
          </div>
        )}

        <div className="space-y-1.5">
          <label htmlFor="signup-email" className="block text-sm font-medium text-ink">
            Email
          </label>
          <input
            ref={emailRef}
            id="signup-email"
            name="email"
            type="email"
            autoComplete="username"
            spellCheck={false}
            required
            value={email}
            onChange={(e) => {
              setEmail(e.target.value)
              if (fields.email) setFields((prev) => ({ ...prev, email: undefined }))
            }}
            aria-invalid={fields.email ? 'true' : 'false'}
            aria-describedby={fields.email ? 'signup-email-error' : undefined}
            className="w-full rounded-[4px] border border-line bg-surface px-3 py-2 text-sm text-ink"
          />
          {fields.email && (
            <p id="signup-email-error" className="text-xs text-accent">
              {fields.email}
            </p>
          )}
        </div>

        <div className="space-y-1.5">
          <div className="flex items-center justify-between">
            <label htmlFor="signup-password" className="block text-sm font-medium text-ink">
              Password
            </label>
            <button
              type="button"
              onClick={() => setShowPassword((prev) => !prev)}
              className="cursor-pointer text-xs text-muted hover:text-ink"
            >
              {showPassword ? 'Hide' : 'Show'}
            </button>
          </div>
          <input
            ref={passwordRef}
            id="signup-password"
            name="password"
            type={showPassword ? 'text' : 'password'}
            autoComplete="new-password"
            required
            value={password}
            onChange={(e) => {
              setPassword(e.target.value)
              if (fields.password) setFields((prev) => ({ ...prev, password: undefined }))
            }}
            aria-invalid={fields.password ? 'true' : 'false'}
            aria-describedby={fields.password ? 'signup-password-error signup-password-hint' : 'signup-password-hint'}
            className="w-full rounded-[4px] border border-line bg-surface px-3 py-2 text-sm text-ink"
          />
          <p id="signup-password-hint" className="text-xs text-muted">
            At least 8 characters, with a letter and a number.
          </p>
          {fields.password && (
            <p id="signup-password-error" className="text-xs text-accent">
              {fields.password}
            </p>
          )}
        </div>

        <button
          type="submit"
          disabled={submitting}
          className="w-full cursor-pointer rounded-[4px] bg-accent px-4 py-2.5 text-sm font-medium text-white transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
        >
          {submitting ? 'Creating account...' : 'Create account'}
        </button>
      </form>

      <p className="mt-6 text-sm text-muted">
        Already have an account?{' '}
        <Link to="/login" className="text-ink underline underline-offset-4 hover:text-muted">
          Sign in
        </Link>
      </p>
    </section>
  )
}
