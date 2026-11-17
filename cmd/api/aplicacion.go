// Programa api · construcción de la aplicación.
//
// Capa: arranque.
// Responsabilidad: la «inyección de dependencias a mano». Este es el único archivo que conoce
// todas las capas a la vez y decide qué implementación recibe cada una.
package main

import (
	"encoding/json"
	"net/http"

	"oddysmedic/internal/config"
	"oddysmedic/internal/repository"
)

// construirAplicacion crea todos los objetos y devuelve el manejador HTTP raíz.
//
// Parámetros: cfg, la configuración; bd, la conexión a la base.
// Devuelve el http.Handler que atiende todas las peticiones.
// No da errores: solo conecta piezas ya construidas.
// Existe para que el orden de construcción (repositorios → servicios → controladores →
// rutas) se lea en un solo lugar.
//
// Etapa 2: de momento solo expone el endpoint de salud. Las rutas de negocio llegan con las
// etapas siguientes.
func construirAplicacion(_ config.Config, bd *repository.BaseDeDatos) http.Handler {
	rutas := http.NewServeMux()
	rutas.HandleFunc("GET /api/salud", func(respuesta http.ResponseWriter, peticion *http.Request) {
		estado, codigo := "ok", http.StatusOK
		if err := bd.Responde(peticion.Context()); err != nil {
			estado, codigo = "sin base de datos", http.StatusServiceUnavailable
		}
		respuesta.Header().Set("Content-Type", "application/json; charset=utf-8")
		respuesta.WriteHeader(codigo)
		_ = json.NewEncoder(respuesta).Encode(map[string]string{"estado": estado})
	})
	return rutas
}
