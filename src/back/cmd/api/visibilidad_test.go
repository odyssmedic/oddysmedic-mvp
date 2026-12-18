package main

import (
	"fmt"
	"net/http"
	"testing"

	"oddysmedic/internal/config"
	"oddysmedic/internal/model"
	"oddysmedic/internal/pruebas"
)

// misionesOcultasEsperadas son las misiones del banco actual que NO tienen ninguna casilla con
// 2 o más variantes (decisión de la Tarea 2): con «solo misiones adaptables» no se ofrecen.
var misionesOcultasEsperadas = []string{"MIS-0002", "MIS-0007", "MIS-0008", "MIS-0009", "MIS-0023", "MIS-0026", "MIS-0028"}

// aplicacionSoloAdaptables arma la API con la política «solo misiones adaptables» activada.
func aplicacionSoloAdaptables(t *testing.T, base *pruebas.Base) *cliente {
	t.Helper()
	cfg := config.Config{
		Entorno: config.EntornoDemo, BytesMaximosExcel: 20 << 20,
		OrigenesCORS: []string{"http://localhost:5173"}, SoloMisionesAdaptables: true,
	}
	return &cliente{t: t, aplicacion: construirAplicacion(cfg, base.BD)}
}

// TestVisibilidad_SoloMisionesAdaptables: con el banco real y la política activada,
//   - las misiones visibles son exactamente las 27 que tienen alguna casilla con 2+ variantes
//     (la lista de ocultas se compara contra una consulta independiente a la base);
//   - explorar, la ficha, iniciar una sesión y el progreso («N de M») tratan igual a las ocultas;
//   - las misiones ocultas siguen cargadas en la base.
func TestVisibilidad_SoloMisionesAdaptables(t *testing.T) {
	base := pruebas.NuevaBase(t)
	cargarBancoReal(t, base)
	alumno := aplicacionSoloAdaptables(t, base).conEstudiante()

	// La verdad, calculada aparte: misiones sin ninguna casilla con 2+ variantes.
	ocultas := map[string]string{} // codigo → id
	filas := base.Mapa(t, `
		SELECT m.codigo, m.id::text FROM mision m
		 WHERE NOT EXISTS (SELECT 1 FROM posicion_variante pv JOIN posicion p ON p.id = pv.posicion_id
		                    WHERE p.mision_id = m.id GROUP BY pv.posicion_id HAVING count(*) >= 2)`)
	for codigo, id := range filas {
		ocultas[codigo] = id
	}
	if len(ocultas) != len(misionesOcultasEsperadas) {
		t.Fatalf("el banco tiene %d misiones sin casilla adaptable y se esperaban %d: %v", len(ocultas), len(misionesOcultasEsperadas), ocultas)
	}
	for _, codigo := range misionesOcultasEsperadas {
		if _, esta := ocultas[codigo]; !esta {
			t.Errorf("%s debía ser una misión sin casilla adaptable", codigo)
		}
	}

	// Explorar: 27 misiones y ninguna oculta.
	lista := alumno.ok(http.MethodGet, "/api/territorios/TER-ENDO/misiones", nil)["misiones"].([]any)
	if len(lista) != 27 {
		t.Fatalf("explorar lista %d misiones; se esperaban 27", len(lista))
	}
	for _, elemento := range lista {
		codigo := elemento.(map[string]any)["codigo"].(string)
		if _, oculta := ocultas[codigo]; oculta {
			t.Errorf("explorar ofrece la misión oculta %s", codigo)
		}
	}

	// Los totales («N de M») y los conteos del mapa coinciden con la lista.
	avance := alumno.ok(http.MethodGet, "/api/progreso", nil)["avance"].([]any)[0].(map[string]any)
	if avance["total"] != float64(27) {
		t.Errorf("el avance del territorio dice %v misiones; se esperaban 27", avance["total"])
	}
	territorios := alumno.ok(http.MethodGet, "/api/mundos/MUN-MI/territorios", nil)["territorios"].([]any)
	for _, elemento := range territorios {
		territorio := elemento.(map[string]any)
		if territorio["codigo"] == "TER-ENDO" && territorio["misiones"] != float64(27) {
			t.Errorf("el mapa de territorios cuenta %v misiones en Endocrinología; se esperaban 27", territorio["misiones"])
		}
	}

	// Una misión oculta no tiene ficha ni se puede empezar, aunque se conozca su id…
	for codigo, id := range ocultas {
		if r := alumno.pedir(http.MethodGet, "/api/misiones/"+id, nil); r.estado != http.StatusNotFound {
			t.Errorf("la ficha de %s dio %d; se esperaba 404", codigo, r.estado)
		}
		if r := alumno.pedir(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": id}); r.estado != http.StatusNotFound {
			t.Errorf("iniciar %s dio %d; se esperaba 404", codigo, r.estado)
		}
	}
	// …pero siguen cargadas en la base.
	var cargadas int
	base.Valor(t, []any{&cargadas}, `SELECT count(*) FROM mision`)
	if cargadas != 34 {
		t.Errorf("la base tiene %d misiones; las ocultas deben seguir cargadas (34)", cargadas)
	}
}

// TestVisibilidad_ElMotorNuncaRecomiendaUnaMisionOculta: con la política activada se juegan
// muchas rondas de «pide la recomendación, juégala» con dos alumnos opuestos (uno que falla todo,
// que dispara la regla 1 de refuerzo, y otro que acierta todo, que sigue la regla 2 de la meta) y
// NINGUNA recomendación apunta a una misión oculta.
func TestVisibilidad_ElMotorNuncaRecomiendaUnaMisionOculta(t *testing.T) {
	base := pruebas.NuevaBase(t)
	cargarBancoReal(t, base)
	app := aplicacionSoloAdaptables(t, base)

	oculta := map[string]bool{}
	for _, codigo := range misionesOcultasEsperadas {
		oculta[codigo] = true
	}
	const rondas = 12
	reglasVistas := map[string]bool{}

	for _, acierta := range []bool{false, true} {
		alumno := app.conEstudiante()
		for ronda := 1; ronda <= rondas; ronda++ {
			siguiente := alumno.ok(http.MethodGet, "/api/siguiente-caso", nil)
			mision := siguiente["mision"].(map[string]any)
			donde := fmt.Sprintf("alumno que acierta=%v, ronda %d", acierta, ronda)
			if oculta[mision["codigo"].(string)] {
				t.Fatalf("%s: el motor recomendó la misión oculta %s (regla %v)", donde, mision["codigo"], siguiente["regla"])
			}
			reglasVistas[siguiente["regla"].(string)] = true

			sesion := alumno.ok(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": mision["id"]})
			sesionID := sesion["id"].(string)
			for orden := 1; orden <= len(sesion["paradas"].([]any)); orden++ {
				alumno.ok(http.MethodGet, fmt.Sprintf("/api/sesiones/%s/paradas/%d", sesionID, orden), nil)
				alumno.ok(http.MethodPost, "/api/sesiones/"+sesionID+"/intentos", map[string]any{
					"orden": orden, "tipo_respuesta": model.RespuestaOpcion,
					"opcion_id": opcionPorEstado(t, base, sesionID, orden, acierta),
				})
			}
		}
	}
	// La prueba solo vale si se ejercitaron las dos reglas del motor.
	for _, regla := range []string{"error_repetido", "cercana_a_tu_nivel"} {
		if !reglasVistas[regla] {
			t.Errorf("la prueba no ejercitó la regla %s (reglas vistas: %v)", regla, reglasVistas)
		}
	}
}
