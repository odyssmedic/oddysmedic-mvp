#!/usr/bin/env bash
# Disposable PostgreSQL databases: never reset the user's content/learning database.
set -euo pipefail
backend_dir="$(cd "$(dirname "$0")/.." && pwd)"
frontend_dir="${FRONTEND_DIR:-$backend_dir/../front/odysmedic-webapp}"
admin_dsn="${TEST_DATABASE_URL:-postgres://postgres:postgres_local@127.0.0.1:54329/postgres?sslmode=disable}"
web_port="${E2E_WEB_PORT:-5173}"
if [[ ! "$web_port" =~ ^[0-9]+$ ]] || ((web_port<1024 || web_port>65535)); then echo "E2E_WEB_PORT inválido" >&2; exit 1; fi
run_tag="$(date +%s)_$$"
content_db="odyss_e2e_content_$run_tag"
learning_db="odyss_e2e_learning_$run_tag"
run_dir="$(mktemp -d /tmp/odyss-e2e.XXXXXX)"
content_pid=''
learning_pid=''
created_content=false
created_learning=false
cleanup(){
 if [[ -n "$learning_pid" ]]; then kill "$learning_pid" 2>/dev/null || true; wait "$learning_pid" 2>/dev/null || true; fi
 if [[ -n "$content_pid" ]]; then kill "$content_pid" 2>/dev/null || true; wait "$content_pid" 2>/dev/null || true; fi
 if $created_learning; then psql "$admin_dsn" -v ON_ERROR_STOP=1 -c "DROP DATABASE $learning_db WITH (FORCE)" >/dev/null; fi
 if $created_content; then psql "$admin_dsn" -v ON_ERROR_STOP=1 -c "DROP DATABASE $content_db WITH (FORCE)" >/dev/null; fi
 rm -rf "$run_dir"
}
trap cleanup EXIT
psql "$admin_dsn" -v ON_ERROR_STOP=1 -c "CREATE DATABASE $content_db" >/dev/null
created_content=true
psql "$admin_dsn" -v ON_ERROR_STOP=1 -c "CREATE DATABASE $learning_db" >/dev/null
created_learning=true
content_dsn="$(python3 - "$admin_dsn" "$content_db" <<'PY'
import sys,urllib.parse
u=urllib.parse.urlsplit(sys.argv[1]);print(urllib.parse.urlunsplit(u._replace(path='/'+sys.argv[2])))
PY
)"
learning_dsn="$(python3 - "$admin_dsn" "$learning_db" <<'PY'
import sys,urllib.parse
u=urllib.parse.urlsplit(sys.argv[1]);print(urllib.parse.urlunsplit(u._replace(path='/'+sys.argv[2])))
PY
)"
cd "$backend_dir"
go_bin="${GO_BIN:-/usr/local/go/bin/go}"
"$go_bin" build -o "$run_dir/content" ./cmd/content
"$go_bin" build -o "$run_dir/learning" ./cmd/learning
"$go_bin" build -o "$run_dir/content-load" ./cmd/content-load
# Match Compose: load the real project bank before starting Learning.
PASSWORD_RECOVERY_ENABLED=true APP_ENV=local DEMO_MODE=true SEED_SOFTWARE_FIXTURES=false DATABASE_URL="$content_dsn" "$run_dir/content-load" --file "$backend_dir/data/clinical/prepared-bank.json" --apply
PASSWORD_RECOVERY_ENABLED=true APP_ENV=local DEMO_MODE=true SEED_SOFTWARE_FIXTURES=false AUTH_DEMO_TOKENS=false DATABASE_URL="$content_dsn" ADDR=127.0.0.1:18081 "$run_dir/content" >"$run_dir/content.log" 2>&1 &
content_pid=$!
PASSWORD_RECOVERY_ENABLED=true APP_ENV=local DEMO_MODE=true SEED_SOFTWARE_FIXTURES=false AUTH_DEMO_TOKENS=false DATABASE_URL="$learning_dsn" ADDR=127.0.0.1:18082 CONTENT_URL=http://127.0.0.1:18081 WEB_ORIGIN="http://localhost:$web_port" RECOMMENDER_MODE="${E2E_RECOMMENDER_MODE:-rules}" SMTP_HOST=127.0.0.1 SMTP_PORT=1025 SMTP_ALLOW_INSECURE=true "$run_dir/learning" >"$run_dir/learning.log" 2>&1 &
learning_pid=$!
for port in 18081 18082; do
 ready=false
 for attempt in {1..40}; do
  if curl -fsS "http://127.0.0.1:$port/health/ready" >/dev/null 2>&1; then ready=true; break; fi
  sleep 0.25
 done
 if ! $ready; then cat "$run_dir/content.log" "$run_dir/learning.log"; exit 1; fi
done
# A draft-only topic reproduces the catalog issue without changing user data.
psql "$content_dsn" -v ON_ERROR_STOP=1 -c "INSERT INTO topics(id,specialty_id,name) SELECT '10000000-0000-4000-8000-000000000004',id,'Tema pendiente de revisión' FROM specialties WHERE name='Endocrinología'; INSERT INTO cases(id,topic_id,source_key,title,initial_context,status) VALUES('20000000-0000-4000-8000-000000000099','10000000-0000-4000-8000-000000000004','pending-e2e','Caso pendiente','Contenido pendiente','draft')" >/dev/null
cd "$frontend_dir"
CI=1 E2E_LEARNING_DATABASE_URL="$learning_dsn" E2E_WEB_PORT="$web_port" E2E_BASE_URL="http://localhost:$web_port" VITE_PASSWORD_RECOVERY_ENABLED=true API_PROXY_TARGET=http://127.0.0.1:18082 npm run test:e2e
