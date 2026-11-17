# C3 · Componentes de la API (Go)

Rojo = dependencia que rompe las reglas de capas de `src/back/AGENTS.md`. Se omiten `internal/model` (entidades, lo usan todas las capas) y `internal/pruebas` (soporte de tests).

## Petición HTTP

```mermaid
flowchart LR
  spa(["<b>SPA</b><br/>HTTP/JSON"]):::externo
  main["<b>arranque + DI manual</b><br/>cmd/api/main.go, aplicacion.go"]:::arranque
  mw["<b>middleware</b><br/>internal/middleware<br/>Recuperar · Registrar · CORS<br/>EstudianteActual · RequireAdmin"]:::http
  router["<b>router</b><br/>internal/router<br/>tabla de rutas /api/*"]:::http
  ctl["<b>controller</b><br/>internal/controller<br/>Alumno · Admin · Salud"]:::controller
  dto["<b>dto</b><br/>internal/dto<br/>contrato = openapi.yaml"]:::soporte
  svc["<b>service</b><br/>internal/service"]:::service
  repo["<b>repository</b><br/>internal/repository<br/>BaseDeDatos y pg_*.go"]:::repository
  bd[("<b>PostgreSQL</b>")]:::externo

  spa --> router
  main -.->|"construye e inyecta"| router
  router -->|"envuelve rutas"| mw
  router --> ctl
  ctl --> svc
  ctl --> dto
  ctl -->|"EstudianteDe(ctx)"| mw
  mw --> dto
  mw -.->|"ExisteEstudiante<br/>(función inyectada)"| svc
  svc --> dto
  svc --> repo
  ctl -.->|"⚠ SaludController recibe bd.Responde<br/>sin pasar por un service"| repo
  repo -->|"SQL (pgx)"| bd

  linkStyle 11 stroke:#D32F2F,stroke-width:3px,color:#D32F2F

  classDef arranque fill:#455A64,stroke:#263238,color:#fff
  classDef http fill:#0277BD,stroke:#01579B,color:#fff
  classDef controller fill:#00838F,stroke:#006064,color:#fff
  classDef service fill:#558B2F,stroke:#33691E,color:#fff
  classDef repository fill:#E65100,stroke:#BF360C,color:#fff
  classDef soporte fill:#757575,stroke:#424242,color:#fff
  classDef externo fill:#ECEFF1,stroke:#455A64,color:#263238,stroke-dasharray:4 3
```

## Servicios, motor e importador

```mermaid
flowchart LR
  ctl["<b>controller</b><br/>internal/controller"]:::controller
  cli["<b>CLI importer</b><br/>cmd/importer/main.go"]:::arranque
  cat["<b>CatalogoService</b><br/>service/catalogo_service.go"]:::service
  ses["<b>SesionService</b><br/>service/sesion_service.go"]:::service
  mot["<b>MotorService</b><br/>service/motor_service.go"]:::service
  imp["<b>ImportacionService</b><br/>service/importacion_service.go"]:::service
  motor["<b>motor</b> (funciones puras)<br/>internal/motor"]:::motor
  importer["<b>importer</b><br/>internal/importer"]:::importer
  repo["<b>repository</b><br/>internal/repository"]:::repository
  cfg["<b>config</b><br/>internal/config"]:::soporte

  ctl --> cat
  ctl --> ses
  ctl --> imp
  cli --> imp
  cli --> cfg
  ses --> mot
  cat --> mot
  cat -->|"NivelDeReferencia, Estado"| motor
  mot -->|"Actualizar, ElegirVariante,<br/>RecomendarMision"| motor
  imp -->|"Analizar, Cargar"| importer
  importer -->|"DificultadInicial"| motor
  importer -->|"EntornoDemo / EntornoProd"| cfg
  repo -.->|"CargaPG satisface importer.Destino<br/>(sin import)"| importer
  repo -->|"⚠ ThetaInicial, EstadoSinEvidencia<br/>(valor de negocio dentro del repositorio)"| motor
  repo -->|"⚠ EntornoDemo en la regla de disponibilidad<br/>(regla de negocio dentro del SQL)"| cfg

  cli -->|"construye BaseDeDatos y CargaPG"| repo

  linkStyle 13,14 stroke:#D32F2F,stroke-width:3px,color:#D32F2F

  classDef arranque fill:#455A64,stroke:#263238,color:#fff
  classDef controller fill:#00838F,stroke:#006064,color:#fff
  classDef service fill:#558B2F,stroke:#33691E,color:#fff
  classDef motor fill:#6A1B9A,stroke:#4A148C,color:#fff
  classDef importer fill:#AD1457,stroke:#880E4F,color:#fff
  classDef repository fill:#E65100,stroke:#BF360C,color:#fff
  classDef soporte fill:#757575,stroke:#424242,color:#fff
```

## Servicios y repositorios

```mermaid
flowchart LR
  cat["<b>CatalogoService</b>"]:::service
  ses["<b>SesionService</b>"]:::service
  mot["<b>MotorService</b>"]:::service

  subgraph repos["internal/repository (pg_*.go)"]
    est["<b>EstudiantePG</b><br/>pg_estudiante.go"]:::repository
    comp["<b>CompetenciaPG</b><br/>pg_estudiante.go"]:::repository
    cont["<b>ContenidoPG</b><br/>pg_contenido.go"]:::repository
    mrp["<b>MotorPG</b><br/>pg_motor.go"]:::repository
    dec["<b>DecisionPG</b><br/>pg_decision.go"]:::repository
    sesp["<b>SesionPG</b><br/>pg_sesion.go"]:::repository
  end

  bd[("<b>BaseDeDatos</b><br/>conexion.go · pool pgx<br/>EnTransaccion · migraciones")]:::repository

  cat --> est
  cat --> comp
  cat --> cont
  cat --> mot
  ses --> cont
  ses --> sesp
  ses --> dec
  ses --> mot
  mot --> mrp
  mot --> comp
  mot --> dec
  mot --> sesp
  mot -->|"Transaccionador"| bd
  repos -->|"SQL (pgx)"| bd

  classDef service fill:#558B2F,stroke:#33691E,color:#fff
  classDef repository fill:#E65100,stroke:#BF360C,color:#fff
  style repos fill:#fff,stroke:#E65100,stroke-dasharray:6 4,color:#E65100
```

