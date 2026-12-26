#!/bin/bash
# Local-only demo. Never uses the production config or an existing PostgreSQL server.
set -euo pipefail
umask 077
export PATH="/opt/homebrew/opt/postgresql@16/bin:$PATH"
for name in initdb pg_ctl createdb go; do
  command -v "$name" >/dev/null || { echo "Missing $name. Install PostgreSQL 16+ and Go."; exit 1; }
done
unset PGHOST PGPORT PGDATABASE PGSERVICE PGUSER PGOPTIONS BOT_CONFIG
base="$PWD/.demo"
mkdir -p "$base"
socket=$(mktemp -d /tmp/duorooms.XXXXXXXX)
trap 'rmdir "$socket" 2>/dev/null || true' EXIT
go build -tags demo -o "$base/club" ./cmd/bot
if [[ ! -f "$base/pg/PG_VERSION" ]]; then
  initdb -D "$base/pg" -A trust --encoding=UTF8 --locale=C >/dev/null
fi
pg_ctl -D "$base/pg" -l "$base/postgres.log" -o "-h '' -p 55879 -k $socket" start
trap 'pg_ctl -D "$base/pg" -m fast stop; rmdir "$socket"' EXIT
for db in club_demo club_test; do
  if [[ $(psql -h "$socket" -p 55879 -d postgres -Atc "select 1 from pg_database where datname='$db'") != 1 ]]; then
    createdb -h "$socket" -p 55879 "$db"
  fi
done
export DEMO_DATABASE_URL="postgres://localhost:55879/club_demo?host=$socket&sslmode=disable"
export DEMO_MEDIA="$base/media"
export TEST_DATABASE_URL="postgres://localhost:55879/club_test?host=$socket&sslmode=disable"
if [[ "${1:-}" == test ]]; then
  make test
else
  "$base/club"
fi
