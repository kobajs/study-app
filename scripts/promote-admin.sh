#!/usr/bin/env bash
# Makes a user who has signed in at least once an active admin (design §12:
# the first admin is promoted by hand).
#
#   make promote-admin email=you@gmail.com            # local database (.env)
#   DATABASE_URL='<neon url>' scripts/promote-admin.sh you@gmail.com
#
# Uses psql from the host, or from the compose Postgres image when the host
# has none.
set -euo pipefail

email=${1:?usage: scripts/promote-admin.sh <email>}
url=${DATABASE_URL:?DATABASE_URL is not set (run it through make, or set it for this command)}

if command -v psql >/dev/null; then
  psql=(psql)
else
  # Inside the container, localhost is the container: point at the host.
  url=${url//@localhost:/@host.docker.internal:}
  url=${url//@127.0.0.1:/@host.docker.internal:}
  psql=(docker run --rm -i postgres:17-alpine psql)
fi

# :'email' is quoted by psql, so the address is never spliced into the SQL.
promoted=$("${psql[@]}" "$url" -X -q -t -A -v ON_ERROR_STOP=1 -v email="$email" <<'SQL'
UPDATE users SET role = 'admin', status = 'active'
WHERE lower(email) = lower(:'email')
RETURNING id || ' ' || email;
SQL
)

if [ -z "$promoted" ]; then
  echo "No user with the email $email: sign in once first, then run this again." >&2
  exit 1
fi
echo "Active admin: $promoted"
