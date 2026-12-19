import { describe, expect, it } from 'vitest'
import { calculateResults, formatVoteCount } from './results'
import { validateCreatePoll } from './validation'

describe('calculateResults', () => {
  it('returns 0% and no leader when there are no votes', () => {
    const rows = calculateResults(
      [
        { id: 'opt_1', text: 'Go', count: 0 },
        { id: 'opt_2', text: 'Rust', count: 0 },
      ],
      0,
    )
    expect(rows).toEqual([
      { id: 'opt_1', text: 'Go', count: 0, percentage: 0, isLeading: false },
      { id: 'opt_2', text: 'Rust', count: 0, percentage: 0, isLeading: false },
    ])
  })

  it('computes rounded percentages and highlights the leading option', () => {
    const rows = calculateResults(
      [
        { id: 'opt_1', text: 'Go', count: 3 },
        { id: 'opt_2', text: 'Node', count: 1 },
      ],
      4,
    )
    expect(rows[0]).toMatchObject({ percentage: 75, isLeading: true })
    expect(rows[1]).toMatchObject({ percentage: 25, isLeading: false })
  })

  it('marks tied leaders and formats vote counts cleanly', () => {
    const rows = calculateResults(
      [
        { id: 'opt_1', text: 'A', count: 2 },
        { id: 'opt_2', text: 'B', count: 2 },
      ],
      4,
    )
    expect(rows[0].isLeading).toBe(true)
    expect(rows[1].isLeading).toBe(true)
    expect(formatVoteCount(1)).toBe('1 vote')
    expect(formatVoteCount(4)).toBe('4 votes')
  })
})

describe('validateCreatePoll', () => {
  it('accepts a valid poll and trims whitespace', () => {
    const result = validateCreatePoll('  Best editor?  ', [' Vim ', 'VS Code'])
    expect(result.fields).toEqual({})
    expect(result.cleanTitle).toBe('Best editor?')
    expect(result.cleanOptions).toEqual(['Vim', 'VS Code'])
  })

  it('rejects short titles, duplicate options, and fewer than 2 options', () => {
    expect(validateCreatePoll('Hi', ['A', 'B']).fields.title).toBeTruthy()
    expect(validateCreatePoll('Valid question', ['Go', 'go']).fields.options).toBeTruthy()
    expect(validateCreatePoll('Valid question', ['Only one']).fields.options).toBeTruthy()
  })

  it('rejects closing dates in the past', () => {
    const res = validateCreatePoll('Valid question', ['A', 'B'], '2020-01-01T10:00')
    expect(res.fields.closesAt).toBeTruthy()
  })
})
