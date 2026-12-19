// Paquete middleware: lo que envuelve a todas las peticiones.
//
// Capa: HTTP transversal (≈ los Filter / HandlerInterceptor de Spring).
// Responsabilidad: tareas que no son de ningún endpoint en particular: CORS, registro de
// peticiones, recuperación ante fallos inesperados e identificación de quién llama.
//
// Cómo funciona un middleware en Go: es una función que recibe un manejador y devuelve otro
// que hace algo antes o después de llamarlo. Se encadenan como capas de una cebolla:
//
//	Recuperar( Registrar( CORS( rutas ) ) )
//
// La petición entra por la capa de fuera y llega al controller; la respuesta sale al revés.
package middleware

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"oddysmedic/internal/dto"
)

// CabeceraEstudiante es la cabecera HTTP en la que el front envía el id del estudiante.
const CabeceraEstudiante = "X-Estudiante-Id"

const (
	cabecerasPermitidas = "Content-Type, " + CabeceraEstudiante
	metodosPermitidos   = "GET, POST, OPTIONS"
	segundosDeCacheCORS = "600"
)

// Middleware es una función que envuelve un handler.
type Middleware func(http.Handler) http.Handler

// Encadenar aplica varios middlewares a un manejador. El primero de la lista queda por fuera.
//
// Parámetros: manejador; capas, de fuera hacia dentro. Devuelve el manejador envuelto.
// Existe para escribir la cadena en el orden en que se lee.
func Encadenar(manejador http.Handler, capas ...Middleware) http.Handler {
	for i := len(capas) - 1; i >= 0; i-- {
		manejador = capas[i](manejador)
	}
	return manejador
}

// responderError escribe un error en JSON. Es una copia mínima de la del paquete controller,
// para que middleware no dependa de él.
func responderError(respuesta http.ResponseWriter, estado int, codigo, mensaje string) {
	respuesta.Header().Set("Content-Type", "application/json; charset=utf-8")
	respuesta.WriteHeader(estado)
	_ = json.NewEncoder(respuesta).Encode(dto.Error{Codigo: codigo, Mensaje: mensaje})
}

// Recuperar evita que un fallo inesperado (un «panic») tumbe el servidor: lo convierte en
// una respuesta 500.
//
// Parámetro: siguiente, el manejador envuelto. Devuelve el manejador protegido.
// Existe como última red de seguridad. El código de la aplicación no usa panic: devuelve
// errores. Pero un índice fuera de rango en alguna parte no debe dejar al resto sin servicio.
//
// Propio de Go: `recover()` dentro de un `defer` captura un panic en curso. Es lo más
// parecido a un `catch (Throwable t)` de Java, y solo se usa en sitios como este.
func Recuperar(siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(respuesta http.ResponseWriter, peticion *http.Request) {
		defer func() {
			if fallo := recover(); fallo != nil {
				slog.Error("fallo inesperado al atender la petición", "ruta", peticion.URL.Path, "fallo", fallo)
				responderError(respuesta, http.StatusInternalServerError, "error_interno",
					"Ocurrió un problema inesperado. Inténtalo de nuevo.")
			}
		}()
		siguiente.ServeHTTP(respuesta, peticion)
	})
}

// respuestaConEstado envuelve la respuesta para recordar qué código HTTP se envió.
//
// Propio de Go: al «incrustar» http.ResponseWriter, esta estructura hereda todos sus métodos
// y solo redefine WriteHeader (≈ un decorador en Java).
type respuestaConEstado struct {
	http.ResponseWriter
	estado int
}

// WriteHeader guarda el código de estado y lo pasa a la respuesta real.
func (r *respuestaConEstado) WriteHeader(estado int) {
	r.estado = estado
	r.ResponseWriter.WriteHeader(estado)
}

