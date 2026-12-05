import type { Schema } from '../../api/client'

export type ReviewSummary = {
  right: number
  total: number
  /** Each reviewed concept once, with its stage after its latest answer. */
  concepts: Schema<'Concept'>[]
}

export function summarize(results: Schema<'AttemptResult'>[]): ReviewSummary {
  const byId = new Map<number, Schema<'Concept'>>()
  for (const r of results) byId.set(r.concept.id, r.concept)
  return {
    right: results.filter((r) => r.correct).length,
    total: results.length,
    concepts: [...byId.values()],
  }
}
