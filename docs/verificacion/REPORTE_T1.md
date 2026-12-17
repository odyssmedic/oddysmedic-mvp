# Reporte T1 · Verificación de punta a punta del núcleo de OddysMedic

Fecha: 17 de diciembre de 2026 · Rama `t1-verificacion` (en los tres repos: raíz, `src/back`, `src/front`) · Sin `push`.

**Resultado en una línea:** el núcleo funcionaba casi todo como estaba escrito. El motor coincide con el pseudocódigo
número por número, el banco real carga y es idempotente, los datos privados no viajan. Se arregló una cosa del
modelo (competencias sin integridad referencial), tres cosas de la interfaz móvil y una de límites del front
(el mock). Todo lo demás quedó en pruebas automáticas que se repiten con un comando.

## Cómo repetirlo

```bash
# Desde MVP/ (Docker encendido). Todo en uno:
bash docs/verificacion/verificar.sh

# O por partes:
docker compose down -v && docker compose up -d --build                  # A. desde cero
cd src/back
export DATABASE_URL="postgres://oddys:oddys_local@localhost:54330/oddysmedic?sslmode=disable"
go run ./cmd/importer -archivo ../../docs/banco.xlsx -modo cargar        # B. carga por CLI
TEST_DATABASE_URL="$DATABASE_URL" go test -count=1 ./...                 # D, E, F y el resto del backend
TEST_DATABASE_URL="$DATABASE_URL" go test ./cmd/api -run TestSimulacion -v   # solo la simulación del motor
cd ../front
npx tsc --noEmit && npm run build && npx playwright test --project=demo
E2E_FRONT_URL=http://localhost:5173 npx playwright test --project=api    # C y G (incluye las capturas)
python -I ../../docs/verificacion/scripts/comparar_excel_api.py          # Excel vs API (34 misiones)
```

Aviso sobre el front: en el árbol de trabajo hay un cambio **sin commitear** tuyo en `src/front/tsconfig.json`
(`"ignoreDeprecations": "6.0"`). Con el TypeScript instalado (5.9.3) eso hace fallar `tsc` con `TS5103`. Para
verificar usé el `tsconfig.json` de `HEAD` en un archivo temporal (ya borrado). No lo toqué; si quieres que `pnpm typecheck`
pase en tu equipo, quita esa línea o actualiza TypeScript a 6.x. Tampoco toqué los cambios sin commitear de
`src/back` (`middleware.go` y `router.go`, solo comentarios).

## A · Levantar desde cero

| Qué se probó | Resultado | Evidencia | Cambio en el código |
| --- | --- | --- | --- |
| `docker compose down -v` → `up -d --build`: Postgres sano, API aplica las migraciones sola, front servido | **OK** | `GET /api/salud` → `{"estado":"ok","entorno":"demo"}`; `schema_migrations` = `6 · dirty=false`; la base arranca con 0 casos | — |
| Front compilado con `VITE_API_URL` (docker compose lo pasa como `build.args`) hablando con la API en `:8088` | **OK** | `e2e/api` (7 pruebas) en verde contra `http://localhost:5173` | — |

La carga del banco es un paso aparte (B): la API no carga el banco sola.

## B · Carga del banco real

