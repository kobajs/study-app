import type { Schema } from '../../api/client'
import { dueLabel } from '../../due'

export type StudyMode = Schema<'StudyMode'>
export type CardId = StudyMode | 'review'

export type CardModel = {
  id: CardId
  title: string
  count: number
  /** What the count means, e.g. "8 concepts ready". */
  detail: string
  disabled: boolean
  /** Extra line under the detail (review gate, next review). */
  note?: string
}

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`

/** The three Study cards. Every count is a number of concepts (docs/design.md §2). */
export function studyCards(s: Schema<'StudySummary'>, now: Date = new Date()): CardModel[] {
  const blocked = s.review > s.review_queue_limit
  const gate = blocked ? 'Clear reviews first' : undefined
  const next = s.review === 0 ? dueLabel(s.next_review_at, now) : null
  return [
    {
      id: 'learn',
      title: 'Learn',
      count: s.learn,
      detail: s.learn === 0 ? 'Nothing new right now' : `${plural(s.learn, 'concept', 'concepts')} ready`,
      disabled: blocked || s.learn === 0,
      note: gate,
    },
    {
      id: 'practice',
      title: 'Practice',
      count: s.practice,
      detail: s.practice === 0 ? 'Nothing to practice' : `${plural(s.practice, 'concept', 'concepts')} to practice`,
      disabled: blocked || s.practice === 0,
      note: gate,
    },
    {
      id: 'review',
      title: 'Review',
      count: s.review,
      detail: s.review === 0 ? 'All caught up' : `${s.review} due`,
      disabled: s.review === 0,
      note: blocked ? `Over the limit of ${s.review_queue_limit}: lessons paused` : next ? `Next ${next}` : undefined,
    },
  ]
}

/** A hint next to a resource: practice usually comes after the concept's video or reading. */
export function resourceHint(r: Schema<'ConceptResource'>, all: Schema<'ConceptResource'>[]): string | null {
  if (r.resource.kind !== 'practice') return null
  return all.some((o) => o.resource.kind !== 'practice') ? 'usually after a video or reading' : null
}

/** Segment and duration, e.g. "ch. 5 · 25 min". */
export function resourceMeta(r: Schema<'ConceptResource'>): string {
  const minutes = r.minutes ?? r.resource.minutes
  return [r.segment, minutes && `${minutes} min`].filter(Boolean).join(' · ')
}

/**
 * The exclude list after a "Something else" pick. When every concept was
 * excluded the server starts over and returns one of them again; then the
 * cycle restarts from that concept.
 */
export function nextExclude(exclude: number[], picked: number): { exclude: number[]; wrapped: boolean } {
  return exclude.includes(picked) ? { exclude: [], wrapped: true } : { exclude, wrapped: false }
}
