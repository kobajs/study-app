import { describe, expect, it } from 'vitest'
import type { Schema } from '../../api/client'
import { nextExclude, resourceHint, resourceMeta, studyCards } from './cards'

const summary = (s: Partial<Schema<'StudySummary'>>): Schema<'StudySummary'> => ({
  learn: 0,
  practice: 0,
  review: 0,
  review_queue_limit: 50,
  ...s,
})

const cr = (kind: Schema<'Category'>, extra: Partial<Schema<'ConceptResource'>> = {}) =>
  ({
    concept_id: 1,
    is_primary: true,
    progress: 'not_started',
    resource: { id: 1, title: 't', kind, minutes: 30, created_at: '' },
    ...extra,
  }) as Schema<'ConceptResource'>

describe('studyCards', () => {
  it('describes each count in concepts', () => {
    const [learn, practice, review] = studyCards(summary({ learn: 8, practice: 1, review: 12 }))
    expect(learn).toMatchObject({ count: 8, detail: '8 concepts ready', disabled: false })
    expect(practice).toMatchObject({ count: 1, detail: '1 concept to practice', disabled: false })
    expect(review).toMatchObject({ count: 12, detail: '12 due', disabled: false, note: undefined })
  })

  it('disables Learn and Practice over the review limit', () => {
    const [learn, practice, review] = studyCards(summary({ learn: 3, practice: 2, review: 52 }))
    expect(learn).toMatchObject({ disabled: true, note: 'Clear reviews first' })
    expect(practice).toMatchObject({ disabled: true, note: 'Clear reviews first' })
    expect(review).toMatchObject({ disabled: false, note: 'Over the limit of 50: lessons paused' })
  })

  it('disables empty cards and shows when the next review is', () => {
    const now = new Date('2026-01-01T00:00:00Z')
    const cards = studyCards(summary({ next_review_at: '2026-01-01T03:00:00Z' }), now)
    expect(cards.map((c) => c.disabled)).toEqual([true, true, true])
    expect(cards[2]).toMatchObject({ detail: 'All caught up', note: 'Next review in 3h' })
  })
})

describe('resourceHint', () => {
  it('marks a practice only when the concept has a video or reading too', () => {
    const video = cr('video')
    const lab = cr('practice')
    expect(resourceHint(lab, [video, lab])).toBe('usually after a video or reading')
    expect(resourceHint(lab, [lab])).toBeNull()
    expect(resourceHint(video, [video, lab])).toBeNull()
  })
})

describe('resourceMeta', () => {
  it('prefers the segment duration over the resource duration', () => {
    expect(resourceMeta(cr('reading', { segment: 'ch. 5', minutes: 25 }))).toBe('ch. 5 · 25 min')
    expect(resourceMeta(cr('video'))).toBe('30 min')
  })
})

describe('nextExclude', () => {
  it('keeps the list until the server starts over', () => {
    expect(nextExclude([1, 2], 3)).toEqual({ exclude: [1, 2], wrapped: false })
    expect(nextExclude([1, 2], 1)).toEqual({ exclude: [], wrapped: true })
  })
})