| Qué se probó | Resultado | Evidencia | Cambio |
| --- | --- | --- | --- |
| **B1.** Subir `docs/banco.xlsx` por la API (`POST /api/admin/importaciones`), por el CLI y por la página `/admin/carga` (Playwright: validar → cargar con confirmación → historial) | **OK** | 0 bloqueos y 116 avisos (101 de K05, 15 de K28) en las tres vías. Conteos: ver tabla de abajo. `evidencia/B1_*`, `B2_*`, `e2e/api/01-admin.spec.ts` | — |
| **B2.** Subir el mismo banco 3 veces seguidas (API, API, CLI) | **OK** | Conteos de 14 tablas idénticos tras cada carga (`evidencia/cuentas.sql`). 2.ª y 3.ª carga: todo «sin cambios» (237 catálogo, 423 evento, …), 0 creadas, 0 actualizadas | — |
| **B3a.** ¿Por qué 21 filas de Competencia para 11 nombres? | **Explicado** | Son **11 códigos** (COM-0001…0011). Las 11 tienen una revisión `-v01` (`es_demo = Sí`) y 10 de ellas además una `-v02` (`es_demo = No`); COM-0011 solo tiene `-v01` y ninguna pregunta. 11 + 10 = 21. Las preguntas del caso demo apuntan a las `-v01`; las 95 del banco real, a las `-v02`. No es un duplicado: son versiones (K15) de la misma competencia | — |
| **B3b.** El motor usa UNA competencia por nombre | **OK** (ya era así) | `estado_competencia` y `ELEGIR-VARIANTE` usan el **código** (decisión D9), no el id de la revisión. Simulación: 11 nombres ↔ 11 códigos; para cada alumno, `n` de cada fila coincide con sus respuestas a preguntas cuya competencia Principal tiene ese código, sin importar si apuntan a `-v01` o `-v02` | `D_simulacion_motor.md` §Competencias |
| **B3c.** `estado_competencia.competencia_codigo` sin FK | **Arreglado** | `INSERT … 'COM-9999'` ahora falla con error 23503 (`estado_competencia_competencia_codigo_fkey`). Una FK real no se puede: en `recurso`, `codigo` solo es único junto con `version`. Se hizo con un disparador (hace lo mismo que la FK, en inserción y en borrado de la última revisión). La migración falla si ya hubiera códigos huérfanos, como una FK | `migrations/000006_competencia_existente.{up,down}.sql`; pruebas en `repository/esquema_test.go` y `cmd/api/simulacion_motor_test.go`; docs: D-32, `05_divergencias.md` (11 y E) |
| **B4.** Reimportar no pisa `dificultad_motor` ni `n_respuestas` | **OK, sin cambio de código** | Tras jugar 22 respuestas: (a) recargar el mismo banco → las 128 variantes idénticas; (b) cambiar `dificultad_estimada` de VAR-0001-v01 (ya usada) de Básica a Avanzada → la carga se **bloquea por K15** y no cambia nada. Defensa en capas: el hash (`huella`) salta lo que no cambió y K15 impide modificar una variante con respuestas; `n_respuestas > 0` implica que hay intentos, es decir, que está «usada». Por eso no agregué un `CASE` extra en el `UPSERT` | `simulacion_motor_test.go` · `comprobarQueReimportarNoPisaLoAprendido` |

Conteos tras la carga (demo): catalogo 237 · mundo 2 · territorio 3 · caso 26 · evento 423 · nodo 98 · pregunta 98 ·
opcion 392 · variante 128 · variante_dato 726 · regla_dato 78 · recurso 79 · vinculo_recurso 226 · caso_etiqueta 58 ·
mision 34 · posicion 109 · posicion_variante 141 · validacion 3 · regla_adaptacion 5 (2 del Excel + 3 `MOT-*` de la migración 5).
Son **26 casos** (25 reales + CAS-0001 demo) y 34 misiones (32 + 2 demo), no 25.

## C · Las pantallas leen de la base, no del mock

| Qué se probó | Resultado | Evidencia | Cambio |
| --- | --- | --- | --- |
| Ninguna pantalla usa `MockDataSource` con `VITE_API_URL` | **Arreglado** (había una fuga de organización) | `crearFuente` ya elegía la API si hay URL, pero `components/comunes.tsx` importaba de `datos/mock/desarrollo`. Se movió a `datos/desarrollo.ts`. Prueba estática: solo `datos/contexto.tsx` importa el mock. En ejecución, cada ruta hace peticiones a la API, no muestra «Reiniciar demo» y no existe el estado del mock (`oddys-demo`) en `sessionStorage` | `src/datos/desarrollo.ts` (movido), `comunes.tsx`, `mock/index.ts`, `mock/contenidoDemo.ts`; `e2e/api/04-sin-mock-con-api.spec.ts` |
| Si la API falla: error claro, no datos falsos | **OK** | Con todas las peticiones a la API abortadas, `/inicio`, `/explorar*`, `/mision/:id`, `/sesion/:id`, `/sesion/:id/resultado` y `/progreso` muestran «No pudimos conectar con el servidor…» con botón Reintentar y ningún texto clínico | mismo spec |
| Lo mostrado coincide con el Excel | **OK** | `comparar_excel_api.py`: 273 comprobaciones sobre las 34 misiones (título, nivel, nº de paradas, paciente, política de corrección, enunciado y opciones de la parada 1 en su orden) → **TODO COINCIDE**. La interfaz muestra lo que dice la API (e2e `02-alumno`, `04`) | `evidencia/C_excel_vs_api.txt`, `scripts/` |
| Recorrido de `/inicio`, `/explorar`, `/explorar/:mundo/:territorio`, `/mision/:id`, `/sesion/:id`, `/sesion/:id/resultado`, `/progreso` | **OK** | Capturas de las 10 rutas × 3 anchos | `capturas/` |
| El bug de «refresh al navegar» sigue resuelto | **OK** | `e2e/demo/navegacion` y `e2e/api/03-navegacion` (detector de eventos `load` y marca en `window`) en verde; el detector además prueba que sí falla ante una recarga real | — |

