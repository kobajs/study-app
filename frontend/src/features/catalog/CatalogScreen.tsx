import { useState } from 'react'
import { AreasList } from './AreasList'
import { ConceptScreen } from './ConceptScreen'

export function CatalogScreen() {
  const [conceptId, setConceptId] = useState<number | null>(null)
  if (conceptId != null) {
    return <ConceptScreen id={conceptId} onBack={() => setConceptId(null)} onOpen={setConceptId} />
  }
  return <AreasList onOpenConcept={setConceptId} />
}
