# Decisiones tomadas durante la integración

Cada vez que hubo que elegir algo sin poder preguntar, quedó anotado aquí: **qué** se decidió, **por qué**
y qué **alternativas** había. Las marcadas con ⚠ conviene revisarlas primero: cambian comportamiento
visible o tocan algo que el equipo médico todavía no confirmó.

## Para revisar primero

| # | Tema | Por qué importa |
| --- | --- | --- |
| ⚠ D-08, D-09, D-10, D-11 | Columnas que se agregaron al DER v2 | El DER es fuente de verdad y aquí se extendió |
| ⚠ D-13 | Huecos del pseudocódigo que hubo que interpretar | Cambian qué misión se recomienda |
| ⚠ D-15 | En `demo` un mundo está «Disponible» aunque nada esté validado | Si no, la demo no tendría nada jugable |
| ⚠ D-16 | K05 se parte en un bloqueo y un aviso | El banco real incumple la regla literal |
| ⚠ D-17 | Reglas K que no se automatizaron | Siguen dependiendo de revisión humana |
| ⚠ D-20 | Qué datos del paciente se ven antes de empezar la misión | Contrato de visibilidad |
| ⚠ D-05 | Cómo se identifica al alumno mientras no hay login | Es el enganche para tu trabajo de auth |

---

## Organización

### D-01 · Carpeta `src/` con `front` y `back` (superada por D-39: ahora es un solo repo)

- **Qué:** `src/front` es un clon local de `Build OddysMedic Case Journey` (conserva historial y el remoto
  `origin` de GitHub). `src/back` es el contenido de `odyss-back-main`. Los documentos pasaron a `docs/`.
- **Por qué:** se pidió una carpeta `src` con front y back. El front no estaba en `MVP/` sino en la
  carpeta hermana; clonar no toca el original.
- **Alternativas:** mover la carpeta original (rompería tu copia de trabajo actual); usar submódulos git
  (más ceremonia de la que hace falta en local).
- **Ojo:** el front ahora existe en dos sitios. El de trabajo es `MVP/src/front`. Cuando quieras publicar,
  haz `git push origin feat/integracion-backend` desde ahí.

### D-02 · La raíz `MVP/` es un tercer repo git (superada por D-39)

- **Qué:** `git init` en la raíz, ignorando `src/front`, `src/back` y `respaldo/`. Versiona `docs/`,
  `docker-compose.yml` y `README.md`.
- **Por qué:** `PLAN.md`, `DECISIONES.md`, `GUIA_BACKEND.md` y `openapi.yaml` se pidieron en `docs/`, que
  está fuera de los dos repos. Sin esto quedarían sin historial.
- **Alternativas:** un monorepo (se pidió «rama nueva en cada repo», o sea dos repos); meter `docs/` en el
  back (el front también depende de `openapi.yaml`).
- **Ojo:** `docs/` incluye `banco.xlsx` y los PDF. No hay remoto configurado; decide si quieres subirlo.

### D-03 · El backend se reescribe; el anterior queda en `main`

- **Qué:** el backend del zip no tenía git. Se hizo `git init`, un commit con el código tal cual en `main`
  y la rama de trabajo parte de ahí. En la rama se retira el código anterior (microservicios `content` y
  `learning`, la LSTM de `neural/`, auth, scripts de Postman).
- **Por qué:** modelo de datos, motor, importador e idioma del dominio son otros (ver `PLAN.md` §2).
  Mantener dos arquitecturas en el mismo módulo confunde a quien llega.
- **Alternativas:** adaptar el código existente (habría que cambiar casi todas las líneas); dejarlo en una
  carpeta `legacy/` (no compilaría con las dependencias nuevas).

### D-04 · Stack del backend

- **Qué:** Go 1.27, `net/http` estándar con el enrutador de Go 1.22+, `pgx/v5`, `golang-migrate` y
  `excelize`. Es el stack sugerido, sin cambios.
- **Por qué:** todo es explícito: se ve el SQL, se ve el registro de rutas y no hay generación de código.
- **Alternativas:** `chi` o `gin` (ya no hacen falta desde Go 1.22); un ORM como GORM (esconde el SQL, que
  es justo lo que se quiere leer).

### D-05 · ⚠ Identidad del alumno sin autenticación

- **Qué:** `POST /api/estudiantes` crea un estudiante anónimo y devuelve su `id`. El front lo guarda en
  `localStorage` y lo envía en la cabecera `X-Estudiante-Id`. El middleware `EstudianteActual` la lee y
  deja el id en el contexto de la petición. `RequireAdmin` deja pasar todo.
- **Por qué:** el motor necesita saber de quién es cada respuesta, y la auth la vas a implementar tú. Con
  este diseño, tu trabajo se concentra en dos funciones: `EstudianteActual` (sacar el id de un token en
  vez de una cabecera) y `RequireAdmin` (verificar el rol). El resto del código no cambia.
- **Alternativas:** un único alumno fijo (no deja probar dos alumnos distintos); una cookie de sesión (ya
  sería empezar a hacer auth).
- **Riesgo conocido:** hoy cualquiera puede enviar el id de otro alumno. Es aceptable solo mientras no haya
  datos reales.

## Front

### D-06 · El modo demo conserva su propio motor

- **Qué:** `MockDataSource` sigue usando `engine.ts` y el historial sembrado tal como estaban.
- **Por qué:** los números de la demo en Vercel (θ sembrados de Bruno, historial de Lucía y Marta) están
  calibrados entre sí; cambiar la fórmula los descuadraría y la demo no tiene backend.
- **Alternativas:** portar el pseudocódigo también a TypeScript (dos implementaciones del motor que hay
  que mantener iguales).
- **Consecuencia:** el modo demo y el modo API pueden dar probabilidades distintas para la misma
  situación. La verdad es la del servidor.

### D-07 · `react-router` en modo declarativo

- **Qué:** `react-router` v7 con `<BrowserRouter>`, `<Routes>`, `<Link>` y `<NavLink>`.
- **Por qué:** es la causa raíz del bug de recargas (no había router). El modo declarativo es el más
  parecido a lo que ya había: un `if` por ruta pasa a ser un `<Route>`.
- **Alternativas:** el modo «data router» con loaders (mezcla carga de datos con rutas y complica la capa
  de datos que se pide en la etapa 6); TanStack Router (más potente y más que aprender).

## Extensiones al DER v2

El DER v2 es la fuente de verdad. Estas columnas no están en el PDF y se agregaron porque el pseudocódigo
o una regla K las necesitan. Todas están comentadas en las migraciones.

### D-08 · ⚠ `variante.n_respuestas`

- **Qué:** columna `int not null default 0`.
- **Por qué:** el pseudocódigo guarda `d[v]` y `n[v]` en VARIANTE. El DER trae `dificultad_motor` (d) pero
  no n, y `PASO(n[v])` lo necesita.
- **Alternativas:** una tabla aparte `estado_variante` (separa mejor contenido de calibración, pero el
  pseudocódigo dice explícitamente que viven en VARIANTE).

