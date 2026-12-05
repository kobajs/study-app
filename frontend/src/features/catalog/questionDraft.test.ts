import { describe, expect, it } from 'vitest'
import { buildChoices } from './questionDraft'

describe('buildChoices', () => {
  it('keeps everything when there are no blanks', () => {
    expect(buildChoices(['a', 'b'], [1])).toEqual({ options: ['a', 'b'], correct_options: [1] })
  })

  it('drops blank options and reindexes the answer key', () => {
    expect(buildChoices(['a', '', '  ', 'd'], [3])).toEqual({ options: ['a', 'd'], correct_options: [1] })
  })

  it('drops an answer that pointed at a blank option', () => {
    expect(buildChoices(['a', '', 'c'], [1, 2])).toEqual({ options: ['a', 'c'], correct_options: [1] })
  })

  it('trims whitespace', () => {
    expect(buildChoices(['  a ', 'b'], [0]).options).toEqual(['a', 'b'])
  })
})
