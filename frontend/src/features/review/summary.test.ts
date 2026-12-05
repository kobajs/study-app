import { describe, expect, it } from 'vitest'
import type { Schema } from '../../api/client'
import { summarize } from './summary'

const concept = (id: number, stage: Schema<'Stage'>) =>
  ({ id, area_id: 1, name: `c${id}`, provisional: false, stage, created_at: '' }) as Schema<'Concept'>

const result = (correct: boolean, c: Schema<'Concept'>) =>
  ({ attempt_id: 1, correct, score: correct ? 1 : 0, correct_options: [0], concept: c }) as Schema<'AttemptResult'>

describe('summarize', () => {
  it('counts right answers and lists each concept once with its latest stage', () => {
    const s = summarize([
      result(true, concept(1, 'learning')),
      result(false, concept(2, 'firm')),
      result(true, concept(1, 'firm')),
    ])
    expect(s.right).toBe(2)
    expect(s.total).toBe(3)
    expect(s.concepts.map((c) => [c.id, c.stage])).toEqual([
      [1, 'firm'],
      [2, 'firm'],
    ])
  })

  it('handles an empty review', () => {
    expect(summarize([])).toEqual({ right: 0, total: 0, concepts: [] })
  })
})
