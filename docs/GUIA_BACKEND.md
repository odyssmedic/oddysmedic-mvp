# Guía del backend para quien viene de Java

El backend de OddysMedic está en `src/back`. Es Go, pero está organizado como una aplicación Spring:
capas con nombre conocido, dependencias por constructor y SQL a la vista. Esta guía te lleva de lo que ya
sabes de Java a lo que vas a ver aquí.

## 1. Mapa de carpetas

```
src/back/
├── cmd/
│   ├── api/main.go              arranque de la API
│   ├── api/aplicacion.go        «inyección de dependencias» a mano
│   ├── api/contrato_test.go     pruebas de la API completa (contrato de visibilidad)
│   └── importer/main.go         CLI del importador (usa el mismo servicio que la API)
├── internal/
│   ├── config/                  variables de entorno → struct Config
│   ├── model/                   entidades y vocabulario del dominio
│   ├── dto/                     JSON de entrada y salida (espejo de docs/openapi.yaml)
│   ├── repository/              interfaces + SQL de PostgreSQL
│   ├── service/                 lógica de negocio
│   ├── motor/                   el motor Elo, funciones puras
│   ├── importer/                Excel → entidades → base
│   ├── controller/              handlers HTTP
│   ├── middleware/              CORS, logs, recuperación, identidad, RequireAdmin
│   ├── router/                  tabla de rutas
│   └── pruebas/                 utilidades para las pruebas (base aislada, contenido mínimo)
└── migrations/                  SQL versionado (golang-migrate), embebido en el binario
```

| Aquí | En Spring | Qué hay |
| --- | --- | --- |
| `cmd/api/main.go` | la clase `@SpringBootApplication` | lee la configuración, migra, conecta, arranca el servidor y lo apaga con orden |
| `cmd/api/aplicacion.go` | el contenedor de beans | crea cada objeto con su constructor y le pasa sus dependencias, de abajo arriba |
| `internal/config` | `@ConfigurationProperties` | `config.Cargar()` lee el entorno una vez y valida |
| `internal/model` | clases `@Entity` | structs del DER v2 en español (`Caso`, `Variante`, `Intento`), sin anotaciones ni ORM |
| `internal/dto` | DTO / `record` | lo que viaja en JSON; las etiquetas `json:"…"` son el `@JsonProperty` |
| `internal/repository` | `JpaRepository` | una interfaz por agregado (`SesionRepository`) y su implementación `SesionPG` con el SQL escrito a mano |
| `internal/service` | `@Service` | reglas de negocio y transacciones |
| `internal/motor` | una clase utilitaria de métodos estáticos | el pseudocódigo del motor, sin BD ni HTTP |
| `internal/controller` | `@RestController` | leer petición → llamar a un servicio → escribir respuesta |
| `internal/controller/respuestas.go` | `@ControllerAdvice` | traduce errores del dominio a 400/404/409/500 |
| `internal/middleware` | `Filter` / `HandlerInterceptor` | funciones que envuelven a los handlers |
| `internal/router` | los `@GetMapping` repartidos | todas las rutas en una tabla, en un solo archivo |
| `migrations/` | `db/migration` de Flyway | `000003_operacion.up.sql` y su `.down.sql` |

**Dos reglas que no se rompen:** el controller nunca toca SQL; el repository nunca decide nada del negocio.

## 2. Go en cinco minutos (traducido a Java)

| Go | Java | Ejemplo en el código |
| --- | --- | --- |
| Interfaces implícitas: un tipo «es» una interfaz si tiene sus métodos | `implements` | `*BaseDeDatos` cumple `repository.Transaccionador` sin declararlo |
| `func (s *MotorService) Metodo()` | un método de instancia; `s` es `this` | `service/motor_service.go` |
| Un error es un valor de retorno: `x, err := f()` | excepciones | `if err != nil { return err }` en todas partes |
| `fmt.Errorf("leer sesión: %w", err)` | `new RuntimeException("leer sesión", causa)` | envolver con contexto sin perder la causa |
| `errors.Is(err, model.ErrNoEncontrado)` | `catch (NoEncontradoException e)` | `controller/respuestas.go` |
| `defer filas.Close()` | `finally` / try-with-resources | casi todos los repositorios |
| `context.Context` | el «contexto de la petición» + `@Transactional` | la transacción viaja dentro del contexto (`repository/conexion.go`) |
| `*string` | un campo que admite `null` | columnas opcionales (`OpcionID *string`) |
| `go func() { … }()` | `executor.submit(…)` | solo en `cmd/api/main.go`, para escuchar y esperar la señal de apagado |
| Struct incrustado | herencia / `@MappedSuperclass` | `model.Caso` incrusta `model.Version` |
| `[T any]` | genéricos `<T>` | `service.puntero[T]`, `importer.filtrar[T]` |
| No hay `null` para `string`; no hay `enum` | — | `iota` para enumeraciones (`motor.Respuesta`) |

No hay variables globales ni `panic`: todo llega por constructor y todo error se devuelve.

