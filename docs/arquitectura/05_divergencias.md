# Divergencias

Lo que el código real hace distinto de `docs/OddysMedic_diccionario_de_datos_y_mapeo.pdf`, y propuestas para el reparto de módulos. Cada punto está verificado en el código, en las migraciones o en `schema.sql`.

## 1. Código frente al PDF

| # | PDF | Código real |
| --- | --- | --- |
| 1 | 18 tablas de contenido + 7 de operación + 1 vista. | Hay una tabla más: `importacion` (migración 000004, D-19). |
| 2 | §7 no incluye estas columnas. | `decision_adaptativa.tipo`, `posicion_id`, `variante_elegida_id`, `detalle` (D-09); `intento.probabilidad_estimada`, `theta_antes`, `theta_despues` (D-10); `estado_competencia.actualizado_en`. |
| 3 | Describe FK simples. | Hay FK compuestas que repiten `pregunta_id` en `intento` y `posicion_variante` para garantizar que variante, opción y posición son de la misma pregunta; `evento_relacionado_id` usa `(id, caso_id)`. |
| 4 | `opcion.error_*_id`: «FK a recurso tipo Error». | La base solo exige FK a `recurso(id)`. Que sea de tipo Error lo comprueba solo el importador (`reglas_contenido.go`, K06). |
| 5 | `momento_uso` solo en Perla y FAQ. | Solo lo comprueba el importador (K28); la base no lo impide. |
| 6 | `regla_adaptacion`: reglas «si pasa esto, haz esto», que edita el equipo técnico. | La lógica está fija en `internal/motor`. La tabla solo da un `regla_id` a cada decisión (`pg_decision.go:70`, por `codigo`); `habilitada` y `parametros` no se leen. La llenan la migración 000005 (`MOT-0001..3`) y el importador (`RAD-*`). |
| 7 | `evidencia`: vista que cruza intentos con etiquetas. | La vista existe y coincide, pero ningún código Go la usa; el progreso se calcula desde `intento` y `decision_adaptativa`. |
| 8 | `estudiante.universidad_codigo` y `etapa_academica` alimentan el registro. | Existen pero la API solo crea alumnos anónimos (`INSERT INTO estudiante DEFAULT VALUES`); nunca se llenan. |
| 9 | Mundo «Disponible si tiene misiones validadas». | En entorno demo basta con tener misiones cargadas (D-15); en prod se exige validada y no demo (`pg_carga.go:476`). |
| 10 | `variante.dificultad_motor` y `n_respuestas` aparecen como contenido del banco. | Son estado del motor: la plataforma los reescribe en cada respuesta (`pg_motor.go:295`), en la misma tabla que carga el importador. |
| 11 | `estado_competencia` por código lógico (D9). | Coincide. Una FK no es posible (en `recurso`, `codigo` solo es único junto con `version`), así que desde la migración 000006 lo garantiza un disparador que se comporta como FK (error 23503): el código debe existir como recurso tipo Competencia y no se borra la última revisión de una competencia con estado guardado (D-32, T1). |

## 2. Reparto de módulos: propuestas

| # | Hallazgo | Propuesta |
| --- | --- | --- |
| A | **M3 ↔ M4 forman un ciclo**: `opcion.error_*_id` va de M3 a M4 y `vinculo_recurso.pregunta_id` va de M4 a M3. | Mover `vinculo_recurso` a M3 (o fusionar M3 y M4). M4 queda como hoja y desaparece el ciclo. |
| B | **M6 mezcla dos cosas**: `validacion` es dato editorial del banco y depende de cinco tablas de M2, M3, M4 y M5; `importacion` no tiene ninguna FK y no deja traza de qué filas cargó. | Separar «Validación editorial» (`validacion`, después de M5) de «Carga» (`importacion`, junto a `schema_migrations` como infraestructura). |
| C | **La vista `evidencia` no encaja en M8 por dependencias**: lee de M2, M3, M4, M5 y M7. | Mantenerla en M8 por función (analítica) y documentar que depende de cinco módulos, o crear un módulo de analítica aparte. |
| D | **Estado del motor dentro de contenido y de sesión**: `variante.dificultad_motor` y `n_respuestas` (M3) y `intento.theta_antes`, `theta_despues`, `probabilidad_estimada` (M7). | Mover la calibración a M8 (p. ej. `calibracion_variante(variante_id, d, n)`) para que el importador no toque estado del motor. Requiere una migración nueva. |
| E | **`estado_competencia.competencia_codigo` sin integridad referencial.** ✅ Resuelto en T1 con un disparador (migración 000006). | Si algún día se quiere una FK real: crear una tabla `competencia(codigo)` con la versión vigente y apuntar la FK a ella. |

## 3. Capas

El detalle y los números de línea están en [03_componentes_api.md](03_componentes_api.md) y [03_componentes_front.md](03_componentes_front.md).

- **API:** `SaludController` consulta la base sin service; `repository` importa `motor` y `config`. Los dos últimos contradicen la regla «los repositorios no tienen reglas de negocio» de `src/back/AGENTS.md`.
- **Front:** tres páginas importan de `ExplorarPages`. (`components/comunes.tsx` ya no importa del mock: `desarrollo.ts` pasó a `datos/` en T1.)
- **Despliegue:** no hay servidor de producción de la API definido; Vercel sirve solo la demo.
- **Seguridad:** `RequireAdmin` y `EstudianteActual` son `TODO(auth)`; hoy `/api/admin/*` y `/admin/carga` están abiertos.
