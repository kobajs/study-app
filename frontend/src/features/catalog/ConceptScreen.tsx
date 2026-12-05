import { useState } from 'react'
import { $api } from '../../api/client'
import { DueText, ErrorText, StageBadge } from '../../ui'
import { PrereqSection } from './PrereqSection'
import { QuestionsSection } from './QuestionsSection'
import { ResourcesSection } from './ResourcesSection'

export function ConceptScreen({ id, onBack, onOpen }: { id: number; onBack: () => void; onOpen: (id: number) => void }) {
  const path = { params: { path: { id } } }
  const concept = $api.useQuery('get', '/concepts/{id}', path)
  const update = $api.useMutation('patch', '/concepts/{id}')
  const remove = $api.useMutation('delete', '/concepts/{id}', { onSuccess: onBack })
  const [editing, setEditing] = useState(false)

  if (concept.isPending) return <p className="muted">Loading…</p>
  if (concept.error) return (<><button className="link" onClick={onBack}>‹ Catalog</button><ErrorText error={concept.error} /></>)
  const c = concept.data

  return (
    <div className="stack">
      <button className="link back" onClick={onBack}>‹ Catalog</button>

      {editing ? (
        <form
          className="stack"
          onSubmit={(e) => {
            e.preventDefault()
            const f = new FormData(e.currentTarget)
            update.mutate(
              { ...path, body: { name: String(f.get('name')).trim(), description: String(f.get('description')) } },
              { onSuccess: () => setEditing(false) },
            )
          }}
        >
          <input name="name" defaultValue={c.name} required aria-label="Name" />
          <textarea name="description" defaultValue={c.description} rows={3} placeholder="Description (optional)" aria-label="Description" />
          <div className="row">
            <button type="submit" disabled={update.isPending}>Save</button>
            <button type="button" className="link" onClick={() => setEditing(false)}>cancel</button>
          </div>
        </form>
      ) : (
        <header className="concept-head">
          <div className="row spread">
            <h2>{c.name}</h2>
            <span className="row nowrap">
              <DueText due={c.due} />
              <StageBadge stage={c.stage} />
            </span>
          </div>
          {c.description && <p className="muted">{c.description}</p>}
          <div className="row">
            <button className="link" onClick={() => setEditing(true)}>edit</button>
            <button
              className="link danger"
              onClick={() => confirm(`Delete "${c.name}"?`) && remove.mutate(path)}
            >
              delete
            </button>
          </div>
        </header>
      )}
      <ErrorText error={update.error ?? remove.error} />

      <PrereqSection concept={c} onOpen={onOpen} />
      <ResourcesSection concept={c} />
      <QuestionsSection conceptId={c.id} />
    </div>
  )
}
