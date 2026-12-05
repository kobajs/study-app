import type { Schema } from './api/client'

export const stageLabel: Record<Schema<'Stage'>, string> = {
  locked: 'locked',
  available: 'available',
  learning: 'learning',
  firm: 'firm',
  mastered: 'mastered',
  done: 'done',
}

export const categoryLabel: Record<Schema<'Category'>, string> = {
  video: 'Video',
  reading: 'Reading',
  practice: 'Practice',
}

/** Turns "" into undefined and numeric text into a number (optional inputs). */
export const optNum = (v: string) => (v.trim() === '' ? undefined : Number(v))
export const optStr = (v: string) => (v.trim() === '' ? undefined : v.trim())