## Importación

```mermaid
flowchart LR
  xls[/"<b>banco.xlsx</b>"/]:::externo
  adm["<b>AdminController</b><br/>controller/admin_controller.go<br/>POST/GET /api/admin/importaciones"]:::controller
  cli["<b>CLI importer</b><br/>cmd/importer/main.go"]:::arranque
  imp["<b>ImportacionService</b><br/>service/importacion_service.go<br/>Ejecutar · Historial"]:::service
  importer["<b>importer</b><br/>internal/importer<br/>libro · reglas K · mapeador<br/>versiones (K15) · cargador"]:::importer
  impp["<b>ImportacionPG</b><br/>repository/pg_importacion.go"]:::repository
  carga["<b>CargaPG</b><br/>repository/pg_carga.go"]:::repository
  bd[("<b>BaseDeDatos</b><br/>conexion.go")]:::repository

  xls -->|"multipart"| adm
  xls -->|"-archivo"| cli
  adm --> imp
  cli --> imp
  imp -->|"Analizar(datos, entorno)"| importer
  imp -->|"Cargar(destino) en una transacción"| importer
  imp -->|"Registrar · VersionesExistentes"| impp
  imp -->|"destino: importer.Destino"| carga
  imp -->|"EnTransaccion"| bd
  impp --> bd
  carga --> bd

  classDef arranque fill:#455A64,stroke:#263238,color:#fff
  classDef controller fill:#00838F,stroke:#006064,color:#fff
  classDef service fill:#558B2F,stroke:#33691E,color:#fff
  classDef importer fill:#AD1457,stroke:#880E4F,color:#fff
  classDef repository fill:#E65100,stroke:#BF360C,color:#fff
  classDef externo fill:#ECEFF1,stroke:#455A64,color:#263238,stroke-dasharray:4 3
```

## Componentes

| Componente | Ruta | Qué hace |
| --- | --- | --- |
| arranque + DI | `cmd/api/main.go`, `aplicacion.go` | Lee config, migra, conecta y construye repositorios → servicios → controllers → router a mano. |
| router | `internal/router/router.go` | Tabla de rutas `/api/*` (públicas, de alumno, de admin) y cadena de middleware global. |
| middleware | `internal/middleware/middleware.go` | `Recuperar`, `Registrar`, `CORS`, `EstudianteActual` y `RequireAdmin` (ambos `TODO(auth)`; este deja pasar todo). |
| controller | `internal/controller/` | `AlumnoController`, `AdminController` y `SaludController`; traducen HTTP ↔ DTO y errores ↔ códigos HTTP. |
| dto | `internal/dto/dto.go` | Contrato JSON; un test lo compara con `docs/openapi.yaml`. |
| CatalogoService | `internal/service/catalogo_service.go` | Mundos, territorios, misiones, progreso, siguiente caso y alta de estudiante. |
| SesionService | `internal/service/sesion_service.go` | Iniciar sesión, paradas, respuestas, resultado y feedback. |
| MotorService | `internal/service/motor_service.go` | Elige variante, califica, actualiza θ y n, recomienda misión, registra decisiones. |
| ImportacionService | `internal/service/importacion_service.go` | Analiza, protege versiones (K15), carga en una transacción y lista el historial. |
| motor | `internal/motor/` | Funciones puras del Elo: `Probabilidad`, `Actualizar`, `ElegirVariante`, `RecomendarMision`. |
| importer | `internal/importer/` | Lee el Excel, valida (reglas K), mapea, calcula huellas y define el orden de carga (`Destino`). |
| repository | `internal/repository/` | Interfaces y 8 implementaciones `pg_*.go`, más `BaseDeDatos` (pool, transacciones, migraciones). |
| CLI importer | `cmd/importer/main.go` | Mismo flujo que la API por consola: validar o cargar. |
| config | `internal/config/config.go` | Variables de entorno (`DATABASE_URL`, `PUERTO`, `ENTORNO`, `ORIGENES_CORS`...). |

## Dependencias que rompen capas

Verificado leyendo los imports: ningún controller importa `repository`.

| # | Dependencia | Dónde | Por qué rompe |
| --- | --- | --- | --- |
| 1 | `SaludController` → `BaseDeDatos.Responde` | `cmd/api/aplicacion.go:59` | El controller consulta la base sin pasar por un service (función inyectada). |
| 2 | `repository` → `motor` | `repository/pg_estudiante.go:98-99` | El repositorio fija el valor inicial del alumno (`ThetaInicial`, `EstadoSinEvidencia`): conocimiento del motor dentro de la capa de datos. |
| 3 | `repository` → `config` | `repository/pg_carga.go:476-498` | `ActualizarDisponibilidad` codifica en SQL la regla «Disponible si tiene misiones validadas» según el entorno: regla de negocio en el repositorio. |

Observaciones sin marcar: `service` importa `dto` (los servicios devuelven tipos del contrato HTTP) y `middleware` llama a `CatalogoService` mediante una función inyectada.
