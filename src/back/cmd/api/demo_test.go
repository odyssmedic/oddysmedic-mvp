package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"oddysmedic/internal/config"
	"oddysmedic/internal/model"
	"oddysmedic/internal/pruebas"
	"oddysmedic/internal/repository"
	"oddysmedic/internal/service"
)

// jugarUnaParada responde la parada 1 de una misión nueva y devuelve el id de la sesión.
func jugarUnaParada(t *testing.T, base *pruebas.Base, alumno *cliente, misionID string) string {
	t.Helper()
	sesion := alumno.ok(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": misionID})
	sesionID := sesion["id"].(string)
	alumno.ok(http.MethodGet, fmt.Sprintf("/api/sesiones/%s/paradas/1", sesionID), nil)
	alumno.ok(http.MethodPost, "/api/sesiones/"+sesionID+"/intentos", map[string]any{
		"orden": 1, "tipo_respuesta": model.RespuestaOpcion, "opcion_id": opcionPorEstado(t, base, sesionID, 1, false),
	})
	return sesionID
}

// TestDemo_PerfilesEntrarYReiniciar: la pantalla de entrada de la demo (TEMPORAL hasta la Tarea 4).
//   - «nuevo» siempre está disponible y se crea al entrar (con nombre y correo); entrar dos veces da el mismo id;
//   - «bruno» no está disponible ni se puede entrar hasta que se siembre;
//   - «Reiniciar este perfil» borra SOLO el progreso del perfil nuevo (no el de otro alumno) y deja el
//     estudiante; con Bruno o con un alumno anónimo responde 409 y no borra nada.
func TestDemo_PerfilesEntrarYReiniciar(t *testing.T) {
	base := pruebas.NuevaBase(t)
	cargarBancoReal(t, base)
	app := nuevaAplicacion(t, base)

	// Perfiles: nuevo disponible, Bruno todavía no.
	disponibles := map[string]bool{}
	for _, elemento := range app.ok(http.MethodGet, "/api/demo/perfiles", nil)["perfiles"].([]any) {
		perfil := elemento.(map[string]any)
		disponibles[perfil["perfil"].(string)] = perfil["disponible"].(bool)
	}
	if !disponibles["nuevo"] || disponibles["bruno"] {
		t.Errorf("disponibilidad inicial %v; se esperaba nuevo=true y bruno=false", disponibles)
	}
	if r := app.pedir(http.MethodPost, "/api/demo/entrar", map[string]any{"perfil": "bruno"}); r.estado != http.StatusNotFound {
		t.Errorf("entrar como Bruno sin sembrar dio %d; se esperaba 404", r.estado)
	}
	if r := app.pedir(http.MethodPost, "/api/demo/entrar", map[string]any{"perfil": "otro"}); r.estado != http.StatusBadRequest {
		t.Errorf("entrar con un perfil desconocido dio %d; se esperaba 400", r.estado)
	}

	// Entrar como nuevo: se crea con nombre y correo, y volver a entrar da el mismo estudiante.
	entrada := app.ok(http.MethodPost, "/api/demo/entrar", map[string]any{"perfil": "nuevo"})
	nuevoID := entrada["estudiante_id"].(string)
	if entrada["nombre"] != "Alumno nuevo" || entrada["reiniciable"] != true {
		t.Errorf("entrada del perfil nuevo: %v", entrada)
	}
	if otra := app.ok(http.MethodPost, "/api/demo/entrar", map[string]any{"perfil": "nuevo"}); otra["estudiante_id"] != nuevoID {
		t.Errorf("entrar dos veces como nuevo dio ids distintos: %v y %v", nuevoID, otra["estudiante_id"])
	}
	var nombre, correo string
	base.Valor(t, []any{&nombre, &correo}, `SELECT nombre, correo FROM estudiante WHERE id::text = $1`, nuevoID)
	if nombre != "Alumno nuevo" || correo != "nuevo@demo.oddysmedic.test" {
		t.Errorf("el perfil nuevo quedó con nombre %q y correo %q", nombre, correo)
	}

	// Dos alumnos con progreso: el perfil nuevo y otro anónimo.
	nuevo := &cliente{t: t, aplicacion: app.aplicacion, estudiante: nuevoID}
	otro := app.conEstudiante()
	var misionID string
	base.Valor(t, []any{&misionID}, `SELECT id::text FROM mision WHERE clave_excel = 'MIS-0001-v01'`)
	jugarUnaParada(t, base, nuevo, misionID)
	jugarUnaParada(t, base, otro, misionID)
	contar := func(estudiante string) (sesiones, intentos, niveles, decisiones int) {
		base.Valor(t, []any{&sesiones, &intentos, &niveles, &decisiones}, `
			SELECT (SELECT count(*) FROM sesion WHERE estudiante_id::text = $1),
			       (SELECT count(*) FROM intento i JOIN sesion s ON s.id = i.sesion_id WHERE s.estudiante_id::text = $1),
			       (SELECT count(*) FROM estado_competencia WHERE estudiante_id::text = $1),
			       (SELECT count(*) FROM decision_adaptativa WHERE estudiante_id::text = $1)`, estudiante)
		return
	}
	if s, i, n, d := contar(nuevoID); s == 0 || i == 0 || n == 0 || d == 0 {
		t.Fatalf("el perfil nuevo debía tener progreso antes de reiniciar: %d/%d/%d/%d", s, i, n, d)
	}
	otroAntes := [4]int{}
	otroAntes[0], otroAntes[1], otroAntes[2], otroAntes[3] = contar(otro.estudiante)

	// Reiniciar el perfil nuevo: 204, su progreso a cero, el estudiante sigue y el del otro alumno no cambió.
	if r := nuevo.pedir(http.MethodPost, "/api/demo/reiniciar", nil); r.estado != http.StatusNoContent {
		t.Fatalf("reiniciar el perfil nuevo dio %d: %s", r.estado, r.cuerpo)
	}
	if s, i, n, d := contar(nuevoID); s+i+n+d != 0 {
		t.Errorf("tras reiniciar quedan %d/%d/%d/%d filas de progreso del perfil nuevo", s, i, n, d)
	}
	var sigue int
	base.Valor(t, []any{&sigue}, `SELECT count(*) FROM estudiante WHERE id::text = $1`, nuevoID)
	if sigue != 1 {
		t.Error("el reinicio borró al estudiante; solo debía borrar su progreso")
	}
	if s, i, n, d := contar(otro.estudiante); [4]int{s, i, n, d} != otroAntes {
		t.Errorf("el reinicio tocó el progreso de OTRO alumno: antes %v, ahora %d/%d/%d/%d", otroAntes, s, i, n, d)
	}
	// El perfil nuevo vuelve a arrancar desde cero.
	if h := nuevo.ok(http.MethodGet, "/api/progreso", nil)["historial"].([]any); len(h) != 0 {
		t.Errorf("tras reiniciar el historial del perfil nuevo trae %d respuestas", len(h))
	}

	// Un alumno anónimo y Bruno NO se pueden reiniciar, y no pierden nada.
	if r := otro.pedir(http.MethodPost, "/api/demo/reiniciar", nil); r.estado != http.StatusConflict {
		t.Errorf("reiniciar a un alumno anónimo dio %d; se esperaba 409", r.estado)
	}
	demo := service.NuevoDemoService(base.BD, repository.NuevoEstudiantePG(base.BD), repository.NuevoReinicioPG(base.BD))
	bruno, err := demo.AsegurarPerfil(context.Background(), service.PerfilBruno, time.Time{})
	if err != nil {
		t.Fatalf("crear a Bruno: %v", err)
	}
	brunoApp := &cliente{t: t, aplicacion: app.aplicacion, estudiante: bruno.ID}
	jugarUnaParada(t, base, brunoApp, misionID)
	if r := brunoApp.pedir(http.MethodPost, "/api/demo/reiniciar", nil); r.estado != http.StatusConflict {
		t.Errorf("reiniciar a Bruno dio %d; se esperaba 409", r.estado)
	}
	if s, _, _, _ := contar(bruno.ID); s != 1 {
		t.Errorf("Bruno tiene %d sesiones tras el intento de reinicio; debía conservar 1", s)
	}
	// Ahora Bruno existe: entrar como Bruno funciona.
	if e := app.ok(http.MethodPost, "/api/demo/entrar", map[string]any{"perfil": "bruno"}); e["estudiante_id"] != bruno.ID {
		t.Errorf("entrar como Bruno dio %v; se esperaba %v", e["estudiante_id"], bruno.ID)
	}
}

// TestDemo_EnProdNoExisten: fuera del entorno demo las rutas /api/demo/* no existen.
func TestDemo_EnProdNoExisten(t *testing.T) {
	base := pruebas.NuevaBase(t)
	cfg := config.Config{Entorno: config.EntornoProd, BytesMaximosExcel: 20 << 20, OrigenesCORS: []string{"http://localhost:5173"}}
	app := construirAplicacion(cfg, base.BD)
	// Se usa httptest directamente: la respuesta «404 page not found» del enrutador no es JSON.
	for _, ruta := range []struct{ metodo, ruta string }{
		{http.MethodGet, "/api/demo/perfiles"}, {http.MethodPost, "/api/demo/entrar"}, {http.MethodPost, "/api/demo/reiniciar"},
	} {
		grabadora := httptest.NewRecorder()
		app.ServeHTTP(grabadora, httptest.NewRequest(ruta.metodo, ruta.ruta, nil))
		if grabadora.Code != http.StatusNotFound && grabadora.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s %s en prod dio %d; se esperaba 404", ruta.metodo, ruta.ruta, grabadora.Code)
		}
	}
}
