# Reporte T1B — correcciones después de la verificación

Rama `t1-correcciones` en los tres repos (raíz, `src/back`, `src/front`). Sin `push`.
Decisiones nuevas en `docs/DECISIONES.md`: **D-34** (feedback), **D-35** (edad, sexo y retrato), **D-36**
(vocabulario), **D-37** (base de pruebas), **D-38** (reinicio).

## Resumen de resultados

| Comprobación | Resultado |
| --- | --- |
| `go vet ./...` y `gofmt -l` | limpios |
| `go test -count=1 ./...` (contra `oddysmedic_test`, sin definir variable) | **verde**: `cmd/api`, `cmd/reiniciar`, `internal/dto`, `importer`, `motor`, `repository`, `service` |
| `tsc --noEmit` (con el `tsconfig` de `HEAD`, ver nota) y `npm run build` | 0 errores / build OK |
| e2e `demo` | 2 de 2 |
| e2e `api` (12 pruebas: admin, alumno, navegación, sin-mock, **4 nuevas de T1B**, capturas T1 con detector de desbordes, capturas T1B) | 12 de 12 |
| Base de la demo al final | reiniciada y limpia (evidencia: `evidencia/T1B_reinicio.txt`) |

Notas de ejecución:

- **Docker Desktop dejó de responder** a mitad de la tarea (el demonio no contestaba ni a `docker ps`; los
  contenedores que ya corrían seguían sirviendo). No pude reconstruir las imágenes. Para verificar levanté el
  API nuevo (`go run ./cmd/api`, puerto 8089) y el front nuevo (Vite, puerto 5174) como procesos locales contra
  el **mismo Postgres de la demo**, corrí ahí los e2e y las capturas, y los detuve al terminar. **Los contenedores
  `api` y `front` que están corriendo ahora tienen el código anterior**: hay que hacer
  `docker compose up -d --build` cuando Docker responda.
- Como en la Tarea 1, `tsc` se verificó con una copia temporal del `tsconfig` de `HEAD` (ya borrada): la línea
  sin commitear de `tsconfig.json` sigue sin tocarse.
- `90-capturas.spec.ts` (T1) se volvió a correr y **regeneró** `docs/verificacion/capturas/` con el código nuevo.

---

## 1. Feedback siempre inmediato, con el porqué

| Qué | Detalle |
| --- | --- |
| Qué cambió | La política efectiva es la constante `model.PoliticaDeFeedbackEfectiva` (= «Tras confirmar»). `SesionService` ya no mira `mision.feedback_aprendizaje`: `Responder` y `Parada` (ya respondida) devuelven siempre la corrección; `Sesion.feedback_aprendizaje` informa la política efectiva. La columna se sigue importando y guardando, pero no decide nada (D-34). «Progreso» ya no filtra por política. El resultado de la sesión sigue siendo el resumen final (409 con la sesión abierta). |
| Pantalla | Al responder se ve: acierto/error; **«Tu respuesta»** con su explicación y, si la opción elegida tiene, **«Error probable»**; **«Correcta»** con su explicación (o «Correcta · tu respuesta»); un bloque **«Explicación»** de la pregunta; **«Para recordar»**. Se quitó el texto «Respuesta registrada. Verás la corrección al terminar el caso.». |
| Archivos | back: `internal/model/vocabulario.go`, `internal/service/sesion_service.go`, `internal/service/catalogo_service.go`, `internal/repository/pg_contenido.go` (se quitó `Corregible`), `internal/model/visible.go`, `internal/dto/dto.go`, `docs/openapi.yaml`. front: `src/pages/JugarPage.tsx`, `src/index.css`. |
| Pruebas | `TestContrato_FeedbackSegunLaPoliticaDeLaMision` → **`TestContrato_ElFeedbackEsInmediatoEnTodasLasMisiones`**: juega MIS-0001 (Excel «Tras confirmar») y MIS-0017 (Excel «Al finalizar») y en ambas comprueba corrección completa en la respuesta, **releer la parada respondida da 200 y no 409**, resultado de sesión abierta 409, resultado final con todas las correcciones. El bucle de las 34 misiones de `contrato_test.go` exige corrección en cada respuesta y en cada relectura (200), y confirma que el Excel sigue marcando «Al finalizar» en 33. `TestContrato_ElProgresoNoAdelantaLaCorreccion` pasó a `…ElProgresoCuentaLaRespuestaAlInstante`. e2e nueva: `05-feedback-y-retratos` (misión de Hugo, «Al finalizar» en el Excel). |
| Evidencia | `capturas_t1b/antes/sesion-feedback-*.png` («Respuesta registrada. Verás la corrección al terminar el caso.») frente a `capturas_t1b/despues/sesion-feedback-*.png` y `sesion-feedback-error-*.png` (respuesta equivocada: tu respuesta, error probable, correcta, explicación, para recordar). |