## D · El motor adaptativo

Simulación: `cmd/api/simulacion_motor_test.go`. Dos alumnos nuevos juegan por HTTP, con el banco real, MIS-0001, MIS-0017 y MIS-0031
(11 paradas cada uno). Las fórmulas se **reescriben dentro del test** sin usar el paquete `motor`. Tabla completa, parada por parada, en
[`evidencia/D_simulacion_motor.md`](evidencia/D_simulacion_motor.md).

| # | Qué se probó | Resultado | Evidencia (números) |
| --- | --- | --- | --- |
| 1 | Fórmulas = pseudocódigo: `P = 1/k + (1−1/k)·σ(θ−d)`, `paso = a/(1+b·n)`, a = 1, b = 0,05, META 0,75, BAJO 0,5, ALTO 0,75, d inicial −1/0/+1, guiada −0,5 | **OK** | k = 4, θ = 0, d = 0 → P = 0,625; n = 0 → paso 1; n = 20 → paso 0,5. En las 22 respuestas, θ y d finales difieren del cálculo independiente en menos de 1e-9. d iniciales en la base: Básica −1, Intermedia 0, Avanzada +1, Guiada −1,5 (Básica) y −0,5 (Intermedia) |
| 2 | θ sube al acertar y baja al fallar, en la competencia correcta | **OK** | Ej. «acierta todo», MIS-0001 parada 1 (COM-0003): θ 0 → 0,1368; «falla todo»: 0 → −0,6250. En cada respuesta solo cambió la competencia de esa pregunta |
| 3 | `d` y `n_respuestas` de la variante se actualizan | **OK** | Ej. Estándar de PRE-0003 (d = 0): acierta → −0,3750, n 0 → 1; luego «falla todo» → d −0,3750 → 0,2864, n 1 → 2. Acertar baja d, fallar la sube |
| 4 | En casillas con 2 versiones la elegida cambia con θ | **OK** | MIS-0001 parada 1 (Guiada d = −1,5 / Estándar d = 0), alumnos con θ fijado: θ −3, −1, 0 → Guiada; θ +1, +3 → Estándar (coincide con el pseudocódigo en los 5). Y en las 11 paradas reales el motor eligió lo que el cálculo independiente elige |
| 5 | Regla 1 (error repetido ≥ 2 → refuerzo) y regla 2 (cercana a META); recomendaciones distintas | **OK** | «falla todo» repite ERR-0007 3 veces → regla 1 → **MIS-0024** (refuerzo de COM-0008, P = 59 %). «acierta todo» no tiene errores → regla 2 → **MIS-0026** (P = 76 %). Tras MIS-0001 solo, la regla 2 también los separa: MIS-0002 (81 %) vs MIS-0031 (68 %) |
| 6 | Cada decisión en `decision_adaptativa`, cada respuesta en `intento` | **OK** | 22 intentos respondidos; decisiones tipo Variante: una por parada (22 + 15 de las 5 sesiones de la prueba por θ = 37); tipo Misión: 6. Cada intento guarda θ antes/después y la P que el motor esperaba, iguales a lo calculado |

**¿Lee `regla_adaptacion` o usa umbrales fijos?** Umbrales fijos. `META`, `BAJO`, `ALTO`, `a`, `b`, los d iniciales y `VECES ≥ 2`
son constantes en `internal/motor/constantes.go`. La tabla solo aporta el `regla_id` (por `codigo`, `MOT-0001/2/3`) que se guarda en cada
decisión; `habilitada` y `parametros` no se leen. Ya estaba anotado en `05_divergencias.md` (fila 6); lo dejé como D-33.

**Diferencias con el pseudocódigo.** En las fórmulas, ninguna. Las que hay vienen de huecos que el pseudocódigo no define y están
decididas en D-13 (no las cambié): `HABILITADAS()` excluye misiones ya completadas, un error deja de contar tras jugar su refuerzo,
empates en `ELEGIR-VARIANTE` gana la variante por defecto. Un caso límite: si una pregunta no tuviera competencia Principal, el motor no actualiza ni θ ni
d (el pseudocódigo necesita c); las 98 preguntas del banco tienen una.

## E · Los datos privados no viajan al alumno

