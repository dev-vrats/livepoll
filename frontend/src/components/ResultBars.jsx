import { calculateResults, formatVoteCount } from '../lib/results'

export function ResultBars({ options, totalVotes, selectedOptionId = '' }) {
  const rows = calculateResults(options, totalVotes)

  return (
    <div className="space-y-4" aria-live="polite">
      {rows.map((row) => {
        const isSelected = selectedOptionId === row.id
        return (
          <div key={row.id} className="space-y-1.5">
            <div className="flex items-baseline justify-between gap-4 text-sm">
              <span className="font-medium text-ink">
                {row.text}
                {isSelected && <span className="ml-2 text-xs font-normal text-muted">(Your vote)</span>}
              </span>
              <span className="shrink-0 tabular-nums text-muted">
                <span className="font-medium text-ink">{row.percentage}%</span>
                <span className="mx-1.5 text-line">/</span>
                <span>{formatVoteCount(row.count)}</span>
              </span>
            </div>

            <div className="h-2 w-full overflow-hidden rounded-[4px] bg-line/70">
              <div
                className={`result-bar-fill h-full rounded-[4px] ${row.isLeading ? 'bg-accent' : 'bg-ink/35'}`}
                style={{ width: `${row.percentage}%` }}
                aria-hidden="true"
              />
            </div>
          </div>
        )
      })}
    </div>
  )
}