Consecuencia que aparece en las capturas: ver el punto «Efecto colateral» al final.

## 2. Avatares coherentes con el paciente

| Qué | Detalle |
| --- | --- |
| Causa | Cada pantalla pasaba **solo el nombre** a `Portrait`; los 6 nombres de la demo tenían un aspecto elegido a mano y el resto (Hugo, Valeria…) salía de una semilla aleatoria, sin sexo ni edad. |
| Qué cambió | **Una función**: `retratoDePaciente(perfil)` en `src/components/portraits.ts` (el componente `Portrait` recibe ahora `paciente={perfil}`). Elige peinado según **sexo** (femenino / masculino / neutro si no está definido) y **tramo de edad** (joven < 40, adulto 40–64, mayor ≥ 65 → pelo canoso, a veces lentes y barba solo en hombres), con un hash del nombre: mismo paciente → mismo retrato siempre. Las listas de rasgos están tipadas con los tipos de Open Peeps (un nombre mal escrito no compila). |
| Dónde se usa | Landing, inicio (siguiente misión y misiones recientes), explorar (cada tarjeta y la recomendada), ficha de misión, **sesión** (se agregó el retrato en «Lo que sabes de Hugo»), resultado (sello y siguiente misión), progreso (mapa del territorio y «Apareció en»), barra superior (el alumno invitado usa la misma función). |
| API | Se agregaron datos al DTO **sin exponer nada privado**: `Mision.paciente` trae siempre `edad`, `unidad_edad`, `sexo` (D-35); `IntentoDeHistorial.perfil_paciente`; `ErrorRepetido.casos` pasó de lista de nombres a lista de pacientes (alias, edad, sexo). `motivo_consulta` y `contexto_asistencial` siguen bajo la lista blanca (D-20). |
| Pruebas | back: `TestContrato_LaTarjetaDelPacienteTraeSiempreEdadYSexo` (las 34 misiones contra la base), `TestContrato_ElProgresoTraeElPerfilDelPaciente`. e2e: Hugo (48) y Elena (68) tienen **exactamente el mismo `src` de retrato** en lista, ficha, sesión, resultado, inicio y progreso. |
| Evidencia (a ojo) | Elena (68, F) con pelo canoso en inicio/explorar/resultado/progreso; Óscar (78, M) canoso con bigote; Hugo (48, M) peinado masculino; Teresa (73, F) canosa; Lucía (24, F) pelo largo. Comparar `antes/inicio-*.png` (Hugo y Lucía con peinados sin criterio, Elena sin edad) con `despues/inicio-*.png`. |

## 3. Edad visible de forma consistente

| Qué | Detalle |
| --- | --- |
| **Por qué pasaba** | No era el Excel ni `estado_edad` ni `unidad_edad`: **los 26 casos tienen la edad definida** (`estado_edad = Definido`, unidad «Años»). Era la regla **D-20** del backend: la tarjeta de misión solo mostraba `edad` (y `sexo`) si la variante por defecto de la **primera parada** los listaba en su lista blanca. Eso daba edad en solo **10 de 26** casos (Elena, Rafael, Lucía, Óscar, Teresa, Miguel, Rosa, Carolina, Javier, Mariana) y sexo en **1 de 26** (Elena). Después, el front escribía «Nombre, NN años» solo si recibía la edad. |
| Qué cambió | Edad y sexo siempre se envían cuando están definidos (D-35). Un solo formateador en el front, `pacienteConEdad()` (`src/utilidades/formato.ts`), escribe «Elena, 68 años» (o «1 año», «3 meses», «10 días» según `unidad_edad`; solo el nombre si no hay edad) y lo usan lista de misiones, siguiente misión, misiones recientes, ficha, resultado. En la ficha se quitó el chip de edad que ahora sería redundante. |
| Casos sin edad definida en el Excel | **Ninguno** (0 de 26). La prueba `TestContrato_LaTarjetaDelPacienteTraeSiempreEdadYSexo` lo imprime y, si algún día un caso no la tuviera, comprueba que la API no inventa una. |
| Excepción deliberada | La etiqueta de cada punto del mapa del territorio en «Tu progreso» sigue siendo solo el nombre (es una etiqueta de 12 px de un mapa, no una tarjeta). |