// Registrar escribe una línea de log por cada petición: método, ruta, estado y duración.
//
// Parámetro: siguiente. Devuelve el manejador con registro.
// Existe para poder ver qué pasa en el servidor sin un depurador.
func Registrar(siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(respuesta http.ResponseWriter, peticion *http.Request) {
		inicio := time.Now()
		envuelta := &respuestaConEstado{ResponseWriter: respuesta, estado: http.StatusOK}
		siguiente.ServeHTTP(envuelta, peticion)
		slog.Info("petición", "metodo", peticion.Method, "ruta", peticion.URL.Path,
			"estado", envuelta.estado, "ms", time.Since(inicio).Milliseconds())
	})
}

// patronAExpresion convierte un patrón de origen con «*» en una expresión regular anclada: el «*»
// solo vale por letras, números y guiones (nunca por un punto, así no salta a otro dominio).
func patronAExpresion(patron string) *regexp.Regexp {
	partes := strings.Split(patron, "*")
	for i, parte := range partes {
		partes[i] = regexp.QuoteMeta(parte)
	}
	return regexp.MustCompile("^" + strings.Join(partes, "[a-z0-9-]*") + "$")
}

// CORS permite que el front, que vive en otra dirección, llame a la API desde el navegador.
//
// Parámetros: origenes, las direcciones autorizadas exactas (http://localhost:5173...); patrones,
// direcciones con «*» para las que cambian en cada despliegue (las preview de Vercel).
// Devuelve el middleware.
// Existe porque el navegador bloquea las llamadas entre orígenes distintos salvo que el
// servidor las autorice con estas cabeceras. Solo se autoriza a los orígenes de la lista:
// nunca se responde con «*».
func CORS(origenes []string, patrones ...string) Middleware {
	autorizados := map[string]bool{}
	for _, origen := range origenes {
		autorizados[origen] = true
	}
	expresiones := make([]*regexp.Regexp, 0, len(patrones))
	for _, patron := range patrones {
		expresiones = append(expresiones, patronAExpresion(patron))
	}
	autorizado := func(origen string) bool {
		if autorizados[origen] {
			return true
		}
		for _, expresion := range expresiones {
			if expresion.MatchString(origen) {
				return true
			}
		}
		return false
	}
	return func(siguiente http.Handler) http.Handler {
		return http.HandlerFunc(func(respuesta http.ResponseWriter, peticion *http.Request) {
			origen := peticion.Header.Get("Origin")
			if autorizado(origen) {
				cabeceras := respuesta.Header()
				cabeceras.Set("Access-Control-Allow-Origin", origen)
				cabeceras.Set("Access-Control-Allow-Headers", cabecerasPermitidas)
				cabeceras.Set("Access-Control-Allow-Methods", metodosPermitidos)
				cabeceras.Set("Access-Control-Max-Age", segundosDeCacheCORS)
				// La respuesta depende del origen: una caché intermedia no debe mezclarlas.
				cabeceras.Add("Vary", "Origin")
			}
			// Antes de un POST con JSON el navegador envía una petición OPTIONS de «consulta
			// previa». Se contesta aquí y no llega a los controllers.
			if peticion.Method == http.MethodOptions {
				respuesta.WriteHeader(http.StatusNoContent)
				return
			}
			siguiente.ServeHTTP(respuesta, peticion)
		})
	}
}

// claveEstudiante es la etiqueta con la que se guarda el id del estudiante en el contexto.
type claveEstudiante struct{}

// VerificadorDeEstudiante dice si un id corresponde a un estudiante que existe.
type VerificadorDeEstudiante func(ctx context.Context, id string) (bool, error)

