/**
 * Converte o rascunho do formulário (opções com possíveis linhas vazias e
 * gabarito por índice do rascunho) em options/correct_options da API:
 * descarta opções vazias e reindexa o gabarito.
 */
export function buildChoices(draft: string[], correct: number[]) {
  const kept = draft.map((text, i) => ({ text: text.trim(), i })).filter((o) => o.text !== '')
  return {
    options: kept.map((o) => o.text),
    correct_options: kept.flatMap((o, idx) => (correct.includes(o.i) ? [idx] : [])),
  }
}
