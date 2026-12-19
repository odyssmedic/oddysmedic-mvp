# OddysMedic — front

Clinical decision-practice tutor. React 19 + Vite + TypeScript + Tailwind CSS v4. The UI is in Spanish.
It lives in `MVP/src/front`; the Go backend is in `MVP/src/back` and the shared docs (API contract,
decisions, data model) in `MVP/docs`.

Read `PRODUCT.md` first for users, constraints, and principles. Clinical content must never be presented as
medically validated. Decisions taken during the backend integration are in `../../docs/DECISIONES.md`
(D-xx); visible changes are summarised in D-31.

## Two data sources

The app talks to one interface, `FuenteDeDatos` (`src/datos/fuente.ts`). `crearFuente()` in
`src/datos/contexto.tsx` picks the implementation once, at startup:

- `VITE_API_URL` set → `ApiDataSource` (`src/datos/api.ts`): the real backend. The adaptive engine runs on
  the server; the browser never knows the correct option before answering.
- `VITE_API_URL` empty → `MockDataSource` (`src/datos/mock/`): the demo with Elena's case and the local
  engine (`motorDemo.ts`, the former `engine.ts`). This is what Vercel publishes.

Screens get the source with `useFuente()` and read with `useConsulta` / write with `useAccion`
(`src/hooks/useConsulta.ts`), and render loading, error, and empty states with `src/components/EstadoDeCarga.tsx`.
Screens never call `fetch` and never import from `src/datos/mock/`.

**Identity.** There is no login yet. `ApiDataSource` creates a student on first use and keeps its id in
`localStorage` (`oddys-estudiante-id`), sent as `X-Estudiante-Id`. The spots marked `TODO(auth)` (in
`src/datos/api.ts`, `src/App.tsx`, `src/pages/admin/CargaPage.tsx`) are where authentication goes;
Camilo implements it — do not add auth.

**API types are generated.** `src/api/esquema.d.ts` comes from `../../docs/openapi.yaml`
(`pnpm generar:api`). Never edit it by hand; change the contract and regenerate. `src/api/cliente.ts` wraps
`openapi-fetch` (`crearCliente`, `ErrorDeApi`, `desenvolver`).

**Visibility contract.** The API never sends the topic, diagnosis, internal title, objective, data
interpretation, or `es_correcta` before answering. The front must not try to reconstruct them.

## Project Structure

- `src/main.tsx` — mounts `BrowserRouter` and `ProveedorDeFuente(crearFuente())`
- `src/App.tsx` — routes only (react-router v7), page titles and scroll reset
- `src/api/` — generated types and the HTTP client
- `src/datos/` — `fuente.ts` (interface and types), `api.ts`, `contexto.tsx`, `islas.ts` (worlds and
  territories → map islands, route helpers), `mock/` (demo content, demo engine, demo history, `?data=`
  development fixtures in `peorCaso.ts`; the `?data=` reader is `src/datos/desarrollo.ts`, outside `mock/`)