// EstudianteActual identifica al alumno que hace la petición y deja su id en el contexto.
//
// Parámetro: existe, la función que comprueba el id contra la base.
// Devuelve el middleware. Responde 401 si la cabecera falta o el estudiante no existe.
// Existe para que los controllers no repitan esta comprobación: llaman a EstudianteDe(ctx).
//
// ┌──────────────────────────────────────────────────────────────────────────────────────┐
// │ TODO(auth): aquí va la identificación real del alumno; lo implementa Camilo.           │
// │                                                                                        │
// │ HOY: se confía en la cabecera X-Estudiante-Id que envía el navegador. Cualquiera puede │
// │ poner el id de otro alumno. Vale para la demo, no para datos reales.                   │
// │                                                                                        │
// │ CUANDO HAYA LOGIN: en vez de leer la cabecera, validar el token o la cookie de sesión  │
// │ y sacar de ahí el id del estudiante. El resto del código no cambia: todos leen el id   │
// │ con EstudianteDe(ctx).                                                                 │
// └──────────────────────────────────────────────────────────────────────────────────────┘
func EstudianteActual(existe VerificadorDeEstudiante) Middleware {
	return func(siguiente http.Handler) http.Handler {
		return http.HandlerFunc(func(respuesta http.ResponseWriter, peticion *http.Request) {
			id := peticion.Header.Get(CabeceraEstudiante)
			if id == "" {
				responderError(respuesta, http.StatusUnauthorized, "sin_estudiante",
					"Falta identificar al estudiante (cabecera "+CabeceraEstudiante+").")
				return
			}
			encontrado, err := existe(peticion.Context(), id)
			if err != nil {
				slog.Error("no se pudo comprobar el estudiante", "error", err)
				responderError(respuesta, http.StatusInternalServerError, "error_interno",
					"Ocurrió un problema inesperado. Inténtalo de nuevo.")
				return
			}
			if !encontrado {
				responderError(respuesta, http.StatusUnauthorized, "estudiante_desconocido",
					"Ese estudiante no existe. Vuelve a entrar para crear uno nuevo.")
				return
			}
			// context.WithValue devuelve un contexto nuevo con el dato dentro; el original no
			// cambia. El id viaja así hasta el controller sin variables globales.
			contexto := context.WithValue(peticion.Context(), claveEstudiante{}, id)
			siguiente.ServeHTTP(respuesta, peticion.WithContext(contexto))
		})
	}
}

// EstudianteDe devuelve el id del estudiante que hace la petición.
//
// Parámetro: ctx, el contexto de la petición. Devuelve el id, o "" si la ruta no pasó por
// EstudianteActual.
func EstudianteDe(ctx context.Context) string {
	id, _ := ctx.Value(claveEstudiante{}).(string)
	return id
}

// RequireAdmin protege las rutas de administración (/api/admin/...).
//
// Parámetro: siguiente. Devuelve el manejador protegido.
//
// ╔══════════════════════════════════════════════════════════════════════════════════════╗
// ║                                                                                        ║
// ║   TODO(auth): aquí va la verificación del rol admin; lo implementa Camilo.             ║
// ║                                                                                        ║
// ║   HOY ESTE MIDDLEWARE DEJA PASAR TODO. Cualquiera que conozca la dirección puede       ║
// ║   subir un banco y cargarlo en la base. No exponer la API a internet así.              ║
// ║                                                                                        ║
// ║   Qué debe hacer cuando exista la autenticación:                                       ║
// ║     1. identificar a quien llama (el mismo token o sesión que use EstudianteActual);   ║
// ║     2. comprobar que tiene el rol de administrador;                                    ║
// ║     3. si no hay identidad → responder 401; si la hay pero no es admin → 403;          ║
// ║     4. solo entonces llamar a siguiente.ServeHTTP.                                     ║
// ║                                                                                        ║
// ║   Ya está aplicado a TODAS las rutas /api/admin en internal/router/router.go, y hay    ║
// ║   una prueba (internal/router) que falla si se agrega una ruta admin sin él.           ║
// ║                                                                                        ║
// ╚══════════════════════════════════════════════════════════════════════════════════════╝
func RequireAdmin(siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(respuesta http.ResponseWriter, peticion *http.Request) {
		// La cabecera permite comprobar, desde fuera, que la ruta pasó por este middleware.
		respuesta.Header().Set(CabeceraGuardiaAdmin, "pendiente-de-auth")
		siguiente.ServeHTTP(respuesta, peticion)
	})
}

// CabeceraGuardiaAdmin es la cabecera que RequireAdmin agrega a sus respuestas. La usa la
// prueba que comprueba que ninguna ruta de administración queda sin proteger.
const CabeceraGuardiaAdmin = "X-Guardia-Admin"
