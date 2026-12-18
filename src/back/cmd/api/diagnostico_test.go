package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"oddysmedic/internal/config"
	"oddysmedic/internal/model"
	"oddysmedic/internal/pruebas"
)

// misionesDeDiagnosticoDePrueba es la duración del diagnóstico en estas pruebas (la de la demo).
const misionesDeDiagnosticoDePrueba = 5

// aplicacionConDiagnostico arma la API con misiones adaptables y diagnóstico de inicio activados.
func aplicacionConDiagnostico(t *testing.T, base *pruebas.Base) *cliente {
	t.Helper()
	cfg := config.Config{
		Entorno: config.EntornoDemo, BytesMaximosExcel: 20 << 20, OrigenesCORS: []string{"http://localhost:5173"},
		SoloMisionesAdaptables: true, MisionesDeDiagnostico: misionesDeDiagnosticoDePrueba,
	}
	return &cliente{t: t, aplicacion: construirAplicacion(cfg, base.BD)}
}

// TestDiagnostico_LasPrimerasMisionesUsanLaRegla0: un alumno NUEVO recibe, durante sus primeras
// 5 misiones, la regla 0 (diagnóstico, MOT-0004); a la sexta vuelven las reglas 1 y 2. Además:
//   - cada recomendación incluye el indicador «misión N de 5» (y desaparece al terminar);
//   - la misión recomendada mide al menos una competencia SIN evidencia (n = 0) para el alumno;
//   - el motivo no habla de «examen» ni de «evaluación»;
//   - la decisión queda registrada con la regla MOT-0004 y el punto del diagnóstico;
//   - la primera recomendación nunca es la continuación de una historia.
func TestDiagnostico_LasPrimerasMisionesUsanLaRegla0(t *testing.T) {
	base := pruebas.NuevaBase(t)
	cargarBancoReal(t, base)
	alumno := aplicacionConDiagnostico(t, base).conEstudiante()

	for ronda := 1; ronda <= misionesDeDiagnosticoDePrueba+1; ronda++ {
		siguiente := alumno.ok(http.MethodGet, "/api/siguiente-caso", nil)
		mision := siguiente["mision"].(map[string]any)
		donde := fmt.Sprintf("ronda %d (%v, regla %v)", ronda, mision["codigo"], siguiente["regla"])

		if ronda <= misionesDeDiagnosticoDePrueba {
			if siguiente["regla"] != "diagnostico" {
				t.Fatalf("%s: durante el diagnóstico la regla debía ser «diagnostico»", donde)
			}
			etapa, hay := siguiente["diagnostico"].(map[string]any)
			if !hay || etapa["mision_actual"] != float64(ronda) || etapa["total"] != float64(misionesDeDiagnosticoDePrueba) {
				t.Errorf("%s: el indicador es %v; se esperaba misión %d de %d", donde, siguiente["diagnostico"], ronda, misionesDeDiagnosticoDePrueba)
			}
			motivo := strings.ToLower(siguiente["motivo"].(string))
			for _, prohibida := range []string{"examen", "evaluaci", "diagnóstico", "diagnostico", "test"} {
				if strings.Contains(motivo, prohibida) {
					t.Errorf("%s: el motivo «%s» dice «%s»; el alumno no debe sentir que lo evalúan", donde, siguiente["motivo"], prohibida)
				}
			}
			// La misión mide competencias en las que el alumno aún no tiene respuestas.
			ficha := alumno.ok(http.MethodGet, "/api/misiones/"+mision["id"].(string), nil)
			if etapa, hay := ficha["diagnostico"].(map[string]any); !hay || etapa["mision_actual"] != float64(ronda) {
				t.Errorf("%s: la ficha de la misión trae el indicador %v", donde, ficha["diagnostico"])
			}
			sinEvidencia := 0
			for _, c := range ficha["competencias"].([]any) {
				if c.(map[string]any)["respuestas"] == float64(0) {
					sinEvidencia++
				}
			}
			if sinEvidencia == 0 {
				t.Errorf("%s: la misión recomendada no mide ninguna competencia sin evidencia", donde)
			}
		} else {
			if siguiente["regla"] == "diagnostico" {
				t.Errorf("%s: pasadas %d misiones debían volver las reglas 1 y 2", donde, misionesDeDiagnosticoDePrueba)
			}
			if _, hay := siguiente["diagnostico"]; hay {
				t.Errorf("%s: el indicador del diagnóstico debía desaparecer", donde)
			}
		}
		if _, continua := continuacionesVisibles[mision["codigo"].(string)]; continua && ronda == 1 {
			t.Errorf("la primera misión recomendada es la continuación %v", mision["codigo"])
		}
		// Se juega la misión recomendada: la sesión también lleva el indicador mientras dura el diagnóstico.
		sesion := alumno.ok(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": mision["id"]})
		if ronda <= misionesDeDiagnosticoDePrueba {
			if etapa, hay := sesion["diagnostico"].(map[string]any); !hay || etapa["mision_actual"] != float64(ronda) {
				t.Errorf("%s: la sesión trae el indicador %v", donde, sesion["diagnostico"])
			}
		}
		sesionID := sesion["id"].(string)
		for orden := 1; orden <= len(sesion["paradas"].([]any)); orden++ {
			alumno.ok(http.MethodGet, fmt.Sprintf("/api/sesiones/%s/paradas/%d", sesionID, orden), nil)
			alumno.ok(http.MethodPost, "/api/sesiones/"+sesionID+"/intentos", map[string]any{
				"orden": orden, "tipo_respuesta": model.RespuestaOpcion, "opcion_id": opcionPorEstado(t, base, sesionID, orden, orden%2 == 1),
			})
		}
	}

	// Las decisiones quedaron registradas con la regla MOT-0004 solo durante el diagnóstico.
	reglas := base.Mapa(t, `
		SELECT (d.detalle ->> 'misiones_completadas'), r.codigo
		  FROM decision_adaptativa d JOIN regla_adaptacion r ON r.id = d.regla_id
		 WHERE d.tipo = 'Misión' AND d.detalle ? 'misiones_completadas'`)
	if len(reglas) != misionesDeDiagnosticoDePrueba {
		t.Errorf("hay %d decisiones del diagnóstico registradas; se esperaban %d: %v", len(reglas), misionesDeDiagnosticoDePrueba, reglas)
	}
	for completadas, regla := range reglas {
		if regla != model.ReglaDiagnostico {
			t.Errorf("la decisión con %s misiones completadas usa la regla %s; debía ser %s", completadas, regla, model.ReglaDiagnostico)
		}
	}
	var otras int
	base.Valor(t, []any{&otras}, `
		SELECT count(*) FROM decision_adaptativa d JOIN regla_adaptacion r ON r.id = d.regla_id
		 WHERE d.tipo = 'Misión' AND r.codigo IN ('MOT-0001', 'MOT-0002')`)
	if otras == 0 {
		t.Error("tras el diagnóstico debía registrarse alguna decisión de las reglas 1 o 2")
	}
}

// TestDiagnostico_Desactivado: con DIAGNOSTICO_MISIONES = 0 nunca aparece la regla 0 ni el indicador.
func TestDiagnostico_Desactivado(t *testing.T) {
	base := pruebas.NuevaBase(t)
	cargarBancoReal(t, base)
	cfg := config.Config{Entorno: config.EntornoDemo, BytesMaximosExcel: 20 << 20, OrigenesCORS: []string{"http://localhost:5173"}, SoloMisionesAdaptables: true}
	alumno := (&cliente{t: t, aplicacion: construirAplicacion(cfg, base.BD)}).conEstudiante()
	siguiente := alumno.ok(http.MethodGet, "/api/siguiente-caso", nil)
	if siguiente["regla"] == "diagnostico" {
		t.Error("con el diagnóstico desactivado no debía usarse la regla 0")
	}
	if _, hay := siguiente["diagnostico"]; hay {
		t.Error("con el diagnóstico desactivado no debía venir el indicador")
	}
}

// TestTutorial_SoloEnLaPrimeraMisionYUnaSolaVez: el tutorial se muestra en la PRIMERA misión del
// alumno; «Omitir» lo apaga para siempre (se guarda en el estudiante); la segunda misión nunca lo
// muestra; y «Reiniciar este perfil» lo vuelve a activar.
func TestTutorial_SoloEnLaPrimeraMisionYUnaSolaVez(t *testing.T) {
	base := pruebas.NuevaBase(t)
	cargarBancoReal(t, base)
	app := aplicacionConDiagnostico(t, base)
	entrada := app.ok(http.MethodPost, "/api/demo/entrar", map[string]any{"perfil": "nuevo"})
	alumno := &cliente{t: t, aplicacion: app.aplicacion, estudiante: entrada["estudiante_id"].(string)}

	var misionA, misionB string
	base.Valor(t, []any{&misionA}, `SELECT id::text FROM mision WHERE clave_excel = 'MIS-0003-v01'`)
	base.Valor(t, []any{&misionB}, `SELECT id::text FROM mision WHERE clave_excel = 'MIS-0004-v01'`)

	primera := alumno.ok(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": misionA})
	if primera["tutorial_pendiente"] != true {
		t.Fatal("la primera misión del alumno debía mostrar el tutorial")
	}
	// Releer la sesión sigue mostrándolo (hasta que se omita o termine).
	if releida := alumno.ok(http.MethodGet, "/api/sesiones/"+primera["id"].(string), nil); releida["tutorial_pendiente"] != true {
		t.Error("el tutorial debía seguir pendiente al releer la sesión")
	}
	if r := alumno.pedir(http.MethodPost, "/api/tutorial/completar", nil); r.estado != http.StatusNoContent {
		t.Fatalf("completar el tutorial dio %d", r.estado)
	}
	if releida := alumno.ok(http.MethodGet, "/api/sesiones/"+primera["id"].(string), nil); releida["tutorial_pendiente"] != false {
		t.Error("tras omitirlo, el tutorial no debía volver a salir")
	}
	var guardado bool
	base.Valor(t, []any{&guardado}, `SELECT tutorial_completado FROM estudiante WHERE id::text = $1`, alumno.estudiante)
	if !guardado {
		t.Error("el tutorial debía quedar guardado en el estudiante")
	}

	// Reiniciar este perfil lo vuelve a activar: la nueva primera misión lo muestra otra vez.
	if r := alumno.pedir(http.MethodPost, "/api/demo/reiniciar", nil); r.estado != http.StatusNoContent {
		t.Fatalf("reiniciar el perfil dio %d", r.estado)
	}
	otra := alumno.ok(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": misionA})
	if otra["tutorial_pendiente"] != true {
		t.Error("tras «Reiniciar este perfil» el tutorial debía volver a mostrarse")
	}

	// Un alumno que ya inició una misión no ve el tutorial en la segunda, aunque no lo haya omitido.
	segundo := app.conEstudiante()
	segundo.ok(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": misionA})
	if s := segundo.ok(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": misionB}); s["tutorial_pendiente"] != false {
		t.Error("el tutorial solo corresponde a la primera misión del alumno")
	}
}
