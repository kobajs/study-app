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
  # Docker Desktop resolves host.docker.internal; --add-host does it on Linux.
  psql=(docker run --rm -i --add-host=host.docker.internal:host-gateway postgres:17-alpine psql)
fi

# :'email' is quoted by psql, so the address is never spliced into the SQL.
# users.email is not unique: the first line counts the matches, and the
# update only runs when there is exactly one.
out=$("${psql[@]}" "$url" -X -q -t -A -v ON_ERROR_STOP=1 -v email="$email" <<'SQL'
SELECT count(*) FROM users WHERE lower(email) = lower(:'email');
UPDATE users SET role = 'admin', status = 'active'
WHERE lower(email) = lower(:'email')
  AND (SELECT count(*) FROM users WHERE lower(email) = lower(:'email')) = 1
RETURNING id || ' ' || email;
SQL
)
matches=$(head -n 1 <<<"$out")

case $matches in
  1) echo "Active admin: $(sed -n 2p <<<"$out")" ;;
  0)
    echo "No user with the email $email: sign in once first, then run this again." >&2
    exit 1
    ;;
  *)
    echo "$matches users have the email $email; nothing changed. Promote the right one by id:" >&2
    echo "  UPDATE users SET role = 'admin', status = 'active' WHERE id = '<id>';" >&2
    exit 1
    ;;
esac
