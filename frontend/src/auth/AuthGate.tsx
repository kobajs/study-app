import { useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent, type ReactNode } from 'react'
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
  const [mode, setMode] = useState<'sign-in' | 'sign-up'>('sign-in')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string>()
  const [pending, setPending] = useState(false)

  async function submit(e: FormEvent) {
    e.preventDefault()
    setPending(true)
    setError(undefined)
    try {
      const res =
        mode === 'sign-in'
          ? await client.signIn.email({ email, password })
          : await client.signUp.email({ email, password, name: email.split('@')[0] || email })
      if (res.error) setError(authErrorMessage(res.error))
    } catch (err) {
      setError(authErrorMessage(err))
    } finally {
      setPending(false)
    }
  }

  const signUp = mode === 'sign-up'
  return (
    <div className="app auth">
      <form className="card stack auth-card" onSubmit={submit}>
        <h1>Study</h1>
        <p className="muted">{signUp ? 'Create your account.' : 'Sign in to continue.'}</p>
        <label className="stack-label">
          Email
          <input type="email" autoComplete="email" required value={email} onChange={(e) => setEmail(e.target.value)} />
        </label>
        <label className="stack-label">
          Password
          <input
            type="password"
            autoComplete={signUp ? 'new-password' : 'current-password'}
            minLength={8}
            required
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
        </label>
        {error && (
          <p className="error" role="alert">
            {error}
          </p>
        )}
        <button type="submit" disabled={pending}>
          {pending ? '…' : signUp ? 'Create account' : 'Sign in'}
        </button>
        <button
          type="button"
          className="link"
          onClick={() => {
            setMode(signUp ? 'sign-in' : 'sign-up')
            setError(undefined)
          }}
        >
          {signUp ? 'I already have an account' : 'Create an account'}
        </button>
      </form>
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
