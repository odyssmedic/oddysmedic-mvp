# Plan de integración front + back

Etapa 0 · 16 de noviembre de 2026. Resultado de la auditoría del backend Go existente, del front y de las
fuentes de verdad (`motor_elo_pseudocodigo.pdf`, `OddysMedic_diccionario_de_datos_y_mapeo.pdf`,
`OddysMedic_modelo_de_datos_y_flujos_1.pdf`, `banco.xlsx` y los documentos de transferencia).

## 1. Cómo quedó ordenada la carpeta

```
MVP/
├── README.md                 cómo levantar todo y correr las pruebas
├── docker-compose.yml        Postgres + API + front
├── docs/                     fuentes de verdad + PLAN, DECISIONES, GUIA_BACKEND, openapi.yaml
├── respaldo/                 el zip original del backend (no se versiona)
└── src/
    ├── front/                React + Vite (antes un clon de «Build OddysMedic Case Journey»)
    └── back/                 backend Go (antes «odyss-back-main»)
```

> **Actualización (D-39):** durante las etapas del plan fueron **tres repos git** (`src/front`, `src/back` y
> la raíz). Desde la unificación es **un solo repositorio** (este, rama `main`) y su historial incluye el de
> los otros dos. El resto de este documento conserva el texto original.

## 2. Auditoría del backend existente (`src/back`, rama `main`)

| Aspecto | Qué hay | Frente al DER v2 |
| --- | --- | --- |
| Arquitectura | Dos microservicios (`content`, `learning`) + un servicio Python con una LSTM (`neural/`), detrás de un proxy (`cmd/serve`) | El pedido es un solo servicio en capas (controller → service → repository) |
| Modelo de datos | `disciplines → specialties → topics → cases → questions → options`, con el caso completo como `jsonb` (`snapshot`) | No existen evento, nodo, variante, variante_dato, misión, posición, recurso ni vínculo. No hay corte temporal ni lista blanca |
| Idioma del dominio | Inglés (`Case`, `Question`, `Mastery`) | El DER y el pedido usan español (`Caso`, `Pregunta`, `EstadoCompetencia`) |
| Motor | Beta-Bernoulli por competencia (`alpha`, `beta`) + ventana de aciertos + LSTM opcional | El pseudocódigo es Elo: θ por competencia, d por variante, k opciones |
| Importador | Lee un Excel de **otro formato** (un caso por fila con P1/P2/P3 en celdas), justo el que el banco v1.1 abandonó | Hay que leer las 18 hojas del banco v1.1 |
| Autenticación | Cuentas, sesiones, CSRF, recuperación por correo | Pedido explícito: **no** implementar auth |
| Acceso a datos | `lib/pq` con SQL embebido en los handlers HTTP | Se pide pgx y que el controller nunca toque SQL |
| Pruebas | Unitarias e integración contra Postgres | Se conserva la idea, no el código |

**Conclusión: se reescribe.** El modelo, el motor, el importador y la forma de la API son otros. Lo que se
reutiliza son ideas y piezas de infraestructura:

- el `Dockerfile` multi-etapa y la forma del `compose`;
- el patrón de migraciones embebidas en el binario;
- los endpoints de salud y el flujo de CI con Postgres como servicio;
- la decisión de separar «mostrar» de «responder» (`question_presentations`), que en el DER v2 es
  `intento.mostrado_en` / `respondido_en`.

El código anterior no se pierde: queda en la rama `main` de `src/back` y en `respaldo/`. En la rama de
trabajo se retira para que no conviva código que no compila con el nuevo módulo.

## 3. Auditoría del front (`src/front`)

### Arquitectura

- Una SPA de React 19 + Vite 8 + Tailwind 4, **sin router**: `App()` decide qué pantalla mostrar leyendo
  `window.location.pathname` una sola vez.
- `src/App.tsx` tiene 3 122 líneas: todas las pantallas, la navegación, el contenido clínico del caso de
  Elena (preguntas, opciones, cuál es la correcta, explicaciones) y la lógica de estado.
- `src/engine.ts` es el motor Elo en el navegador. `src/history.ts` es un historial sembrado.
- El estado vive en `sessionStorage` (`elena-plan`, `elena-answers`, `elena-closed`).
- No hay pruebas, ni linter, ni capa de datos: los componentes leen `sessionStorage` y constantes.

### Bugs y problemas encontrados

| # | Problema | Dónde | Gravedad |
| --- | --- | --- | --- |
| F1 | **Cada navegación recarga la página.** Todos los enlaces son `<a href>` nativos y no hay router que los intercepte | `App.tsx` (36 enlaces), `MapaMundos.tsx:346` (`window.location.assign`), `Redirect` (`window.location.replace`) | Alta |
| F2 | «Reiniciar demo» hace `window.location.reload()` | `App.tsx:242` | Media |
| F3 | El título del documento se fija una vez al montar; con un router quedaría desactualizado | `App.tsx:3029` | Baja |
| F4 | El contenido clínico completo, incluida la opción correcta, viaja en el bundle. Viola el contrato de visibilidad (Transferencia §6.2) | `baseElenaStops` | Alta al conectar el back |
| F5 | El motor del navegador difiere del pseudocódigo (ver `DECISIONES.md`, sección del motor) | `engine.ts` | Alta al conectar el back |
| F6 | `casesInTerritory = 26` y «26 casos» están escritos a mano | `App.tsx:1018`, landing | Baja |
| F7 | Recargar a mitad del caso vuelve a la parada 1 (ya anotado en `PRODUCT.md` como pendiente) | `ElenaCasePlay` | Media |
| F8 | Todo gira alrededor de un caso fijo (`/caso/elena`): no puede jugarse otra misión | rutas y componentes `Elena*` | Alta al conectar el back |
| F9 | No hay estados de carga ni de error, porque todo es síncrono | todas las pantallas | Media |
| F10 | `window.location.search` se lee al cargar el módulo (`?data=worst`); con navegación SPA el parámetro se perdería al cambiar de ruta | `App.tsx:71` | Media |

