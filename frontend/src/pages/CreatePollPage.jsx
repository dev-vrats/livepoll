import { useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { api } from '../api/client'
import { POLL_LIMITS, validateCreatePoll } from '../lib/validation'

export function CreatePollPage() {
  const navigate = useNavigate()
  const [title, setTitle] = useState('')
  const [options, setOptions] = useState(['', ''])
  const [closesAt, setClosesAt] = useState('')
  const [fields, setFields] = useState({})
  const [formError, setFormError] = useState('')
  const [submitting, setSubmitting] = useState(false)

  const titleRef = useRef(null)
  const optionRefs = useRef([])
  const closesAtRef = useRef(null)

  const updateOption = (index, value) => {
    setOptions((prev) => prev.map((item, i) => (i === index ? value : item)))
    if (fields.options) setFields((prev) => ({ ...prev, options: undefined }))
  }

  const addOption = () => {
    if (options.length >= POLL_LIMITS.maxOptions) return
    setOptions((prev) => [...prev, ''])
  }

  const removeOption = (index) => {
    if (options.length <= POLL_LIMITS.minOptions) return
    setOptions((prev) => prev.filter((_, i) => i !== index))
    if (fields.options) setFields((prev) => ({ ...prev, options: undefined }))
  }

  const handleSubmit = async (event) => {
    event.preventDefault()
    setFormError('')

    const result = validateCreatePoll(title, options, closesAt)
    setFields(result.fields)
    if (Object.keys(result.fields).length > 0) {
      if (result.fields.title) titleRef.current?.focus()
      else if (result.fields.options) optionRefs.current[0]?.focus()
      else if (result.fields.closesAt) closesAtRef.current?.focus()
      return
    }

    setSubmitting(true)
    try {
      const payload = {
        title: result.cleanTitle,
        options: result.cleanOptions,
      }
      if (result.closesAt) payload.closesAt = result.closesAt

      const data = await api.createPoll(payload)
      navigate(`/polls/${data.poll.id}`, { replace: true })
    } catch (err) {
      if (err.fields) setFields(err.fields)
      setFormError(err.message)
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <section className="max-w-xl">
      <h1 className="font-serif text-3xl font-medium tracking-tight text-ink">Create a poll</h1>
      <p className="mt-2 text-sm text-muted">
        Add between {POLL_LIMITS.minOptions} and {POLL_LIMITS.maxOptions} unique options. Anyone with the link can vote.
      </p>

      <form onSubmit={handleSubmit} noValidate className="mt-8 space-y-6">
        {formError && (
          <div role="alert" className="rounded-[4px] border border-accent/40 bg-surface px-3.5 py-2.5 text-sm text-accent">
            {formError}
          </div>
        )}

        <div className="space-y-1.5">
          <label htmlFor="poll-title" className="block text-sm font-medium text-ink">
            Question
          </label>
          <input
            ref={titleRef}
            id="poll-title"
            name="title"
            type="text"
            required
            maxLength={POLL_LIMITS.maxTitle}
            value={title}
            onChange={(e) => {
              setTitle(e.target.value)
              if (fields.title) setFields((prev) => ({ ...prev, title: undefined }))
            }}
            aria-invalid={fields.title ? 'true' : 'false'}
            aria-describedby={fields.title ? 'poll-title-error' : undefined}
            className="w-full rounded-[4px] border border-line bg-surface px-3 py-2 text-sm text-ink"
            placeholder="Which day works best for the team sync?"
          />
          {fields.title && (
            <p id="poll-title-error" className="text-xs text-accent">
              {fields.title}
            </p>
          )}
        </div>

        <fieldset className="space-y-3" aria-describedby={fields.options ? 'poll-options-error' : undefined}>
          <legend className="text-sm font-medium text-ink">Options</legend>
          <div className="space-y-2.5">
            {options.map((option, index) => (
              <div key={index} className="flex items-center gap-2">
                <label htmlFor={`poll-option-${index}`} className="sr-only">
                  Option {index + 1}
                </label>
                <input
                  ref={(el) => {
                    optionRefs.current[index] = el
                  }}
                  id={`poll-option-${index}`}
                  type="text"
                  maxLength={POLL_LIMITS.maxOptionLength}
                  value={option}
                  onChange={(e) => updateOption(index, e.target.value)}
                  aria-invalid={fields.options ? 'true' : 'false'}
                  className="w-full rounded-[4px] border border-line bg-surface px-3 py-2 text-sm text-ink"
                  placeholder={`Option ${index + 1}`}
                />
                {options.length > POLL_LIMITS.minOptions && (
                  <button
                    type="button"
                    onClick={() => removeOption(index)}
                    className="shrink-0 cursor-pointer rounded-[4px] border border-line bg-surface px-2.5 py-2 text-xs text-muted hover:border-ink/40 hover:text-ink"
                  >
                    Remove
                  </button>
                )}
              </div>
            ))}
          </div>

          {fields.options && (
            <p id="poll-options-error" className="text-xs text-accent">
              {fields.options}
            </p>
          )}

          {options.length < POLL_LIMITS.maxOptions && (
            <button
              type="button"
              onClick={addOption}
              className="cursor-pointer rounded-[4px] border border-line bg-surface px-3 py-1.5 text-xs font-medium text-ink hover:border-ink/40"
            >
              Add option
            </button>
          )}
        </fieldset>

        <div className="space-y-1.5">
          <label htmlFor="poll-closes-at" className="block text-sm font-medium text-ink">
            Close automatically <span className="font-normal text-muted">(optional)</span>
          </label>
          <input
            ref={closesAtRef}
            id="poll-closes-at"
            type="datetime-local"
            value={closesAt}
            onChange={(e) => {
              setClosesAt(e.target.value)
              if (fields.closesAt) setFields((prev) => ({ ...prev, closesAt: undefined }))
            }}
            aria-invalid={fields.closesAt ? 'true' : 'false'}
            aria-describedby={fields.closesAt ? 'poll-closes-error' : undefined}
            className="w-full rounded-[4px] border border-line bg-surface px-3 py-2 text-sm text-ink sm:w-auto"
          />
          {fields.closesAt && (
            <p id="poll-closes-error" className="text-xs text-accent">
              {fields.closesAt}
            </p>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-3 pt-2">
          <button
            type="submit"
            disabled={submitting}
            className="cursor-pointer rounded-[4px] bg-accent px-5 py-2.5 text-sm font-medium text-white transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
          >
            {submitting ? 'Creating poll...' : 'Create poll'}
          </button>
          <button
            type="button"
            onClick={() => navigate('/dashboard')}
            className="cursor-pointer text-sm text-muted hover:text-ink"
          >
            Cancel
          </button>
        </div>
      </form>
    </section>
  )
}
