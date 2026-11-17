# C4 · Datos

El esquema real está en [`schema.sql`](schema.sql): `pg_dump --schema-only --no-owner --no-privileges` de la base `oddysmedic` (PostgreSQL 16.16, migraciones en la versión 5, sin estado `dirty`). Son 26 tablas de dominio, 1 vista (`evidencia`) y `schema_migrations`, que es solo infraestructura de golang-migrate.

```bash
docker exec oddysmedic-postgres-1 pg_dump -U oddys -d oddysmedic --schema-only --no-owner --no-privileges > docs/arquitectura/schema.sql
```

## Diagrama general

Cada flecha va del módulo que guarda la FK al módulo al que apunta. La línea punteada no es una FK: es una referencia lógica.

```mermaid
flowchart LR
  M1["<b>M1 Navegación y catálogos</b><br/>mundo · territorio · catalogo"]:::M1
  M2["<b>M2 Caso clínico</b><br/>caso · caso_etiqueta · evento · nodo"]:::M2
  M3["<b>M3 Preguntas</b><br/>pregunta · opcion · variante<br/>variante_dato · regla_dato"]:::M3
  M4["<b>M4 Recursos pedagógicos</b><br/>recurso · vinculo_recurso"]:::M4
  M5["<b>M5 Misiones</b><br/>mision · posicion · posicion_variante"]:::M5
  M6["<b>M6 Validación y carga</b><br/>validacion · importacion"]:::M6
  M7["<b>M7 Alumno y sesiones</b><br/>estudiante · sesion · intento<br/>feedback_sesion"]:::M7
  M8["<b>M8 Motor adaptativo</b><br/>estado_competencia · regla_adaptacion<br/>decision_adaptativa · vista evidencia"]:::M8

  M2 -->|"caso.tema_codigo · caso_etiqueta.etiqueta_codigo<br/>evento.momento_clinico, tipo_evento<br/>nodo.tipo_decision, grupo_equivalencia<br/>→ catalogo"| M1
  M3 -->|"pregunta.nodo_id → nodo<br/>variante_dato.evento_id, regla_dato.evento_id → evento"| M2
  M3 -->|"opcion.error_principal_id, error_secundario_id → recurso"| M4
  M4 -->|"vinculo_recurso.pregunta_id → pregunta"| M3
  M4 -->|"vinculo_recurso.nodo_id → nodo<br/>vinculo_recurso.caso_id → caso"| M2
  M4 -->|"vinculo_recurso.tema_codigo → catalogo"| M1
  M5 -->|"mision.territorio_codigo → territorio"| M1
  M5 -->|"mision.caso_id → caso"| M2
  M5 -->|"posicion.pregunta_id → pregunta<br/>posicion_variante.variante_id → variante"| M3
  M6 -->|"validacion.caso_id → caso"| M2
  M6 -->|"validacion.pregunta_id → pregunta<br/>validacion.variante_id → variante"| M3
  M6 -->|"validacion.recurso_id → recurso"| M4
  M6 -->|"validacion.mision_id → mision"| M5
  M7 -->|"estudiante.universidad_codigo<br/>sesion.proposito_exposicion → catalogo"| M1
  M7 -->|"sesion.mision_id → mision<br/>intento.posicion_id, variante_id → posicion_variante"| M5
  M7 -->|"intento.variante_id → variante<br/>intento.opcion_id → opcion"| M3
  M8 -->|"estado_competencia.estudiante_id → estudiante<br/>decision_adaptativa.estudiante_id → estudiante<br/>decision_adaptativa.sesion_origen_id, sesion_destino_id → sesion"| M7
  M8 -->|"decision_adaptativa.mision_elegida_id → mision<br/>decision_adaptativa.posicion_id → posicion"| M5
  M8 -->|"decision_adaptativa.variante_elegida_id → variante"| M3
  M8 -.->|"estado_competencia.competencia_codigo → recurso.codigo<br/>(lógico, SIN FK)"| M4

  classDef M1 fill:#E3F2FD,stroke:#1E88E5,stroke-width:2px,color:#0D47A1
  classDef M2 fill:#E8F5E9,stroke:#43A047,stroke-width:2px,color:#1B5E20
  classDef M3 fill:#FFF8E1,stroke:#F9A825,stroke-width:2px,color:#6D4C00
  classDef M4 fill:#F3E5F5,stroke:#8E24AA,stroke-width:2px,color:#4A148C
  classDef M5 fill:#E0F2F1,stroke:#00897B,stroke-width:2px,color:#004D40
  classDef M6 fill:#EFEBE9,stroke:#6D4C41,stroke-width:2px,color:#3E2723
  classDef M7 fill:#FFF3E0,stroke:#EF6C00,stroke-width:2px,color:#8A3F00
  classDef M8 fill:#E8EAF6,stroke:#3949AB,stroke-width:2px,color:#1A237E
```

