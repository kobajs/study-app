/**
 * Turns the form draft (options that may include blank rows, and an answer
 * key indexed by draft position) into the API's options/correct_options:
 * drops blank options and reindexes the answer key.
 */
export function buildChoices(draft: string[], correct: number[]) {
  const kept = draft.map((text, i) => ({ text: text.trim(), i })).filter((o) => o.text !== '')
  return {
    options: kept.map((o) => o.text),
    correct_options: kept.flatMap((o, idx) => (correct.includes(o.i) ? [idx] : [])),
  }
}
