import { describe, expect, it } from 'vitest'
import { countReport, exampleImport, parseDraft, sortedItems } from './importDraft'

describe('parseDraft', () => {
  it('treats blank input as empty', () => {
    expect(parseDraft('  \n')).toEqual({ kind: 'empty' })
  })

  it('treats anything not starting like JSON as free text', () => {
    expect(parseDraft('DDIA ch. 5 — Replication')).toEqual({ kind: 'text' })
  })

  it('accepts an import object', () => {
    expect(parseDraft(JSON.stringify(exampleImport))).toEqual({ kind: 'json', value: exampleImport })
  })

  it('wraps a bare list of concepts', () => {
    expect(parseDraft('[{"area":"A","name":"B"}]')).toEqual({ kind: 'json', value: { concepts: [{ area: 'A', name: 'B' }] } })
  })

  it('reports broken JSON and JSON without concepts', () => {
    expect(parseDraft('{"concepts": [').kind).toBe('invalid')
    expect(parseDraft('{"areas": []}')).toEqual({ kind: 'invalid', error: 'The JSON needs a "concepts" list.' })
  })
})

describe('report helpers', () => {
  const report = {
    applied: false,
    errors: [],
    items: [
      { entity: 'area' as const, action: 'unchanged' as const, label: 'A' },
      { entity: 'concept' as const, action: 'create' as const, label: 'A / B' },
      { entity: 'edge' as const, action: 'update' as const, label: 'B requires C (soft)' },
    ],
  }

  it('counts actions and changes', () => {
    expect(countReport(report)).toEqual({ create: 1, update: 1, unchanged: 1, changes: 2 })
  })

  it('lists changes before unchanged items', () => {
    expect(sortedItems(report).map((i) => i.label)).toEqual(['A / B', 'B requires C (soft)', 'A'])
  })
})