## 4. Vocabulario: misión vs caso

| Qué | Detalle |
| --- | --- |
| Regla | Lo que el alumno juega es una **misión**; el **caso** es la historia del paciente, que se nombra por su nombre («Elena, 68 años»). |
| Totales | «Misiones completadas: N de M». M sale de la **misma consulta que la lista del territorio** (34 hoy) y N cuenta misiones terminadas y vigentes (`Avance` ahora excluye misiones retiradas). Prueba: `avance.total == len(lista)` y `completadas == misiones jugadas`; e2e: «1 de N» con N contado en la pantalla de explorar. **Ojo:** en `ENTORNO=demo` esas 34 **incluyen las 2 misiones `es_demo`** (MIS-0001 y MIS-0002, Elena) porque en demo se cargan y se listan; en `prod` no se cargan. No las oculté (cambiaría el contenido visible); si el equipo quiere excluirlas en demo es una condición más en `misionVigente`. |
| Archivos | `InicioPage`, `ExplorarPages`, `MisionPage`, `JugarPage`, `ResultadoPage`, `ProgresoPage`, `LandingPage`, `App.tsx`, `CalificacionCaso.tsx`, `charts.tsx`, mock de la demo; back: `catalogo_service.go` (`tipo` «Siguiente misión»), `sesion_service.go`, `openapi.yaml`. e2e actualizados a los textos nuevos. |
| Se dejó igual, a propósito | Nombres internos del código (`siguienteCaso`, `/api/siguiente-caso`, `CalificacionCaso`), «banco de casos» (es el nombre del Excel en la pantalla de administración) y el titular de la portada «Decide como en la consulta, caso a caso» (es un modismo, no nombra ni cuenta nada). |

### Textos cambiados (antes → después)

**Inicio**

| Antes | Después |
| --- | --- |
| Tu siguiente caso | Tu siguiente misión |
| Empezar caso | Empezar misión |
| Casos recientes | Misiones recientes |
| Aquí verás los casos que vayas terminando. | Aquí verás las misiones que vayas terminando. |
| Aparecerán cuando respondas tu primer caso. | Aparecerán cuando respondas tu primera misión. |
| Buscando tu siguiente caso… | Buscando tu siguiente misión… |
| 6 de 34 misiones | Misiones completadas: 6 de 34 |
| Valeria (paciente sin edad en la tarjeta) | Valeria, 39 años (todas las tarjetas) |

**Explorar**

| Antes | Después |
| --- | --- |
| Elige un territorio para practicar sus casos. | Elige un territorio para practicar sus misiones. |
| Casos clínicos para practicar decisiones. No te adelantamos el diagnóstico: lo descubres en el caso. | Misiones para practicar decisiones clínicas. No te adelantamos el diagnóstico: lo descubres en cada misión. |
| Completado / Recomendado para ti | Completada / Recomendada para ti |
| Empezar caso | Empezar misión |
| Hugo / Lucía (sin edad en varias tarjetas) | Hugo, 48 años / Lucía, 24 años |

**Ficha de la misión**

| Antes | Después |
| --- | --- |
| Empezar caso / Preparando el caso… | Empezar misión / Preparando la misión… |
| Ruta del caso (lector de pantalla) | Ruta de la misión |
| …también nos ayuda a elegir tu siguiente caso. | …también nos ayuda a elegir tu siguiente misión. |
| Cargando el caso… | Cargando la misión… |
| Elena (nombre) + chip «68 años» | Elena, 68 años (sin chip repetido) |
| (título de la pestaña) Caso clínico | Misión |

**Sesión**

| Antes | Después |
| --- | --- |
| (título de pestaña y barra) Caso en curso | Misión en curso |
| Cargando el caso… | Cargando la misión… |
| Información del caso (lector de pantalla) | Información del paciente |
| Respuesta registrada. Verás la corrección al terminar el caso. | (ya no aparece; la corrección llega al responder) |
| Correcta | Correcta · tu respuesta (cuando eligió la correcta) |
| — | **Error probable** y **Explicación** (bloques nuevos) |

**Resultado**

