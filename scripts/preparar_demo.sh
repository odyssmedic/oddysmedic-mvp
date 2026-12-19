#!/usr/bin/env bash
# Deja la demo lista para presentar, en un solo comando.
#
#     ./scripts/preparar_demo.sh          pide confirmación antes de borrar el progreso
#     ./scripts/preparar_demo.sh -si      sin preguntar (para correrlo desde otro script)
#
# Qué hace, en orden:
#   1. Reinicia el progreso de TODOS los alumnos (con confirmación) y devuelve cada variante a su
#      dificultad inicial. Ver scripts/reiniciar_progreso.sh.
#   2. Vuelve a cargar el banco (docs/banco.xlsx) y las preguntas tipo examen de ejemplo
#      (docs/banco_examen_ejemplo.xlsx) en la base. Es idempotente: no duplica nada.
#   3. Siembra a Bruno (un alumno con ~14 misiones en las últimas 3 semanas, jugadas con la lógica
#      REAL del motor y un reloj simulado) y deja el perfil «Alumno nuevo» vacío.
#
# IDEMPOTENTE: correrlo dos veces el mismo día da exactamente el mismo resultado (la historia de
# Bruno sale de una semilla fija, y el paso 1 borra lo anterior antes de volver a sembrar).
#
# Requisitos: Go y la base levantada (la local: `docker compose up -d postgres`).
# Variables opcionales: SEMILLA (por defecto 37), HOY (AAAA-MM-DD; por defecto hoy),
# DATABASE_URL (por defecto la base local de la demo).
#
# Contra la base de Render (o cualquier otra), con la «External Database URL» entre comillas:
#     DATABASE_URL="postgresql://usuario:clave@dpg-xxxx-a.virginia-postgres.render.com/oddysmedic" \
#       ./scripts/preparar_demo.sh
# Por internet tarda varios minutos. Ver docs/DESPLIEGUE.md.
set -euo pipefail

raiz="$(cd "$(dirname "$0")/.." && pwd)"
# shellcheck source=comun.sh
source "$raiz/scripts/comun.sh"
puerto="${PUERTO_POSTGRES:-54330}"
DATABASE_URL="${DATABASE_URL:-postgres://oddys:oddys_local@localhost:${puerto}/oddysmedic?sslmode=disable}"
export DATABASE_URL="$(normalizar_url "$DATABASE_URL")"
servidor="$(host_de "$DATABASE_URL")"

# 0. ¿Hay base? Sin Postgres accesible, el resto fallaría con un mensaje confuso.
if ! timeout 15 bash -c "exec 3<>/dev/tcp/${servidor}/$(puerto_de "$DATABASE_URL")" 2>/dev/null; then
  if es_local "$servidor"; then
    echo "No hay Postgres en ${servidor}:$(puerto_de "$DATABASE_URL"). Levántalo con: docker compose up -d postgres" >&2
  else
    echo "No se pudo conectar a ${servidor}. Revisa la External Database URL y tu conexión." >&2
  fi
  exit 1
fi
if ! es_local "$servidor"; then
  echo "OJO: vas a preparar la demo en una base REMOTA (${servidor}). Tarda varios minutos."
fi

echo "== 1/3 Reiniciar el progreso =="
"$raiz/scripts/reiniciar_progreso.sh" "$@"

cd "$raiz/src/back"

echo "== 2/3 Cargar los bancos (casos y preguntas tipo examen de ejemplo) =="
go run ./cmd/importer -archivo ../../docs/banco.xlsx -modo cargar -entorno demo | head -4
# Las preguntas tipo examen citan competencias y errores del banco de casos: se cargan después.
go run ./cmd/importer -archivo ../../docs/banco_examen_ejemplo.xlsx -modo cargar -entorno demo | head -4

echo "== 3/3 Sembrar a Bruno y dejar vacío al alumno nuevo =="
argumentos=(-semilla "${SEMILLA:-37}")
if [ -n "${HOY:-}" ]; then argumentos+=(-hoy "$HOY"); fi
go run ./cmd/sembrar_bruno "${argumentos[@]}"

echo
echo "Listo. En la pantalla de entrada: «Entrar como Bruno» o «Empezar como alumno nuevo»."
