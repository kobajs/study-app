import { useQueryClient } from '@tanstack/react-query'
import { useState, type ReactNode } from 'react'
import { authClient } from './client'
import { gateView } from './gate'
import { authErrorMessage } from './messages'

type Client = NonNullable<typeof authClient>

/** Renders children once signed in; without VITE_AUTH_ENABLED=true there is no sign-in. */
export function AuthGate({ children }: { children: ReactNode }) {
  if (!authClient) return <>{children}</>
  return <SessionGate client={authClient}>{children}</SessionGate>
}

function SessionGate({ client, children }: { client: Client; children: ReactNode }) {
  const session = client.useSession()
  const view = gateView({ isPending: session.isPending, hasUser: !!session.data?.user, failed: !!session.error })
  if (view === 'app') return <>{children}</>
  if (view === 'loading') return <p className="placeholder auth-loading">Loading…</p>
  if (view === 'sign-in') return <SignIn client={client} />
  return (
    <div className="app auth">
      <div className="card stack auth-card">
        <h1>Study</h1>
        <p className="error" role="alert">
          Could not check your sign-in. {authErrorMessage(session.error)}
        </p>
        <button onClick={() => void session.refetch()}>Try again</button>
      </div>
    </div>
  )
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
  const [failed, setFailed] = useState(false)
  if (!authClient) return null
  const client = authClient
  return (
    <button
      className={`link small${failed ? ' danger' : ''}`}
      title={failed ? 'Sign-out failed. Check your connection and try again.' : undefined}
      onClick={async () => {
        setFailed(false)
        try {
          const res = await client.signOut()
          if (res?.error) throw res.error
          queryClient.clear()
        } catch {
          setFailed(true)
        }
      }}
    >
      {failed ? 'Sign out failed, retry' : 'Sign out'}
    </button>
  )
}
