import { describe, expect, it } from 'vitest'
import { optNum, optStr } from './labels'

describe('optional form values', () => {
  it('optNum: empty → undefined, text → number', () => {
    expect(optNum('')).toBeUndefined()
    expect(optNum('  ')).toBeUndefined()
    expect(optNum('42')).toBe(42)
  })

  it('optStr: empty → undefined, trims the rest', () => {
    expect(optStr('')).toBeUndefined()
    expect(optStr('  ch. 5 ')).toBe('ch. 5')
  })
})
