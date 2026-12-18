# OddysMedic

Tutor de razonamiento clínico: el alumno resuelve casos por paradas y un motor adaptativo (Elo) elige qué
practica después. Este directorio reúne el front, el backend y la documentación del proyecto.

```
MVP/
├── docker-compose.yml   Postgres + API + front
├── docs/                fuentes de verdad, plan, decisiones, guía del backend, openapi.yaml
└── src/
    ├── front/           React + Vite + TypeScript
    └── back/            Go
```

Todo vive en **un solo repositorio git** (este, rama `main`).

## Levantar todo

Requisito: Docker Desktop.

```bash
docker compose up --build
```

| Servicio | Dirección |
| --- | --- |
| Front | http://localhost:5173 |
| API | http://localhost:8088 (salud: `/api/salud`) |
| PostgreSQL | `localhost:54330`, usuario `oddys`, clave `oddys_local`, base `oddysmedic` |

La base empieza vacía. Carga el banco de casos en **http://localhost:5173/admin/carga** (elige
`docs/banco.xlsx`, «Validar» y «Cargar a la base») o por consola:

```bash
docker compose exec api importer -archivo /ruta/al/banco.xlsx -modo cargar
# o, con Go instalado:
cd src/back && DATABASE_URL="postgres://oddys:oddys_local@localhost:54330/oddysmedic?sslmode=disable" \
  go run ./cmd/importer -archivo ../../docs/banco.xlsx -modo cargar
```

Para cambiar puertos o el entorno (`demo` | `prod`), copia `.env.example` como `.env`.

```bash
docker compose down        # detener (los datos se conservan)
docker compose down -v     # detener y borrar la base
```

## Front sin backend

El front funciona también solo, con datos de demostración (así se publica en Vercel):

```bash
cd src/front
corepack pnpm install
corepack pnpm dev                                    # demo, sin backend
VITE_API_URL=http://localhost:8088 corepack pnpm dev # contra la API
```

## Pruebas

```bash
# Backend (con Postgres levantado: docker compose up -d postgres)
# Usa la base oddysmedic_test, que se crea sola: NUNCA toca la base de la demo (D-37).
cd src/back
go test ./...

# Front: tipos y build
cd src/front
corepack pnpm typecheck && corepack pnpm build

# Front: e2e en modo demostración (levanta Vite solo)
corepack pnpm test:e2e --project=demo

# Front: e2e contra el stack completo (con docker compose up)
E2E_FRONT_URL=http://localhost:5173 corepack pnpm test:e2e --project=api
```

La primera vez, Playwright necesita su navegador: `corepack pnpm exec playwright install chromium`.

## Preparar la demo para presentar

```bash
docker compose up -d --build        # API, front y Postgres con el código actual
./scripts/preparar_demo.sh          # reinicia el progreso, recarga el banco y siembra a Bruno
```

`preparar_demo.sh` pide confirmación (con `-si` no) y es idempotente: correrlo dos veces el mismo día deja la
misma demo. En la pantalla de entrada (`/entrar`) hay dos perfiles: **Entrar como Bruno** (un alumno con unas 14
misiones en las últimas 3 semanas) y **Empezar como alumno nuevo** (vacío, con «Reiniciar este perfil»). Solo se
ofrecen las misiones adaptables (`SOLO_MISIONES_ADAPTABLES`, activada por defecto en demo). Ver D-40, D-41 y D-42.

Los e2e del proyecto `api` juegan misiones de verdad en la base de la demo. Para dejarla limpia después
(borra el progreso de los alumnos y devuelve cada variante a su dificultad inicial; pide confirmación):

```bash
./scripts/reiniciar_progreso.sh
```

## Documentación

| Archivo | Para qué |
| --- | --- |
| `docs/PLAN.md` | auditoría inicial y plan por etapas |
| `docs/DECISIONES.md` | cada decisión tomada, con el porqué y las alternativas |
| `docs/GUIA_BACKEND.md` | el backend explicado para quien viene de Java/Spring |
| `docs/openapi.yaml` | el contrato de la API (el front genera sus tipos desde aquí) |
| `docs/*.pdf`, `docs/*.docx`, `docs/banco.xlsx` | fuentes de verdad: DER v2, pseudocódigo del motor, banco del equipo médico |

## Pendiente

La autenticación todavía no existe. Los puntos donde va están marcados con `TODO(auth)`; ver la sección 7
de `docs/GUIA_BACKEND.md`.
