// Paquete controller · navegación, sesión y progreso del alumno.
//
// Capa: controlador.
// Responsabilidad: los endpoints que usa el alumno. Cada método hace lo mismo: saca los
// datos de la petición, llama a un servicio y responde. Ver docs/openapi.yaml para el
// contrato de cada uno.
package controller

import (
	"net/http"
	"strconv"

	"oddysmedic/internal/dto"
	"oddysmedic/internal/middleware"
	"oddysmedic/internal/model"
	"oddysmedic/internal/service"
)

// AlumnoController atiende los endpoints del alumno.
type AlumnoController struct {
	catalogo *service.CatalogoService
	sesiones *service.SesionService
}

// NuevoAlumnoController construye el controller del alumno.
//
// Parámetros: catalogo, para navegación y progreso; sesiones, para jugar una misión.
// Devuelve el controller listo.
func NuevoAlumnoController(catalogo *service.CatalogoService, sesiones *service.SesionService) *AlumnoController {
	return &AlumnoController{catalogo: catalogo, sesiones: sesiones}
}

// CrearEstudiante atiende POST /api/estudiantes.
//
// Crea un estudiante anónimo y devuelve su id (201). El front lo guarda y lo envía en la
// cabecera X-Estudiante-Id. TODO(auth): desaparecerá cuando haya registro e inicio de sesión.
func (c *AlumnoController) CrearEstudiante(respuesta http.ResponseWriter, peticion *http.Request) {
	estudiante, err := c.catalogo.CrearEstudiante(peticion.Context())
	if err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	responderJSON(respuesta, http.StatusCreated, estudiante)
}

// CompletarTutorial atiende POST /api/tutorial/completar: marca como visto el tutorial de la
// primera misión (lo llama «Omitir» y también «Terminar»). Responde 204.
func (c *AlumnoController) CompletarTutorial(respuesta http.ResponseWriter, peticion *http.Request) {
	ctx := peticion.Context()
	if err := c.catalogo.CompletarTutorial(ctx, middleware.EstudianteDe(ctx)); err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	respuesta.WriteHeader(http.StatusNoContent)
}

// EstadoDelAlumno atiende GET /api/estado-del-alumno: si hay que mostrar la bienvenida.
func (c *AlumnoController) EstadoDelAlumno(respuesta http.ResponseWriter, peticion *http.Request) {
	ctx := peticion.Context()
	estado, err := c.catalogo.EstadoDelAlumno(ctx, middleware.EstudianteDe(ctx))
	if err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	responderJSON(respuesta, http.StatusOK, estado)
}

// CompletarBienvenida atiende POST /api/bienvenida/completar: la bienvenida ya se vio (o se omitió).
// Responde 204.
func (c *AlumnoController) CompletarBienvenida(respuesta http.ResponseWriter, peticion *http.Request) {
	ctx := peticion.Context()
	if err := c.catalogo.CompletarBienvenida(ctx, middleware.EstudianteDe(ctx)); err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	respuesta.WriteHeader(http.StatusNoContent)
}

// RefuerzoExplicado atiende POST /api/refuerzo/explicado: ya se le explicó al alumno qué es una parada
// de refuerzo. Responde 204.
func (c *AlumnoController) RefuerzoExplicado(respuesta http.ResponseWriter, peticion *http.Request) {
	ctx := peticion.Context()
	if err := c.catalogo.MarcarRefuerzoExplicado(ctx, middleware.EstudianteDe(ctx)); err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	respuesta.WriteHeader(http.StatusNoContent)
}

// Mundos atiende GET /api/mundos: el mapa de mundos.
func (c *AlumnoController) Mundos(respuesta http.ResponseWriter, peticion *http.Request) {
	mundos, err := c.catalogo.Mundos(peticion.Context())
	if err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	responderJSON(respuesta, http.StatusOK, mundos)
}

// Territorios atiende GET /api/mundos/{codigo}/territorios.
//
// peticion.PathValue lee un parámetro de la ruta (≈ @PathVariable de Spring).
func (c *AlumnoController) Territorios(respuesta http.ResponseWriter, peticion *http.Request) {
	territorios, err := c.catalogo.Territorios(peticion.Context(), peticion.PathValue("codigo"))
	if err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	responderJSON(respuesta, http.StatusOK, territorios)
}

// Misiones atiende GET /api/territorios/{codigo}/misiones.
func (c *AlumnoController) Misiones(respuesta http.ResponseWriter, peticion *http.Request) {
	ctx := peticion.Context()
	misiones, err := c.catalogo.Misiones(ctx, peticion.PathValue("codigo"), middleware.EstudianteDe(ctx))
	if err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	responderJSON(respuesta, http.StatusOK, misiones)
}

