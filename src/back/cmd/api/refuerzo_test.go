package main

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"oddysmedic/internal/config"
	"oddysmedic/internal/model"
	"oddysmedic/internal/pruebas"
	"oddysmedic/internal/repository"
	"oddysmedic/internal/service"
)

// cargarBancoDeExamen carga docs/banco_examen_ejemplo.xlsx sobre el banco de casos ya cargado.
func cargarBancoDeExamen(t *testing.T, base *pruebas.Base) {
	t.Helper()
	importador := service.NuevoImportacionService(base.BD, repository.NuevoImportacionPG(base.BD), repository.NuevoCargaPG(base.BD))
	importacion, err := importador.Ejecutar(context.Background(), service.SolicitudDeImportacion{
		Archivo: "banco_examen_ejemplo.xlsx", Contenido: pruebas.LeerBancoDeExamen(t), Modo: model.ModoCargar, Entorno: config.EntornoDemo,
	})
	if err != nil || importacion.Estado != model.ImportacionCargada {
		t.Fatalf("cargar el banco de examen: estado %q, error %v, resumen %+v", importacion.Estado, err, importacion.Resumen)
	}
}

// opcionDeRefuerzo devuelve la opción correcta o una incorrecta de la parada de refuerzo N de una sesión.
func opcionDeRefuerzo(t *testing.T, base *pruebas.Base, sesionID string, ordenDeRefuerzo int, correcta bool) (opcionID string) {
	t.Helper()
	base.Valor(t, []any{&opcionID}, `
		SELECT o.id::text FROM intento i JOIN opcion o ON o.pregunta_id = i.pregunta_id AND o.es_correcta = $3
		 WHERE i.sesion_id::text = $1 AND i.tipo_parada = 'Refuerzo' AND i.orden_refuerzo = $2
		 ORDER BY o.orden LIMIT 1`, sesionID, ordenDeRefuerzo, correcta)
	return opcionID
}

// responderCasos responde todas las paradas de caso de una sesión (acertando o fallando) y devuelve
// la respuesta de la ÚLTIMA (la que puede abrir el refuerzo).
func responderCasos(t *testing.T, base *pruebas.Base, alumno *cliente, sesion map[string]any, acierta bool) map[string]any {
	t.Helper()
	sesionID := sesion["id"].(string)
	var ultima map[string]any
	for orden := 1; orden <= len(sesion["paradas"].([]any)); orden++ {
		alumno.ok(http.MethodGet, fmt.Sprintf("/api/sesiones/%s/paradas/%d", sesionID, orden), nil)
		ultima = alumno.ok(http.MethodPost, "/api/sesiones/"+sesionID+"/intentos", map[string]any{
			"orden": orden, "tipo_respuesta": model.RespuestaOpcion, "opcion_id": opcionPorEstado(t, base, sesionID, orden, acierta),
		})
	}
	return ultima
}

// primeraMision devuelve el id de la misión que el motor recomienda a un alumno nuevo.
func primeraMision(t *testing.T, alumno *cliente) string {
	t.Helper()
	return alumno.ok(http.MethodGet, "/api/siguiente-caso", nil)["mision"].(map[string]any)["id"].(string)
}

