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

Las **preguntas tipo examen** (refuerzo al final de una misión) van en un Excel aparte con la hoja
`PREGUNTAS_EXAMEN`; se cargan igual, **después** del banco de casos (citan sus competencias y errores). El ejemplo es
`docs/banco_examen_ejemplo.xlsx` y sus columnas están en `docs/DICCIONARIO_PREGUNTAS_EXAMEN.md`.

Para cambiar puertos o el entorno (`demo` | `prod`), copia `.env.example` como `.env`. Variables de la experiencia del alumno:
`SOLO_MISIONES_ADAPTABLES` (solo misiones con variantes que elegir) y `DIAGNOSTICO_MISIONES` (por defecto 5: misiones
iniciales con la regla de diagnóstico; `0` la desactiva).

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
./scripts/preparar_demo.sh          # reinicia el progreso, recarga los bancos (casos y examen) y siembra a Bruno
```

`preparar_demo.sh` pide confirmación (con `-si` no) y es idempotente: correrlo dos veces el mismo día deja la
misma demo. En la pantalla de entrada (`/entrar`) hay dos perfiles: **Entrar como Bruno** (un alumno con unas 14
misiones en las últimas 3 semanas) y **Empezar como alumno nuevo** (vacío, con «Reiniciar este perfil»). Solo se
ofrecen las misiones adaptables (`SOLO_MISIONES_ADAPTABLES`, activada por defecto en demo). Ver D-40, D-41 y D-42.

Qué verá quien pruebe la demo (Tarea 3, D-43 a D-47):

- **Diagnóstico de inicio:** las primeras 5 misiones usan la regla 0 y muestran «Conociendo tu nivel · misión N de 5».
- **Tutorial** de 5 indicaciones, solo en la primera misión de cada alumno (se guarda en el estudiante).
- **Continuaciones:** una misión que continúa una historia no se recomienda sin haber jugado la anterior; en explorar
  sigue disponible con la sugerencia de empezar por la primera.
- **Refuerzo tipo examen:** quien falla algo recibe al final 1–2 preguntas de la competencia que más falló.
- **Perla clínica:** tarjeta en el resultado y perla «tras error» en la corrección (nunca antes de responder).

Los e2e del proyecto `api` juegan misiones de verdad en la base de la demo. Para dejarla limpia después
(borra el progreso de los alumnos y devuelve cada variante a su dificultad inicial; pide confirmación):

```bash
./scripts/reiniciar_progreso.sh
```

## Publicar en internet

API y base en Render (`render.yaml`), front en Vercel. Guía paso a paso: [docs/DESPLIEGUE.md](docs/DESPLIEGUE.md).

En GitHub, cada push y pull request a `main` corre `.github/workflows/ci.yml` (back: formato, `go vet` y
`go test` con PostgreSQL; front: tipos y build). Los e2e **no** corren en CI todavía: necesitan toda la pila.

## Documentación

| Archivo | Para qué |
| --- | --- |
| `docs/PLAN.md` | auditoría inicial y plan por etapas |
| `docs/DECISIONES.md` | cada decisión tomada, con el porqué y las alternativas |
| `docs/GUIA_BACKEND.md` | el backend explicado para quien viene de Java/Spring |
| `docs/openapi.yaml` | el contrato de la API (el front genera sus tipos desde aquí) |
| `docs/DESPLIEGUE.md` | publicar la demo en Render y Vercel, límites del plan gratis y respaldo |
| `docs/DICCIONARIO_PREGUNTAS_EXAMEN.md` | columnas y reglas del Excel de preguntas tipo examen |
| `docs/verificacion/` | reportes por tarea (`REPORTE_T1`…`REPORTE_T3`) y sus capturas |
| `docs/*.pdf`, `docs/*.docx`, `docs/banco.xlsx` | fuentes de verdad: DER v2, pseudocódigo del motor, banco del equipo médico |
| `docs/banco_examen_ejemplo.xlsx` | banco de ejemplo (borrador) de preguntas tipo examen; lo genera `cmd/generar_banco_examen` |

## Pendiente

La autenticación todavía no existe. Los puntos donde va están marcados con `TODO(auth)`; ver la sección 7
de `docs/GUIA_BACKEND.md`.
