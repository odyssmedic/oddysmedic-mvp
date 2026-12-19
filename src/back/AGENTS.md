# OddysMedic — backend (Go)

REST API, adaptive Elo engine, and Excel bank importer for OddysMedic. It lives in `MVP/src/back`; the
front is in `MVP/src/front` and the shared docs in `MVP/docs`.

Read first:

- `../../docs/GUIA_BACKEND.md` — the code explained for a Java/Spring developer (folder map, a request
  walkthrough, how to add an endpoint, how to run and test)
- `../../docs/DECISIONES.md` — every decision (D-xx) with its reason and alternatives
- `../../docs/openapi.yaml` — the API contract; `internal/dto` must match it (a test checks it)
- Sources of truth: `../../docs/*.pdf` (DER v2, engine pseudocode, data dictionary) and `../../docs/banco.xlsx`

## Layers

`cmd/api` (startup + manual DI in `aplicacion.go`), `cmd/importer` (CLI), `internal/config`, `model`, `dto`,
`repository`, `service`, `motor`, `importer`, `controller`, `middleware`, `router`, `migrations/`.

Rules that are not broken:

- Controllers never touch SQL; repositories never hold business rules.
- `internal/motor` is pure functions (no DB, no HTTP), one per pseudocode function.
- The CLI and `POST /api/admin/importaciones` share `service.ImportacionService`.
- No globals, no `panic`; errors are wrapped with `fmt.Errorf("…: %w", err)` and mapped to HTTP codes in
  `controller/respuestas.go`.
- Domain names in Spanish. Every file and every function has a Spanish comment (what, params, returns,
  errors, why), with Java equivalents for Go idioms. Named constants, never magic numbers.
- Schema changes go in a new numbered migration (`migrations/00000N_*.up.sql` + `.down.sql`); never edit an
  applied one.

## Visibility contract

The student API never sends `interpretacion_dato`, `rol_problema`, `tema_codigo`, `objetivo`,
`titulo_interno`, or `notas`, and sends `es_correcta` only after answering. Feedback is always immediate:
`model.PoliticaDeFeedbackEfectiva` («Tras confirmar») applies to every mission and the Excel column
`mision.feedback_aprendizaje` is imported but decides nothing (D-34). `ContenidoRepository.Resolucion` is the
only query that reads `es_correcta`. `cmd/api/contrato_test.go` plays all missions and fails if anything
private leaks; keep it green.

## Authentication

Not implemented on purpose: Camilo implements it. The hooks are marked `TODO(auth)`:
`middleware.EstudianteActual` (today trusts `X-Estudiante-Id`) and `middleware.RequireAdmin` (today lets
everything through; every `/api/admin` route goes through it, and a test checks that). Do not add auth.

## Run

```bash
# from MVP/: Postgres on localhost:54330
docker compose up -d postgres
export DATABASE_URL="postgres://oddys:oddys_local@localhost:54330/oddysmedic?sslmode=disable"
go run ./cmd/api                                                   # migrates on start, listens on PORT or PUERTO (8080)
go run ./cmd/importer -archivo ../../docs/banco.xlsx               # validate
go run ./cmd/importer -archivo ../../docs/banco.xlsx -modo cargar  # load (-entorno demo|prod)
```

Environment: `DATABASE_URL`, `PORT` (set by the host; wins) or `PUERTO`, `ENTORNO` (demo | prod), `CORS_ORIGENES`,
`CORS_PATRON_PREVIEW`, `MIGRAR_AL_INICIAR`,
`TAMANO_MAXIMO_EXCEL_MB` (`internal/config/config.go`).

## Test

```bash
go test ./...
```

DB tests use their own database, `oddysmedic_test` (created automatically in the demo Postgres, D-37), and
refuse any `TEST_DATABASE_URL` whose database name does not end in `_test`, so tests never touch the demo
data. If no Postgres is reachable they are skipped (engine and importer tests still run). Each DB test uses
its own schema (`internal/pruebas`). `scripts/reiniciar_progreso.sh` (at `MVP/`) wipes student progress from
the demo database and restores every variant's initial difficulty. Tests are table-driven; engine tests carry hand-computed values in
comments. After changing the API, update `docs/openapi.yaml` and run `pnpm generar:api` in the front.
