# Diccionario · hoja `PREGUNTAS_EXAMEN`

Banco de **preguntas tipo examen** que el motor usa como **refuerzo** al final de una misión (D-45). Vive en un
Excel **aparte** del banco de casos (`docs/banco_examen_ejemplo.xlsx` es el ejemplo). Se carga igual que el banco de
casos: pantalla `/admin/carga` o `go run ./cmd/importer -archivo <archivo>.xlsx -modo cargar -entorno demo`.

Un archivo es «de examen» si trae la hoja `PREGUNTAS_EXAMEN` y **no** trae `CASOS_MAESTROS`. Las hojas de ayuda
(`LEEME`…) se ignoran. **Orden de carga:** primero el banco de casos (de él salen las competencias y los errores
que las preguntas citan), después este archivo.

Cada **fila** es una pregunta completa. El importador la convierte en: una pregunta de formato `Examen` (sin nodo),
cuatro opciones, **una** variante «Estándar» y un vínculo «Principal» a su competencia.

| Columna | Obligatoria | Qué lleva | Regla |
| --- | --- | --- | --- |
| `pregunta_rev` | sí | Clave de la revisión: `EXA-0001-v01` | X01: debe ser `id_pregunta` + `-v` + versión de dos dígitos; única |
| `id_pregunta` | sí | Identidad lógica: `EXA-0001` | X01: prefijo `EXA` + 4 dígitos (no choca con `PRE-`) |
| `version` | sí | Entero desde 1 | X01 |
| `competencia_rev` | sí | Clave de la competencia **Principal** en la base: `COM-0009-v02` | X06: debe existir en la base |
| `enunciado` | sí | La pregunta, **autosuficiente** (sin paciente ni datos) | X02 |
| `opcion_a` … `opcion_d` | sí | Texto de las cuatro opciones | X02 (las cuatro) y X04 (sin textos repetidos) |
| `correcta` | sí | Letra de la correcta: `A`, `B`, `C` o `D` | X03 |
| `explicacion_a` … `explicacion_d` | no | Por qué esa opción es correcta o no (se ve **tras responder**) | — |
| `error_a` … `error_d` | no | Clave del error probable de esa opción: `ERR-0007-v01` | X06: debe existir en la base |
| `explicacion` | sí | Explicación general (solo tras responder) | X02 |
| `retroalimentacion` | no | «Para recordar» (solo tras responder) | — |
| `fuente_opcional` | no | Fuente real de la pregunta (`ENAM 2023`). Si trae valor, se muestra tal cual en la parada de refuerzo | — |
| `pregunta_origen` | no | Para las preguntas de **ejemplo**: código de la pregunta de caso de la que se reformuló (`PRE-0034`). Sin fuente real, la parada dice «Práctica basada en el caso de <paciente>» | X09: forma `PRE-0000` |
| `estado_editorial` | sí | Borrador, Listo para revisión, Observado, Validado o Retirado | X05; **«Validado» no se admite aquí** (X07: no hay hoja `VALIDACION`) |
| `es_demo` | sí | `Sí` o `No` | X05 |
| `nota` | no | Nota interna del equipo (no se importa) | — |
| `dificultad_estimada` | no | Básica, Intermedia (por defecto) o Avanzada; fija el `d` inicial de la variante | X08 |
| `tiempo_estimado_s` | no | Segundos estimados (por defecto 90) | X08 |

**Producción:** solo entra lo que tenga `es_demo = No` **y** estado «Validado»; como «Validado» no se admite en este
archivo, hoy en producción no entra ninguna (el reporte lo avisa con el número de preguntas omitidas).

**Qué ve el alumno:** el enunciado y las cuatro opciones (sin paciente, sin datos). Tras responder: la corrección con
la misma estructura de siempre (explicación de la opción elegida, explicación general, «Para recordar», error probable).
**Nunca** antes de responder: `correcta`, `explicacion*`, `retroalimentacion` ni `error_*`.

**Claves derivadas** (las genera el importador, no van en el Excel): opciones `OPE-0001-v01-A`…, variante
`VAE-0001-v01`, vínculo `VIE-0001-v01`.
