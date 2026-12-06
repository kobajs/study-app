export type GateView = 'loading' | 'error' | 'sign-in' | 'app'

/**
 * What the auth gate shows for a useSession() state. A failed session check
 * (offline, Neon Auth down) is an error to retry, not a signed-out user.
 */
export function gateView(s: { isPending: boolean; hasUser: boolean; failed: boolean }): GateView {
  if (s.hasUser) return 'app'
  if (s.isPending) return 'loading'
  if (s.failed) return 'error'
  return 'sign-in'
}
