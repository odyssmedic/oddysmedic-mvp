# C1 · Contexto

OddysMedic es una sola caja: un tutor web donde el alumno resuelve casos clínicos por paradas y un motor Elo elige qué practica después.

```mermaid
flowchart LR
  est(["<b>Estudiante</b><br/>Alumno de medicina"]):::persona
  med(["<b>Equipo médico / admin de contenido</b><br/>Autores del banco de casos"]):::persona
  tec(["<b>Equipo técnico</b><br/>Desarrolladores y operación"]):::persona

  sis["<b>OddysMedic</b><br/>Tutor de razonamiento clínico:<br/>casos por paradas + motor adaptativo Elo"]:::sistema

  xls[/"<b>Banco de casos (banco.xlsx)</b><br/>Excel v1.1 del equipo médico"/]:::externo
  vercel["<b>Vercel</b><br/>Hosting estático del front (demo)"]:::externo

  est -->|"Resuelve casos y ve su progreso"| sis
  med -->|"Valida y carga el banco en /admin/carga"| sis
  tec -->|"Carga por CLI, migra el esquema, mantiene reglas"| sis
  med -->|"Edita"| xls
  xls -->|"Archivo .xlsx de entrada"| sis
  sis -.->|"Publica el front sin backend"| vercel

  classDef persona fill:#08427B,stroke:#052E56,color:#fff
  classDef sistema fill:#1168BD,stroke:#0B4884,color:#fff
  classDef externo fill:#ECEFF1,stroke:#455A64,color:#263238,stroke-dasharray:4 3
```

## Actores

| Actor | Qué hace con el sistema |
| --- | --- |
| Estudiante | Resuelve casos por paradas, recibe corrección y ve su progreso y la siguiente recomendación. Es anónimo: no hay login. |
| Equipo médico / admin de contenido | Edita el banco en Excel y lo valida y carga desde `/admin/carga`, con el reporte de hallazgos. |
| Equipo técnico | Carga con el CLI `importer`, aplica migraciones, mantiene las reglas del motor y opera el despliegue. |

## Sistemas externos

| Sistema | Relación |
| --- | --- |
| Banco de casos (`banco.xlsx`, v1.1) | Entrada de contenido. Es un archivo que se sube o se pasa al CLI, no una integración en línea. |
| Vercel | Aloja el front estático en modo demo (sin API). |

El código no llama a ningún otro servicio externo ni a un proveedor de identidad (`TODO(auth)`).