| Qué se probó | Resultado | Evidencia | Cambio |
| --- | --- | --- | --- |
| Nunca llegan `es_correcta` (antes de responder), `interpretacion_dato`, `rol_problema`, `tema_codigo`, `titulo_interno`, `objetivo`, `notas` | **OK** (ya existía) | `TestContrato_NingunaRespuestaAlAlumnoFiltraDatosPrivados` recorre las 34 misiones y revisa cada respuesta JSON (claves y valores privados de la base) | — |
| Solo llegan los datos de la lista blanca de la variante, **en su orden** | **OK** | En cada parada de las 34 misiones, los `orden` de los datos enviados son iguales a los que permite un oráculo SQL independiente (variante_dato − corte − Prohibido) | `cmd/api/contrato_datos_test.go` (`verificarDatosDeLaParada`), enganchado en `contrato_test.go` |
| Ningún dato «Prohibido» llega. EVE-0006 en PRE-0001 | **OK** | Estado real: ninguna variante lista EVE-0006 (ni ningún evento prohibido ni posterior al corte: 0 filas). **Control negativo:** se agregan a propósito EVE-0006 (prohibido) y EVE-0010 (posterior al corte) a las dos variantes de PRE-0001 y el servidor no los envía. Verificado que el test falla si se rompe el filtro (mutación temporal del SQL) | `TestContrato_UnDatoProhibidoONoPosteriorAlCorteNoLlega` |
| Laboratorios con valor y rango de referencia, sin «alto/bajo» | **OK** | Cada laboratorio enviado tiene `valor`; si el banco trae rango (127 de 169 eventos de laboratorio), llega `referencia`. Ningún valor de texto de la respuesta es «Alto», «Bajo», «Normal», «Alterado», «Positivo» o «Negativo» | mismo archivo |

## F · Feedback después de responder

| Qué se probó | Resultado | Evidencia | Cambio |
| --- | --- | --- | --- |
| «Tras confirmar» (MIS-0001, la única): cada respuesta trae resultado, explicación de la opción elegida, explicación y «Para recordar» de la pregunta, y el error probable; al releer la parada también | **OK** | Fallando, acertando y fallando las 3 paradas: los textos coinciden con la base. Captura `sesion-feedback-*.png` | `TestContrato_FeedbackSegunLaPoliticaDeLaMision` |
| «Al finalizar» (33 misiones, p. ej. MIS-0017): ninguna corrección hasta cerrar; el resultado de una sesión abierta da 409; el resultado final trae la corrección de todas las paradas | **OK** | Mismos textos que la base en las 4 paradas | idem |

## G · Se ve bien en el celular

Capturas de las 10 rutas (+ la corrección tras responder) en 375, 768 y 1280 px: **37 archivos** en [`capturas/`](capturas/).
`e2e/api/90-capturas.spec.ts` además mide, en cada una, si algo se sale del ancho de la pantalla (ignora lo recortado a propósito) y falla si hay desborde;
el informe de cada medición es `capturas/desbordes.json`.

| Hallazgo | Resultado | Evidencia | Cambio |
| --- | --- | --- | --- |
| `/admin/carga` a 375 px medía 706 px: la tabla del historial ensanchaba toda la página | **Arreglado** | Antes: página de 706 px. Después: 375 px, la tabla hace scroll dentro de su caja | `src/index.css`: `.carga-main > * { min-width: 0 }` |
| En la parada, a 375 px «Tratamiento» y «Seguimiento» se pisaban | **Arreglado** | `sesion-feedback-375.png` | `src/index.css`: `@media (max-width: 420px)` en `.play-route`, `.play-lead`, `.play-stop-label` |
| En el resultado, el sello «Caso cerrado» tapaba «Seguimiento» a 375 px | **Arreglado** | `resultado-375.png` | `src/index.css`: sello más pequeño y por debajo de las etiquetas |
| Las órbitas decorativas de `/inicio` y `/resultado` «se salen» de su tarjeta | **Sin problema** | Están recortadas por la tarjeta; la página no tiene scroll horizontal en ninguna ruta | — |

Pendiente de G: revisé a ojo las capturas de 375 px de resultado, parada, progreso y admin; las de 768 y 1280 solo pasaron la medición automática de desborde, sin revisión visual detenida.

## Comprobaciones finales

