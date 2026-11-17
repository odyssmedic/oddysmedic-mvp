# C2 · Contenedores

```mermaid
flowchart LR
  est(["<b>Estudiante</b>"]):::persona
  med(["<b>Equipo médico</b>"]):::persona
  tec(["<b>Equipo técnico</b>"]):::persona
  xls[/"<b>banco.xlsx</b><br/>Excel v1.1"/]:::externo

  subgraph sis["OddysMedic"]
    spa["<b>SPA</b><br/>React 19 + Vite + TypeScript<br/>src/front"]:::contenedor
    api["<b>API</b><br/>Go, net/http estándar<br/>src/back/cmd/api"]:::contenedor
    cli["<b>CLI importer</b><br/>Go, mismo código del importador<br/>src/back/cmd/importer"]:::contenedor
    db[("<b>PostgreSQL 16</b><br/>esquema por migraciones")]:::contenedor
  end

  est -->|"Navega (HTTPS)"| spa
  med -->|"/admin/carga"| spa
  tec -->|"Terminal"| cli
  med -.->|"Edita"| xls
  xls -.->|"Se sube"| spa
  xls -.->|"-archivo"| cli
  spa -->|"HTTP/JSON<br/>cabecera X-Estudiante-Id · CORS"| api
  api -->|"SQL (pgx)<br/>migra al iniciar"| db
  cli -->|"SQL (pgx)"| db

  classDef persona fill:#08427B,stroke:#052E56,color:#fff
  classDef contenedor fill:#438DD5,stroke:#2E6295,color:#fff
  classDef externo fill:#ECEFF1,stroke:#455A64,color:#263238,stroke-dasharray:4 3
  style sis fill:#fff,stroke:#1168BD,stroke-dasharray:6 4,color:#1168BD
```

## Contenedores

| Contenedor | Tecnología | Ruta | Cómo habla |
| --- | --- | --- | --- |
| SPA | React 19, Vite 8, TypeScript, react-router 7, openapi-fetch, Tailwind 4 | `src/front` | HTTP/JSON a la API si `VITE_API_URL` está definida; si no, usa datos de demo en el navegador. |
| API | Go (`net/http` estándar), pgx v5, golang-migrate | `src/back/cmd/api` | Sirve JSON a la SPA; SQL a PostgreSQL; migra el esquema al iniciar. |
| CLI importer | Go, excelize | `src/back/cmd/importer` | Lee un `.xlsx` y carga por SQL; comparte `ImportacionService` con la API. |
| PostgreSQL | PostgreSQL 16 | migraciones en `src/back/migrations` | SQL por pgx. |

## Protocolos

- **HTTP/JSON** SPA → API: CORS con `ORIGENES_CORS`; el alumno se identifica con la cabecera `X-Estudiante-Id`; el banco sube como multipart con tope `TAMANO_MAXIMO_EXCEL_MB`.
- **SQL** API y CLI → PostgreSQL: pool pgx, esquema creado por las migraciones 000001–000005 empaquetadas en el binario.

## Despliegue

```mermaid
flowchart LR
  nav(["<b>Navegador</b><br/>del estudiante o admin"]):::externo

  subgraph vercel["Vercel (publicado)"]
    spaV["<b>SPA estática</b><br/>pnpm build → dist/<br/>sin VITE_API_URL: datos demo en el navegador"]:::contenedor
  end

  subgraph compose["docker compose local (127.0.0.1)"]
    front["<b>front</b> · nginx:1.29<br/>SPA compilada con VITE_API_URL<br/>:5173 → 80"]:::contenedor
    api["<b>api</b> · alpine 3.22<br/>binarios api + importer<br/>:8088 → 8080"]:::contenedor
    pg[("<b>postgres</b> · 16-alpine<br/>volumen datos-postgres<br/>:54330 → 5432")]:::contenedor
  end

  prod["<b>Servidor de la API en producción</b><br/>no definido en el repositorio"]:::pendiente

  nav -->|"HTTPS"| spaV
  nav -->|"HTTP"| front
  nav -->|"HTTP/JSON (CORS)"| api
  api -->|"SQL"| pg

  classDef contenedor fill:#438DD5,stroke:#2E6295,color:#fff
  classDef externo fill:#ECEFF1,stroke:#455A64,color:#263238,stroke-dasharray:4 3
  classDef pendiente fill:#fff,stroke:#D32F2F,color:#D32F2F,stroke-dasharray:4 3
  style vercel fill:#fff,stroke:#1168BD,stroke-dasharray:6 4,color:#1168BD
  style compose fill:#fff,stroke:#1168BD,stroke-dasharray:6 4,color:#1168BD
```

| Dónde | Qué corre |
| --- | --- |
| Vercel | SPA estática en modo demo (`vercel.json`); no está conectada a una API. |
| docker compose local | `front` (nginx, `:5173`), `api` (con los binarios `api` e `importer`, `:8088`) y `postgres` (volumen `datos-postgres`, `:54330`); todo en 127.0.0.1. |
| Servidor de la API en producción | No está definido en el repositorio. |
