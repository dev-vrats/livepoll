export const POLL_LIMITS = {
  minTitle: 3,
  maxTitle: 200,
  minOptions: 2,
  maxOptions: 10,
  minOptionLength: 1,
  maxOptionLength: 120,
}

export function validateEmail(email) {
  const value = (email || '').trim().toLowerCase()
  if (!value) return 'Email is required.'
  if (value.length > 254 || /\s/.test(value)) return 'Enter a valid email address.'
  const parts = value.split('@')
  if (parts.length !== 2 || !parts[0] || !parts[1]) return 'Enter a valid email address.'
  const domain = parts[1]
  if (!domain.includes('.') || domain.startsWith('.') || domain.endsWith('.')) {
    return 'Enter a valid email address.'
  }
  return ''
}

export function validateSignup(email, password) {
  const fields = {}
  const emailError = validateEmail(email)
  if (emailError) fields.email = emailError

  if (!password) {
    fields.password = 'Password is required.'
  } else if (Array.from(password).length < 8) {
    fields.password = 'Password must be at least 8 characters long.'
  } else if (new TextEncoder().encode(password).length > 72) {
    fields.password = 'Password must be 72 bytes or fewer.'
  } else if (!/[a-zA-Z]/.test(password) || !/\d/.test(password)) {
    fields.password = 'Password must contain at least one letter and one number.'
  }
  return fields
}

export function validateLogin(email, password) {
  const fields = {}
  const emailError = validateEmail(email)
  if (emailError) fields.email = emailError
  if (!password) fields.password = 'Password is required.'
  return fields
}

export function validateCreatePoll(title, options, closesAtInput = '') {
  const fields = {}
  const cleanTitle = (title || '').trim()
  const titleLen = Array.from(cleanTitle).length

  if (titleLen === 0) {
    fields.title = 'Poll title is required.'
  } else if (titleLen < POLL_LIMITS.minTitle || titleLen > POLL_LIMITS.maxTitle) {
    fields.title = `Poll title must be between ${POLL_LIMITS.minTitle} and ${POLL_LIMITS.maxTitle} characters.`
  }

  const cleanOptions = []
  if (!Array.isArray(options) || options.length < POLL_LIMITS.minOptions || options.length > POLL_LIMITS.maxOptions) {
    fields.options = `Provide between ${POLL_LIMITS.minOptions} and ${POLL_LIMITS.maxOptions} options.`
  } else {
    const seen = new Map()
    for (let i = 0; i < options.length; i += 1) {
      const text = (options[i] || '').trim()
      const optLen = Array.from(text).length
      if (optLen < POLL_LIMITS.minOptionLength || optLen > POLL_LIMITS.maxOptionLength) {
        fields.options = `Option ${i + 1} must be between ${POLL_LIMITS.minOptionLength} and ${POLL_LIMITS.maxOptionLength} characters.`
        break
      }
      const key = text.toLowerCase()
      if (seen.has(key)) {
        fields.options = `Option ${i + 1} duplicates option ${seen.get(key) + 1}.`
        break
      }
      seen.set(key, i)
      cleanOptions.push(text)
    }
  }

  let closesAt = null
  if (closesAtInput && closesAtInput.trim() !== '') {
    const parsed = new Date(closesAtInput)
    if (Number.isNaN(parsed.getTime())) {
      fields.closesAt = 'Enter a valid closing date and time.'
    } else if (parsed.getTime() <= Date.now()) {
      fields.closesAt = 'Closing time must be in the future.'
    } else {
      closesAt = parsed.toISOString()
    }
  }

  return { cleanTitle, cleanOptions, closesAt, fields }
}
