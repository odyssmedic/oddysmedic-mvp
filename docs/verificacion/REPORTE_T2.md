# Reporte T2 — modo demo: solo misiones adaptables y un alumno con historia

Rama `t2-demo` (parte de `main`; desde la unificación D-39 hay un solo repositorio, así que es una sola rama).
Sin `push`. Decisiones nuevas en `docs/DECISIONES.md`: **D-40** (misiones adaptables), **D-41** (perfiles de
demo) y **D-42** (Bruno con reloj inyectable).

## Resumen

| Comprobación | Resultado |
| --- | --- |
| `go vet` / `gofmt` | limpios |
| `go test -count=1 ./...` (base `oddysmedic_test`) | **verde**: `cmd/api`, `cmd/reiniciar`, `internal/config`, `dto`, `importer`, `motor`, `repository`, `sembrador`, `service` |
| `tsc` (con el `tsconfig` de `HEAD`, ver nota) y `npm run build` | 0 errores / build OK |
| e2e `demo` | 2 de 2 |
| e2e `api`: 18 pruebas (14 de comportamiento, 4 de ellas nuevas de la T2, y 4 de capturas) | **18 de 18**, sin desbordes horizontales |
| `docker compose up -d --build` con el código final y `scripts/preparar_demo.sh` ejecutado | hecho (ver «Estado final») |

**Docker:** tras reiniciar el PC, Docker Desktop no estaba arrancado y los contenedores estaban detenidos. Lo abrí yo
(`Docker Desktop.exe`) y levanté Postgres; después reconstruí las imágenes sin problema. En la Tarea 1B el demonio
de Docker llegó a quedarse colgado a mitad de trabajo (se resolvió reiniciándolo); no volvió a pasar en esta tarea.
Nota de `tsc`: como antes, se verificó con una copia temporal del `tsconfig` de `HEAD` (la línea sin commitear de
`tsconfig.json` sigue sin tocarse).

---

## 1. Solo misiones adaptables

### Definición exacta de «misión visible»

Una misión es visible si cumple **las dos** condiciones (`src/back/internal/repository/visibilidad.go`):

1. **Vigente:** `estado_editorial <> 'Retirado'` y es la última versión de su código.
2. **Adaptable** (solo si `SOLO_MISIONES_ADAPTABLES` está activa): tiene **al menos una casilla (`posicion`) con 2 o
   más filas en `posicion_variante`**:

```sql
EXISTS (SELECT 1 FROM posicion_variante pv JOIN posicion pos ON pos.id = pv.posicion_id
         WHERE pos.mision_id = m.id GROUP BY pv.posicion_id HAVING count(*) >= 2)
```

Con el banco actual quedan **27 de 34**. Ocultas (una sola variante por casilla): **MIS-0002, 0007, 0008, 0009,
0023, 0026 y 0028** (la prueba compara esta lista contra una consulta independiente a la base). Siguen cargadas.

| Qué | Dónde |
| --- | --- |
| Una sola función | `PoliticaDeVisibilidad.MisionVisible()` devuelve la condición SQL; todas las consultas la concatenan, ninguna la repite |
| Configuración | `SOLO_MISIONES_ADAPTABLES` (`config.Cargar`): por defecto **activada en demo y desactivada en prod**; `true/false` la fuerza; `docker-compose.yml` y `.env.example` la pasan. Valor inválido → error al arrancar |
| Quién la usa | explorar (`Mundos`, `Territorios`, `MisionesDeTerritorio`), la ficha de una misión (`EsMisionVisible` → 404), iniciar una sesión (`MotorPG.Mision.Visible` → 404), el progreso («N de M», `Avance`), el mapa del recorrido, «Tu recorrido» y **el motor** (`MisionesHabilitadas`: reglas 1 y 2) |
| Archivos | back: `internal/repository/visibilidad.go` (nuevo), `pg_contenido.go`, `pg_motor.go`, `internal/service/catalogo_service.go`, `motor_service.go`, `internal/config/config.go`, `cmd/api/aplicacion.go`, `internal/model/motor.go` |

**Pruebas:** `cmd/api/visibilidad_test.go`
- `TestVisibilidad_SoloMisionesAdaptables`: 27 en explorar; ninguna de las 7; total 27 en el progreso y en el mapa de
  territorios; la ficha y `POST /api/sesiones` de cada oculta dan 404; en la base siguen las 34.
- `TestVisibilidad_ElMotorNuncaRecomiendaUnaMisionOculta`: **12 rondas «pide la recomendación y júgala» con dos alumnos
  opuestos** (falla todo → regla 1; acierta todo → regla 2): ninguna recomendación apunta a una oculta, y la prueba
  exige haber ejercitado **las dos reglas**.
