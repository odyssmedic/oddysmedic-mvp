# Reporte · Tarea 3 — Diagnóstico de inicio, preguntas tipo examen, perla clínica y pulido

Rama `t3-experiencia` (desde `t2-demo`). Sin push. Decisiones completas en `docs/DECISIONES.md` (D-43 a D-47).

## 0. Corrección del motor: nada de continuaciones sin haber empezado la historia (D-43)

- **Regla:** una misión cuyo tramo no empieza al inicio de la historia solo se recomienda si el alumno completó antes
  una misión anterior **del mismo caso**. Aplica a la regla 0, la 1 y la 2 y a la lista de misiones habilitadas.
- **Campos usados:** `mision.orden_inicio` y `mision.nivel_progresion`. La misión A *precede* a M (mismo caso, por
  código lógico) si `A.orden_inicio < M.orden_inicio`, o si son iguales y `A.nivel_progresion < M.nivel_progresion`.
  M es *continuación* si existe alguna misión visible que la precede.
- **Ejemplos del banco:** MIS-0020 «Vigilar la corrección y preparar el alta» (Óscar) continúa MIS-0010; MIS-0021
  (Valeria) continúa MIS-0015.
- **Explorar:** siguen visibles y jugables. Muestran «Continúa la historia de Óscar» y, si no jugó la anterior,
  «Te recomendamos empezar por «Confusión y sed en un adulto mayor»» con enlace (capturas `continuacion-*`).
- **Pruebas:** `cmd/api/continuacion_test.go` (con control negativo: sin el filtro falla con MIS-0021) y el e2e
  `07-experiencia-t3`.
- **Primera recomendación del alumno nuevo:** **«Fiebre y deterioro general» (MIS-0015, Valeria)**, regla 0 · motivo:
  «esta misión practica competencias en las que todavía no tenemos datos tuyos». No es una continuación.

## 1. Diagnóstico de inicio y tutorial (D-44, D-46)

- `DIAGNOSTICO_MISIONES = 5` (0 lo desactiva). Regla 0 = `MOT-0004`: prioriza misiones visibles y permitidas con más
  competencias con n = 0; desempata por P más cercana a 0,5. Cada decisión queda en `decision_adaptativa` con su
  `regla_id`. Indicador «Conociendo tu nivel · misión 2 de 5» en inicio y ficha de misión; sin «examen» ni «evaluación»
  (probado). Tras la quinta misión vuelven las reglas 1 y 2.
- Tutorial de 5 indicaciones sobre la pantalla real (historia, pregunta, seguridad, «No sé», corrección), solo en la
  primera misión; se salta; guardado en `estudiante.tutorial_completado`; «Reiniciar este perfil» lo reactiva; Bruno
  nace con el tutorial completado. Endpoint `POST /api/tutorial/completar`.

## 2. Preguntas tipo examen como refuerzo (D-45)

**Migraciones:** `000008_diagnostico_y_tutorial` (reglas `MOT-0004` y `MOT-0005`, `estudiante.tutorial_completado`) y
`000009_preguntas_examen`.

**Cómo se modeló la parada de refuerzo (decisión D-45):**

- `pregunta.formato` admite `Examen` y `pregunta.nodo_id` es opcional con
  `CHECK ((formato = 'Examen') = (nodo_id IS NULL))`: examen ⇒ sin nodo; cualquier otro formato ⇒ nodo obligatorio.
- El refuerzo **es un intento más**: `intento.tipo_parada` (`Caso`/`Refuerzo`), `intento.posicion_id` opcional y
  `intento.orden_refuerzo` (1, 2…), con un CHECK de coherencia y un índice único por sesión. Usa el mismo camino
  (`RegistrarRespuesta`, transacción, θ/d/n, feedback inmediato).
- El plan queda en `decision_adaptativa` (`tipo = 'Refuerzo'`, regla `MOT-0005`, detalle con competencia, fallos y
  pregunta).
- Flujo: al responder la última parada de caso, si hubo ≥ 1 fallo se elige la competencia con más fallos y 1–2
  preguntas de examen (`min(2, fallos)`); si no hay preguntas de esa competencia se omite; si acertó todo no hay
  refuerzo. La sesión termina al responder la última de refuerzo. El `resumen` del resultado cuenta solo el caso.
- API: `Parada.tipo` / `ParadaDeRuta.tipo` / `ParadaResuelta.tipo` (`Caso` | `Refuerzo`); la de refuerzo no trae paciente
  ni datos y antes de responder no trae corrección (probado en el contrato de visibilidad, ahora con refuerzos).

**Importador.** Excel aparte con la hoja `PREGUNTAS_EXAMEN` (`docs/DICCIONARIO_PREGUNTAS_EXAMEN.md`); `/admin/carga` y
`cmd/importer` lo detectan (hoja presente y sin `CASOS_MAESTROS`). Reglas X01–X08 (claves, obligatorios, correcta A–D,
opciones distintas, estado/demo, referencias a competencia y errores contra la base, «Validado» no admitido, dificultad
y tiempo). Reutiliza K15 y huellas. En producción solo entra lo `Validado` y real (hoy ninguna).