## Por módulo

En los diagramas, las cajas con borde discontinuo son tablas de otro módulo (stub) y llevan el color de su módulo de origen.

### M1 · Navegación y catálogos

Mundos, territorios y el catálogo editable (temas, tipos de evento, universidades...).

```mermaid
erDiagram
  mundo:::M1 {
    text codigo PK
    text nombre
    text estado "Disponible / Próximamente"
    int orden
  }
  territorio:::M1 {
    text codigo PK
    text mundo_codigo FK
    text nombre
    text estado "Disponible / Próximamente"
    text icono
    int orden
  }
  catalogo:::M1 {
    text codigo PK
    text grupo "tema, etiqueta, tipo_evento, universidad..."
    text etiqueta
    text padre_codigo FK "autorreferencia"
    boolean activo
  }
  mundo ||--o{ territorio : "mundo_codigo"
  catalogo |o--o{ catalogo : "padre_codigo"

  classDef M1 fill:#E3F2FD,stroke:#1E88E5,stroke-width:2px,color:#0D47A1
```

### M2 · Caso clínico

El caso, su historia clínica (eventos) y los puntos de decisión (nodos).

```mermaid
erDiagram
  M1_catalogo["catalogo · M1"]:::S1 {
    text codigo PK
  }
  caso:::M2 {
    uuid id PK
    text codigo UK "UK (codigo, version)"
    int version UK
    text clave_excel UK
    text estado_editorial
    boolean es_demo
    text tema_codigo FK "privado"
    text titulo_interno "privado"
  }
  caso_etiqueta:::M2 {
    uuid caso_id PK, FK
    text etiqueta_codigo PK, FK
  }
  evento:::M2 {
    uuid id PK "UK (id, caso_id)"
    text clave_excel UK
    uuid caso_id FK
    int orden_clinico
    text momento_clinico FK
    text tipo_evento FK
    text dato
    text estado_dato
    uuid evento_relacionado_id FK "FK compuesta (evento_relacionado_id, caso_id)"
  }
  nodo:::M2 {
    uuid id PK
    text clave_excel UK
    uuid caso_id FK
    text tipo_decision FK
    text objetivo "privado"
    int corte
    text grupo_equivalencia FK
  }
  caso ||--o{ caso_etiqueta : "caso_id"
  caso ||--o{ evento : "caso_id"
  caso ||--o{ nodo : "caso_id"
  evento |o--o{ evento : "evento_relacionado_id"
  M1_catalogo ||--o{ caso : "tema_codigo"
  M1_catalogo ||--o{ caso_etiqueta : "etiqueta_codigo"
  M1_catalogo ||--o{ evento : "momento_clinico, tipo_evento"
  M1_catalogo ||--o{ nodo : "tipo_decision"
  M1_catalogo |o--o{ nodo : "grupo_equivalencia"

  classDef M2 fill:#E8F5E9,stroke:#43A047,stroke-width:2px,color:#1B5E20
  classDef S1 fill:#fff,stroke:#1E88E5,stroke-width:2px,stroke-dasharray:4 3,color:#0D47A1
```

### M3 · Preguntas

Pregunta por nodo, sus opciones y las variantes con la lista blanca de datos visibles.