| Antes | Después |
| --- | --- |
| (título de pestaña) Resultado del caso | Resultado de la misión |
| Terminaste el caso de Elena | Terminaste la misión «Consulta por cansancio» |
| Acertaste 3 de 3 decisiones. | Elena, 68 años. Acertaste 3 de 3 decisiones. |
| Sello «CASO CERRADO · CASO CERRADO ·» (aria: Caso cerrado) | «MISIÓN CUMPLIDA · MISIÓN CUMPLIDA ·» (aria: Misión cumplida) |
| Tu siguiente caso / Empezar siguiente caso | Tu siguiente misión / Empezar siguiente misión |
| Eligiendo tu siguiente caso… | Eligiendo tu siguiente misión… |
| ¿Te sirvió este caso? | ¿Te sirvió esta misión? |
| Gracias. Calificaste el caso con N de 5 | Gracias. Calificaste la misión con N de 5 |

**Progreso**

| Antes | Después |
| --- | --- |
| 1 caso completado de 34. | Misiones completadas: 1 de 34. |
| Casos completados (tarjeta) | Misiones completadas |
| caso actual (lector de pantalla) | misión actual |
| Ruta de casos de X (lector de pantalla) | Ruta de misiones de X |
| …si se repite en otro caso. | …si se repite en otra misión. |
| …nos ayuda a elegir tu siguiente caso. | …nos ayuda a elegir tu siguiente misión. |
| Caso y parada (tabla para lectores de pantalla) | Paciente y parada |
| Decisiones del sistema: «Siguiente caso» | «Siguiente misión» (valor de `DecisionDelSistema.tipo`) |

**Portada**

| Antes | Después |
| --- | --- |
| Casos (menú) | Misiones |
| Cada caso avanza por paradas… elige tu siguiente caso. | Cada misión avanza por paradas… elige tu siguiente misión. |
| Empezar mi primer caso | Empezar mi primera misión |
| Vista previa de un caso clínico (lector de pantalla) | Vista previa de una misión |

**Mensajes del servidor y de la demo**

| Antes | Después |
| --- | --- |
| podrás calificar el caso cuando lo termines | podrás calificar la misión cuando la termines |
| …y este caso vuelve a pedirte interpretar pruebas / …y este caso te lo pide (motivos de la demo) | …y esta misión vuelve a pedirte… / …y esta misión te lo pide |

## 6. Base limpia y pruebas que no la ensucien

(El punto 5 no estaba en el encargo.)

| Qué | Detalle |
| --- | --- |
| **Base separada para las pruebas** | `internal/pruebas/pruebas.go`: las pruebas se conectan a `oddysmedic_test` (por defecto `postgres://oddys:oddys_local@localhost:54330/oddysmedic_test`), **la crean solas** la primera vez (entran por la base `postgres`; tolera la carrera entre paquetes que corren a la vez) y siguen aplicando las migraciones en el esquema de cada prueba. Si `TEST_DATABASE_URL` apunta a una base cuyo nombre **no termina en `_test`** la prueba se detiene con un mensaje (probado apuntando a `oddysmedic`). Sin Postgres, se saltan. Ya no hace falta definir ninguna variable. |
| Comprobación | `go test ./...` completo sin variable: verde, y la demo no cambió (progreso 0/0/0/0/0/0 y 10 variantes Avanzada/Estándar con d = 1 antes y después). |
| **Reinicio** | `scripts/reiniciar_progreso.sh` → `src/back/cmd/reiniciar` → `service.ReinicioService` → `repository.ReinicioPG`. Muestra la base y cuánto borraría, **pide escribir `REINICIAR`** (cualquier otra cosa cancela; `-si` para scripts), y en **una transacción** borra estudiante, sesion, intento, estado_competencia, decision_adaptativa y feedback_sesion y devuelve cada variante a su `d` inicial con `n_respuestas = 0`. El `d` lo calcula `motor.DificultadInicial`, la misma función del importador (Básica −1, Intermedia 0, Avanzada +1; Guiada −0,5). Usa `DELETE` tabla por tabla (no `TRUNCATE … CASCADE`) y no toca contenido ni el historial de importaciones. |
| Pruebas del reinicio | `TestReinicio_DejaLaBaseComoRecienCargada` (banco real: se juega una misión, y tras reiniciar cada variante queda **idéntica a la foto tomada recién cargada**, el progreso queda en cero y el contenido no cambia); `cmd/reiniciar/main_test.go` (cancela con vacío / otra palabra / minúscula; borra con `REINICIAR` y con `-si`; no imprime la contraseña). |
| Ejecutado | Ver `evidencia/T1B_reinicio.txt`: antes 35 estudiantes, 163 sesiones, 341 respuestas, 115 niveles, 674 decisiones, 3 calificaciones y 29 variantes recalibradas; después todo en 0 y las 128 variantes en su `d` inicial. Contenido idéntico (26/98/128/34/392/7). |
| Documentación | README raíz, `docs/GUIA_BACKEND.md`, `src/back/AGENTS.md`, `docs/verificacion/verificar.sh` (ahora usa la base de pruebas), D-37 y D-38. **Aviso:** los e2e del proyecto `api` sí usan la base de la demo; hay que reiniciarla después de correrlos. |