### D-09 · ⚠ `decision_adaptativa` también guarda el plan de la sesión

- **Qué:** se agregan `tipo` («Misión» o «Variante»), `posicion_id`, `variante_elegida_id` y
  `detalle jsonb` (la P de cada candidata, el error que disparó la regla, la distancia a META).
- **Por qué:** el pseudocódigo registra dos cosas distintas con `REGISTRAR-DECISIÓN`: la misión recomendada
  y la variante elegida en cada posición, esta última «con la P de cada candidata». Además el manual
  (B5) pide persistir el plan para poder retomar una sesión. Las filas de tipo «Variante» de una sesión
  **son** el plan: una tabla, dos usos.
- **Alternativas:** una tabla `sesion_plan` aparte (duplicaría lo que ya dice `decision_adaptativa`);
  guardar el plan en `jsonb` dentro de `sesion` (se pierde la clave foránea a la variante).

### D-10 · ⚠ `intento.probabilidad_estimada`, `theta_antes` y `theta_despues`

- **Qué:** tres columnas `numeric` que el servidor llena al calificar: la P que el motor esperaba y el θ
  del alumno antes y después de esa respuesta.
- **Por qué:** la pantalla de progreso dibuja el nivel tras cada respuesta. Recalcularlo «repitiendo» los
  intentos no da el mismo resultado, porque d[v] también se mueve con las respuestas de otros alumnos.
  El manual (B7) prevé estos «snapshots generados por la plataforma».
- **Alternativas:** recalcular al vuelo (inexacto); no mostrar la evolución (se pierde una pantalla que ya
  existe).

### D-11 · ⚠ `huella` en las cinco tablas versionadas

- **Qué:** columna `text` con un hash SHA-256 del contenido importado de `caso`, `pregunta`, `variante`,
  `recurso` y `mision`, **incluidos sus hijos** (los eventos y nodos del caso, las opciones de la
  pregunta, los datos de la variante, los puestos de la misión).
- **Por qué:** K15 dice que una versión usada o validada no se sobrescribe. Para saberlo hay que detectar
  si el contenido cambió; comparar un hash es más simple y fiable que comparar columna por columna, y
  además permite saltarse lo que no cambió.
- **Alternativas:** comparar campo a campo en SQL (largo y frágil); bloquear cualquier reimportación de
  algo usado aunque sea idéntico (rompería la idempotencia que pide el PDF).

## Motor adaptativo

### D-12 · Dificultad inicial de cada variante

- **Qué:** `dificultad_motor` = Básica −1, Intermedia 0, Avanzada +1; si la variante se llama «Guiada» se
  le resta 0,5. La calcula el importador una sola vez, al crear la variante.
- **Por qué:** es lo que dice el pseudocódigo («baja −1, media 0, alta +1, la guiada empieza en d − 0,5»)
  y la equivalencia propuesta en D3 del PDF.
- **Pendiente con el equipo médico:** la pregunta 1 del PDF (¿aceptan esta equivalencia?) sigue abierta.

### D-13 · ⚠ Huecos del pseudocódigo y cómo se llenaron

El pseudocódigo usa funciones que no define. Esto es lo que hace el código:

| Función del pseudocódigo | Interpretación | Por qué |
| --- | --- | --- |
| `COMPETENCIA(pregunta)` | La competencia con rol **Principal** en `vinculo_recurso` | D2 del PDF: «el motor usa la principal» |
| Empates en `ELEGIR-VARIANTE` | Gana la primera; se recorren con la variante **por defecto** primero | El pseudocódigo usa `<` estricto; el DER dice que `por_defecto` es «la que sale si el tutor no decide otra» |
| `HABILITADAS()` | Misiones de territorios disponibles, no retiradas, **que el alumno aún no completó**. Si ya las completó todas, vuelven a entrar | Sin esto, la regla 2 podría recomendar una y otra vez la misma misión. Transferencia §7.4: «preferir otra antes de repetir» |
| `ERRORES-COMETIDOS(s)` y `VECES(s, e)` | Intentos incorrectos cuya opción tiene `error_principal_id`; se cuentan por código lógico del error (`ERR-0003`) | Es lo que da la vista `evidencia` |
| Orden al recorrer los errores | El más repetido primero; a igualdad, el más reciente | El pseudocódigo no fija un orden y el resultado depende de él |
| Cuándo deja de dispararse la regla 1 | Un error deja de contar cuando el alumno **ya jugó** una misión de refuerzo recomendada por él. Desde ese momento solo cuentan las veces posteriores: hace falta repetirlo otras dos veces para un nuevo refuerzo | Literalmente, `VECES ≥ 2` sería cierto para siempre y el alumno quedaría atrapado en refuerzos |
| `COMPETENCIA(e)` | La competencia principal de la pregunta donde el alumno cometió ese error por última vez | El banco no vincula errores con competencias |
| `MISIÓN-DE-REFUERZO(c)` | Entre las habilitadas que tienen alguna posición de la competencia c, la de menor distancia a META **en esas posiciones** | El banco no marca misiones «de refuerzo»; así se elige la que más practica c a un nivel adecuado. Si no hay ninguna, se pasa a la regla 2 |
| `k[v]` | Número de filas de `opcion` de la pregunta | «No sé» no es una fila de `opcion`, así que no cuenta |
| Orden en la regla 2 | `nivel_progresion` ascendente y luego `codigo` | Hace el resultado reproducible |

Pregunta abierta: el documento de flujos dice que un error «cambia el estado» cuando se repite **en
pacientes distintos**. El pseudocódigo solo dice `VECES ≥ 2`; se implementó el pseudocódigo.

### D-14 · Todas las diferencias entre `engine.ts` y el pseudocódigo

El backend sigue el pseudocódigo. Esto es lo que cambia respecto del motor del front:

