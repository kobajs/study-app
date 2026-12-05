import type { Schema } from './api/client'

export const stageLabel: Record<Schema<'Stage'>, string> = {
  locked: 'bloqueado',
  available: 'disponível',
  learning: 'aprendendo',
  firm: 'firme',
  mastered: 'dominado',
  done: 'concluído',
}

export const categoryLabel: Record<Schema<'Category'>, string> = {
  video: 'Vídeo',
  reading: 'Leitura',
  practice: 'Prática',
}

/** Turns "" into undefined and numeric text into a number (optional inputs). */
export const optNum = (v: string) => (v.trim() === '' ? undefined : Number(v))
export const optStr = (v: string) => (v.trim() === '' ? undefined : v.trim())