// TestRefuerzo_AlFallarSeAgregaUnaParadaTipoExamen: quien falla al menos una pregunta recibe, tras
// la última parada del caso, una parada final «Refuerzo» con 1–2 preguntas tipo examen de la
// competencia que más falló. Es una parada sin paciente ni datos, con el mismo feedback inmediato, que
// actualiza el nivel del alumno; la misión solo termina al responderla; el resumen del caso no la cuenta.
func TestRefuerzo_AlFallarSeAgregaUnaParadaTipoExamen(t *testing.T) {
	base := pruebas.NuevaBase(t)
	cargarBancoReal(t, base)
	cargarBancoDeExamen(t, base)
	alumno := nuevaAplicacion(t, base).conEstudiante()

	sesion := alumno.ok(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": primeraMision(t, alumno)})
	sesionID := sesion["id"].(string)
	casos := len(sesion["paradas"].([]any))

	// Antes de responder todo no hay refuerzo: la parada siguiente no existe.
	if r := alumno.pedir(http.MethodGet, fmt.Sprintf("/api/sesiones/%s/paradas/%d", sesionID, casos+1), nil); r.estado != http.StatusNotFound {
		t.Errorf("pedir el refuerzo antes de tiempo dio %d; se esperaba 404", r.estado)
	}

	ultima := responderCasos(t, base, alumno, sesion, false)
	if ultima["sesion_finalizada"] == true || ultima["siguiente_orden"] != float64(casos+1) {
		t.Fatalf("tras fallar, la sesión debía seguir con la parada %d y devolvió %v (finalizada=%v)", casos+1, ultima["siguiente_orden"], ultima["sesion_finalizada"])
	}

	// La competencia que más falló es la del refuerzo, y se registró su plan.
	var competencia string
	var preguntas int
	base.Valor(t, []any{&competencia, &preguntas}, `
		SELECT detalle ->> 'competencia_codigo', count(*) FROM decision_adaptativa
		 WHERE tipo = 'Refuerzo' AND sesion_destino_id::text = $1 GROUP BY 1`, sesionID)
	var masFallada string
	base.Valor(t, []any{&masFallada}, `
		SELECT r.codigo FROM intento i
		  JOIN vinculo_recurso v ON v.pregunta_id = i.pregunta_id AND v.rol = 'Principal'
		  JOIN recurso r ON r.id = v.recurso_id AND r.tipo = 'Competencia'
		 WHERE i.sesion_id::text = $1 AND i.tipo_parada = 'Caso' AND i.resultado = 'Incorrecta'
		 GROUP BY r.codigo ORDER BY count(*) DESC, r.codigo LIMIT 1`, sesionID)
	if competencia != masFallada || preguntas < 1 || preguntas > 2 {
		t.Errorf("refuerzo de %s con %d preguntas; se esperaba la competencia más fallada (%s) y 1–2 preguntas", competencia, preguntas, masFallada)
	}

	// La sesión muestra la parada de refuerzo en su ruta.
	vista := alumno.ok(http.MethodGet, "/api/sesiones/"+sesionID, nil)
	ruta := vista["paradas"].([]any)
	if len(ruta) != casos+preguntas || ruta[casos].(map[string]any)["tipo"] != "Refuerzo" || ruta[0].(map[string]any)["tipo"] != "Caso" {
		t.Errorf("la ruta debía traer %d paradas de caso y %d de refuerzo: %v", casos, preguntas, ruta)
	}

	for n := 1; n <= preguntas; n++ {
		orden := casos + n
		parada := alumno.ok(http.MethodGet, fmt.Sprintf("/api/sesiones/%s/paradas/%d", sesionID, orden), nil)
		if parada["tipo"] != "Refuerzo" || parada["total"] != float64(casos+preguntas) {
			t.Errorf("parada %d: tipo %v, total %v", orden, parada["tipo"], parada["total"])
		}
		if len(parada["opciones"].([]any)) != 4 || len(parada["datos"].([]any)) != 0 || parada["paciente"].(map[string]any)["alias"] != "" {
			t.Errorf("parada %d: debe traer 4 opciones y ningún paciente ni dato: %v", orden, parada)
		}
		claves := map[string]bool{}
		clavesDe(parada, claves)
		for _, prohibida := range []string{"correccion", "es_correcta", "explicacion", "para_recordar", "perla", "error_probable"} {
			if claves[prohibida] {
				t.Errorf("parada %d de refuerzo: antes de responder no puede traer %q", orden, prohibida)
			}
		}

		antes, _ := nivelDe(t, base, alumno.estudiante, competencia)
		respuesta := alumno.ok(http.MethodPost, "/api/sesiones/"+sesionID+"/intentos", map[string]any{
			"orden": orden, "tipo_respuesta": model.RespuestaOpcion, "opcion_id": opcionDeRefuerzo(t, base, sesionID, n, n == 1),
		})
		correccion := respuesta["correccion"].(map[string]any)
		esperado := map[bool]string{true: model.ResultadoCorrecta, false: model.ResultadoIncorrecta}[n == 1]
		if correccion["resultado"] != esperado || correccion["explicacion"] == "" || correccion["para_recordar"] == "" {
			t.Errorf("parada %d: la corrección inmediata debe traer resultado %s, explicación y «para recordar»: %v", orden, esperado, correccion)
		}
		if despues, _ := nivelDe(t, base, alumno.estudiante, competencia); despues == antes {
			t.Errorf("parada %d: responder el refuerzo debía actualizar el nivel de %s", orden, competencia)
		}
		ultimo := n == preguntas
		if respuesta["sesion_finalizada"] != ultimo {
			t.Errorf("parada %d: sesion_finalizada = %v; la misión solo termina con la última de refuerzo", orden, respuesta["sesion_finalizada"])
		}
		// Releer una parada de refuerzo respondida devuelve su corrección.
		relectura := alumno.ok(http.MethodGet, fmt.Sprintf("/api/sesiones/%s/paradas/%d", sesionID, orden), nil)
		if relectura["respondida"] != true || relectura["correccion"] == nil {
			t.Errorf("parada %d: al releerla debía traer su corrección", orden)
		}
	}

	resultado := alumno.ok(http.MethodGet, "/api/sesiones/"+sesionID+"/resultado", nil)
	paradas := resultado["paradas"].([]any)
	if len(paradas) != casos+preguntas || paradas[casos].(map[string]any)["tipo"] != "Refuerzo" {
		t.Errorf("el resultado debía listar %d paradas con el refuerzo al final: %d", casos+preguntas, len(paradas))
	}
	if resultado["resumen"].(map[string]any)["total"] != float64(casos) {
		t.Errorf("el resumen del caso cuenta %v; debía contar solo las %d paradas del caso", resultado["resumen"].(map[string]any)["total"], casos)
	}

	// Quedó guardado en el historial de intentos (D-45): sin posición, con su orden de refuerzo.
	var guardados, sinPosicion int
	base.Valor(t, []any{&guardados, &sinPosicion}, `
		SELECT count(*), count(*) FILTER (WHERE posicion_id IS NULL) FROM intento
		 WHERE sesion_id::text = $1 AND tipo_parada = 'Refuerzo' AND theta_despues IS NOT NULL`, sesionID)
	if guardados != preguntas || sinPosicion != preguntas {
		t.Errorf("intentos de refuerzo guardados con θ: %d (sin posición %d); se esperaban %d", guardados, sinPosicion, preguntas)
	}
}

// TestRefuerzo_SiAciertaTodoNoHayRefuerzo: sin ningún fallo, la misión termina con la última parada de caso.
func TestRefuerzo_SiAciertaTodoNoHayRefuerzo(t *testing.T) {
	base := pruebas.NuevaBase(t)
	cargarBancoReal(t, base)
	cargarBancoDeExamen(t, base)
	alumno := nuevaAplicacion(t, base).conEstudiante()

	sesion := alumno.ok(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": primeraMision(t, alumno)})
	ultima := responderCasos(t, base, alumno, sesion, true)
	if ultima["sesion_finalizada"] != true || ultima["siguiente_orden"] != nil {
		t.Errorf("acertando todo la misión debía terminar: %v", ultima)
	}
	var refuerzos int
	base.Valor(t, []any{&refuerzos}, `SELECT count(*) FROM decision_adaptativa WHERE tipo = 'Refuerzo'`)
	if refuerzos != 0 {
		t.Errorf("no debía planificarse refuerzo y hay %d decisiones", refuerzos)
	}
}

// TestRefuerzo_SinPreguntasDeLaCompetenciaSeOmite: si el banco de examen no tiene preguntas de la
// competencia (o no está cargado), el alumno que falla termina igual con la última parada de caso.
func TestRefuerzo_SinPreguntasDeLaCompetenciaSeOmite(t *testing.T) {
	base := pruebas.NuevaBase(t)
	cargarBancoReal(t, base) // sin banco de examen
	alumno := nuevaAplicacion(t, base).conEstudiante()

	sesion := alumno.ok(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": primeraMision(t, alumno)})
	ultima := responderCasos(t, base, alumno, sesion, false)
	if ultima["sesion_finalizada"] != true {
		t.Errorf("sin preguntas de examen la misión debía terminar al responder el caso: %v", ultima)
	}
}