```mermaid
erDiagram
  M2_nodo["nodo · M2"]:::S2 {
    uuid id PK
  }
  M2_evento["evento · M2"]:::S2 {
    uuid id PK
  }
  M4_recurso["recurso · M4"]:::S4 {
    uuid id PK
  }
  pregunta:::M3 {
    uuid id PK
    text codigo UK "UK (codigo, version)"
    int version UK
    text clave_excel UK
    text estado_editorial
    boolean es_demo
    uuid nodo_id FK
    text enunciado
    text modo_datos
  }
  opcion:::M3 {
    uuid id PK "UK (id, pregunta_id)"
    text clave_excel UK
    uuid pregunta_id FK "UK (pregunta_id, orden)"
    int orden
    boolean es_correcta "una por pregunta (índice parcial)"
    uuid error_principal_id FK
    uuid error_secundario_id FK
  }
  variante:::M3 {
    uuid id PK "UK (id, pregunta_id)"
    text codigo UK "UK (codigo, version)"
    int version UK
    text clave_excel UK
    uuid pregunta_id FK
    text nombre
    text dificultad_editorial
    numeric dificultad_motor
    int n_respuestas
  }
  variante_dato:::M3 {
    uuid id PK
    text clave_excel UK
    uuid variante_id FK "UK (variante_id, orden_visual)"
    text campo_caso
    uuid evento_id FK
    text funcion
    int orden_visual
  }
  regla_dato:::M3 {
    uuid id PK
    text clave_excel UK
    uuid pregunta_id FK
    text campo_caso
    uuid evento_id FK
    text permiso
  }
  M2_nodo ||--o{ pregunta : "nodo_id"
  pregunta ||--o{ opcion : "pregunta_id"
  pregunta ||--o{ variante : "pregunta_id"
  variante ||--o{ variante_dato : "variante_id"
  pregunta ||--o{ regla_dato : "pregunta_id"
  M2_evento |o--o{ variante_dato : "evento_id"
  M2_evento |o--o{ regla_dato : "evento_id"
  M4_recurso |o--o{ opcion : "error_principal_id, error_secundario_id"

  classDef M3 fill:#FFF8E1,stroke:#F9A825,stroke-width:2px,color:#6D4C00
  classDef S2 fill:#fff,stroke:#43A047,stroke-width:2px,stroke-dasharray:4 3,color:#1B5E20
  classDef S4 fill:#fff,stroke:#8E24AA,stroke-width:2px,stroke-dasharray:4 3,color:#4A148C
```

### M4 · Recursos pedagógicos

Competencias, errores, perlas y FAQ, y sus vínculos a cada destino.

```mermaid
erDiagram
  M1_catalogo["catalogo · M1"]:::S1 {
    text codigo PK
  }
  M2_caso["caso · M2"]:::S2 {
    uuid id PK
  }
  M2_nodo["nodo · M2"]:::S2 {
    uuid id PK
  }
  M3_pregunta["pregunta · M3"]:::S3 {
    uuid id PK
  }
  recurso:::M4 {
    uuid id PK
    text codigo UK "UK (codigo, version)"
    int version UK
    text clave_excel UK
    text estado_editorial
    boolean es_demo
    text tipo "Competencia, Error, Prerrequisito, Perla, FAQ"
    text titulo
    text gravedad
  }
  vinculo_recurso:::M4 {
    uuid id PK
    text clave_excel UK
    uuid recurso_id FK
    text rol "Principal, Secundaria, Prerrequisito, Apoyo"
    uuid pregunta_id FK "exactamente un destino (CHECK)"
    uuid nodo_id FK
    uuid caso_id FK
    text tema_codigo FK
    uuid recurso_destino_id FK
    text momento_uso
  }
  recurso ||--o{ vinculo_recurso : "recurso_id"
  recurso |o--o{ vinculo_recurso : "recurso_destino_id"
  M3_pregunta |o--o{ vinculo_recurso : "pregunta_id"
  M2_nodo |o--o{ vinculo_recurso : "nodo_id"
  M2_caso |o--o{ vinculo_recurso : "caso_id"
  M1_catalogo |o--o{ vinculo_recurso : "tema_codigo"

  classDef M4 fill:#F3E5F5,stroke:#8E24AA,stroke-width:2px,color:#4A148C
  classDef S1 fill:#fff,stroke:#1E88E5,stroke-width:2px,stroke-dasharray:4 3,color:#0D47A1
  classDef S2 fill:#fff,stroke:#43A047,stroke-width:2px,stroke-dasharray:4 3,color:#1B5E20
  classDef S3 fill:#fff,stroke:#F9A825,stroke-width:2px,stroke-dasharray:4 3,color:#6D4C00
```

### M5 · Misiones

La misión recorta un tramo del caso en posiciones, cada una con sus variantes permitidas.

