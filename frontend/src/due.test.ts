import { describe, expect, it } from 'vitest'
import { dueLabel } from './due'

const now = new Date('2026-12-06T12:00:00Z')
const at = (ms: number) => new Date(now.getTime() + ms).toISOString()
const min = 60_000
const hour = 60 * min
const day = 24 * hour

describe('dueLabel', () => {
  it('is null when the concept is not scheduled', () => {
    expect(dueLabel(null, now)).toBeNull()
    expect(dueLabel(undefined, now)).toBeNull()
    expect(dueLabel('not a date', now)).toBeNull()
  })

  it('says due when the date has passed', () => {
    expect(dueLabel(at(0), now)).toBe('review due')
    expect(dueLabel(at(-3 * day), now)).toBe('review due')
  })

  it('uses the largest unit that fits', () => {
    expect(dueLabel(at(10 * 1000), now)).toBe('review in 1 min')
    expect(dueLabel(at(25 * min), now)).toBe('review in 25 min')
    expect(dueLabel(at(5 * hour + 20 * min), now)).toBe('review in 5h')
    expect(dueLabel(at(2 * day + 3 * hour), now)).toBe('review in 2d')
    expect(dueLabel(at(95 * day), now)).toBe('review in 3 mo')
  })
})
