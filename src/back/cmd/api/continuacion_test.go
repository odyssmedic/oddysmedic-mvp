package main

import (
	"fmt"
	"net/http"
	"testing"

	"oddysmedic/internal/model"
	"oddysmedic/internal/pruebas"
)

// continuacionesVisibles son las misiones visibles que CONTINÚAN una historia: antes hay otra
// misión del mismo caso (MIS-0020 continúa a MIS-0010; MIS-0021, a MIS-0015). Las demás
// continuaciones del banco (MIS-0002, 0008, 0009, 0023, 0026, 0028) no son adaptables y están ocultas.
var continuacionesVisibles = map[string]string{
	"MIS-0020": "MIS-0010", // Óscar: «Vigilar la corrección…» continúa «Confusión y sed en un adulto mayor»
	"MIS-0021": "MIS-0015", // Valeria: «Secuenciar tratamiento…» continúa «Fiebre y deterioro general»
}

// misionesPorCodigo indexa la lista de explorar por código de misión.
func misionesPorCodigo(lista map[string]any) map[string]map[string]any {
	indice := map[string]map[string]any{}
	for _, elemento := range lista["misiones"].([]any) {
		mision := elemento.(map[string]any)
		indice[mision["codigo"].(string)] = mision
	}
	return indice
}

// TestContinuacion_ExplorarAvisaYNoBloquea: en explorar, las misiones que continúan una historia
// traen `continuacion` con la misión anterior y si ya se completó; las demás no. Siguen siendo
// visibles y se pueden empezar aunque no se haya jugado la anterior.
func TestContinuacion_ExplorarAvisaYNoBloquea(t *testing.T) {
	base := pruebas.NuevaBase(t)
	cargarBancoReal(t, base)
	alumno := aplicacionSoloAdaptables(t, base).conEstudiante()

	antes := misionesPorCodigo(alumno.ok(http.MethodGet, "/api/territorios/TER-ENDO/misiones", nil))
	for continua, anterior := range continuacionesVisibles {
		mision, esta := antes[continua]
		if !esta {
			t.Fatalf("%s debía estar visible en explorar", continua)
		}
		cont, hay := mision["continuacion"].(map[string]any)
		if !hay {
			t.Fatalf("%s debía traer `continuacion`", continua)
		}
		if cont["anterior_completada"] != false {
			t.Errorf("%s: anterior_completada debía ser false al inicio", continua)
		}
		if titulo := antes[anterior]["titulo_publico"]; cont["anterior_titulo"] != titulo || cont["anterior_id"] != antes[anterior]["id"] {
			t.Errorf("%s: la misión anterior sugerida es %v; se esperaba %s «%v»", continua, cont["anterior_titulo"], anterior, titulo)
		}
		// No se impide el ingreso: se puede iniciar sin haber jugado la anterior.
		if r := alumno.pedir(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": mision["id"]}); r.estado != http.StatusCreated {
			t.Errorf("iniciar la continuación %s dio %d; no debe bloquearse", continua, r.estado)
		}
	}
	for codigo, mision := range antes {
		if _, esContinuacion := continuacionesVisibles[codigo]; !esContinuacion {
			if _, hay := mision["continuacion"]; hay {
				t.Errorf("%s no continúa ninguna historia y trae `continuacion`", codigo)
			}
		}
	}

	// Al completar la anterior, la continuación lo refleja.
	for continua, anterior := range continuacionesVisibles {
		jugarMisionCompleta(t, base, alumno, antes[anterior]["id"].(string))
		despues := misionesPorCodigo(alumno.ok(http.MethodGet, "/api/territorios/TER-ENDO/misiones", nil))
		if despues[continua]["continuacion"].(map[string]any)["anterior_completada"] != true {
			t.Errorf("%s: tras completar %s, anterior_completada debía ser true", continua, anterior)
		}
	}
}

// jugarMisionCompleta responde todas las paradas de una misión (la primera opción) y la deja terminada.
func jugarMisionCompleta(t *testing.T, base *pruebas.Base, alumno *cliente, misionID string) string {
	t.Helper()
	sesion := alumno.ok(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": misionID})
	sesionID := sesion["id"].(string)
	for orden := 1; orden <= len(sesion["paradas"].([]any)); orden++ {
		alumno.ok(http.MethodGet, fmt.Sprintf("/api/sesiones/%s/paradas/%d", sesionID, orden), nil)
		alumno.ok(http.MethodPost, "/api/sesiones/"+sesionID+"/intentos", map[string]any{
			"orden": orden, "tipo_respuesta": model.RespuestaOpcion, "opcion_id": opcionPorEstado(t, base, sesionID, orden, true),
		})
	}
	return sesionID
}

// TestContinuacion_ElMotorNuncaEmpiezaUnaHistoriaPorLaMitad: con la política de misiones
// adaptables, el motor NUNCA recomienda una continuación a quien no completó una misión anterior
// de esa historia, sea cual sea la regla que decide (refuerzo o META). Se juegan rondas con un
// alumno que falla todo (regla 1) y otro que acierta todo (regla 2), y se comprueba cada
// recomendación; la primera de un alumno nuevo tampoco es una continuación.
func TestContinuacion_ElMotorNuncaEmpiezaUnaHistoriaPorLaMitad(t *testing.T) {
	base := pruebas.NuevaBase(t)
	cargarBancoReal(t, base)
	app := aplicacionSoloAdaptables(t, base)

	for _, acierta := range []bool{false, true} {
		alumno := app.conEstudiante()
		completadas := map[string]bool{}
		for ronda := 1; ronda <= 14; ronda++ {
			siguiente := alumno.ok(http.MethodGet, "/api/siguiente-caso", nil)
			mision := siguiente["mision"].(map[string]any)
			codigo := mision["codigo"].(string)
			donde := fmt.Sprintf("alumno que acierta=%v, ronda %d, regla %v", acierta, ronda, siguiente["regla"])
			if anterior, continua := continuacionesVisibles[codigo]; continua && !completadas[anterior] {
				t.Fatalf("%s: el motor recomendó la continuación %s sin haber completado %s", donde, codigo, anterior)
			}
			jugarYMarcar(t, base, alumno, mision["id"].(string), acierta)
			completadas[codigo] = true
		}
	}
}

// jugarYMarcar juega una misión completa acertando o fallando todo.
func jugarYMarcar(t *testing.T, base *pruebas.Base, alumno *cliente, misionID string, acierta bool) {
	t.Helper()
	sesion := alumno.ok(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": misionID})
	sesionID := sesion["id"].(string)
	for orden := 1; orden <= len(sesion["paradas"].([]any)); orden++ {
		alumno.ok(http.MethodGet, fmt.Sprintf("/api/sesiones/%s/paradas/%d", sesionID, orden), nil)
		alumno.ok(http.MethodPost, "/api/sesiones/"+sesionID+"/intentos", map[string]any{
			"orden": orden, "tipo_respuesta": model.RespuestaOpcion, "opcion_id": opcionPorEstado(t, base, sesionID, orden, acierta),
		})
	}
}
