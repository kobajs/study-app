import { $api, type Schema } from '../../api/client'
import { ErrorText } from '../../ui'
import { sortUsers, userActions } from './users'

const statusLabel: Record<Schema<'UserStatus'>, string> = {
  pending: 'waiting',
  active: 'active',
  disabled: 'disabled',
}

/** Admin screen: everyone who signed in, to activate or disable them. */
export function UsersScreen({ me }: { me: Schema<'User'> }) {
  const users = $api.useQuery('get', '/admin/users')
  const update = $api.useMutation('patch', '/admin/users/{id}')

  if (users.isPending) return <p className="muted">Loading…</p>
  if (!users.data) return <ErrorText error={users.error} />

  return (
    <div className="stack">
      <p className="muted small">
        New users wait here after their first sign-in. Each user has their own catalog and progress.
      </p>
      <ul className="list card">
        {sortUsers(users.data).map((u) => (
          <li key={u.id} className="list-row user-row">
            <span className="user-email">
              {u.email}
              {u.role === 'admin' && <span className="muted small"> · admin</span>}
              {u.id === me.id && <span className="muted small"> · you</span>}
            </span>
            <span className={`badge user-${u.status}`}>{statusLabel[u.status]}</span>
            {userActions(u, me.id).map((a) => (
              <button
                key={a.status}
                className={`link${a.danger ? ' danger' : ''}`}
                disabled={update.isPending}
                onClick={() => update.mutate({ params: { path: { id: u.id } }, body: { status: a.status } })}
              >
                {a.label}
              </button>
            ))}
          </li>
        ))}
      </ul>
      <ErrorText error={update.error} />
    </div>
  )
}
