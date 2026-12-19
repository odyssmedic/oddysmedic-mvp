// Paquete router: el registro de rutas.
//
// Capa: HTTP (≈ lo que en Spring hacen @RequestMapping, @GetMapping y @PostMapping, pero
// reunido en un solo archivo en vez de repartido en anotaciones).
// Responsabilidad: decir qué método de qué controller atiende cada ruta, y qué middlewares
// la envuelven. Es el índice de la API: para saber qué hace un endpoint, empieza aquí.
//
// Usa el enrutador de la biblioteca estándar (Go 1.22+): el patrón lleva el método y la ruta
// juntos ("GET /api/mundos") y los tramos entre llaves son parámetros ("{id}").
package router

import (
	"net/http"

	"oddysmedic/internal/controller"
	"oddysmedic/internal/middleware"
)

// Dependencias es todo lo que el router necesita para armar las rutas.
type Dependencias struct {
	Alumno *controller.AlumnoController
	Admin  *controller.AdminController
	Salud  *controller.SaludController
	// Demo atiende los perfiles de la demo (/api/demo/*). Es nil fuera del entorno demo: en prod
	// esas rutas no existen. TEMPORAL hasta la Tarea 4 (inicio de sesión real).
	Demo *controller.DemoController
	// ExisteEstudiante comprueba el id del estudiante que llega en la cabecera.
	ExisteEstudiante middleware.VerificadorDeEstudiante
	// OrigenesCORS son las direcciones del front autorizadas.
	OrigenesCORS []string
	// PatronesCORS son las direcciones con «*» (preview de Vercel) también autorizadas.
	PatronesCORS []string
}

// ruta es una entrada de la tabla de rutas.
type ruta struct {
	// patron es «MÉTODO /ruta», tal como lo entiende http.ServeMux.
	patron string
	// manejador es el método del controller que la atiende.
	manejador http.HandlerFunc
}

// Nuevo construye el manejador HTTP con todas las rutas de la API.
//
// Parámetro: deps, los controllers y la configuración.
// Devuelve el manejador raíz, ya envuelto en los middlewares generales.
// Existe para que agregar un endpoint sea agregar UNA línea en la tabla que le corresponde.
func Nuevo(deps Dependencias) http.Handler {
	// Crea un objeto vacio. Sabe buscar a qué handler corresponde cada ruta y extraer los parámetros de la URL.
	rutas := http.NewServeMux()

	// Rutas públicas: no necesitan identificar al alumno.
	// Se guarda la ruta y tambien el handler que le corresponde.
	publicas := []ruta{
		{"GET /api/salud", deps.Salud.Salud},
		{"POST /api/estudiantes", deps.Alumno.CrearEstudiante},
		{"GET /api/mundos", deps.Alumno.Mundos},
		{"GET /api/mundos/{codigo}/territorios", deps.Alumno.Territorios},
	}

	// Rutas del alumno: pasan por EstudianteActual, que exige la cabecera X-Estudiante-Id.
	delAlumno := []ruta{
		{"GET /api/territorios/{codigo}/misiones", deps.Alumno.Misiones},
		{"GET /api/misiones/{id}", deps.Alumno.Mision},
		{"GET /api/siguiente-caso", deps.Alumno.SiguienteCaso},
		{"GET /api/progreso", deps.Alumno.Progreso},
		{"POST /api/sesiones", deps.Alumno.IniciarSesion},
		{"GET /api/sesiones/{id}", deps.Alumno.Sesion},
		{"GET /api/sesiones/{id}/paradas/{orden}", deps.Alumno.Parada},
		{"POST /api/sesiones/{id}/intentos", deps.Alumno.EnviarIntento},
		{"GET /api/sesiones/{id}/resultado", deps.Alumno.Resultado},
		{"POST /api/sesiones/{id}/feedback", deps.Alumno.Calificar},
		{"POST /api/tutorial/completar", deps.Alumno.CompletarTutorial},
		{"GET /api/estado-del-alumno", deps.Alumno.EstadoDelAlumno},
		{"POST /api/bienvenida/completar", deps.Alumno.CompletarBienvenida},
		{"POST /api/refuerzo/explicado", deps.Alumno.RefuerzoExplicado},
	}

	// Rutas de administración: TODAS pasan por RequireAdmin.
	// TODO(auth): hoy RequireAdmin deja pasar todo; ver internal/middleware/middleware.go.
	deAdministracion := RutasDeAdministracion(deps.Admin)

	// Devuelve otro handler que primero llama a middleware.EstudianteActual y luego al handler del alumno.
	identificar := middleware.EstudianteActual(deps.ExisteEstudiante)

	// Perfiles de la demo (solo con el entorno demo). TEMPORAL hasta la Tarea 4.
	if deps.Demo != nil {
		publicas = append(publicas,
			ruta{"GET /api/demo/perfiles", deps.Demo.Perfiles},
			ruta{"POST /api/demo/entrar", deps.Demo.Entrar})
		delAlumno = append(delAlumno, ruta{"POST /api/demo/reiniciar", deps.Demo.Reiniciar})
	}

	// Se registran las rutas y su handler en el enrutador.
	for _, r := range publicas {
		rutas.Handle(r.patron, r.manejador)
	}
	for _, r := range delAlumno {
		rutas.Handle(r.patron, identificar(r.manejador))
	}
	for _, r := range deAdministracion {
		rutas.Handle(r.patron, middleware.RequireAdmin(r.manejador))
	}

	// Capas generales, de fuera hacia dentro: primero se protege de fallos, luego se registra
	// la petición y por último se resuelve CORS.
	return middleware.Encadenar(rutas, middleware.Recuperar, middleware.Registrar, middleware.CORS(deps.OrigenesCORS, deps.PatronesCORS...))
}

// RutasDeAdministracion devuelve las rutas bajo /api/admin.
//
// Parámetro: admin, el controller. Devuelve la tabla de rutas.
// Existe como función aparte para que una prueba pueda recorrerlas y comprobar que todas
// responden con la marca de RequireAdmin.
func RutasDeAdministracion(admin *controller.AdminController) []ruta {
	return []ruta{
		{"POST /api/admin/importaciones", admin.Importar},
		{"GET /api/admin/importaciones", admin.Historial},
	}
}

// Patron devuelve el «MÉTODO /ruta» de una entrada (para las pruebas).
func (r ruta) Patron() string {
	return r.patron
}