| # | Tema | `engine.ts` (front) | Pseudocódigo (backend) |
| --- | --- | --- | --- |
| 1 | Probabilidad | `0,25 + 0,75·σ(θ−d)`: azar fijo de 4 opciones | `1/k + (1−1/k)·σ(θ−d)`, con k = opciones reales de la pregunta |
| 2 | Qué se actualiza al responder | Solo θ del alumno | θ del alumno **y** d de la variante, cada uno con su propio n |
| 3 | n de la variante | No existe | `n[v]`, respuestas de todos los alumnos a esa variante |
| 4 | Nombre del paso | Lo llama `k` (choca con k = opciones) | `PASO(n) = a / (1 + b·n)`; la fórmula es la misma |
| 5 | Dificultad inicial | Números puestos a mano: paradas 0, −1, 0 | Sale de la dificultad del médico: −1, 0, +1 |
| 6 | Variante guiada | d = −1,5 fijo | d de la variante − 0,5 |
| 7 | Omisión | No existe: solo hay acierto, error y «No sé» | Una omisión no actualiza nada |
| 8 | Elegir variante | Solo en la parada 1, entre dos variantes escritas en el código | En **todas** las posiciones, entre las de `posicion_variante` |
| 9 | Recomendar: regla 1 | No existe | Error repetido ≥ 2 veces → misión de refuerzo de su competencia |
| 10 | Recomendar: regla 2 | Ordena competencias por estado (refuerzo, sin evidencia, en progreso, adecuado) y toma el caso más cercano al 75 % **para esa competencia** | Para cada misión, promedia sobre sus posiciones la distancia mínima a META y elige la menor. No mira el estado |
| 11 | Candidatos | Dos casos escritos en el código, cada uno con una sola competencia | Todas las misiones habilitadas, con todas sus posiciones |
| 12 | Competencias | Seis ids fijos en el código | Los recursos tipo Competencia del banco (`COM-0001`…) |
| 13 | Punto de partida | θ sembrados para «Bruno» | θ = 0 y n = 0 para todo alumno nuevo |
| 14 | Dónde vive el estado | Se recalcula en cada pantalla repitiendo las respuestas de `sessionStorage` | Se guarda en `estado_competencia` y se actualiza en la misma transacción que el intento |
| 15 | Registro de decisiones | Se arma al vuelo para mostrarlo | Cada recomendación y cada variante elegida se guarda en `decision_adaptativa` con su motivo |
| 16 | Etiqueta de estado | Mismos umbrales (n < 2, 0,50 y 0,75) | Igual: es la única función que coincide del todo |

## Importador

### D-15 · ⚠ Entornos y estado de mundos y territorios

- **Qué:** en `demo` se carga todo. En `prod`, solo `es_demo = No` y `estado_editorial = Validado`, y los
  hijos siguen a su padre (los eventos de un caso que no entra tampoco entran; una misión entra solo si
  entran su caso y todas sus variantes). Un mundo o territorio queda «Disponible» si tiene misiones
  cargadas: en `prod` eso equivale a validadas; en `demo` basta con que existan.
- **Por qué:** el PDF dice «Disponible si tiene misiones validadas». Aplicado literalmente al entorno
  `demo`, el banco actual (nada validado) dejaría todos los mundos en «Próximamente» y no habría nada que
  jugar.
- **Consecuencia:** con el banco actual, `prod` no carga ningún caso. Es correcto y el resumen lo dice.

### D-16 · ⚠ K05 se divide en dos gravedades

- **Qué:** más de un evento de tipo Diagnóstico con rol Principal en un caso → **BLOQUEA**. Un
  `rol_problema` en un evento que no es Diagnóstico, o un caso sin diagnóstico principal → **AVISO**.
- **Por qué:** el banco real tiene 94 eventos de laboratorio, signos y tratamientos con `rol_problema`.
  Con la regla literal como bloqueo, el banco del equipo médico no cargaría nunca.
- **Alternativas:** bloquear todo (deja al equipo sin poder cargar); ignorar la regla (se pierde el aviso).
- **Pendiente:** confirmar con el equipo médico si ese uso de `rol_problema` es intencional. Si lo es,
  la regla del banco debería reescribirse.

### D-16 bis · K28 también avisa en vez de bloquear

- **Qué:** un `momento_uso` distinto de «No aplica» en un recurso que no es Perla ni FAQ es un **AVISO**.
  Un `uso_automatico = Sí` sobre un recurso sin validar, también.
- **Por qué:** el banco real tiene 13 vínculos de recursos tipo Error con momento «Tras error» (el error
  probable se muestra tras fallar). La regla dice «momento solo aplica a Perla/FAQ»; como bloqueo, el
  banco no cargaría.
- **Pendiente:** confirmar con el equipo médico si la regla debe admitir también los errores.

### D-22 · K27 no es un CHECK de la base

- **Qué:** «límite inferior ≤ superior» lo comprueba el importador como **AVISO** y la tabla `evento` no
  tiene un CHECK para ello.
- **Por qué:** el banco marca K27 como «Revisar» y el ejemplo de reporte del PDF la muestra como AVISO. Si
  además fuera un CHECK, un aviso acabaría haciendo fallar la carga.
- **Alternativas:** bloquear (contradice el PDF); cargar el evento sin sus límites (alteraría un dato
  clínico sin decirlo).

### D-23 · Cuándo se evalúa K15 y qué cuenta como «usada»

- **Qué:** K15 se comprueba al final, solo si el archivo no tiene otros bloqueos, comparando la huella de
  cada revisión con la de la base. «Usada» significa: un caso o una misión con sesiones; una pregunta o
  una variante con intentos; un recurso que es el error de una opción elegida o la competencia de una
  pregunta respondida.
- **Por qué:** la huella se calcula sobre el contenido ya convertido, y eso exige que el archivo esté
  sano. Reimportar el mismo archivo no bloquea nada (misma huella → no se toca).
- **Límite conocido:** los vínculos de recursos no forman parte de ninguna huella: se actualizan siempre
  por su clave y nunca se borran, aunque desaparezcan del Excel.

### D-17 · ⚠ Reglas K que el importador no puede comprobar solo

| Regla | Qué pide | Qué se hizo |
| --- | --- | --- |
| K14 | Que una parada no filtre datos por lo ya mostrado en paradas anteriores | Es revisión editorial de la secuencia. No se automatiza |
| K31 | Que una variante reutilizada no cambie de sentido en otra misión | Ídem |
| K29 | Revalidación tras un cambio | `CAMBIOS_CONTENIDO` y `REVALIDACION` son de la fase 2 (D11 del PDF). No se importan |
| K24 | Qué se envía a la IA | Es de la plataforma. Del lado del importador solo se comprueba que una variante no liste un campo privado |
| K16 | «Validado exige revisiones reales aprobadas» | Se exige **al menos una** aprobada y no simulada (`QuorumValidacion = 1`). El quórum real es la pregunta 2 del PDF |
| K27 | Límites no repetidos en el texto; interpretación coherente | Solo se comprueba inferior ≤ superior. Lo demás es criterio médico |

### D-18 · Las hojas de operación del banco no se importan

- **Qué:** `SESIONES`, `INTENTOS`, `EVIDENCIA` y `DECISIONES_ADAPTATIVAS` se ignoran también en `demo`.
- **Por qué:** el PDF las deja «solo para probar gráficos». Traen dos sesiones de ejemplo con vocabulario
  distinto al del DER («Correcto» frente a «Correcta», seguridad «Alta» frente a confianza «Mucho») y un
  alumno `EST-DEMO-01` que no es un uuid. Importarlas mezclaría datos inventados con los del motor.
- **Alternativas:** traducirlas y cargarlas (poco valor: los gráficos ya se prueban jugando una misión).

### D-19 · La tabla `importacion` tiene exactamente las columnas pedidas

- **Qué:** `id, archivo, entorno, estado, resumen jsonb, creado_en`. El modo (validar o cargar), los
  conteos por tabla y el reporte completo van dentro de `resumen`.
- **Por qué:** se pidió esa lista de columnas. `estado` es uno de: «Sin bloqueos», «Con bloqueos»,
  «Cargada», «Fallida».