- `internal/config/config_test.go`: valores por defecto por entorno y override.
- e2e `06-perfiles-demo`: «ninguna misión oculta aparece ni se recomienda» (27 en pantalla, ninguna oculta, total «de 27»).

## 2. Dos perfiles de demo, sin login

| Qué | Detalle |
| --- | --- |
| Pantalla | `/entrar` (`pages/EntradaPage.tsx`): **«Entrar como Bruno»** y **«Empezar como alumno nuevo»**. Con backend, la portada y las pantallas del alumno llevan ahí; sin perfil elegido (o si la base se reinició) se vuelve a `/entrar` (`RequiereAlumno`). Sin backend (demo de Vercel) no cambia nada |
| «Reiniciar este perfil» | Botón en el inicio y en el menú de la cuenta, **solo del perfil nuevo**. `POST /api/demo/reiniciar` borra únicamente el progreso de ESE estudiante (sesiones, respuestas, niveles, decisiones y calificaciones) y deja al estudiante; con Bruno o un alumno anónimo responde 409. **No** toca la calibración de las variantes (d y n): es global y la comparten todos |
| API (solo con `ENTORNO=demo`) | `GET /api/demo/perfiles`, `POST /api/demo/entrar`, `POST /api/demo/reiniciar` (en `openapi.yaml`). En prod no existen |
| Tabla `estudiante` | migración **000007**: columnas `nombre` y `correo` NULL-ables + índice único sobre `lower(correo)`. Los perfiles demo se llenan con `Bruno` / `bruno@demo.oddysmedic.test` y `Alumno nuevo` / `nuevo@demo.oddysmedic.test` |
| **Aislado y documentado como «temporal hasta la Tarea 4»** | back: `service/demo_service.go` + `controller/demo_controller.go` + las rutas `/api/demo/*` (se borran) y `middleware.EstudianteActual` (`TODO(auth)`, sin cambios). front: **un único módulo**, `src/datos/identidad.ts` (guarda y lee el id; nadie más toca `localStorage`), más `EntradaPage` y `OpcionesDeEntrada` en `datos/fuente.ts`. `ApiDataSource` ya no crea alumnos anónimos por su cuenta |
| Pruebas | back: `cmd/api/demo_test.go` (perfiles; entrar; mismo id al reentrar; Bruno sin sembrar → 404; reiniciar borra solo ese perfil y no el de otro alumno; Bruno y anónimo → 409; en prod las rutas no existen). e2e: sin perfil → `/entrar`; entrar como Bruno; entrar como nuevo y reiniciar; ninguna misión oculta |
| Archivos | back: `migrations/000007_*`, `internal/model/operacion.go`, `repository/{pg_estudiante,pg_reinicio,repository}.go`, `service/demo_service.go`, `controller/demo_controller.go`, `router/router.go`, `dto/dto.go`, `docs/openapi.yaml`. front: `datos/{identidad,api,fuente}.ts`, `pages/{EntradaPage,LandingPage,InicioPage,ProgresoPage}.tsx`, `components/Topbar.tsx`, `App.tsx`, `index.css`, `api/esquema.d.ts` (regenerado) |

## 3. Bruno: un alumno con historia creíble

**Cómo se hace:** `go run ./cmd/sembrar_bruno` (paquete `internal/sembrador`). **Juega por `SesionService.Responder`** con la
lógica real del motor: nada de θ o d a mano. Lo único simulado es la **hora** (`RelojSimulado`, que se le pasa a
`MotorService` como su reloj inyectable) y lo que decide el alumno (qué misión elige y qué responde), que sale de un
generador con **semilla** (29): misma semilla y misma fecha → el mismo Bruno. Para que las fechas de **todo** salgan del
reloj, también las de las decisiones del motor, los niveles de competencia y las calificaciones dejaron de ser `now()`
de la base (si llegan vacías, se sigue usando `now()`).

**Defecto que encontré y corregí:** la primera versión recorría un `map` de Go (orden aleatorio) al elegir el error a
repetir, y la prueba de determinismo falló una vez de forma intermitente. Ahora se recorre por código de misión; la
prueba corre 3 veces seguidas en verde y el script, dos veces, dio salida idéntica.

**Perfil final** (evidencia completa en `evidencia/T2_bruno.md`; los números salen de los servicios reales):