## 3. Recorrido completo de una petición: `POST /api/sesiones/{id}/intentos`

El alumno responde una parada. Esto es lo que pasa, archivo por archivo.

```
navegador ──POST──▶ router ─▶ middleware ─▶ controller ─▶ SesionService ─▶ MotorService ─┬─▶ motor (cuentas)
                                                                                         └─▶ repositories ─▶ PostgreSQL
```

1. **Router** — `internal/router/router.go`. La línea
   `{"POST /api/sesiones/{id}/intentos", deps.Alumno.EnviarIntento}` asocia la ruta con el método. Al ser una
   ruta del alumno, queda envuelta por `middleware.EstudianteActual`.

2. **Middlewares** — `internal/middleware/middleware.go`. En orden: `Recuperar` (si algo revienta, responde
   500 en vez de tumbar el servidor), `Registrar` (una línea de log), `CORS` y `EstudianteActual`, que lee la
   cabecera `X-Estudiante-Id`, comprueba que el alumno existe y deja su id en el contexto.

3. **Controller** — `AlumnoController.EnviarIntento` en `internal/controller/alumno_controller.go`. Lee el
   JSON a un `dto.EnviarIntento`, toma el id de la ruta (`peticion.PathValue("id")`) y del alumno
   (`middleware.EstudianteDe(ctx)`), llama a `SesionService.Responder` y escribe la respuesta con 201. Si el
   servicio devuelve un error, `responderError` elige el código HTTP.

4. **SesionService.Responder** — `internal/service/sesion_service.go`. Comprueba que la sesión es de este
   alumno, traduce «parada 2» a la posición de la misión y delega en el motor. Después decide si la respuesta
   lleva la corrección: siempre (feedback inmediato en todas las misiones, D-34; la columna `feedback_aprendizaje` del Excel ya no decide).

5. **MotorService.RegistrarRespuesta** — `internal/service/motor_service.go`. Abre UNA transacción
   (`transacciones.EnTransaccion`) y dentro:
   - bloquea el intento «Pendiente» de esa posición (`SesionRepository.IntentoDePosicion(…, true)` →
     `SELECT … FOR UPDATE`): un doble clic no puede registrar dos respuestas;
   - lee la variante bloqueada (d, n, k);
   - **califica** en el servidor (`OpcionEsCorrecta`): el navegador nunca supo cuál era la correcta;
   - llama a **`motor.Actualizar`** (función pura, `internal/motor/actualizar.go`) con θ, n, d, n[v], k;
   - guarda el nuevo θ (`CompetenciaRepository.Guardar`) y el nuevo d, n[v] (`GuardarCalibracion`);
   - completa el intento (`CompletarIntento`), con la foto del motor (P, θ antes, θ después);
   - si era la última parada, cierra la sesión (CERRAR-SESIÓN).

   Si cualquier paso falla, la transacción se deshace completa.

6. **Motor** — `internal/motor/actualizar.go`. `Actualizar` es la función ACTUALIZAR del pseudocódigo:
   P = 1/k + (1 − 1/k)·σ(θ − d), ∆ = r − P, θ += PASO(n)·∆, d −= PASO(n[v])·∆. No sabe de bases de datos.

7. **Repositories** — `internal/repository/pg_sesion.go`, `pg_motor.go`, `pg_estudiante.go`. SQL explícito.
   Por ejemplo, `CompletarIntento` hace `UPDATE intento … WHERE id = $1 AND tipo_respuesta = 'Pendiente'`: esa
   condición es la que garantiza que una respuesta registrada nunca se reescribe.

8. **Respuesta** — de vuelta en el controller, `dto.Intento` se serializa a JSON:
   `{"orden": 2, "sesion_finalizada": false, "siguiente_orden": 3, "correccion": {…}}`.

## 4. Cómo agregar un endpoint nuevo

Ejemplo: `GET /api/competencias`, la lista de competencias del banco.

1. **Contrato.** Agrega la ruta y el esquema en `docs/openapi.yaml`.
2. **DTO.** Agrega la estructura en `internal/dto/dto.go` con los mismos campos.
   `go test ./internal/dto` falla si el YAML y el DTO no coinciden.
3. **Repositorio.** Si hace falta una consulta nueva, declárala en la interfaz (`repository.go` o la del
   archivo correspondiente) e impleméntala en el `pg_*.go`. Aquí, `ContenidoRepository.Competencias` ya existe.
4. **Servicio.** Agrega un método al servicio que corresponda (aquí, `CatalogoService.Competencias`) que
   llame al repositorio y arme el DTO. Las reglas de negocio van aquí.
5. **Controller.** Agrega un método al controller que lea la petición, llame al servicio y responda:

   ```go
   // Competencias atiende GET /api/competencias.
   func (c *AlumnoController) Competencias(respuesta http.ResponseWriter, peticion *http.Request) {
       competencias, err := c.catalogo.Competencias(peticion.Context())
       if err != nil {
           responderError(respuesta, peticion, err)
           return
       }
       responderJSON(respuesta, http.StatusOK, competencias)
   }
   ```

