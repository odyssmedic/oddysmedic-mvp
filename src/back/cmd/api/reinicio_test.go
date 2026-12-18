package main

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"oddysmedic/internal/model"
	"oddysmedic/internal/pruebas"
	"oddysmedic/internal/repository"
	"oddysmedic/internal/service"
)

// TestReinicio_DejaLaBaseComoRecienCargada: con el banco real cargado, se juegan misiones (el
// motor mueve d y n de las variantes y se crean alumnos, sesiones, respuestas, niveles,
// decisiones y una calificación); después ReinicioService:
//   - borra todo el progreso de los alumnos;
//   - devuelve CADA variante exactamente a la calibración que tenía recién cargada
//     (comparada contra una foto tomada antes de jugar);
//   - no toca el contenido (casos, preguntas, variantes, misiones, reglas).
func TestReinicio_DejaLaBaseComoRecienCargada(t *testing.T) {
	base := pruebas.NuevaBase(t)
	cargarBancoReal(t, base)
	alumno := nuevaAplicacion(t, base).conEstudiante()

	calibracion := func() map[string]string {
		t.Helper()
		return base.Mapa(t, `SELECT clave_excel, dificultad_motor::text || ' / ' || n_respuestas::text FROM variante`)
	}
	contenido := func() string {
		var texto string
		base.Valor(t, []any{&texto}, `
			SELECT (SELECT count(*) FROM caso) || ',' || (SELECT count(*) FROM pregunta) || ',' ||
			       (SELECT count(*) FROM variante) || ',' || (SELECT count(*) FROM mision) || ',' ||
			       (SELECT count(*) FROM regla_adaptacion) || ',' || (SELECT count(*) FROM opcion)`)
		return texto
	}
	recienCargada, contenidoAntes := calibracion(), contenido()

	// Se juega MIS-0001 completa y se califica: deja progreso en todas las tablas.
	var misionID string
	base.Valor(t, []any{&misionID}, `SELECT id::text FROM mision WHERE clave_excel = 'MIS-0001-v01'`)
	sesion := alumno.ok(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": misionID})
	sesionID := sesion["id"].(string)
	for orden := 1; orden <= len(sesion["paradas"].([]any)); orden++ {
		alumno.ok(http.MethodGet, fmt.Sprintf("/api/sesiones/%s/paradas/%d", sesionID, orden), nil)
		alumno.ok(http.MethodPost, "/api/sesiones/"+sesionID+"/intentos", map[string]any{
			"orden": orden, "tipo_respuesta": model.RespuestaOpcion,
			"opcion_id": opcionPorEstado(t, base, sesionID, orden, orden%2 == 0),
		})
	}
	alumno.ok(http.MethodPost, "/api/sesiones/"+sesionID+"/feedback", map[string]any{"calificacion": 4})

	jugada := calibracion()
	cambiaron := 0
	for clave, valor := range jugada {
		if valor != recienCargada[clave] {
			cambiaron++
		}
	}
	if cambiaron == 0 {
		t.Fatal("la prueba no sirve: jugar no movió la calibración de ninguna variante")
	}

	reinicio := service.NuevoReinicioService(base.BD, repository.NuevoReinicioPG(base.BD))
	hay, err := reinicio.Resumen(context.Background())
	if err != nil || hay.Estudiantes != 1 || hay.Sesiones != 1 || hay.Intentos == 0 || hay.Niveles == 0 ||
		hay.Decisiones == 0 || hay.Calificaciones != 1 {
		t.Fatalf("el resumen previo es %+v (error %v); se esperaba 1 alumno, 1 sesión y progreso en todas las tablas", hay, err)
	}
	resultado, err := reinicio.Reiniciar(context.Background())
	if err != nil {
		t.Fatalf("reiniciar: %v", err)
	}
	if resultado.Borrado != hay {
		t.Errorf("el reinicio dice que borró %+v; había %+v", resultado.Borrado, hay)
	}

	// Sin progreso.
	for _, tabla := range []string{"estudiante", "sesion", "intento", "estado_competencia", "decision_adaptativa", "feedback_sesion"} {
		var filas int
		base.Valor(t, []any{&filas}, "SELECT count(*) FROM "+tabla)
		if filas != 0 {
			t.Errorf("tras reiniciar, %s tiene %d filas", tabla, filas)
		}
	}
	// Cada variante exactamente como recién cargada.
	despues := calibracion()
	if resultado.VariantesRestauradas != len(recienCargada) {
		t.Errorf("variantes restauradas: %d; había %d", resultado.VariantesRestauradas, len(recienCargada))
	}
	for clave, esperado := range recienCargada {
		if despues[clave] != esperado {
			t.Errorf("variante %s: tras reiniciar queda %s; recién cargada era %s", clave, despues[clave], esperado)
		}
	}
	// El contenido, intacto.
	if contenidoDespues := contenido(); contenidoDespues != contenidoAntes {
		t.Errorf("el contenido cambió: antes %s, después %s", contenidoAntes, contenidoDespues)
	}
	// Y la aplicación sigue funcionando con un alumno nuevo.
	nuevo := nuevaAplicacion(t, base).conEstudiante()
	nuevo.ok(http.MethodGet, "/api/siguiente-caso", nil)
}
