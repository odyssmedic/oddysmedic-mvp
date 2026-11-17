# C3 · Componentes del front (React)

Rojo = dependencia que rompe las capas descritas en `src/front/src/App.tsx`. No hay carpeta `services/`: ese papel lo cumple `datos/` (la interfaz `FuenteDeDatos`).

## Capas

```mermaid
flowchart LR
  main["<b>main.tsx · App.tsx</b><br/>src/<br/>montaje, rutas, ProveedorDeFuente"]:::arranque
  pages["<b>pages</b><br/>src/pages<br/>una pantalla por ruta"]:::pages
  expl["<b>ExplorarPages</b><br/>src/pages/ExplorarPages.tsx<br/>Mundos · Territorios · Misiones"]:::pages
  comps["<b>components</b><br/>src/components<br/>Topbar, charts, MapaMundos, ..."]:::components
  hooks["<b>hooks</b><br/>src/hooks/useConsulta.ts<br/>useConsulta · useAccion"]:::hooks
  datos["<b>datos</b><br/>src/datos<br/>contexto.tsx · fuente.ts · islas.ts"]:::datos
  apids["<b>ApiDataSource</b><br/>src/datos/api.ts"]:::fuentes
  mock["<b>MockDataSource</b><br/>src/datos/mock/"]:::fuentes
  cliente["<b>cliente API</b><br/>src/api/cliente.ts"]:::cliente
  util["<b>utilidades</b><br/>src/utilidades/formato.ts"]:::soporte
  be(["<b>API Go</b><br/>HTTP/JSON"]):::externo

  main --> pages
  main --> datos
  pages --> comps
  pages --> hooks
  pages --> datos
  pages --> util
  pages -->|"⚠ InicioPage, MisionPage y ResultadoPage<br/>importan rutaDelTerritorioDe de otra página"| expl
  comps --> hooks
  comps --> datos
  comps --> util
  comps -->|"⚠ comunes.tsx importa<br/>datos/mock/desarrollo"| mock
  hooks --> cliente
  datos --> apids
  datos --> mock
  apids --> cliente
  mock --> cliente
  mock --> datos
  apids --> datos
  cliente -->|"fetch"| be
  expl --> comps
  expl --> datos

  linkStyle 6,10 stroke:#D32F2F,stroke-width:3px,color:#D32F2F

  classDef arranque fill:#455A64,stroke:#263238,color:#fff
  classDef pages fill:#283593,stroke:#1A237E,color:#fff
  classDef components fill:#0097A7,stroke:#006064,color:#fff
  classDef hooks fill:#827717,stroke:#524C00,color:#fff
  classDef datos fill:#4E342E,stroke:#321911,color:#fff
  classDef fuentes fill:#F9A825,stroke:#C17900,color:#212121
  classDef cliente fill:#00695C,stroke:#003D33,color:#fff
  classDef soporte fill:#757575,stroke:#424242,color:#fff
  classDef externo fill:#ECEFF1,stroke:#455A64,color:#263238,stroke-dasharray:4 3
```

## Rutas y páginas

```mermaid
flowchart LR
  app["<b>App.tsx</b><br/>Routes (react-router 7)"]:::arranque

  land["<b>LandingPage</b><br/>pages/LandingPage.tsx"]:::pages
  inicio["<b>StudentHome</b><br/>pages/InicioPage.tsx"]:::pages
  expl["<b>Worlds · Territories · Missions</b><br/>pages/ExplorarPages.tsx"]:::pages
  mision["<b>MisionPage</b><br/>pages/MisionPage.tsx"]:::pages
  jugar["<b>JugarPage</b><br/>pages/JugarPage.tsx"]:::pages
  result["<b>ResultadoPage</b><br/>pages/ResultadoPage.tsx"]:::pages
  prog["<b>ProgressPage</b><br/>pages/ProgresoPage.tsx"]:::pages
  carga["<b>CargaPage</b><br/>pages/admin/CargaPage.tsx"]:::pages

  app -->|"/"| land
  app -->|"/inicio"| inicio
  app -->|"/explorar<br/>/explorar/:mundo<br/>/explorar/:mundo/:territorio"| expl
  app -->|"/mision/:id"| mision
  app -->|"/sesion/:id"| jugar
  app -->|"/sesion/:id/resultado"| result
  app -->|"/progreso"| prog
  app -->|"/admin/carga"| carga

  classDef arranque fill:#455A64,stroke:#263238,color:#fff
  classDef pages fill:#283593,stroke:#1A237E,color:#fff
```

## Fuentes de datos

