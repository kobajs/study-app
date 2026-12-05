const MINUTE = 60_000
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR

/**
 * How long until a concept's next review, e.g. "review in 3d". null when the
 * concept is not scheduled (no lesson done yet, or done).
 */
export function dueLabel(due: string | null | undefined, now: Date = new Date()): string | null {
  if (!due) return null
  const ms = new Date(due).getTime() - now.getTime()
  if (Number.isNaN(ms)) return null
  if (ms <= 0) return 'review due'
  if (ms < HOUR) return `review in ${Math.max(1, Math.round(ms / MINUTE))} min`
  if (ms < DAY) return `review in ${Math.round(ms / HOUR)}h`
  if (ms < 30 * DAY) return `review in ${Math.round(ms / DAY)}d`
  return `review in ${Math.round(ms / (30 * DAY))} mo`
}
