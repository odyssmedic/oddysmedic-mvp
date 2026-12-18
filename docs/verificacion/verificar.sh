#!/usr/bin/env bash
# Repite toda la verificación T1 con un solo comando (desde MVP/, con Docker encendido):
#
#     bash docs/verificacion/verificar.sh
#
# 1. Levanta la base (docker compose up -d postgres) y corre TODAS las pruebas del backend,
#    incluida la simulación del motor y los contratos de datos privados.
# 2. Typecheck, build y pruebas e2e del front (el stack completo debe estar arriba: docker compose up -d --build).
set -euo pipefail
raiz="$(cd "$(dirname "$0")/../.." && pwd)"
# Las pruebas usan la base oddysmedic_test (se crea sola); nunca la de la demo (D-37).
export TEST_DATABASE_URL="postgres://oddys:oddys_local@localhost:54330/oddysmedic_test?sslmode=disable"

docker compose -f "$raiz/docker-compose.yml" up -d postgres
echo "== Backend: go vet y go test =="
(cd "$raiz/src/back" && go vet ./... && go test -count=1 ./...)

echo "== Simulación del motor (deja la tabla de números en docs/verificacion/evidencia) =="
(cd "$raiz/src/back" && SIMULACION_SALIDA="$raiz/docs/verificacion/evidencia/D_simulacion_motor.md" \
  go test -count=1 ./cmd/api -run TestSimulacion -v | grep -E "^(--- |ok|FAIL)")

echo "== Front: typecheck, build, e2e =="
(cd "$raiz/src/front" && npx tsc --noEmit && npm run build \
  && npx playwright test --project=demo \
  && E2E_FRONT_URL=http://localhost:5173 npx playwright test --project=api)

echo "== Excel vs API =="
python -I "$raiz/docs/verificacion/scripts/comparar_excel_api.py"