6. **Ruta.** Agrega una línea en la tabla que corresponda de `internal/router/router.go`
   (`publicas`, `delAlumno` o `RutasDeAdministracion`).
7. **Si es de administración**, va en `RutasDeAdministracion`: así pasa por `RequireAdmin`, y la prueba
   `TestContrato_TodaRutaDeAdministracionPasaPorRequireAdmin` lo comprueba.
8. **Pruebas.** Una prueba del servicio en `internal/service/*_test.go` y, si devuelve datos al alumno, que la
   recorra la prueba de contrato de `cmd/api/contrato_test.go`.
9. **Front.** `pnpm generar:api` en `src/front` regenera los tipos; agrega el método a `FuenteDeDatos` y a sus
   dos implementaciones.

Si el servicio necesita un repositorio nuevo, se crea en `cmd/api/aplicacion.go` y se pasa por constructor.

## 5. Cómo correr todo

Requisitos: Docker Desktop y Go 1.27 (y Node 22 + pnpm para el front).

```bash
# desde MVP/
docker compose up --build              # Postgres + API (:8088) + front (:5173)
docker compose up -d postgres          # solo la base, para desarrollar o probar
```

La API aplica sus migraciones al arrancar. La base empieza vacía: carga el banco desde
http://localhost:5173/admin/carga o con la CLI:

```bash
cd src/back
export DATABASE_URL="postgres://oddys:oddys_local@localhost:54330/oddysmedic?sslmode=disable"
go run ./cmd/importer -archivo ../../docs/banco.xlsx                  # validar (no escribe contenido)
go run ./cmd/importer -archivo ../../docs/banco.xlsx -modo cargar     # cargar
go run ./cmd/importer -archivo ../../docs/banco.xlsx -entorno prod    # validar para producción
```

Para correr la API fuera de Docker: `DATABASE_URL=… go run ./cmd/api` (escucha en `PORT` —la que pone
Render— o en `PUERTO`, 8080 por defecto). Variables: `DATABASE_URL`, `PUERTO`, `ENTORNO` (demo | prod),
`CORS_ORIGENES`, `CORS_PATRON_PREVIEW` (ver `docs/DESPLIEGUE.md`),
`MIGRAR_AL_INICIAR`, `TAMANO_MAXIMO_EXCEL_MB` (ver `internal/config/config.go`).

## 6. Cómo correr las pruebas

```bash
cd src/back
go test ./...                       # todo (usa la base oddysmedic_test; no hace falta definir nada)
go test ./internal/motor            # solo el motor (no necesita base)
go test -run Contrato ./cmd/api     # solo las pruebas de contrato
```

- Las pruebas usan una base **aparte**, `oddysmedic_test`, en el mismo Postgres que la demo. Se crea sola
  la primera vez. Si defines `TEST_DATABASE_URL`, su base debe llamarse `…_test`: con cualquier otra (por
  ejemplo `oddysmedic`) las pruebas se detienen con un mensaje, para no tocar nunca la base de la demo.
- Sin un Postgres al que conectarse, las pruebas que necesitan base **se saltan** (no fallan); las del
  motor y el importador siguen corriendo.
- Cada prueba con base crea su propio esquema de PostgreSQL (con las migraciones aplicadas) y lo borra al
  terminar: pueden correr en paralelo.
- Para dejar limpia la base de la demo después de probar a mano o con e2e: `./scripts/reiniciar_progreso.sh`.
- Las pruebas del importador leen `docs/banco.xlsx` (o la ruta de `BANCO_XLSX`).

| Paquete | Qué prueba |
| --- | --- |
| `internal/motor` | cada función del pseudocódigo con ejemplos calculados a mano en los comentarios |
| `internal/repository` | migraciones (subir, bajar, subir), tablas del DER, 24 restricciones y la vista `evidencia` |
| `internal/importer` | el banco real sin bloqueos, el mapeo campo a campo y 15 errores puestos a propósito |
| `internal/service` | el motor contra la base (plan, θ, d, decisiones) y el importador (validar, cargar, K15, prod) |
| `internal/dto` | que `docs/openapi.yaml` coincide con los DTO |
| `cmd/api` | la API completa: recorre las 34 misiones y falla si algo privado llega al alumno |

## 7. Dónde enchufar la autenticación

Hay dos puntos marcados con `TODO(auth)`; el resto del código no necesita cambiar:

1. `middleware.EstudianteActual` — hoy confía en la cabecera `X-Estudiante-Id`. Con login, debe sacar el id
   del alumno del token o la cookie de sesión. Todos los controllers lo leen con `EstudianteDe(ctx)`.
2. `middleware.RequireAdmin` — hoy deja pasar todo. Debe responder 401 sin identidad, 403 sin rol de admin.

En el front: `src/front/src/datos/api.ts` (`IdentidadLocal`) y `src/front/src/pages/admin/CargaPage.tsx`.