- `src/hooks/useConsulta.ts` — `useConsulta`, `useAccion`, `comoErrorDeApi`
- `src/components/` — shared UI: `Topbar.tsx`, `comunes.tsx`, `EstadoDeCarga.tsx`, `CalificacionCaso.tsx`
  (1–5 rating + comment → `feedback_sesion`), `experiencia.tsx` (diagnosis indicator, continuation note, clinical pearl, first-mission tutorial — D-43…D-47), `MapaMundos.tsx` (island maps), `charts.tsx`, `icons.tsx`,
  `portraits.ts` (`retratoDePaciente`: the one function that picks a patient's portrait from name, sex and age), `reinicio.tsx`
- `src/pages/` — one file per screen (`LandingPage`, `InicioPage`, `ExplorarPages`, `MisionPage`,
  `JugarPage`, `ResultadoPage`, `ProgresoPage`, `admin/CargaPage`)
- `src/utilidades/formato.ts` — the only time and number formats
- `src/index.css` — Tailwind import and the hand-written classes for every screen
- `e2e/` — Playwright tests (`sinRecarga.ts` detects full page reloads)
- `Dockerfile`, `nginx.conf` — production image used by `../../docker-compose.yml`

## Routes

All navigation is client-side (`Link`, `NavLink`, `useNavigate`); a full page reload is a bug and the e2e
tests fail on it.

- `/` — landing
- `/inicio` — student home: next mission recommended by the engine, recent missions, competencies, journey
- `/explorar`, `/explorar/:mundo`, `/explorar/:mundo/:territorio` — worlds map, territories map, missions
  (routes use the bank's codes). Missions show only their public title
- `/mision/:id` — patient card and "Empezar misión"
- `/sesion/:id` — the case stops. Reloading resumes at the first unanswered stop (the plan lives on the server)
- `/sesion/:id/resultado` — result, rating, and next mission
- `/progreso` — progress and the engine's decisions
- `/admin/carga` — bank upload (validate, then load). Hidden from the menus; `TODO(auth)`
- anything else → `/`

## Development

```bash
corepack pnpm install
corepack pnpm dev                                      # demo, no backend
VITE_API_URL=http://localhost:8088 corepack pnpm dev   # against the API (docker compose up in MVP/)
```

`?data=worst|empty|one|many` (demo source, development only) loads extreme data.

## Checks

```bash
corepack pnpm typecheck && corepack pnpm build
corepack pnpm test:e2e --project=demo                              # starts Vite by itself
E2E_FRONT_URL=http://localhost:5173 corepack pnpm test:e2e --project=api   # needs docker compose up
```

The `api` project runs in file order: `01-admin` loads `docs/banco.xlsx` through `/admin/carga`, then the
student flow and navigation run against that content. Format only the files you changed with
`pnpm exec oxfmt <files>`.

## Despliegue

A static site on Vercel (`vercel.json`: every route except `/assets/` is rewritten to `/index.html`; long cache
only for assets). With `VITE_API_URL` set (see `.env.production.example` and `../../docs/DESPLIEGUE.md`) it talks to
the API on Render; without it, it serves the demo source. The free API sleeps: `src/api/despertar.ts` waits for
`/api/salud` before the first request and `components/AvisoDeServidor.tsx` shows the notice. The `?data=` tools are gated by
`import.meta.env.DEV` and are not in the build. Fonts come from Google Fonts at runtime.

## Styling

`src/index.css` imports Tailwind with `@import 'tailwindcss';`. The screens use hand-written classes with
fixed hex colors, not Tailwind utilities (`sr-only` is the exception); follow that pattern.

Primary buttons are #2E2A78 with white text. Use aquamarine #43D6BE for buttons only on indigo backgrounds,
because elsewhere aquamarine means a correct answer. The lab shows raw values with their reference range,
never "alta"/"baja", red or a range bar, so the student interprets.

Fonts load with `<link>` tags in `index.html`, **never with `@import` in CSS**. Request Bricolage Grotesque
as `family=Bricolage+Grotesque:wght@700;800`.

The page background is warm paper (`--paper`, #FAF8F5). Every block of content is a white card (`.card`:
1 px #E3E1F0 border, radius 16, padding 24). Radii: hero 20, card 16, inner elements 12. Newsreader
(`--story`) is only for clinical narrative. The admin screen uses the "Mar vinoso" palette (`carga-*`
classes) to look distinct from the student app.

Motion uses `--ease-out` and `--ease-in-out`. Each animation plays once and its resting state is the finished
one. `prefers-reduced-motion` keeps only opacity.

Put global element styles inside `@layer base { ... }` so utility classes still apply.

Charts use colors with a fixed meaning: aquamarine is a correct answer, #C2392F an error, gray "No sé", and
indigo the system's voice. Numbers use `font-variant-numeric: tabular-nums`.