- **Nota:** «validar» no escribe contenido, pero sí deja su fila en `importacion`, porque se pidió que cada
  ejecución quede registrada.

## API y visibilidad

### D-20 · ⚠ Qué se ve del paciente antes de empezar

- **Qué:** la tarjeta de una misión muestra el título público, el alias del paciente y, **solo si están en
  la lista blanca de la variante por defecto del primer puesto**, la edad, el sexo, el motivo de consulta
  y el contexto asistencial.
- **Por qué:** el contrato dice que lo no enumerado permanece oculto. La variante por defecto del primer
  puesto es lo mínimo que el alumno verá de todos modos al empezar.
- **Sobre el alias:** ninguna variante del banco lista `alias_paciente`, pero el front lo usa en todas
  partes y el diccionario no lo marca como privado. Se trata como dato de presentación público. El
  sufijo «(ficticia)» o «(sintético)» lo quita el front al mostrarlo.
- **Alternativas:** mostrar siempre edad y sexo (más cómodo, pero se salta la lista blanca).
- **Actualización T1B (D-35):** edad y sexo ahora se muestran siempre; el motivo y el contexto siguen así.

### D-21 · Un intento nace «Pendiente» y se completa una sola vez

- **Qué:** al pedir una parada se inserta el intento con `tipo_respuesta = 'Pendiente'` y `mostrado_en`.
  Al responder, esa misma fila pasa a su estado final. Después ya no se toca.
- **Por qué:** el DER tiene el valor «Pendiente» y los campos `mostrado_en` / `respondido_en`
  precisamente para distinguir mostrar de responder. El pseudocódigo dice «INTENTO: solo se agrega»; se
  respeta en lo que importa: una respuesta registrada nunca se modifica.
- **Alternativas:** guardar el momento de mostrado en memoria del servidor (se pierde al reiniciar).

### D-24 · ⚠ La corrección respeta `feedback_aprendizaje` de cada misión (REEMPLAZADA por D-34)

> **Ya no aplica:** desde la T1B el feedback es inmediato en todas las misiones (ver D-34). Se conserva el
> texto original como historia.

- **Qué:** en una misión «Tras confirmar», la respuesta de cada intento trae la corrección. En una misión
  «Al finalizar», el intento solo dice «registrado»; la corrección completa llega con el resultado. Mientras
  esa sesión siga abierta, ni la ruta, ni la parada ya respondida, ni el progreso revelan si se acertó.
- **Por qué:** es un campo del banco y **33 de las 34 misiones son «Al finalizar»**; solo la de Elena corrige
  tras cada respuesta. El front de demo corregía siempre al instante.
- **Consecuencia visible:** con el banco real, casi todas las misiones muestran «Respuesta registrada» y dan
  la corrección al final. Si el equipo médico prefiere corrección inmediata, basta con cambiar esa columna
  en MISIONES.

### D-25 · Las paradas se entregan en orden

- **Qué:** `GET /api/sesiones/{id}/paradas/{orden}` responde 409 si la parada anterior aún no se respondió.
- **Por qué:** una parada posterior suele dar por sabida la respuesta de la anterior («Confirmado el
  diagnóstico, ¿qué tratamiento…?»). Entregarla antes sería filtrar esa respuesta.

### D-26 · Los servicios devuelven DTO

- **Qué:** los servicios de lectura (`CatalogoService`, `SesionService`) arman directamente los objetos de
  `internal/dto`; el controller solo lee la petición y escribe la respuesta.
- **Por qué:** evita una tercera familia de estructuras (modelo de lectura → «vista» → DTO) y su código de
  copia. Sigue habiendo dos barreras de visibilidad: `model/visible.go` y `dto/dto.go` no tienen campos
  para los datos privados.
- **Alternativas:** que el servicio devuelva modelos y el controller los convierta (más «puro», el doble de
  estructuras).

### D-27 · `openapi.yaml` se comprueba contra el código

- **Qué:** una prueba de Go (`internal/dto/openapi_test.go`) falla si un esquema de `docs/openapi.yaml` y
  su estructura en `dto.go` no tienen los mismos campos y los mismos obligatorios.
- **Por qué:** el front genera su cliente tipado desde el YAML; sin esta prueba podrían separarse sin que
  nadie lo note.

## Front

### D-28 · Rutas con los códigos del banco

- **Qué:** `/explorar/MUN-MI/TER-ENDO`, `/mision/{id}`, `/sesion/{id}` y `/sesion/{id}/resultado`. Las rutas
  fijas del caso de Elena (`/caso/elena/...`) desaparecen.
- **Por qué:** con la API hay 34 misiones y cualquier mundo o territorio del banco; las rutas tienen que salir
  de los datos. Usar el código evita mantener una tabla de «slugs».
- **Alternativa:** rutas legibles («medicina-interna») con una tabla de conversión (más bonitas, un dato más
  que mantener sincronizado con el banco).

### D-29 · Una misión sin paradas no se puede jugar

- **Qué:** si `paradas` es 0 la interfaz muestra «Disponible muy pronto» en vez de «Empezar caso».
- **Por qué:** en la demo sin backend solo Elena tiene contenido; el resto del catálogo de ejemplo llega con
  0 paradas. Con la API toda misión tiene paradas (lo garantiza K12), así que la regla no afecta al banco real.

### D-30 · El cliente se genera y se versiona

- **Qué:** `pnpm generar:api` regenera `src/api/esquema.d.ts` desde `docs/openapi.yaml`, y el archivo
  generado se sube al repo.
- **Por qué:** Vercel compila solo el repo del front y `docs/` vive fuera; si no se versionara, el build
  fallaría. La prueba `internal/dto/openapi_test.go` del backend mantiene el YAML al día.

### D-31 · Cambios visibles al pasar a la API

- **«Ver cómo calcula el sistema»** ahora muestra θ, n y el nivel σ(θ), que es lo que calcula el servidor. La
  explicación de la variante elegida (antes en esa misma sección) pasa a la línea de tiempo «Decisiones del
  sistema».
- **Recargar a mitad de un caso** retoma la parada en la que ibas (el plan vive en el servidor). Resuelve el
  pendiente F7 de `PLAN.md`.
- **«Hola, Bruno»** solo en la demo. Con backend no hay nombre: dice «Hola» y el menú muestra «Tú · Invitado»
  hasta que exista el inicio de sesión.

### D-32 · Competencias: un código, un nivel; el código debe existir (T1)

- **Qué:** el banco trae 21 filas de recurso tipo Competencia para 11 códigos (COM-0001…COM-0011): cada
  código tiene una revisión `-v01` (`es_demo = Sí`) y una `-v02` (`es_demo = No`), salvo COM-0011 que solo
  tiene la `-v01` y ninguna pregunta. El motor ya guardaba θ por **código** (D9), de modo que las dos
  revisiones comparten una sola fila de `estado_competencia`; la simulación T1 lo comprueba.
  La migración 000006 agrega un disparador que rechaza un `competencia_codigo` que no exista en `recurso`
  (y el borrado de la última revisión de una competencia con estado guardado).
