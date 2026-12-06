import { createAuthClient } from '@neon/auth'
import { BetterAuthReactAdapter } from '@neon/auth/react/adapters'

// Neon Auth URL of the branch (NEON_AUTH_BASE_URL). Unset means no sign-in:
// local development against an API started with AUTH_DISABLED=true.
const url: string | undefined = import.meta.env.VITE_NEON_AUTH_URL || undefined

export const authClient = url ? createAuthClient(url, { adapter: BetterAuthReactAdapter() }) : null

/**
 * The Neon Auth JWT for the API's Authorization header, or undefined when
 * signed out. The SDK puts the JWT in session.token and caches it until it
 * is about to expire, so calling this per request is cheap.
 */
export async function getToken(): Promise<string | undefined> {
  if (!authClient) return undefined
  try {
    const { data } = await authClient.getSession()
    return data?.session.token ?? undefined
  } catch {
    return undefined
  }
}