```mermaid
erDiagram
  M1_territorio["territorio · M1"]:::S1 {
    text codigo PK
  }
  M2_caso["caso · M2"]:::S2 {
    uuid id PK
  }
  M3_pregunta["pregunta · M3"]:::S3 {
    uuid id PK
  }
  M3_variante["variante · M3"]:::S3 {
    uuid id PK
  }
  mision:::M5 {
    uuid id PK
    text codigo UK "UK (codigo, version)"
    int version UK
    text clave_excel UK
    text estado_editorial
    boolean es_demo
    text territorio_codigo FK
    uuid caso_id FK
    text titulo_publico
    int orden_inicio
    int orden_fin
    int nivel_progresion
    text feedback_aprendizaje
  }
  posicion:::M5 {
    uuid id PK "UK (id, pregunta_id)"
    uuid mision_id FK "UK (mision_id, orden)"
    int orden
    uuid pregunta_id FK
  }
  posicion_variante:::M5 {
    uuid id PK
    text clave_excel UK
    uuid posicion_id FK "UK (posicion_id, variante_id)"
    uuid variante_id FK
    uuid pregunta_id FK "FK compuestas con posicion y variante"
    boolean por_defecto "una por posición (índice parcial)"
  }
  M1_territorio ||--o{ mision : "territorio_codigo"
  M2_caso ||--o{ mision : "caso_id"
  mision ||--o{ posicion : "mision_id"
  posicion ||--o{ posicion_variante : "posicion_id, pregunta_id"
  M3_pregunta ||--o{ posicion : "pregunta_id"
  M3_variante ||--o{ posicion_variante : "variante_id, pregunta_id"

  classDef M5 fill:#E0F2F1,stroke:#00897B,stroke-width:2px,color:#004D40
  classDef S1 fill:#fff,stroke:#1E88E5,stroke-width:2px,stroke-dasharray:4 3,color:#0D47A1
  classDef S2 fill:#fff,stroke:#43A047,stroke-width:2px,stroke-dasharray:4 3,color:#1B5E20
  classDef S3 fill:#fff,stroke:#F9A825,stroke-width:2px,stroke-dasharray:4 3,color:#6D4C00
```

### M6 · Validación y carga

Dictámenes de los revisores y el historial de cada validación o carga del banco.

```mermaid
erDiagram
  M2_caso["caso · M2"]:::S2 {
    uuid id PK
  }
  M3_pregunta["pregunta · M3"]:::S3 {
    uuid id PK
  }
  M3_variante["variante · M3"]:::S3 {
    uuid id PK
  }
  M4_recurso["recurso · M4"]:::S4 {
    uuid id PK
  }
  M5_mision["mision · M5"]:::S5 {
    uuid id PK
  }
  validacion:::M6 {
    uuid id PK
    text clave_excel UK
    uuid caso_id FK "exactamente un objeto (CHECK)"
    uuid pregunta_id FK
    uuid variante_id FK
    uuid mision_id FK
    uuid recurso_id FK
    text revisor_id
    date fecha
    text decision
    boolean es_simulada
  }
  importacion:::M6 {
    uuid id PK "sin FK: tabla aislada"
    text archivo
    text entorno "demo / prod"
    text estado
    jsonb resumen
    timestamptz creado_en
  }
  M2_caso |o--o{ validacion : "caso_id"
  M3_pregunta |o--o{ validacion : "pregunta_id"
  M3_variante |o--o{ validacion : "variante_id"
  M5_mision |o--o{ validacion : "mision_id"
  M4_recurso |o--o{ validacion : "recurso_id"

  classDef M6 fill:#EFEBE9,stroke:#6D4C41,stroke-width:2px,color:#3E2723
  classDef S2 fill:#fff,stroke:#43A047,stroke-width:2px,stroke-dasharray:4 3,color:#1B5E20
  classDef S3 fill:#fff,stroke:#F9A825,stroke-width:2px,stroke-dasharray:4 3,color:#6D4C00
  classDef S4 fill:#fff,stroke:#8E24AA,stroke-width:2px,stroke-dasharray:4 3,color:#4A148C
  classDef S5 fill:#fff,stroke:#00897B,stroke-width:2px,stroke-dasharray:4 3,color:#004D40
```

### M7 · Alumno y sesiones