- **Por qué disparador y no FK:** `recurso.codigo` no es único (lo es `codigo + version`), PostgreSQL no
  permite una FK a una columna sin restricción de unicidad.
- **Alternativas:** tabla `competencia(codigo)` con FK real (más piezas que mantener; ver divergencia E).

### D-33 · Qué lee el motor de `regla_adaptacion` (T1)

- **Nada de umbrales.** `META`, `BAJO`, `ALTO`, `a` y `b` son constantes en `internal/motor/constantes.go`.
  `regla_adaptacion` solo da el `regla_id` que se guarda en cada `decision_adaptativa`; `habilitada` y
  `parametros` no se leen (ver `05_divergencias.md`, fila 6).


### D-34 · ⚠ El feedback es siempre inmediato; `feedback_aprendizaje` ya no decide nada (T1B)

- **Qué:** el alumno recibe la corrección al responder CADA parada, en todas las misiones: si acertó, la
  explicación de la opción que eligió y la de la correcta, la explicación general de la pregunta, el «Para
  recordar» y el error probable de la opción elegida (cuando la tiene). La política efectiva es la constante
  `model.PoliticaDeFeedbackEfectiva` (= «Tras confirmar»); `SesionService` la usa en un solo sitio y
  `Sesion.feedback_aprendizaje` informa esa política, no la del Excel. La pantalla de resultado sigue
  existiendo como resumen: pedirla con la sesión abierta sigue dando 409.
- **Por qué:** decisión del equipo. El Excel marcaba «Al finalizar» en 33 de las 34 misiones y el alumno solo
  veía «Respuesta registrada».
- **Qué se sigue haciendo con la columna:** se importa, se valida (K: «Tras confirmar» o «Al finalizar») y se
  guarda en `mision.feedback_aprendizaje`, pero no se lee para decidir nada. Si algún día el equipo quiere
  volver a respetarla, el cambio es una línea (la constante).
- **Es seguro:** las variantes de las paradas siguientes se fijan al iniciar la sesión, así que ver la
  corrección no cambia lo que viene. «Progreso» ya cuenta las respuestas al instante.
- **Alternativas:** respetar la columna y editar el Excel (no se toca el contenido del Excel).

### D-35 · ⚠ Edad y sexo del paciente siempre visibles en la tarjeta; el retrato sale de ellos (T1B)

- **Qué:** `Mision.paciente` trae SIEMPRE `edad`, `unidad_edad` y `sexo` cuando el caso los tiene definidos
  (sexo solo si es Femenino, Masculino o Intersexual). `motivo_consulta` y `contexto_asistencial` siguen
  dependiendo de la lista blanca de la primera parada (D-20). Dentro de una parada (`Parada.paciente`) todo
  sigue dependiendo de la lista blanca de su variante. `IntentoDeHistorial.perfil_paciente` y
  `ErrorRepetido.casos` (ahora una lista de pacientes) llevan nombre, edad y sexo para el retrato.
- **Por qué:** la edad aparecía en solo 10 de 26 casos (únicamente donde la primera parada listaba `edad`) y el
  sexo en 1 de 26; sin ellos el front no podía escribir «Rafael, 52 años» ni dibujar un retrato coherente
  (Hugo salía con peinado femenino; Elena, de 68, como un joven). Edad y sexo no revelan el diagnóstico ni
  son datos privados del contrato (tema, diagnóstico, título interno, objetivo, interpretación, `es_correcta`).
- **Los 26 casos tienen la edad definida** (`estado_edad = Definido`, unidad «Años»): ninguno queda sin edad.
- **Retrato:** una función del front (`retratoDePaciente`, `components/portraits.ts`) elige el peinado según
  sexo y tramo de edad (joven < 40, adulto 40–64, mayor ≥ 65) con un hash del nombre, así el mismo paciente
  se ve igual en todas las pantallas. Sin sexo definido, un peinado neutro.
- **Alternativas:** dejar edad y sexo bajo la lista blanca (D-20) y poner un retrato genérico.

### D-36 · Vocabulario: misión vs caso (T1B)

- **Qué:** lo que el alumno juega es una **misión**; el **caso** es la historia del paciente. Los botones,
  títulos y totales dicen «misión» («Empezar misión», «Tu siguiente misión», «Misiones completadas: 1 de 34»,
  «Terminaste la misión «…»»); al paciente se le nombra por su nombre («Elena, 68 años»). El valor
  `DecisionDelSistema.tipo` pasa de «Siguiente caso» a «Siguiente misión». La lista completa de textos
  cambiados está en `docs/verificacion/REPORTE_T1B.md`.
- **Los totales** («N de M») cuentan misiones (no casos) y solo las que el alumno ve en la lista de su
  territorio: M sale de la misma consulta que la lista y N excluye las retiradas. En `ENTORNO=demo` esas
  34 incluyen las 2 misiones marcadas `es_demo` (MIS-0001 y MIS-0002), porque en demo se cargan y se listan;
  en `prod` no se cargan.
- **Se dejó:** los nombres internos del código (`siguienteCaso`, `/api/siguiente-caso`, `CalificacionCaso`)
  y el eslogan de la portada «Decide como en la consulta, caso a caso» (idiomático, no cuenta ni nombra nada).

### D-37 · Las pruebas usan su propia base (T1B)

- **Qué:** `go test ./...` se conecta a `oddysmedic_test` (la crea sola, en el mismo Postgres de la demo) y se
  niega a correr si `TEST_DATABASE_URL` apunta a una base cuyo nombre no termine en `_test`. Sin la variable,
  usa `postgres://oddys:oddys_local@localhost:54330/oddysmedic_test`; sin servidor, las pruebas con base se
  saltan. Dentro de esa base cada prueba sigue teniendo su propio esquema, migrado y borrado al terminar.
- **Por qué:** la verificación T1 corrió contra la base de la demo y dejó sesiones de prueba y calibración de
  variantes movida.
- **Ojo:** las pruebas e2e de Playwright con proyecto `api` SÍ usan la API y la base de la demo (juegan misiones
  de verdad). Tras correrlas, `scripts/reiniciar_progreso.sh`.

### D-38 · Reinicio del progreso (T1B)

- **Qué:** `scripts/reiniciar_progreso.sh` (envuelve `src/back/cmd/reiniciar`) muestra cuánto progreso hay,
  pide escribir REINICIAR y entonces borra estudiantes, sesiones, respuestas, niveles de competencia,
  decisiones del motor y calificaciones, y devuelve cada variante a su `dificultad_motor` inicial (con
  `motor.DificultadInicial`, la misma función del importador) con `n_respuestas = 0`. No toca el contenido ni
  el historial de importaciones. `-si` omite la pregunta.
- **Por qué:** dejar la demo limpia sin volver a cargar el Excel (volver a cargarlo no sirve: K15 protege las
  variantes ya usadas y no recalibra).

