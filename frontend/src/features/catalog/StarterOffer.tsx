import { $api } from '../../api/client'
import { ErrorText } from '../../ui'

/** Offered while the catalog is empty: imports the bundled interview-prep catalog. */
export function StarterOffer() {
  const starter = $api.useMutation('post', '/catalog/starter')
  return (
    <div className="card stack">
      <strong>Start from the interview-prep catalog</strong>
      <p className="muted small">
        About 170 concepts in 9 areas (algorithms, system design, distributed systems, backend, frontend, AI and more),
        with free resources and review questions. It becomes your own copy to edit and re-weight.
      </p>
      <button disabled={starter.isPending} onClick={() => starter.mutate({})}>
        {starter.isPending ? 'Importing…' : 'Import the starter catalog'}
      </button>
      <ErrorText error={starter.error} />
    </div>
  )
}