El alumno, cada exposición a una misión, cada respuesta y la opinión de cierre.

```mermaid
erDiagram
  M1_catalogo["catalogo · M1"]:::S1 {
    text codigo PK
  }
  M3_variante["variante · M3"]:::S3 {
    uuid id PK
  }
  M3_opcion["opcion · M3"]:::S3 {
    uuid id PK
  }
  M5_mision["mision · M5"]:::S5 {
    uuid id PK
  }
  M5_posicion_variante["posicion_variante · M5"]:::S5 {
    uuid id PK
  }
  estudiante:::M7 {
    uuid id PK
    text universidad_codigo FK
    text etapa_academica
    timestamptz creado_en
  }
  sesion:::M7 {
    uuid id PK
    uuid estudiante_id FK
    uuid mision_id FK
    timestamptz inicio
    timestamptz fin
    text estado "En curso, Finalizada, Abandonada"
    text modo "Aprendizaje / Examen"
    text proposito_exposicion FK
    boolean es_demo
  }
  intento:::M7 {
    uuid id PK
    uuid sesion_id FK "UK (sesion_id, posicion_id)"
    uuid posicion_id FK
    uuid variante_id FK
    uuid pregunta_id FK
    uuid opcion_id FK
    text tipo_respuesta
    text resultado
    timestamptz mostrado_en
    timestamptz respondido_en
    numeric theta_antes
    numeric theta_despues
  }
  feedback_sesion:::M7 {
    uuid sesion_id PK, FK
    int calificacion "1 a 5"
    text comentario
  }
  M1_catalogo |o--o{ estudiante : "universidad_codigo"
  M1_catalogo |o--o{ sesion : "proposito_exposicion"
  estudiante ||--o{ sesion : "estudiante_id"
  M5_mision ||--o{ sesion : "mision_id"
  sesion ||--o{ intento : "sesion_id"
  sesion ||--o| feedback_sesion : "sesion_id"
  M5_posicion_variante ||--o{ intento : "posicion_id, variante_id"
  M3_variante ||--o{ intento : "variante_id, pregunta_id"
  M3_opcion |o--o{ intento : "opcion_id, pregunta_id"

  classDef M7 fill:#FFF3E0,stroke:#EF6C00,stroke-width:2px,color:#8A3F00
  classDef S1 fill:#fff,stroke:#1E88E5,stroke-width:2px,stroke-dasharray:4 3,color:#0D47A1
  classDef S3 fill:#fff,stroke:#F9A825,stroke-width:2px,stroke-dasharray:4 3,color:#6D4C00
  classDef S5 fill:#fff,stroke:#00897B,stroke-width:2px,stroke-dasharray:4 3,color:#004D40
```

### M8 · Motor adaptativo

La memoria del tutor (θ y n por competencia), las reglas y cada decisión explicada.

