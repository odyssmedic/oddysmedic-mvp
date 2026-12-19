// Pruebas del middleware CORS: qué orígenes reciben permiso del navegador y cuáles no.
package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"oddysmedic/internal/middleware"
)

func TestCORS(t *testing.T) {
	manejador := middleware.CORS(
		[]string{"https://oddysmedic.vercel.app", "http://localhost:5173"},
		"https://oddysmedic-mvp-*-equipo.vercel.app",
	)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))

	casos := []struct {
		nombre, origen string
		permitido      bool
	}{
		{"el front de producción", "https://oddysmedic.vercel.app", true},
		{"el front local", "http://localhost:5173", true},
		{"una preview del proyecto", "https://oddysmedic-mvp-git-deploy-equipo.vercel.app", true},
		{"otro sitio", "https://sitio-ajeno.example", false},
		{"otro proyecto de Vercel", "https://otro-proyecto-equipo.vercel.app", false},
		{"subdominio que imita el patrón", "https://oddysmedic-mvp-x.malo.example-equipo.vercel.app", false},
		{"el patrón como sufijo de otro dominio", "https://oddysmedic-mvp-x-equipo.vercel.app.malo.example", false},
		{"sin origen", "", false},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			for _, metodo := range []string{http.MethodOptions, http.MethodGet} {
				peticion := httptest.NewRequest(metodo, "/api/mundos", nil)
				if caso.origen != "" {
					peticion.Header.Set("Origin", caso.origen)
				}
				grabadora := httptest.NewRecorder()
				manejador.ServeHTTP(grabadora, peticion)

				esperado := ""
				if caso.permitido {
					esperado = caso.origen
				}
				if got := grabadora.Header().Get("Access-Control-Allow-Origin"); got != esperado {
					t.Errorf("%s desde %q: Access-Control-Allow-Origin = %q; se esperaba %q", metodo, caso.origen, got, esperado)
				}
			}
		})
	}
}