### D-39 · ⚠ Un solo repositorio: MVP (T1B)

- **Qué:** el repo `MVP` es el central. `src/back` y `src/front` dejaron de ser repos git propios: su contenido y
  **todo su historial** se fusionaron en `MVP` (rama `main`), y desaparecieron las ramas `feat/integracion-backend`,
  `t1-verificacion` y `t1-correcciones` (estaban en línea recta y quedaron incluidas en `main`; ningún commit se
  perdió).
- **Respaldo:** los `.git` que tenían los repos internos se guardaron sin tocar en
  `respaldo/git-back-antes-de-unificar` y `respaldo/git-front-antes-de-unificar` (carpeta ignorada por git). El del
  front conserva su remoto `origin` (`CaVassM/Build-OddysMedic-Case-Journey`) y la rama `ui-ficha-clinica` remota.
- **Qué implica:** (1) `MVP` no tiene remoto: hay que crear o elegir uno para subirlo. (2) El deploy de la demo en
  Vercel estaba ligado al repo de GitHub del front (`vercel.json` en `src/front`, se publicaba con cada push a
  `main`): al subir `MVP` hay que apuntar Vercel a este repo con «Root Directory» = `src/front`. (3) Mientras no se
  haga eso, el repo de GitHub del front **no recibe** estos cambios.
- **Alternativas:** dejar tres repos (como estaba); submódulos o `git subtree` (más ceremonia).

### D-40 · ⚠ Solo se ofrecen las misiones adaptables (T2)

- **Qué:** con `SOLO_MISIONES_ADAPTABLES=true` (activada por defecto en `ENTORNO=demo`, desactivada en prod) solo
  son visibles las misiones que tienen **al menos una casilla (`posicion`) con 2 o más variantes permitidas en
  `posicion_variante`**. Con el banco actual quedan **27 de 34**; fuera: MIS-0002, 0007, 0008, 0009, 0023, 0026 y
  0028 (todas con una sola variante por casilla).
- **Una sola definición:** `repository.PoliticaDeVisibilidad.MisionVisible()` (`visibilidad.go`) devuelve la condición
  SQL «vigente (no retirada, última versión) Y adaptable». La usan explorar (mundos, territorios y misiones),
  la ficha de una misión, iniciar una sesión, el progreso («N de M»), el mapa del recorrido y el motor
  (`MisionesHabilitadas`, o sea las reglas 1 y 2). La política llega desde la configuración (`cmd/api/aplicacion.go`).
- **Las ocultas siguen cargadas:** no se borra nada; su ficha y `POST /api/sesiones` responden 404.
- **Por qué:** sin elegir entre variantes, el motor no tiene nada que adaptar dentro de la misión; para la demo
  interesa mostrar la adaptación.
- **Alternativas:** filtrar en el front (el motor seguiría pudiendo recomendarlas: descartado).

### D-41 · Perfiles de demo sin login (T2) — temporal hasta la Tarea 4

- **Qué:** la pantalla `/entrar` ofrece «Entrar como Bruno» y «Empezar como alumno nuevo». El back expone
  `GET /api/demo/perfiles`, `POST /api/demo/entrar` y `POST /api/demo/reiniciar` (solo con `ENTORNO=demo`); el
  perfil se reconoce por el **correo** (`bruno@demo.oddysmedic.test`, `nuevo@demo.oddysmedic.test`).
  `estudiante` tiene ahora `nombre` y `correo` (NULL-ables; la Tarea 4 los usará; migración 000007).
- **Reiniciar este perfil:** borra solo el progreso del estudiante que lo pide y solo si es un perfil reiniciable
  (el nuevo); con Bruno o un alumno anónimo responde 409. **No** toca la calibración de las variantes (d y n), que
  es global.
- **Aislamiento para la Tarea 4:** back: `service/demo_service.go`, `controller/demo_controller.go` y las rutas
  `/api/demo/*` (se borran) más `middleware.EstudianteActual` (`TODO(auth)`). Front: `datos/identidad.ts` (el único
  módulo que guarda y lee el id), `pages/EntradaPage.tsx` y `OpcionesDeEntrada` en `datos/fuente.ts`.
- **Alternativas:** reutilizar `POST /api/estudiantes` (anónimo): no distingue perfiles ni permite una historia.

### D-42 · Bruno se siembra jugando, con reloj inyectable (T2)

- **Qué:** `cmd/sembrar_bruno` (paquete `internal/sembrador`) «juega» como Bruno por `SesionService.Responder`, con
  la lógica real del motor: nada de escribir θ o d a mano. Lo único simulado es la **hora** (`RelojSimulado`, que
  se le pasa a `MotorService` como su reloj) y las decisiones del alumno (qué misión elige y qué responde), que
  salen de un generador con **semilla**: misma semilla y misma fecha de referencia = mismo Bruno.
- **Reloj:** las fechas de las decisiones del motor, de los niveles y de las calificaciones también salen del reloj
  del servicio (antes eran `now()` de la base); un valor vacío sigue usando `now()`.
- **Perfil:** 14 misiones visibles en los últimos 20 días; aciertos con un «crédito» por competencia (estable aun con
  pocas paradas); un error probable que repite 3 veces y cuyo refuerzo (regla 1) es su siguiente misión.
- **Límite del banco:** solo hay 3 paradas de «Formulación diagnóstica» en misiones visibles, así que Bruno las juega
  todas; con 3 respuestas el nivel más alto posible es ~68 %.
- **Semilla:** 37 desde T3 (en T2 era 29; las reglas de continuación, diagnóstico y refuerzo cambiaron la historia), elegida entre 70 por dar un perfil coherente (fuerte en Formulación diagnóstica, flojo en Manejo
  terapéutico); queda como valor por defecto del comando y de la prueba.

### D-43 · ⚠ El motor no recomienda una continuación a quien no empezó la historia (T3)

- **Qué:** una misión cuyo tramo **no empieza al inicio de la historia** (una *continuación*) solo se recomienda si
  el alumno completó antes una misión anterior **del mismo caso**. Vale para todas las recomendaciones (regla 0 de
  diagnóstico, regla 1 de refuerzo, regla 2 de META) y para la lista «habilitadas».
- **Cómo se sabe que es una continuación:** con `mision.orden_inicio` y `mision.nivel_progresion`. Una misión **A
  precede** a otra **M** del mismo caso (mismo código lógico de caso, cualquier revisión) si
  `A.orden_inicio < M.orden_inicio` **o** (`A.orden_inicio = M.orden_inicio` **y** `A.nivel_progresion <
  M.nivel_progresion`). M es continuación si existe **alguna** misión visible que la precede. Con el banco actual son
  MIS-0020 (Óscar, continúa MIS-0010) y MIS-0021 (Valeria, continúa MIS-0015).
- **Una sola función:** `repository.precedeA` (SQL) arma `continua` y `anterior_completada`;
  `service.sinContinuacionesPrematuras` es el único filtro del motor (se aplica antes de `sinCompletar`).