```mermaid
erDiagram
  M3_variante["variante · M3"]:::S3 {
    uuid id PK
  }
  M4_recurso["recurso · M4"]:::S4 {
    text codigo "competencia (COM-xxxx)"
  }
  M5_mision["mision · M5"]:::S5 {
    uuid id PK
  }
  M5_posicion["posicion · M5"]:::S5 {
    uuid id PK
  }
  M7_estudiante["estudiante · M7"]:::S7 {
    uuid id PK
  }
  M7_sesion["sesion · M7"]:::S7 {
    uuid id PK
  }
  estado_competencia:::M8 {
    uuid estudiante_id PK, FK
    text competencia_codigo PK "lógico, sin FK"
    numeric theta
    int n
    text estado
    timestamptz actualizado_en
  }
  regla_adaptacion:::M8 {
    uuid id PK
    text codigo UK "UK (codigo, version)"
    int version UK
    text clave_excel UK
    int prioridad
    jsonb parametros
    boolean habilitada
    text version_motor
  }
  decision_adaptativa:::M8 {
    uuid id PK
    uuid estudiante_id FK
    uuid sesion_origen_id FK
    uuid sesion_destino_id FK
    uuid regla_id FK
    uuid mision_elegida_id FK
    text tipo "Misión / Variante"
    uuid posicion_id FK
    uuid variante_elegida_id FK
    text motivo
    jsonb detalle
  }
  evidencia["evidencia · VISTA"]:::M8 {
    uuid intento_id
    uuid estudiante_id
    text competencia_codigo
    text rol
    boolean correcta
    text error_codigo
    text caso_codigo
    bigint previas_caso
    bigint previas_pregunta
  }
  M7_estudiante ||--o{ estado_competencia : "estudiante_id"
  M7_estudiante ||--o{ decision_adaptativa : "estudiante_id"
  M7_sesion |o--o{ decision_adaptativa : "sesion_origen_id"
  M7_sesion |o--o{ decision_adaptativa : "sesion_destino_id"
  regla_adaptacion ||--o{ decision_adaptativa : "regla_id"
  M5_mision ||--o{ decision_adaptativa : "mision_elegida_id"
  M5_posicion |o--o{ decision_adaptativa : "posicion_id"
  M3_variante |o--o{ decision_adaptativa : "variante_elegida_id"
  M4_recurso |o..o{ estado_competencia : "competencia_codigo (lógico)"

  classDef M8 fill:#E8EAF6,stroke:#3949AB,stroke-width:2px,color:#1A237E
  classDef S3 fill:#fff,stroke:#F9A825,stroke-width:2px,stroke-dasharray:4 3,color:#6D4C00
  classDef S4 fill:#fff,stroke:#8E24AA,stroke-width:2px,stroke-dasharray:4 3,color:#4A148C
  classDef S5 fill:#fff,stroke:#00897B,stroke-width:2px,stroke-dasharray:4 3,color:#004D40
  classDef S7 fill:#fff,stroke:#EF6C00,stroke-width:2px,stroke-dasharray:4 3,color:#8A3F00
```

La vista `evidencia` cruza `intento` y `sesion` (M7), `pregunta` y `opcion` (M3), `nodo` y `caso` (M2), `vinculo_recurso` y `recurso` (M4) y `mision` (M5). No tiene FK y ningún código Go la consulta.

## Quién escribe y quién usa cada módulo

| Módulo | Tablas | Quién escribe | Servicio de la API que lo usa |
| --- | --- | --- | --- |
| M1 | `mundo`, `territorio`, `catalogo` | Importador (`CargaPG`); el `icono` de `territorio` lo puede fijar a mano el equipo técnico y el importador lo respeta | `CatalogoService` (lee mundos y territorios); `MotorService` (consulta `catalogo`); `ImportacionService` (escribe) |
| M2 | `caso`, `caso_etiqueta`, `evento`, `nodo` | Importador | `SesionService` (caso y eventos de cada parada); `CatalogoService` (detalle de misión); `ImportacionService` |
| M3 | `pregunta`, `opcion`, `variante`, `variante_dato`, `regla_dato` | Importador; la plataforma escribe `variante.dificultad_motor` y `n_respuestas` | `SesionService` (pregunta, opciones, datos autorizados, resolución); `MotorService` (califica y calibra); `ImportacionService` |
| M4 | `recurso`, `vinculo_recurso` | Importador | `MotorService` (competencia principal, errores del alumno); `CatalogoService` (lista de competencias); `ImportacionService` |
| M5 | `mision`, `posicion`, `posicion_variante` | Importador | `CatalogoService` (misiones); `SesionService` (paradas); `MotorService` (posiciones, misiones habilitadas); `ImportacionService` |
| M6 | `validacion`, `importacion` | `validacion`: importador (`CargaPG`); `importacion`: `ImportacionService` (`ImportacionPG`), tanto desde la API como desde el CLI | `ImportacionService` |
| M7 | `estudiante`, `sesion`, `intento`, `feedback_sesion` | Plataforma | `CatalogoService` (alta de estudiante, progreso); `SesionService` (sesión, respuesta, feedback); `MotorService` (sesión, intentos) |
| M8 | `estado_competencia`, `regla_adaptacion`, `decision_adaptativa`, vista `evidencia` | Plataforma (`estado_competencia`, `decision_adaptativa`); equipo técnico (`regla_adaptacion`: migración 000005, reglas `MOT-*`) e importador (reglas `RAD-*` del Excel); la vista no la escribe nadie | `MotorService`; `SesionService` (decisión de la parada); `CatalogoService` (progreso y recomendación); `evidencia`: ninguno |
| Infra | `schema_migrations` | golang-migrate al iniciar la API (`MIGRAR_AL_INICIAR`) | `repository/conexion.go` |