```mermaid
flowchart LR
  ctx["<b>contexto.tsx</b><br/>src/datos<br/>crearFuente · useFuente"]:::datos
  fuente["<b>fuente.ts</b><br/>src/datos<br/>interface FuenteDeDatos"]:::datos
  apids["<b>ApiDataSource</b><br/>src/datos/api.ts<br/>id del alumno en localStorage"]:::fuentes
  mock["<b>MockDataSource</b><br/>src/datos/mock/index.ts<br/>estado en sessionStorage"]:::fuentes
  mdatos["<b>datos de demo</b><br/>mock/contenidoDemo · historialDemo<br/>motorDemo · peorCaso"]:::fuentes
  dev["<b>desarrollo.ts</b><br/>src/datos/mock<br/>?data=worst|empty|one|many"]:::fuentes
  cliente["<b>cliente.ts</b><br/>src/api<br/>openapi-fetch · ErrorDeApi · desenvolver"]:::cliente
  esq["<b>esquema.d.ts</b><br/>src/api<br/>generado de docs/openapi.yaml"]:::cliente
  be(["<b>API Go</b><br/>HTTP/JSON"]):::externo

  ctx -->|"VITE_API_URL definida"| apids
  ctx -->|"VITE_API_URL vacía"| mock
  ctx --> fuente
  apids -->|"implements"| fuente
  mock -->|"implements"| fuente
  apids --> cliente
  mock -->|"ErrorDeApi, tipos"| cliente
  fuente -->|"tipos"| cliente
  mock --> mdatos
  mock --> dev
  mdatos --> dev
  cliente --> esq
  cliente -->|"fetch + X-Estudiante-Id"| be

  classDef datos fill:#4E342E,stroke:#321911,color:#fff
  classDef fuentes fill:#F9A825,stroke:#C17900,color:#212121
  classDef cliente fill:#00695C,stroke:#003D33,color:#fff
  classDef externo fill:#ECEFF1,stroke:#455A64,color:#263238,stroke-dasharray:4 3
```

## Componentes

| Capa | Ruta | Contenido |
| --- | --- | --- |
| arranque | `src/main.tsx`, `src/App.tsx` | Monta el router y el `ProveedorDeFuente`; `App` define las rutas. |
| pages | `src/pages/`, `src/pages/admin/` | Una pantalla por ruta; solo presentación. |
| components | `src/components/` | `Topbar`, `EstadoDeCarga`, `MapaMundos`, `CalificacionCaso`, `charts`, `comunes`, `icons`, `portraits`, `reinicio`. |
| hooks | `src/hooks/useConsulta.ts` | `useConsulta` y `useAccion`: estados cargando, error y listo. |
| datos | `src/datos/contexto.tsx`, `fuente.ts`, `islas.ts` | Elige la fuente al arrancar (`crearFuente`), la expone (`useFuente`) y define `FuenteDeDatos`. |
| ApiDataSource | `src/datos/api.ts` | Traduce cada método a su endpoint; recuerda el id del alumno en `localStorage`. |
| MockDataSource | `src/datos/mock/` | Demo sin backend; estado en `sessionStorage`. |
| cliente API | `src/api/cliente.ts`, `esquema.d.ts` | Cliente tipado; los tipos se generan de `docs/openapi.yaml` (`pnpm generar:api`). |
| utilidades | `src/utilidades/formato.ts` | Formato de duraciones, fechas, plurales y datos del paciente. |

| Ruta | Página | Archivo |
| --- | --- | --- |
| `/` | `LandingPage` | `pages/LandingPage.tsx` |
| `/inicio` | `StudentHome` | `pages/InicioPage.tsx` |
| `/explorar`, `/explorar/:mundo`, `/explorar/:mundo/:territorio` | `WorldsPage`, `TerritoriesPage`, `MissionsPage` | `pages/ExplorarPages.tsx` |
| `/mision/:id` | `MisionPage` | `pages/MisionPage.tsx` |
| `/sesion/:id` | `JugarPage` | `pages/JugarPage.tsx` |
| `/sesion/:id/resultado` | `ResultadoPage` | `pages/ResultadoPage.tsx` |
| `/progreso` | `ProgressPage` | `pages/ProgresoPage.tsx` |
| `/admin/carga` | `CargaPage` | `pages/admin/CargaPage.tsx` |

## Dependencias que rompen capas

| # | Dependencia | Dónde | Por qué rompe |
| --- | --- | --- | --- |
| 1 | `components` → `datos/mock/desarrollo` | `components/comunes.tsx:9` | Un componente lee el selector de datos de desarrollo de la demo y se salta `FuenteDeDatos`. |
| 2 | `pages` → `pages` | `InicioPage.tsx:24`, `MisionPage.tsx:16`, `ResultadoPage.tsx:25` | Tres páginas importan `rutaDelTerritorioDe` de `ExplorarPages`; un helper de rutas debería vivir en `datos/islas.ts`. |

Observación sin marcar: `Topbar` y `CalificacionCaso` usan `useFuente`, aunque `App.tsx` describe `components/` como presentación.
