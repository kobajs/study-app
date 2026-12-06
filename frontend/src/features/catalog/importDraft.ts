import type { Schema } from '../../api/client'

type Report = Schema<'ImportReport'>
type Action = Schema<'ImportItem'>['action']

/** A small, valid import, shown as a starting point. */
export const exampleImport: Schema<'CatalogImport'> = {
  concepts: [
    {
      area: 'Distributed systems',
      name: 'Partitioning',
      resources: [{ title: 'Designing Data-Intensive Applications', kind: 'reading', segment: 'ch. 6' }],
    },
    {
      area: 'Distributed systems',
      name: 'Replication',
      description: 'Keeping copies of the same data on several nodes.',
      requires: [{ name: 'Partitioning', kind: 'soft' }],
      resources: [{ title: 'Designing Data-Intensive Applications', kind: 'reading', segment: 'ch. 5' }],
      questions: [
        {
          prompt: 'Why replicate data?',
          options: ['To keep serving reads when a node fails', 'To use less disk space'],
          correct_options: [0],
          explanation: 'Copies on other nodes keep the data available.',
        },
      ],
    },
  ],
}

export type ParsedDraft =
  | { kind: 'empty' }
  | { kind: 'json'; value: Schema<'CatalogImport'> }
  | { kind: 'text' } // not a JSON import: free text for the AI
  | { kind: 'invalid'; error: string } // JSON, but not an import

/**
 * Tells what the textarea holds. Text that does not start like JSON is free
 * text for the AI; JSON must be an object with a concepts array (the server
 * validates the rest).
 */
export function parseDraft(text: string): ParsedDraft {
  const t = text.trim()
  if (!t) return { kind: 'empty' }
  if (!t.startsWith('{') && !t.startsWith('[')) return { kind: 'text' }
  let value: unknown
  try {
    value = JSON.parse(t)
  } catch (e) {
    return { kind: 'invalid', error: `Invalid JSON: ${e instanceof Error ? e.message : String(e)}` }
  }
  if (Array.isArray(value)) value = { concepts: value } // a bare list of concepts
  if (typeof value !== 'object' || value === null || !Array.isArray((value as { concepts?: unknown }).concepts)) {
    return { kind: 'invalid', error: 'The JSON needs a "concepts" list.' }
  }
  return { kind: 'json', value: value as Schema<'CatalogImport'> }
}

export type ReportCounts = Record<Action, number> & { changes: number }

export function countReport(report: Report): ReportCounts {
  const counts: ReportCounts = { create: 0, update: 0, unchanged: 0, changes: 0 }
  for (const it of report.items) counts[it.action]++
  counts.changes = counts.create + counts.update
  return counts
}

/** Items to show: changes first (in file order), unchanged ones last. */
export function sortedItems(report: Report): Schema<'ImportItem'>[] {
  return [...report.items.filter((i) => i.action !== 'unchanged'), ...report.items.filter((i) => i.action === 'unchanged')]
}