- **En explorar:** siguen visibles y se pueden jugar (no se impide el ingreso). La tarjeta y la ficha muestran
  «Continúa la historia de <paciente>» y, si no jugó la anterior, «Te recomendamos empezar por «<misión anterior>»»
  con enlace (`Mision.continuacion`: `anterior_id`, `anterior_titulo`, `anterior_completada`).
- **Por qué:** al alumno nuevo se le sugería «Vigilar la corrección y preparar el alta», que da por sabido todo lo
  anterior.
- **Prueba:** `cmd/api/continuacion_test.go` (control negativo verificado: sin el filtro falla con MIS-0021).

### D-44 · Regla 0 · diagnóstico de inicio (T3)

- **Qué:** mientras el alumno tenga **menos de `DIAGNOSTICO_MISIONES` (5)** misiones completadas, el motor usa la
  **regla 0** (`MOT-0004`, `regla = "diagnostico"`): entre las misiones visibles y permitidas (D-40 y D-43) elige la
  que mide **más competencias con n = 0**; empata por la **P más cercana a 0,5**; si siguen empatadas, la primera.
  `0` desactiva el diagnóstico. Pasadas las N misiones vuelven las reglas 1 y 2.
- **Registro:** `decision_adaptativa.regla_id` apunta a `MOT-0004` (migración 000008) y el `detalle` guarda
  `misiones_completadas`, `misiones_diagnostico`, `competencias_nuevas` (cuántas competencias sin evidencia mide)
  y la distancia a P = 0,5.
- **Interfaz:** indicador discreto «Conociendo tu nivel · misión 2 de 5» (`diagnostico.{mision_actual,total}` en
  `siguiente-caso`, ficha de misión y sesión). El texto no dice «examen» ni «evaluación» (probado).
- **Alternativas:** una prueba de nivel aparte (descartado: el alumno entra jugando casos desde el primer minuto).

### D-45 · ⚠ Refuerzo tipo examen: una parada final que no es de la historia (T3)

- **Qué:** al responder la **última parada de caso**, si el alumno falló ≥ 1 (respuesta «Incorrecta»; «No sé» y
  omisión no cuentan), el servidor agrega una parada final **«Refuerzo»** con **1–2 preguntas tipo examen** de la
  competencia que **más falló** (empate: código menor). Número de preguntas = `min(2, fallos de esa competencia)`.
  Si no hay preguntas de esa competencia en el banco de examen, **se omite**; si acertó todo, no hay refuerzo.
- **Cómo se modeló (migración 000009):**
  - `pregunta.formato` admite `Examen`; `pregunta.nodo_id` es opcional con `CHECK ((formato = 'Examen') = (nodo_id IS NULL))`:
    una pregunta de examen no tiene nodo y cualquier otra lo exige.
  - `intento.posicion_id` es opcional; `intento.tipo_parada` (`Caso` | `Refuerzo`) y `intento.orden_refuerzo` (1, 2…),
    con `CHECK intento_parada_coherente` (caso ⇒ posición y sin orden de refuerzo; refuerzo ⇒ sin posición y con
    orden) e índice único `(sesion_id, orden_refuerzo)`. **El refuerzo es un intento más**: usa la misma
    transacción, `ACTUALIZAR` (θ, d, n), el mismo feedback inmediato y el mismo historial.
  - El **plan** de refuerzo se registra en `decision_adaptativa` con `tipo = 'Refuerzo'`, regla `MOT-0005`, la variante
    elegida y `detalle = {orden, pregunta_id, pregunta_codigo, competencia_codigo, fallos}`; es único por
    `(sesion_destino_id, orden)`. Así queda trazado por qué se mostró cada pregunta.
- **Numeración:** las paradas de refuerzo siguen a las de caso (`orden = paradas de caso + n`). `Parada.tipo` y
  `ParadaDeRuta.tipo`/`ParadaResuelta.tipo` valen `Caso` o `Refuerzo`; una parada de refuerzo no trae paciente ni
  datos. La sesión **termina** al responder la última de refuerzo (`cerrarSiTermino`).
- **Resumen:** `resumen` del resultado cuenta solo las paradas del caso; el refuerzo se lista aparte (con su `tipo`).
- **Banco:** se carga desde un Excel **aparte** con la hoja `PREGUNTAS_EXAMEN` (`docs/DICCIONARIO_PREGUNTAS_EXAMEN.md`):
  `/admin/carga` y `cmd/importer` lo detectan por tener esa hoja y no tener `CASOS_MAESTROS`. Reglas X01–X08;
  competencias y errores se citan por su clave y deben existir ya en la base (X06, se comprueba contra la base);
  «Validado» no se admite porque el archivo no trae hoja `VALIDACION` (misma lógica que K16).
- **Contenido de ejemplo:** `docs/banco_examen_ejemplo.xlsx` (8 preguntas de Endocrinología reformuladas de
  preguntas de caso, sin afirmaciones clínicas nuevas; `es_demo = Sí`, Borrador, «ejemplo técnico, pendiente de
  reemplazo por ENAM»). Lo genera `cmd/generar_banco_examen`.
- **Alternativas:** guardar el refuerzo en una tabla aparte (descartado: duplicaría el historial y el aprendizaje del
  motor); crear nodos y posiciones falsos para cada pregunta de examen (descartado: ensucia el banco de casos).

### D-46 · El tutorial es del estudiante, no del navegador (T3)

- **Qué:** `estudiante.tutorial_completado` (migración 000008). El tutorial se muestra **solo en la primera misión**
  del alumno (`Sesion.tutorial_pendiente`) y mientras no lo haya completado u omitido
  (`POST /api/tutorial/completar`, 204). «Reiniciar este perfil» lo reactiva. Bruno nace con el tutorial completado.
- **Por qué no `localStorage`:** al cambiar de navegador o reiniciar el perfil, el estado debe seguir al estudiante.

### D-47 · Perla clínica: al final de la misión y tras un error, nunca antes de responder (T3)

- **Qué:** (1) tarjeta **«Perla clínica»** en el resultado con las perlas de `momento_uso = 'Fin de misión'`
  ligadas a **cualquier pregunta de la misión**, sin duplicados (sin perlas, no se muestra); (2) perla **«Tras error»**
  de uso automático (`uso_automatico`) dentro de la corrección cuando el alumno **falla eligiendo** una opción cuyo
  error probable es el de la perla (`Correccion.perla`).
- **Contrato de visibilidad:** la API **no** expone perlas antes de responder: el vigilante de
  `contrato_test.go` rechaza las claves `perla`/`perlas` y el **texto** de cualquier perla en una respuesta previa a la
  corrección.
- **Contenido en Borrador:** la perla trae `sin_validar = true` y la interfaz muestra «Contenido sin validación médica».

### D-48 · Bienvenida del alumno nuevo, una sola vez y guardada en el estudiante (T3C)

- **Qué:** antes del primer inicio, 3 pantallas cortas a pantalla completa (qué es OddysMedic, cómo funciona,
  «Empezar»), saltables. Sin las palabras «evaluación» ni «examen»: el diagnóstico de inicio (D-44) va camuflado.
