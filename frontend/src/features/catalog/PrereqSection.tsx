import { useState, type FormEvent } from 'react'
import { $api, type Schema } from '../../api/client'
import { ErrorText, Section, StageBadge } from '../../ui'

export function PrereqSection({ concept, onOpen }: { concept: Schema<'ConceptDetail'>; onOpen: (id: number) => void }) {
  const all = $api.useQuery('get', '/concepts')
  const add = $api.useMutation('post', '/concepts/{id}/edges')
  const del = $api.useMutation('delete', '/concepts/{id}/edges/{prereqId}')
  const [prereq, setPrereq] = useState('')
  const [kind, setKind] = useState<Schema<'EdgeKind'>>('hard')

  const taken = new Set([concept.id, ...concept.prerequisites.map((p) => p.prereq_id)])
  const options = (all.data ?? []).filter((c) => !taken.has(c.id))

  const submit = (e: FormEvent) => {
    e.preventDefault()
    add.mutate(
      { params: { path: { id: concept.id } }, body: { prereq_id: Number(prereq), kind } },
      { onSuccess: () => setPrereq('') },
    )
  }

  return (
    <Section title="Pré-requisitos">
      {concept.prerequisites.length === 0 && <p className="muted small">Nenhum: o conceito fica disponível direto.</p>}
      <ul className="list">
        {concept.prerequisites.map((p) => (
          <li key={p.prereq_id} className="list-row">
            <button className="link" onClick={() => onOpen(p.prereq_id)}>{p.prereq_name}</button>
            <span className={`tag ${p.kind}`} title={p.kind === 'hard' ? 'exige firme' : 'exige a lição feita'}>{p.kind}</span>
            <StageBadge stage={p.prereq_stage} />
            <button
              className="link danger"
              aria-label={`Remover ${p.prereq_name}`}
              onClick={() => del.mutate({ params: { path: { id: concept.id, prereqId: p.prereq_id } } })}
            >
              ✕
            </button>
          </li>
        ))}
      </ul>
      {options.length > 0 && (
        <form className="inline-form" onSubmit={submit}>
          <select value={prereq} onChange={(e) => setPrereq(e.target.value)} aria-label="Pré-requisito">
            <option value="">Adicionar pré-requisito…</option>
            {options.map((c) => (
              <option key={c.id} value={c.id}>{c.name}</option>
            ))}
          </select>
          <select value={kind} onChange={(e) => setKind(e.target.value as Schema<'EdgeKind'>)} aria-label="Tipo">
            <option value="hard">hard</option>
            <option value="soft">soft</option>
          </select>
          <button type="submit" disabled={!prereq || add.isPending}>Ok</button>
        </form>
      )}
      <ErrorText error={add.error ?? del.error} />
    </Section>
  )
}
