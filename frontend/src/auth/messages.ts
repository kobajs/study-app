/**
 * A readable message for a failed sign-in or sign-up. The Neon Auth SDK either
 * returns `{ error }` or throws an HTTP error; both carry an optional Better
 * Auth `code`, a `message` and an HTTP `status`.
 */
export function authErrorMessage(error: unknown): string {
  if (!error || typeof error !== 'object') return 'Something went wrong. Try again.'
  const e = error as { code?: unknown; message?: unknown; status?: unknown }
  const code = typeof e.code === 'string' ? e.code : ''
  switch (code) {
    case 'INVALID_EMAIL_OR_PASSWORD':
      return 'Wrong email or password.'
    case 'USER_ALREADY_EXISTS':
    case 'USER_ALREADY_EXISTS_USE_ANOTHER_EMAIL':
      return 'An account with this email already exists. Sign in instead.'
    case 'PASSWORD_TOO_SHORT':
      return 'The password is too short (at least 8 characters).'
    case 'PASSWORD_TOO_LONG':
      return 'The password is too long.'
    case 'INVALID_EMAIL':
      return 'Enter a valid email address.'
    case 'EMAIL_NOT_VERIFIED':
      return 'Verify your email first: check your inbox.'
  }
  if (e.status === 429) return 'Too many attempts. Wait a moment and try again.'
  if (typeof e.message === 'string' && e.message) return e.message
  return 'Something went wrong. Try again.'
}