---

## Entregable 2: capturas antes/después (revisadas a ojo)

`docs/verificacion/capturas_t1b/antes/` y `…/despues/`: inicio, explorar (misiones), sesión con feedback, resultado y
progreso en 375, 768 y 1280 px (más `sesion-feedback-error-*` solo en «después»). Las «antes» se tomaron con la
pila de la Tarea 1 antes de cambiar nada. Las generó `e2e/api/91-capturas-t1b.spec.ts` (`CAPTURAS_T1B=antes|despues`).

Las miré **una por una a ojo en los tres anchos** (375, 768 y 1280) y encontré y arreglé un defecto:

- **Defecto encontrado y arreglado:** en la sesión de una misión de **4 paradas** (la de Hugo) los nombres del
  recorrido superior («Selección de prueba», «Siguiente conducta», «Interpretación») **se pisaban en 375 y 768 px**
  (ya pasaba antes de la T1B; en la T1 solo se había mirado una misión de 3 paradas). Ahora el nombre se parte en
  dos líneas centradas bajo su punto (`@media (max-width: 900px)` y `420px` en `src/index.css`).
- Visto y correcto: tarjetas con «Nombre, NN años» y retrato coherente en inicio, explorar y progreso; sello
  «MISIÓN CUMPLIDA» legible en los tres anchos y sin tapar «Seguimiento»; bloques de corrección (tu respuesta, error
  probable, correcta, explicación, para recordar) sin cortes en 375; mapa del territorio con los retratos correctos.
- Las páginas largas de explorar y progreso en 375 y 768 las revisé a su tamaño reducido (se ve la estructura, no
  cada palabra); el detector automático de desbordes (T1) pasó en las 11 rutas × 3 anchos con el código nuevo.

## Efecto colateral que corregí (consecuencia del punto 1)

Con el feedback inmediato en todas las misiones, **«Misiones recientes» empezó a listar sesiones a medias** (en la
captura aparecía Hugo dos veces con «1/1 aciertos» y un «Ver resultado» que no existe hasta terminar). Antes pasaba
solo con Elena, que era la única «Tras confirmar»; es lo que se veía como «Consulta por cansancio 0/1 tres veces».
`IntentoDeHistorial` ahora trae `sesion_finalizada` y el inicio solo lista misiones terminadas (coherente con su
texto vacío «Aquí verás las misiones que vayas terminando»). Las respuestas de sesiones a medias siguen contando en
las cifras de «Mi progreso».

## Decisiones que tomé y por qué

1. **Constante, no columna** para el feedback (D-34): un solo lugar; la columna del Excel queda importada pero inerte.
2. **Edad y sexo siempre visibles, motivo y contexto no** (D-35): sin ellos no se puede nombrar ni dibujar al paciente,
   y no son datos privados del contrato; el motivo de consulta sí puede orientar el diagnóstico.
3. **`ErrorRepetido.casos` cambió de tipo** (lista de nombres → lista de pacientes) en vez de añadir un campo paralelo:
   el front es el único consumidor y así no hay dos fuentes del mismo dato.
4. **Retrato por reglas + hash del nombre**, no por paciente a mano: funciona para cualquier banco futuro y es estable.
5. **Los totales no ocultan las misiones `es_demo`** en demo (ver punto 4); solo se aseguró que total y lista salgan de
   la misma consulta.
6. **Base de pruebas con guarda de nombre `_test`** además de crearla sola: el requisito era que las pruebas «nunca
   vuelvan a tocar la demo», y una guarda lo garantiza aunque alguien defina mal la variable.
7. **Reinicio en Go (no SQL en el `.sh`)** para no duplicar la fórmula del `d` inicial; el script solo apunta a la base.

## Para el equipo médico / pendientes

- Nada nuevo en el Excel: no se tocó contenido clínico. Sigue vigente la lista del reporte T1 (K05/K28, distractores
  sin error probable —las explicaciones de «Error probable» solo aparecen en las opciones que lo tienen—, etc.).
- Con el feedback inmediato, **la columna `feedback_aprendizaje` del Excel ya no hace nada**: conviene decidir si se
  elimina o se deja como dato editorial.
- Pendiente de infraestructura: reconstruir las imágenes de Docker (`docker compose up -d --build`) para que los
  contenedores corran el código nuevo.
