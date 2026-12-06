import { useQueryClient } from '@tanstack/react-query'
import { useState, type ReactNode } from 'react'
import { authClient } from './client'
import { authErrorMessage } from './messages'

type Client = NonNullable<typeof authClient>

/** Renders children once signed in; without VITE_NEON_AUTH_URL there is no sign-in. */
export function AuthGate({ children }: { children: ReactNode }) {
  if (!authClient) return <>{children}</>
  return <SessionGate client={authClient}>{children}</SessionGate>
}

function SessionGate({ client, children }: { client: Client; children: ReactNode }) {
  const session = client.useSession()
  if (session.isPending) return <p className="placeholder auth-loading">Loading…</p>
  if (!session.data?.user) return <SignIn client={client} />
  return <>{children}</>
}

function SignIn({ client }: { client: Client }) {
  const [error, setError] = useState<string>()
  const [pending, setPending] = useState(false)

  async function signIn() {
    setPending(true)
    setError(undefined)
    try {
      // Redirects to Google and back here; the session is restored on return.
      const res = await client.signIn.social({ provider: 'google', callbackURL: window.location.href })
      if (res.error) {
        setError(authErrorMessage(res.error))
        setPending(false)
      }
    } catch (err) {
      setError(authErrorMessage(err))
      setPending(false)
    }
  }

  return (
    <div className="app auth">
      <div className="card stack auth-card">
        <h1>Study</h1>
        <p className="muted">Sign in to continue.</p>
        {error && (
          <p className="error" role="alert">
            {error}
          </p>
        )}
        <button onClick={signIn} disabled={pending}>
          {pending ? '…' : 'Continue with Google'}
        </button>
      </div>
    </div>
  )
}

/** Sign-out link for the header; nothing when sign-in is off. */
export function SignOutButton() {
  const queryClient = useQueryClient()
  if (!authClient) return null
  const client = authClient
  return (
    <button
      className="link small"
      onClick={async () => {
        await client.signOut()
        queryClient.clear()
      }}
    >
      Sign out
    </button>
  )
}