- **Dónde vive la marca:** `estudiante.bienvenida_vista` (migración 000010), como el tutorial (D-46). `GET
  /api/estado-del-alumno` dice `bienvenida_pendiente`; `POST /api/bienvenida/completar` (204) la apaga, tanto con
  «Saltar» como con «Empezar». «Reiniciar este perfil» la reactiva (`BorrarProgresoDe`). Bruno nace con ella vista.
- **Dónde se aplica:** `/inicio` (`InicioConBienvenida` en `App.tsx`) desvía a `/bienvenida` si está pendiente;
  `/bienvenida` devuelve al inicio a quien ya la vio. La demo sin servidor no tiene bienvenida.
- **Alternativas:** `localStorage` (descartado, igual que en D-46: debe seguir al estudiante y reiniciarse con él).

### D-49 · De dónde viene la pregunta de refuerzo (T3C)

- **Qué:** la parada de refuerzo muestra su origen: si la pregunta trae `fuente_opcional` (p. ej. «ENAM 2023») se
  muestra tal cual; si no y es de ejemplo, «Práctica basada en el caso de <paciente>», con el paciente del caso de la
  pregunta de origen (sin la marca «(sintético)»). Si no hay ninguno de los dos, no se muestra nada.
- **Cómo se guarda:** columna `pregunta_origen` (opcional, `PRE-0034`, regla X09) en `PREGUNTAS_EXAMEN` →
  `pregunta.origen_codigo`. El ejemplo ya no usa `fuente_opcional` para esto: queda vacía, reservada para fuentes
  reales. `Parada.origen` (solo en refuerzo) lo arma `service.textoDeOrigen` con `ContenidoRepository.OrigenDePregunta`.

### D-50 · Explicar el refuerzo la primera vez, una sola vez (T3C)

- **Qué:** la primera parada de refuerzo que ve un alumno trae `explicar_refuerzo = true` y la pantalla intermedia
  que anuncia el refuerzo (ver D-53) añade «No forma parte del caso: sirve para practicar y ajustar tu nivel». `estudiante.refuerzo_explicado` (migración 000010); `POST
  /api/refuerzo/explicado` (204), que la interfaz llama al pulsar «Entendido» o al responder. «Reiniciar este perfil»
  la reactiva; Bruno nace con ella vista.

### D-51 · El tutorial bloquea el resto de la pantalla (T3C)

- **Qué:** mientras está activo, nada fuera del paso responde a clics ni teclado. Se logra con `inert` sobre
  `#root` (cubre clic, teclado y lectores de pantalla) y el tutorial en un **portal** fuera de `#root`; además los
  atajos 1–4 de la pregunta se ignoran porque los eventos de un portal suben por el árbol de React.
- **Halo:** el resto se oscurece con una sombra enorme del halo; este queda rodeado por un borde blanco y un anillo
  aguamarina que **pulsa 3 veces** (`animation-iteration-count: 3`) y desaparece. Con `prefers-reduced-motion`,
  halo fijo sin pulso. Los pasos sin elemento (refuerzo, final) oscurecen toda la pantalla.
- **Tarjeta:** se ancla al elemento señalado (debajo, arriba, a la derecha o a la izquierda: la primera que no lo
  tape) y se recalcula al cambiar de paso, de scroll y de tamaño. Hasta 520 px va como hoja inferior y el elemento se
  sube a la parte alta (la pantalla gana 280 px abajo mientras dura).
- **Pasos:** historia y pestañas, pregunta, seguridad, «No sé», corrección, **refuerzo** («Si te equivocas, al final
  puede aparecer una pregunta tipo examen. Te diremos de dónde viene») y **final** («¡Ahora te toca a ti! Prueba
  completando este caso» → «Empezar», que desbloquea todo y lo marca como visto). «Saltar tutorial» y Esc también.
- **Consecuencia para las pruebas:** un alumno con el tutorial pendiente no puede responder; los helpers de e2e lo
  completan por la API salvo que se pida lo contrario.

### D-52 · Transiciones y siluetas de carga, con mesura (T3C)

- Fundido corto (180 ms, con un desliz de 6 px) al cambiar de pantalla; la clave es la ruta, así que pasar de parada
  dentro de una sesión no vuelve a animar. La corrección ya entraba suave (`.reveal`, D-34); no se anima cada clic de opción.
- La carga muestra **siluetas grises quietas** (sin brillo en bucle) en lugar de un texto suelto; el texto
  «Cargando…» sigue en el DOM para lectores de pantalla.
- `prefers-reduced-motion`: solo un fundido de opacidad. Nada en bucle ni decorativo.

### D-53 · El refuerzo se anuncia con una pantalla intermedia; el cronómetro va al pie (T3C)

- **Qué:** al llegar a una parada de refuerzo sin responder, una ventana modal («Pregunta de refuerzo») dice que es
  «una última pregunta, tipo examen, sobre lo que más te costó», la primera vez explica que no forma parte del caso
  y muestra el origen; «Ver la pregunta» la cierra y aparece la pregunta. Mientras está abierta la aplicación queda
  inerte (como en el tutorial). Sustituye a la nota que antes iba dentro de la pantalla de la pregunta.
- **Cronómetro:** sale de la ruta de paradas (arriba solo queda «Parada 2 de 5») y va al pie, a la derecha.
- **Explorar:** filtro «Todas · Por hacer · Hechas» (con el número de cada grupo) en la lista de misiones; los mapas de
  mundos y territorios con una o dos islas usan un lienzo más bajo y las islas más grandes y juntas.
- **Progreso:** los errores repetidos se leen como errores (fondo rojizo, ×N en rojo) y «Decisiones del sistema» pasa a la
  columna izquierda, bajo «Tu seguridad», para no dejar un hueco junto a la lista de errores.

### D-54 · Despliegue: API y base en Render, front en Vercel (planes gratis)

- **API:** escucha en `PORT` (la pone Render; si no, `PUERTO` u 8080). `CORS_ORIGENES` (lista) y
  `CORS_PATRON_PREVIEW` (un «*» en la primera parte del dominio, con texto fijo: `https://*.vercel.app` se rechaza); sin
  variables, solo localhost. Antes la variable se llamaba `ORIGENES_CORS`. Las migraciones se aplican al arrancar (el
  plan free no tiene `preDeployCommand`).
- **Blueprint:** `render.yaml`; despliega solo si el CI pasa (`autoDeployTrigger: checksPass`).
- **Arranque en frío:** el front comprueba `/api/salud` antes de la primera petición (y tras 10 minutos sin
  respuestas), avisa «Despertando el servidor…» y reintenta hasta 90 s. Las demás peticiones esperan ahí, así que
  nunca se repite un POST.
- **Administración abierta:** por decisión del equipo, el enlace público no protege `/admin` todavía.
- **CI:** el front usa pnpm (no npm). Los e2e quedan fuera (necesitan toda la pila).