| Qué | Resultado |
| --- | --- |
| `go vet ./...` y `gofmt -l .` en `src/back` | limpio |
| `go test -count=1 ./...` en `src/back` (con base real) | **todo en verde** (`cmd/api` 39 s, `service` 40 s, `repository`, `importer`, `motor`, `dto`) |
| `tsc --noEmit` (con el tsconfig de `HEAD`, ver aviso) | 0 errores |
| `npm run build` en `src/front` | OK (aviso conocido de bundle > 500 kB, no tocado) |
| Linter del front | **No hay** (no existe script `lint` ni configuración). `oxfmt --check` sin configuración marca 67 de 112 archivos que ya venían así; solo formateé los archivos nuevos. No agregué un linter: queda fuera de esta tarea |
| e2e `demo` (2) y `api` (7) | **todo en verde** |
| `comparar_excel_api.py` | 273 comprobaciones, todo coincide |

## Decisiones que tomé y por qué

1. **Disparador y no FK** para el código de competencia: la FK es imposible con `recurso.codigo` repetido entre versiones; una tabla `competencia(codigo)` era más cambio del que pedía esta tarea (D-32).
2. **No toqué el `UPSERT` de `variante`** (B4): la prueba muestra que lo aprendido ya está protegido por K15 y el hash; agregar un `CASE` habría sido código de más.
3. **La simulación reescribe las fórmulas** en vez de reutilizar el paquete `motor`, para que detecte un motor roto; los tests de `motor` ya cubren el código y esta prueba cubre el flujo completo.
4. **El oráculo de datos autorizados es SQL propio** de la prueba (no el del servicio) por la misma razón; se verificó con una mutación que realmente detecta un filtro roto.
5. **`desarrollo.ts` salió de `mock/`** para que la regla «nada importa el mock salvo `contexto.tsx`» sea verificable con un test.
6. **Los falsos positivos del detector de desbordes** (tablas solo para lectores de pantalla, adornos recortados) se descartan por regla en el test, en lugar de «arreglarlos»: no son defectos.
7. **No bajé a 25 los casos ni hice nada con `es_demo`**: el banco trae 26 (25 + CAS-0001 demo); `demo` los carga todos, como pide `ENTORNO=demo`.
8. **Capturas con el stack de Docker** (no con `vite dev`): así se prueba lo que se despliega. Reconstruí la imagen del front tras cada arreglo de CSS.

## Cosas que el equipo médico debe corregir o confirmar en el Excel

No modifiqué el Excel ni su contenido clínico.

1. **`prod` no cargaría nada.** Ningún recurso, caso ni misión está en `Validado` (casos y misiones: «Listo para revisión»; recursos: «Borrador»). Hasta que se valide algo, solo sirve `ENTORNO=demo`.
2. **K05, 101 avisos.** 94 eventos que no son diagnóstico (laboratorios, signos, tratamientos) traen `rol_problema` (la regla dice que es solo para diagnósticos) y 7 casos (CAS-0020 a CAS-0026) no tienen ningún diagnóstico con rol Principal. ¿Es intencional? Si lo es, hay que reescribir la regla (D-16).
3. **K28, 15 avisos.** Vínculos con `momento_uso` en recursos que no son Perla ni FAQ (según D-16 bis, 13 son recursos tipo Error con «Tras error»); la regla dice que `momento_uso` solo aplica a Perla y FAQ.
4. **Distractores sin error probable: 59 de 294 (20 %).** Se concentran en las misiones 27 a 34: MIS-0031 tiene 11 de 12, MIS-0033 10, MIS-0032, MIS-0029 y MIS-0030 7 cada una. En 11 preguntas ningún distractor trae error. Sin error probable, la regla 1 del motor (error repetido) no puede dispararse con esas misiones, y el alumno no ve «error probable» en la corrección.
5. **COM-0011 «Transferencia»** no tiene ninguna pregunta que la use como Principal: nunca podrá medirse. Además, `COM-0006-v01` solo aparece como Secundaria en una pregunta del caso demo.
6. **Dos revisiones por competencia (`-v01` demo, `-v02` no demo):** si la intención era una sola revisión por competencia, conviene retirar la `-v01` de 10 de ellas; si la intención es versionar, dejarlo así es correcto y el motor ya lo trata bien.
7. **Regla de equivalencia de dificultad** (Básica −1, Intermedia 0, Avanzada +1, Guiada −0,5): sigue pendiente la confirmación del equipo médico (D-12, pregunta 1 del PDF).
8. **Solo 1 misión de 34 corrige «Tras confirmar»** (MIS-0001, la demo); las otras 33 corrigen «Al finalizar». Confirmar que es lo deseado para el MVP.
9. **Reglas `RAD-0001` y `RAD-0002`** del Excel están `habilitada = No` y el motor no las lee (usa `MOT-0001..3`). Si el equipo espera que esas reglas gobiernen algo, hoy no lo hacen.
