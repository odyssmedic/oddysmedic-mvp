#!/usr/bin/env bash
# Reinicia el progreso de los alumnos de la base de la demo.
#
# Qué hace: borra TODO el progreso (estudiantes, sesiones, respuestas, niveles de competencia,
# decisiones del motor y calificaciones) y devuelve cada variante a su dificultad inicial
# (según su dificultad editorial y si es guiada) con n_respuestas = 0. NO toca el contenido
# cargado del banco.
#
# Antes de borrar muestra cuánto hay y pide escribir REINICIAR. Para usarlo sin preguntar
# (por ejemplo, desde otro script): ./scripts/reiniciar_progreso.sh -si
#
# Requisitos: la base levantada (docker compose up -d postgres) y Go instalado. La lógica está en
# src/back/cmd/reiniciar; este archivo solo apunta a la base de la demo.
#
# Otra base: DATABASE_URL=postgres://usuario:clave@servidor:puerto/base ./scripts/reiniciar_progreso.sh
set -euo pipefail

cd "$(dirname "$0")/../src/back"

# Por defecto, la base de desarrollo que levanta docker-compose.yml (no la de pruebas).
export DATABASE_URL="${DATABASE_URL:-postgres://oddys:oddys_local@localhost:${PUERTO_POSTGRES:-54330}/oddysmedic?sslmode=disable}"

exec go run ./cmd/reiniciar "$@"
