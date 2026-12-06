import createFetchClient from 'openapi-fetch'
import createClient from 'openapi-react-query'
import { endSession, getToken } from '../auth/client'
import type { components, paths } from './schema'

// In production VITE_API_BASE_URL points to https://api.<domain>; in dev Vite proxies /api.
const baseUrl = `${import.meta.env.VITE_API_BASE_URL ?? ''}/api/v1`

/** Fetch client typed from the OpenAPI spec (for use outside components). */
export const fetchClient = createFetchClient<paths>({ baseUrl })

// Every request carries the Neon Auth JWT when signed in (the API answers 401 without it).
fetchClient.use({
  async onRequest({ request }) {
    const token = await getToken()
    if (token) request.headers.set('Authorization', `Bearer ${token}`)
    return request
  },
  async onResponse({ response }) {
    // The API rejected the token: drop the session so the sign-in screen shows.
    if (response.status === 401) await endSession()
    return response
  },
})

/**
 * TanStack Query hooks typed from the OpenAPI spec:
 *   $api.useQuery('get', '/concepts/{id}', { params: { path: { id } } })
 *   $api.useMutation('post', '/lessons/pick')
 *   $api.queryOptions('get', '/areas')  // for prefetch / invalidate
 * Route, params, body and response are checked against api/openapi.yaml.
 */
export const $api = createClient(fetchClient)

/** Shorthand for schemas: Schema<'Concept'>, Schema<'LessonPickResult'>… */
export type Schema<K extends keyof components['schemas']> = components['schemas'][K]
