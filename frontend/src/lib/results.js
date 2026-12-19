export function calculateResults(options = [], totalVotes = 0) {
  const safeTotal = totalVotes > 0 ? totalVotes : options.reduce((sum, o) => sum + (o.count || 0), 0)
  const maxCount = options.reduce((max, o) => Math.max(max, o.count || 0), 0)

  return options.map((option) => {
    const count = option.count || 0
    const percentage = safeTotal > 0 ? Math.round((count / safeTotal) * 100) : 0
    const isLeading = safeTotal > 0 && count === maxCount && count > 0
    return {
      ...option,
      count,
      percentage,
      isLeading,
    }
  })
}

export function formatVoteCount(count) {
  return count === 1 ? '1 vote' : `${count} votes`
}