// Mision atiende GET /api/misiones/{id}: la ficha de una misión antes de empezarla.
func (c *AlumnoController) Mision(respuesta http.ResponseWriter, peticion *http.Request) {
	ctx := peticion.Context()
	mision, err := c.catalogo.Mision(ctx, peticion.PathValue("id"), middleware.EstudianteDe(ctx))
	if err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	responderJSON(respuesta, http.StatusOK, mision)
}

// SiguienteCaso atiende GET /api/siguiente-caso: la misión que recomienda el motor.
func (c *AlumnoController) SiguienteCaso(respuesta http.ResponseWriter, peticion *http.Request) {
	ctx := peticion.Context()
	siguiente, err := c.catalogo.SiguienteCaso(ctx, middleware.EstudianteDe(ctx))
	if err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	responderJSON(respuesta, http.StatusOK, siguiente)
}

// Progreso atiende GET /api/progreso.
func (c *AlumnoController) Progreso(respuesta http.ResponseWriter, peticion *http.Request) {
	ctx := peticion.Context()
	progreso, err := c.catalogo.Progreso(ctx, middleware.EstudianteDe(ctx))
	if err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	responderJSON(respuesta, http.StatusOK, progreso)
}

// IniciarSesion atiende POST /api/sesiones: empieza una misión.
//
// Recorrido completo de esta petición (es el ejemplo de docs/GUIA_BACKEND.md):
// router → este método → SesionService.Iniciar → MotorService.IniciarMision →
// motor.ElegirVariante → repositorios → PostgreSQL.
func (c *AlumnoController) IniciarSesion(respuesta http.ResponseWriter, peticion *http.Request) {
	var entrada dto.IniciarSesion
	if err := leerJSON(respuesta, peticion, &entrada); err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	if entrada.MisionID == "" {
		responderError(respuesta, peticion, model.NuevoErrorDeValidacion("mision_id", "indica qué misión quieres empezar"))
		return
	}
	ctx := peticion.Context()
	sesion, err := c.sesiones.Iniciar(ctx, middleware.EstudianteDe(ctx), entrada.MisionID)
	if err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	responderJSON(respuesta, http.StatusCreated, sesion)
}

// Sesion atiende GET /api/sesiones/{id}: el estado de una sesión (para retomarla).
func (c *AlumnoController) Sesion(respuesta http.ResponseWriter, peticion *http.Request) {
	ctx := peticion.Context()
	sesion, err := c.sesiones.Obtener(ctx, middleware.EstudianteDe(ctx), peticion.PathValue("id"))
	if err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	responderJSON(respuesta, http.StatusOK, sesion)
}

// Parada atiende GET /api/sesiones/{id}/paradas/{orden}: una parada con la variante que
// eligió el motor.
func (c *AlumnoController) Parada(respuesta http.ResponseWriter, peticion *http.Request) {
	orden, err := strconv.Atoi(peticion.PathValue("orden"))
	if err != nil {
		responderError(respuesta, peticion, model.NuevoErrorDeValidacion("orden", "el número de parada debe ser un entero"))
		return
	}
	ctx := peticion.Context()
	parada, err := c.sesiones.Parada(ctx, middleware.EstudianteDe(ctx), peticion.PathValue("id"), orden)
	if err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	responderJSON(respuesta, http.StatusOK, parada)
}

// EnviarIntento atiende POST /api/sesiones/{id}/intentos: la respuesta a una parada.
func (c *AlumnoController) EnviarIntento(respuesta http.ResponseWriter, peticion *http.Request) {
	var entrada dto.EnviarIntento
	if err := leerJSON(respuesta, peticion, &entrada); err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	ctx := peticion.Context()
	intento, err := c.sesiones.Responder(ctx, middleware.EstudianteDe(ctx), peticion.PathValue("id"), entrada)
	if err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	responderJSON(respuesta, http.StatusCreated, intento)
}

// Resultado atiende GET /api/sesiones/{id}/resultado: el cierre de una sesión terminada.
func (c *AlumnoController) Resultado(respuesta http.ResponseWriter, peticion *http.Request) {
	ctx := peticion.Context()
	resultado, err := c.sesiones.Resultado(ctx, middleware.EstudianteDe(ctx), peticion.PathValue("id"))
	if err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	responderJSON(respuesta, http.StatusOK, resultado)
}

// Calificar atiende POST /api/sesiones/{id}/feedback: la calificación de 1 a 5 al cerrar.
func (c *AlumnoController) Calificar(respuesta http.ResponseWriter, peticion *http.Request) {
	var entrada dto.FeedbackDeSesion
	if err := leerJSON(respuesta, peticion, &entrada); err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	ctx := peticion.Context()
	feedback, err := c.sesiones.Calificar(ctx, middleware.EstudianteDe(ctx), peticion.PathValue("id"), entrada)
	if err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	responderJSON(respuesta, http.StatusOK, feedback)
}