- **14 misiones completadas, todas visibles**, repartidas del 27/11 al 16/12 (última «ayer»), a horas de 9 a 21 h;
  27 de 49 decisiones acertadas (55 %); tiempo medio por decisión 77 s (todas entre 40 y 120 s, nunca 0 s).
- Variedad: respuestas «No sé», los tres niveles de seguridad (Poco / Algo / Mucho, incluidos errores con «Mucho»),
  y **calificación de 1 a 5 estrellas en 9 de las 14 misiones** (valores 1, 3, 4 y 5), alguna con comentario.

| Competencia | Aciertos | θ | Nivel | Estado |
| --- | --- | --- | --- | --- |
| **Formulación diagnóstica** (fuerte) | 3/3 (100 %) | 0,73 | **68 %** | En progreso |
| **Manejo terapéutico** (débil) | 4/11 (36 %) | −1,32 | **21 %** | Refuerzo sugerido |
| Selección de pruebas | 5/8 (63 %) | −0,29 | 43 % | Refuerzo sugerido |
| Interpretación de resultados | 5/9 (56 %) | −0,51 | 38 % | Refuerzo sugerido |
| Priorización | 3/5 (60 %) | −0,12 | 47 % | Refuerzo sugerido |
| Toma de decisiones | 2/5 (40 %) | −1,05 | 26 % | Refuerzo sugerido |
| Diagnóstico diferencial | 1/2 (50 %) | −0,29 | 43 % | Refuerzo sugerido |
| Prevención | 3/5 (60 %) | 0,00 | 50 % | En progreso |
| Reconocimiento de información clínica | 1/1 | 0,14 | 53 % | Sin evidencia suficiente |

- **Error repetido:** «Ignora una condición que modifica el tratamiento» (ERR-0007), **3 veces** (ningún otro error llega
  a 3).
- **Su siguiente misión:** **«Metas clínicas y opciones de tratamiento» (MIS-0031, Gabriel, 44 años)** por la **regla 1
  (refuerzo)**: «repetiste el error «Ignora una condición que modifica el tratamiento» y esta misión refuerza esa
  competencia», P de acierto estimada 66 %. Se ve en su inicio. La sembradora **falla** si el cierre de la historia no
  es un refuerzo.
- **Nota sobre «~70 %» en Formulación diagnóstica:** el banco solo tiene **3 paradas** de esa competencia en misiones
  visibles; Bruno las juega todas. Con 3 respuestas acertadas el nivel (σ(θ)) es 68 %, que es lo más alto posible: por
  eso el «~70 %» es de **nivel**, no de acierto (100 %). La semilla (29) se eligió entre 80 por dar este perfil coherente.

**Pruebas:** `internal/sembrador/bruno_test.go` (con el banco real): 12–15 misiones, ninguna oculta, fechas dentro de
~3 semanas y en orden, tiempos 40–120 s, hay «No sé», niveles de seguridad y calificaciones, fechas de decisiones /
calificaciones / niveles no posteriores a «hoy» (usan el reloj simulado), Formulación fuerte y Manejo débil, error
repetido y siguiente misión de refuerzo no completada, el perfil nuevo existe y está vacío; **determinista** (dos bases,
misma semilla, mismo resultado; otra semilla, otro Bruno); no se puede sembrar dos veces.

## 4. Preparar la demo en un comando

```bash
docker compose up -d --build        # API, front y Postgres con el código actual
./scripts/preparar_demo.sh          # pide confirmación; con -si no pregunta
```

`scripts/preparar_demo.sh`: (1) reinicia el progreso de todos los alumnos y la calibración (`reiniciar_progreso.sh`,
con confirmación), (2) vuelve a cargar `docs/banco.xlsx` (idempotente), (3) siembra a Bruno y deja el perfil «Alumno
nuevo» vacío. Comprueba antes que haya Postgres en `localhost:54330`. Variables opcionales: `SEMILLA`, `HOY`,
`DATABASE_URL`. **Idempotente verificado:** se corrió dos veces seguidas y la salida del perfil de Bruno es idéntica
(`diff` sin diferencias). Requiere Go en el equipo (corre `go run` contra la base de Docker).

## 5. Pulido: «Por qué no» en pantallas chicas

En la corrección a ≤ 520 px el enlace pasa **debajo** del texto de la opción (antes iba al lado y dejaba las opciones C y
D de 4–5 líneas muy angostas). Archivo: `src/front/src/index.css`. Evidencia: `capturas_t2/sesion-correccion-375.png`
(las opciones C y D ocupan todo el ancho y «Por qué no» queda debajo).

## Capturas (entregable 2) — revisadas a ojo en 375, 768 y 1280 px

