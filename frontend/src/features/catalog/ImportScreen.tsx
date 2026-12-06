import { useState } from 'react'
import { $api, type Schema } from '../../api/client'
import { ErrorText } from '../../ui'
import { countReport, exampleImport, parseDraft, sortedItems } from './importDraft'

const actionLabel: Record<Schema<'ImportItem'>['action'], string> = {
  create: 'new',
  update: 'update',
  unchanged: 'same',
}

/**
 * Bulk import: paste JSON (or free text that the AI turns into JSON),
 * preview what would change, then apply it.
 */
export function ImportScreen({ onBack }: { onBack: () => void }) {
  const [text, setText] = useState('')
  const parse = $api.useMutation('post', '/catalog/import:parse')
  const preview = $api.useMutation('post', '/catalog/import')
  const apply = $api.useMutation('post', '/catalog/import')

  const draft = parseDraft(text)
  const edit = (t: string) => {
    setText(t)
    preview.reset()
    apply.reset()
  }

  const convert = () =>
    parse.mutate({ body: { text } }, { onSuccess: (catalog) => edit(JSON.stringify(catalog, null, 2)) })
  const runPreview = () => {
    if (draft.kind !== 'json') return
    apply.reset()
    preview.mutate({ params: { query: { dry_run: true } }, body: draft.value })
  }
  const runApply = () => {
    if (draft.kind !== 'json') return
    apply.mutate({ params: { query: { dry_run: false } }, body: draft.value })
  }

  const report = apply.data ?? preview.data
  const counts = report && countReport(report)

  return (
    <div className="stack">
      <button className="link back" onClick={onBack}>← Catalog</button>
      <h2>Import</h2>
      <p className="muted small">
        Paste free text (a reading list, a table of contents, a quiz, a Notion or CSV export) and convert it with AI, or
        paste the import JSON directly. Concepts can carry review questions; the ones found by AI wait for your approval in the catalog. Nothing is saved until you confirm the preview, and nothing is ever deleted.
      </p>
      <textarea
        className="import-text"
        value={text}
        onChange={(e) => edit(e.target.value)}
        rows={14}
        spellCheck={false}
        placeholder="Paste text or JSON here"
        aria-label="Text or JSON to import"
      />
      <div className="row">
        <button onClick={convert} disabled={draft.kind !== 'text' || parse.isPending}>
          {parse.isPending ? 'Converting…' : 'Convert with AI'}
        </button>
        <button onClick={runPreview} disabled={draft.kind !== 'json' || preview.isPending}>
          {preview.isPending ? 'Checking…' : 'Preview'}
        </button>
        {draft.kind === 'empty' && (
          <button className="link" onClick={() => edit(JSON.stringify(exampleImport, null, 2))}>show an example</button>
        )}
      </div>
      {draft.kind === 'invalid' && <p className="error">{draft.error}</p>}
      {draft.kind === 'text' && !parse.isPending && (
        <p className="muted small">This is free text: convert it with AI, then review the JSON before the preview.</p>
      )}
      <ErrorText error={parse.error ?? preview.error ?? apply.error} />

      {report && counts && (
        <div className="card stack">
          {report.applied ? (
            <p><strong>Imported.</strong> {counts.create} created, {counts.update} updated.</p>
          ) : report.errors.length > 0 ? (
            <>
              <p className="error">Fix these before importing (nothing was saved):</p>
              <ul className="small">
                {report.errors.map((e, i) => <li key={i} className="error">{e}</li>)}
              </ul>
            </>
          ) : (
            <div className="row spread">
              <span>
                {counts.create} new, {counts.update} updated, {counts.unchanged} unchanged.
              </span>
              <button onClick={runApply} disabled={counts.changes === 0 || apply.isPending}>
                {apply.isPending ? 'Importing…' : counts.changes === 0 ? 'Nothing to import' : `Import ${counts.changes} changes`}
              </button>
            </div>
          )}
          <ul className="list import-items">
            {sortedItems(report).map((it, i) => (
              <li key={i} className={`list-row small ${it.action === 'unchanged' ? 'muted' : ''}`}>
                <span className={`badge import-${it.action}`}>{actionLabel[it.action]}</span>
                <span className="muted">{it.entity}</span>
                <span>{it.label}</span>
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  )
}
