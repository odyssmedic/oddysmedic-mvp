#!/usr/bin/env bash
# Export only the prepared content bank through the existing validated importer.
set -euo pipefail
umask 077
backend_dir="$(cd "$(dirname "$0")/.." && pwd)"
output="${1:-$backend_dir/private-deploy/seed-content.sql}"
if [[ -e "$output" ]]; then echo 'Output already exists; choose a new path.' >&2; exit 1; fi
work="$(mktemp -d /tmp/odyss-seed.XXXXXX)"
container="odyss-seed-$(basename "$work" | tr '[:upper:]' '[:lower:]')"
cleanup() { docker rm -f "$container" >/dev/null 2>&1 || true; rm -rf "$work"; }
trap cleanup EXIT
export POSTGRES_PASSWORD="$(python3 -c 'import secrets; print(secrets.token_hex(24))')"
docker run -d --name "$container" -e POSTGRES_PASSWORD -p 127.0.0.1::5432 postgres:16-alpine >/dev/null
for attempt in {1..60}; do
 if docker exec "$container" pg_isready -U postgres >/dev/null 2>&1; then break; fi
 sleep 1
done
port="$(docker port "$container" 5432/tcp | cut -d: -f2)"
docker exec "$container" createdb -U postgres content
cd "$backend_dir"
"${GO_BIN:-/usr/local/go/bin/go}" build -o "$work/content-load" ./cmd/content-load
APP_ENV=local DEMO_MODE=true SEED_SOFTWARE_FIXTURES=false DATABASE_URL="postgres://postgres:$POSTGRES_PASSWORD@127.0.0.1:$port/content?sslmode=disable" "$work/content-load" --file "${PREPARED_BANK_PATH:-$backend_dir/data/clinical/prepared-bank.json}" --apply
mkdir -p "$(dirname "$output")"
# Migrations are applied separately. No users, sessions, roles, passwords or DDL.
tables=(disciplines specialties topics cases questions options question_dependencies case_versions topic_cases)
args=()
for table in "${tables[@]}"; do args+=(--table="public.$table"); done
docker exec "$container" pg_dump -U postgres -d content --data-only --no-owner --no-privileges --column-inserts "${args[@]}" > "$work/data.sql"
python3 - "$work/data.sql" "$output" <<'PY'
import pathlib,sys
source, output = map(pathlib.Path,sys.argv[1:])
tables = ['disciplines','specialties','topics','cases','questions','options','question_dependencies','case_versions','topic_cases']
guard = 'BEGIN;\nLOCK TABLE ' + ', '.join('public.'+t for t in tables) + ' IN SHARE ROW EXCLUSIVE MODE;\nDO $guard$ BEGIN\n'
for table in tables:
 guard += f"IF EXISTS (SELECT 1 FROM public.{table}) THEN RAISE EXCEPTION 'Seed requires empty content tables'; END IF;\n"
guard += 'END $guard$;\n'
output.write_text('-- PRIVATE: initial content only; run after migrations with psql -v ON_ERROR_STOP=1.\n'+guard+source.read_text()+'\nCOMMIT;\n')
output.chmod(0o600)
PY
# Verify against a separate database with identical schema, then reject a rerun.
docker exec "$container" createdb -U postgres seed_verify
docker exec "$container" pg_dump -U postgres -d content --schema-only --no-owner --no-privileges > "$work/schema.sql"
docker exec -i "$container" psql -U postgres -d seed_verify -v ON_ERROR_STOP=1 < "$work/schema.sql" >/dev/null
docker exec -i "$container" psql -U postgres -d seed_verify -v ON_ERROR_STOP=1 < "$output" >/dev/null
if docker exec -i "$container" psql -U postgres -d seed_verify -v ON_ERROR_STOP=1 < "$output" > "$work/rerun.log" 2>&1; then
 echo 'ERROR: second seed execution must fail' >&2; exit 1
fi
for table in "${tables[@]}"; do
 original="$(docker exec "$container" psql -U postgres -d content -Atc "SELECT count(*) FROM $table")"
 restored="$(docker exec "$container" psql -U postgres -d seed_verify -Atc "SELECT count(*) FROM $table")"
 [[ "$original" == "$restored" ]] || { echo "Count mismatch: $table" >&2; exit 1; }
 printf '%s: %s rows verified\n' "$table" "$restored"
done
printf 'Private seed verified: %s\n' "$output"
