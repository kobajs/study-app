/**
 * A readable message for a failed Google sign-in. The Neon Auth SDK either
 * returns `{ error }` or throws an HTTP error; both carry an optional Better
 * Auth `code`, a `message` and an HTTP `status`.
 */
export function authErrorMessage(error: unknown): string {
  if (!error || typeof error !== 'object') return 'Something went wrong. Try again.'
  const e = error as { code?: unknown; message?: unknown; status?: unknown }
  if (e.status === 429) return 'Too many attempts. Wait a moment and try again.'
  if (e.status === 404) return 'Sign-in is not set up on the API: set NEON_AUTH_BASE_URL there.'
  if (e.code === 'PROVIDER_NOT_FOUND') return 'Google sign-in is not enabled for this app.'
  if (typeof e.message === 'string' && e.message) return e.message
  return 'Something went wrong. Try again.'
}