**Contenido de ejemplo** — `docs/banco_examen_ejemplo.xlsx` (lo genera `cmd/generar_banco_examen`). 8 preguntas de
Endocrinología, reformuladas de preguntas de caso (mismas explicaciones y «Para recordar»; solo se reescribe el
enunciado para que se entienda sin el caso). Todas `es_demo = Sí`, Borrador, «ejemplo técnico, pendiente de reemplazo
por ENAM».

| Pregunta | Competencia | Pregunta de origen |
| --- | --- | --- |
| EXA-0001 | Manejo terapéutico | PRE-0034 (hipertensión con albuminuria A3 en diabetes) |
| EXA-0002 | Manejo terapéutico | PRE-0036 (protección renal con SGLT2) |
| EXA-0003 | Toma de decisiones | PRE-0070 (TSH < 10 asintomático, anti-TPO) |
| EXA-0004 | Interpretación de resultados | PRE-0096 (clasificar la hiponatremia) |
| EXA-0005 | Selección de pruebas | PRE-0076 (antes de levotiroxina en hipotiroidismo central) |
| EXA-0006 | Priorización | PRE-0009 (potasio antes de la insulina) |
| EXA-0007 | Prevención | PRE-0007 (cribado renal en DM2) |
| EXA-0008 | Diagnóstico diferencial | PRE-0097 (qué comprobar antes de etiquetar SIAD) |

7 competencias distintas, con Manejo terapéutico (2 preguntas, la más jugada).

## 3. Perla clínica (D-47)

- Tarjeta «Perla clínica» en el resultado: perlas con `momento_uso = Fin de misión` ligadas a cualquier pregunta de la
  misión, sin duplicados; sin perlas no se muestra. Perla «Tras error» automática dentro de la corrección solo si el alumno
  falla eligiendo la opción cuyo error la dispara. Nota «Contenido sin validación médica» mientras no estén validadas.
- **La API nunca las manda antes de responder:** el vigilante de `contrato_test.go` prohíbe las claves `perla`/`perlas` y
  el texto de cualquier perla (y de las explicaciones de examen) en respuestas previas a la corrección.
- **Misiones visibles con perla «Fin de misión»:** MIS-0003, 0004, 0005, 0006, 0011, 0013, 0017, 0022, 0030, 0031, 0033 y
  0034 (12). PER-0001 es «Bajo solicitud» en MIS-0001 y no entra en la tarjeta.
- **Perlas «Tras error»:** PER-0001 (error ERR-0001) y PER-0002 (ERR-0003); p. ej. MIS-0001, parada 1, opción 2.

## 4. Pulido

- Inicio del alumno nuevo: la fila final del grid absorbe la altura de la columna derecha, así que «Misiones recientes»
  queda pegada a «Tu siguiente misión» (375/768/1280; ver `nuevo-inicio-*`).
- «Tus competencias» del inicio: primero la del refuerzo recomendado, luego las de menor nivel con evidencia, al final
  las sin evidencia. Bruno: **Manejo terapéutico (28 %) arriba**, tras ajustar el sembrador para que su error repetido solo
  se cometa en esa competencia (el motor refuerza la competencia de la última vez).

## Bruno (sembrador)

Ahora no juega continuaciones sin su anterior, responde las paradas de refuerzo y empieza con el tutorial completado.
La historia cambió, así que se volvió a buscar semilla: **37** (antes 29; 70 semillas probadas). Su siguiente misión es el
refuerzo «Metas clínicas y opciones de tratamiento» (MIS-0031, regla `error_repetido`, competencia Manejo terapéutico).

## Pruebas

- Back (contra `oddysmedic_test`): `go vet ./... && go test ./...` en verde. Nuevas: continuación, diagnóstico, tutorial,
  perla, refuerzo (`cmd/api/refuerzo_test.go`), importador de examen (unitarias y contra la base), sembrador, esquema
  (restricciones nuevas) y contrato de visibilidad ampliado.
- Front: `tsc` (con el `tsconfig` de `HEAD`; el `ignoreDeprecations` sin commitear del usuario no se tocó), `vite build`,
  e2e `demo` (2) y `api` (19), incluido `07-experiencia-t3`: indicador y regla de diagnóstico en las primeras 5, nunca
  empieza por continuación, explorar con sugerencia, tutorial una sola vez, perla tras error y en resultado, refuerzo al
  fallar y no al acertar todo.
- La demo sin servidor (Vercel) no tiene tutorial, perlas ni refuerzo: son del banco real.

## Capturas (375 / 768 / 1280) — `docs/verificacion/capturas_t3/`

`nuevo-inicio`, `tutorial-paso1`, `tutorial-paso3`, `continuacion-explorar`, `continuacion-ficha`, `refuerzo-pregunta`,
`refuerzo-correccion`, `resultado-perla`, `correccion-perla-tras-error`, `bruno-inicio`. Revisadas a ojo: sin scroll
horizontal; la tarjeta del tutorial se aparta del elemento señalado y no lo tapa.

## Demo lista

`scripts/preparar_demo.sh` carga el banco de casos y `banco_examen_ejemplo.xlsx`, reinicia el progreso y siembra a Bruno
(se corrió al final, después de los e2e). Confirmado por la API: ver sección siguiente.

## Pendiente / límites

- El banco de examen es de ejemplo (borrador); el real (ENAM) y su validación médica llegan después. «Validado» no se
  admite en este archivo hasta tener hoja de validación.
- Docker Desktop se reinició varias veces en la sesión; no hubo fallos de Docker en esta tarea.
