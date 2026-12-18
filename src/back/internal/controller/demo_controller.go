// Paquete controller · perfiles de la demo.
//
// Capa: controlador.
// TEMPORAL hasta la Tarea 4 (inicio de sesión con Supabase): se borra junto con
// service/demo_service.go y las rutas /api/demo/*. Ver docs/openapi.yaml.
package controller

import (
	"net/http"

	"oddysmedic/internal/dto"
	"oddysmedic/internal/middleware"
	"oddysmedic/internal/service"
)

// DemoController atiende los endpoints de la pantalla de entrada de la demo.
type DemoController struct {
	demo *service.DemoService
}

// NuevoDemoController construye el controller. Parámetro: demo, el servicio de perfiles.
func NuevoDemoController(demo *service.DemoService) *DemoController {
	return &DemoController{demo: demo}
}

// Perfiles atiende GET /api/demo/perfiles: las opciones de la pantalla de entrada.
func (c *DemoController) Perfiles(respuesta http.ResponseWriter, peticion *http.Request) {
	perfiles, err := c.demo.Perfiles(peticion.Context())
	if err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	responderJSON(respuesta, http.StatusOK, perfiles)
}

// Entrar atiende POST /api/demo/entrar: devuelve el id del estudiante del perfil elegido.
func (c *DemoController) Entrar(respuesta http.ResponseWriter, peticion *http.Request) {
	var entrada dto.EntrarDemo
	if err := leerJSON(respuesta, peticion, &entrada); err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	elegido, err := c.demo.Entrar(peticion.Context(), entrada.Perfil)
	if err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	responderJSON(respuesta, http.StatusOK, elegido)
}

// Reiniciar atiende POST /api/demo/reiniciar: borra el progreso del estudiante identificado
// (solo si su perfil es reiniciable). Responde 204.
func (c *DemoController) Reiniciar(respuesta http.ResponseWriter, peticion *http.Request) {
	ctx := peticion.Context()
	if err := c.demo.ReiniciarPerfil(ctx, middleware.EstudianteDe(ctx)); err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	respuesta.WriteHeader(http.StatusNoContent)
}
