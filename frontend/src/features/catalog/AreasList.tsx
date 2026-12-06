import { useState, type FormEvent } from 'react'
import { $api, type Schema } from '../../api/client'
import { DueText, ErrorText, StageBadge } from '../../ui'
import { StarterOffer } from './StarterOffer'

export function AreasList({ onOpenConcept, onImport }: { onOpenConcept: (id: number) => void; onImport: () => void }) {
  const areas = $api.useQuery('get', '/areas')
  const concepts = $api.useQuery('get', '/concepts')
  const createArea = $api.useMutation('post', '/areas')
  const [name, setName] = useState('')

  const submit = (e: FormEvent) => {
    e.preventDefault()
    createArea.mutate({ body: { name: name.trim() } }, { onSuccess: () => setName('') })
  }

  if (areas.isPending || concepts.isPending) return <p className="muted">Loading…</p>
  if (areas.error || concepts.error) return <ErrorText error={areas.error ?? concepts.error} />

  const byArea = new Map<number, Schema<'Concept'>[]>()
  for (const c of concepts.data) byArea.set(c.area_id, [...(byArea.get(c.area_id) ?? []), c])

  return (
    <div className="stack">
      <div className="row spread">
        <span className="muted small">{concepts.data.length} concepts</span>
        <button className="link" onClick={onImport}>Import many…</button>
      </div>
      {areas.data.length === 0 && concepts.data.length === 0 && (
        <>
          <StarterOffer />
          <p className="muted">Or create an area below, or import a whole list of concepts at once.</p>
        </>
      )}
      {areas.data.map((a) => (
        <AreaCard key={a.id} area={a} concepts={byArea.get(a.id) ?? []} onOpenConcept={onOpenConcept} />
      ))}
      <form className="inline-form" onSubmit={submit}>
        <input value={name} onChange={(e) => setName(e.target.value)} placeholder="New area" aria-label="New area" />
        <button type="submit" disabled={!name.trim() || createArea.isPending}>
          Create
        </button>
      </form>
      <ErrorText error={createArea.error} />
    </div>
  )
}

function AreaCard({
  area,
  concepts,
  onOpenConcept,
}: {
  area: Schema<'Area'>
  concepts: Schema<'Concept'>[]
  onOpenConcept: (id: number) => void
}) {
  const [open, setOpen] = useState(true)
  const [name, setName] = useState('')
  const createConcept = $api.useMutation('post', '/concepts')
  const updateArea = $api.useMutation('patch', '/areas/{id}')
  const deleteArea = $api.useMutation('delete', '/areas/{id}')
  const path = { params: { path: { id: area.id } } }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    createConcept.mutate(
      { body: { area_id: area.id, name: name.trim() } },
      { onSuccess: (c) => { setName(''); onOpenConcept(c.id) } },
    )
  }
  const rename = () => {
    const n = prompt('Area name', area.name)?.trim()
    if (n && n !== area.name) updateArea.mutate({ ...path, body: { name: n } })
  }
  const remove = () => {
    if (confirm(`Delete "${area.name}" and its ${concepts.length} concepts?`)) deleteArea.mutate(path)
  }

  return (
    <div className="card">
      <div className="card-head">
        <button className="link title" onClick={() => setOpen(!open)} aria-expanded={open}>
          {open ? '▾' : '▸'} {area.name} <span className="muted">({concepts.length})</span>
        </button>
        <div className="row">
          <label className="weight" title="Weight when picking lessons">
            weight
            <input
              type="number"
              step="0.1"
              min="0"
              defaultValue={area.weight}
              onBlur={(e) => {
                const w = Number(e.target.value)
                if (!Number.isNaN(w) && w >= 0 && w !== area.weight) updateArea.mutate({ ...path, body: { weight: w } })
              }}
            />
          </label>
          <button className="link" onClick={rename}>rename</button>
          <button className="link danger" onClick={remove}>delete</button>
        </div>
      </div>
      {open && (
        <>
          <ul className="list">
            {concepts.map((c) => (
              <li key={c.id}>
                <button className="list-item" onClick={() => onOpenConcept(c.id)}>
                  <span>{c.name}</span>
                  <span className="row nowrap">
                    <DueText due={c.due} />
                    <StageBadge stage={c.stage} />
                  </span>
                </button>
              </li>
            ))}
          </ul>
          <form className="inline-form" onSubmit={submit}>
            <input value={name} onChange={(e) => setName(e.target.value)} placeholder="New concept" aria-label={`New concept in ${area.name}`} />
            <button type="submit" disabled={!name.trim() || createConcept.isPending}>Add</button>
          </form>
        </>
      )}
      <ErrorText error={createConcept.error ?? updateArea.error ?? deleteArea.error} />
    </div>
  )
}