`docs/verificacion/capturas_t2/` (las genera `e2e/api/92-capturas-t2.spec.ts`, con detector de desbordes que pasó):
`entrada-*`, `bruno-inicio-*`, `bruno-explorar-*`, `bruno-progreso-*`, `nuevo-inicio-*` y `sesion-correccion-*`.

Qué vi: la pantalla de entrada con dos tarjetas claras (en 375 se apilan, en 768 y 1280 van lado a lado); el inicio de
Bruno con su siguiente misión de refuerzo, Formulación diagnóstica 68 % «En progreso», «Misiones completadas: 14 de 27» y
las tres misiones recientes con tiempos realistas; explorar con **27 misiones**, la recomendada arriba y las completadas
al final; el progreso con el mapa de pacientes, el error repetido ×3, «Decisiones del sistema» y la tabla de
competencias; y el inicio del alumno nuevo vacío («0 de 27», «Aquí verás las misiones que vayas terminando», botón
«Reiniciar este perfil»). Ajuste hecho tras mirarlas: el botón «Reiniciar este perfil» salía sin borde y se le dio
estilo propio. Detalle conocido: en el perfil vacío queda un hueco entre «Tu siguiente misión» y «Misiones recientes»
(es la maquetación de dos columnas que ya existía, con la columna derecha más alta).

## Estado final

- `docker compose up -d --build` hecho con el código final; `scripts/preparar_demo.sh` ejecutado al final (después de
  correr los e2e, que juegan misiones y mueven la calibración global de las variantes).
- Comprobado por la API tras `preparar_demo.sh`: Bruno = 14 de 27 misiones, 49 respuestas, siguiente misión «Metas clínicas
  y opciones de tratamiento» por la regla `error_repetido`; Alumno nuevo = 0 de 27 y sin respuestas. Los contenedores
  `api`, `front` y `postgres` están arriba y sanos. (Al correr las capturas de la T1 y T1B con el código nuevo, las
  imágenes de `capturas/` y `capturas_t1b/despues/` se regeneraron con la interfaz actual.)
- Aviso: **correr los e2e del proyecto `api` ensucia la demo** (juegan misiones con alumnos propios y modifican d y n de
  las variantes): después hay que volver a correr `scripts/preparar_demo.sh`.

## Decisiones que tomé y por qué

1. **La regla de visibilidad vive en un solo sitio (SQL) y se configura al armar los repositorios**, no con `if` en cada
   pantalla: así el motor y las pantallas no pueden discrepar.
2. **Misiones ocultas: 404 en ficha e inicio de sesión** (no solo ocultas de la lista): un id conocido no las resucita.
   Las sesiones ya jugadas de una misión que luego se oculte se siguen leyendo.
3. **Perfiles identificados por correo** (columna que ya pedía la Tarea 4) en vez de una tabla nueva de perfiles; el
   perfil «nuevo» se crea al entrar, Bruno solo lo siembra el comando (su historia no se inventa al vuelo).
4. **Reiniciar un perfil no recalibra variantes:** d y n son globales; deshacerlos por alumno no tiene sentido.
5. **Bruno acepta la sugerencia del motor el 60 % de las veces, pero ignora los refuerzos** durante la historia: así el
   error repetido sigue «pendiente» y es lo que recomienda al final (el motor deja de contar un error cuando el alumno
   ya jugó su refuerzo).
6. **Crédito de acierto por competencia en vez de un sorteo puro:** con 3 paradas, un sorteo daba 0 % o 100 %; el
   crédito acumulado sigue el perfil (70 %, 35 %…) de forma estable y sigue siendo reproducible.
7. **`/api/demo/*` solo en `ENTORNO=demo`:** en prod no existen.

## Para el equipo médico / pendientes

- El banco solo tiene **3 paradas de «Formulación diagnóstica»** y 2 de «Reconocimiento de información clínica» y de
  «Integración clínica» en misiones adaptables: con tan pocas, esas competencias casi nunca llegan a «tener evidencia»
  (≥ 2 respuestas) para un alumno real. Conviene agregar preguntas o variantes de esas competencias.
- Las 7 misiones ocultas (MIS-0002, 0007, 0008, 0009, 0023, 0026, 0028) necesitan **una segunda variante** en alguna
  casilla para volver a ofrecerse con la regla activa.
- Cuando llegue la Tarea 4: borrar `service/demo_service.go`, `controller/demo_controller.go`, las rutas `/api/demo/*`,
  `datos/identidad.ts` y `pages/EntradaPage.tsx`, y llenar `estudiante.nombre`/`correo` desde el login.