La causa raíz de F1 es estructural (no hay router), no un enlace suelto: por eso el arreglo es introducir
`react-router` y pasar toda la navegación por él.

### Qué se conserva del front

Todo lo visual: el sistema de diseño «Mar vinoso» (`index.css`), los mapas de islas, los gráficos, los
iconos y los retratos. La reorganización mueve el código de sitio; no rediseña.

## 4. Front frente al DER v2

| El front necesita | De dónde sale en el DER v2 |
| --- | --- |
| Mundos y territorios con estado | `mundo`, `territorio` |
| Lista de misiones con título público | `mision.titulo_publico` (nunca `objetivo` ni el tema) |
| Paciente (nombre, edad, sexo) | `caso.alias_paciente` + campos de la lista blanca |
| Paradas de la misión | `posicion` (orden) + `nodo.tipo_decision` |
| Pregunta y opciones | `pregunta.enunciado`, `opcion.texto` |
| «Lo que sabes del paciente» | `variante_dato` filtrado por `nodo.corte` |
| Variante elegida y su porqué | `decision_adaptativa` |
| Competencias con nivel y estado | `estado_competencia` (θ, n, estado) |
| Historial y errores repetidos | `intento` + vista `evidencia` |
| Calificación al cerrar | `feedback_sesion` |

## 5. Qué se reutiliza, qué falta y qué se reescribe

| Pieza | Decisión |
| --- | --- |
| Backend Go completo | **Se reescribe** en capas, con el dominio del DER v2 en español |
| Migraciones | **Nuevas**: DER v2 completo + `importacion` |
| Motor | **Nuevo** en `internal/motor`, función por función del pseudocódigo |
| Importador | **Nuevo**: 18 hojas del banco v1.1, reglas K, dry-run y carga transaccional |
| API | **Nueva**, descrita en `docs/openapi.yaml` |
| Autenticación | **No se implementa**. Quedan dos enganches: `RequireAdmin` y `EstudianteActual` |
| Front: estilos, mapas, gráficos, iconos, retratos | **Se reutilizan** tal cual |
| Front: navegación | **Se reescribe** con `react-router` |
| Front: `App.tsx` | **Se divide** en `pages/`, `components/`, `hooks/`, `datos/` y `api/` |
| Front: `engine.ts`, `history.ts` | **Se quedan solo dentro de `MockDataSource`** (demo sin backend) |
| Front: pantalla `/admin/carga` | **Falta**: se crea |
| Pruebas | **Faltan**: Go (unitarias, integración, contrato) y Playwright (navegación y e2e) |

## 6. Etapas

| Etapa | Entrega | Repo |
| --- | --- | --- |
| 0 | Esta auditoría, `PLAN.md` y el arranque de `DECISIONES.md` | raíz |
| 1 | Navegación sin recargas + prueba Playwright | front |
| 2 | Migraciones del DER v2, tabla `importacion`, `docker-compose.yml` | back, raíz |
| 3 | Motor adaptativo + pruebas con ejemplos a mano | back |
| 4 | Importador Excel → BD (validar / cargar, demo / prod) + CLI | back |
| 5 | API REST, `openapi.yaml`, `RequireAdmin`, pruebas de contrato | back, raíz |
| 6 | Front en capas con `ApiDataSource` / `MockDataSource` y feedback de sesión | front |
| 7 | Pantalla `/admin/carga` | front |
| 8 | E2E, README, `AGENTS.md`, `GUIA_BACKEND.md` y resumen | los tres |

## 7. Riesgos vistos desde el inicio

1. **El banco real no tiene nada «Validado».** Sus 25 casos están en «Listo para revisión» y el de Elena en
   «Borrador». En entorno `prod` el importador no cargará contenido clínico; es lo correcto según la
   regla 6 del PDF, pero conviene saberlo antes de la demo (D-15).
2. **El banco incumple K05 tal como está escrito** («rol solo en Diagnóstico»): 94 eventos que no son
   diagnósticos llevan `rol_problema`. Hay que decidir la gravedad con el equipo médico (D-16).
3. **El DER v2 no tiene dónde guardar el plan de la sesión ni n[v].** El pseudocódigo los necesita; se
   agregan como extensiones mínimas y documentadas (D-08 a D-10).
4. **El front de demo muestra mundos que el banco no tiene** (Pediatría, Ginecología). Con la API se
   muestra lo que haya en la base (pregunta 3 del PDF, aún abierta).
