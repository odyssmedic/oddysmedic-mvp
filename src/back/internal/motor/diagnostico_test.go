package motor

import (
	"errors"
	"testing"
)

// variantesDePrueba arma una posición con una sola variante de la dificultad y las opciones dadas.
func posicionDePrueba(competencia string, dificultad float64) PosicionCandidata {
	return PosicionCandidata{CompetenciaCodigo: competencia, Variantes: []NivelVariante{{Dificultad: dificultad, Opciones: 4}}}
}

// TestRecomendarDiagnostico: tabla de casos de la regla 0. Todas usan θ = 0 (alumno nuevo), así que
// P = 1/k + (1 − 1/k)·σ(0 − d) con k = 4: d = 0 → 0,625; d = 1 → 0,25 + 0,75·0,2689 = 0,4517;
// d = −1 → 0,25 + 0,75·0,7311 = 0,7983. La distancia a 0,5 de cada una es 0,125, 0,0483 y 0,2983.
func TestRecomendarDiagnostico(t *testing.T) {
	casos := []struct {
		nombre    string
		evidencia map[string]int
		misiones  []MisionCandidata
		esperada  string
		nuevas    int
	}{
		{
			nombre:    "gana la que cubre más competencias sin evidencia, aunque su P quede más lejos de 0,5",
			evidencia: map[string]int{},
			misiones: []MisionCandidata{
				{ID: "una-competencia-cercana", Posiciones: []PosicionCandidata{posicionDePrueba("COM-1", 1)}},
				{ID: "dos-competencias", Posiciones: []PosicionCandidata{posicionDePrueba("COM-1", -1), posicionDePrueba("COM-2", -1)}},
			},
			esperada: "dos-competencias", nuevas: 2,
		},
		{
			nombre:    "una competencia con evidencia no cuenta como nueva",
			evidencia: map[string]int{"COM-1": 3},
			misiones: []MisionCandidata{
				{ID: "solo-conocida", Posiciones: []PosicionCandidata{posicionDePrueba("COM-1", 1)}},
				{ID: "con-una-nueva", Posiciones: []PosicionCandidata{posicionDePrueba("COM-1", 0), posicionDePrueba("COM-2", 0)}},
			},
			esperada: "con-una-nueva", nuevas: 1,
		},
		{
			nombre:    "a igual cobertura gana la de P más cercana a 0,5 (d = 1 → P 0,452 contra d = 0 → 0,625)",
			evidencia: map[string]int{},
			misiones: []MisionCandidata{
				{ID: "p-0-625", Posiciones: []PosicionCandidata{posicionDePrueba("COM-1", 0)}},
				{ID: "p-0-452", Posiciones: []PosicionCandidata{posicionDePrueba("COM-1", 1)}},
			},
			esperada: "p-0-452", nuevas: 1,
		},
		{
			nombre:    "un empate total lo gana la primera de la lista (orden estable)",
			evidencia: map[string]int{},
			misiones: []MisionCandidata{
				{ID: "primera", Posiciones: []PosicionCandidata{posicionDePrueba("COM-1", 0)}},
				{ID: "segunda", Posiciones: []PosicionCandidata{posicionDePrueba("COM-1", 0)}},
			},
			esperada: "primera", nuevas: 1,
		},
		{
			nombre:    "una misión sin variantes en una posición no se puede evaluar y se salta",
			evidencia: map[string]int{},
			misiones: []MisionCandidata{
				{ID: "rota", Posiciones: []PosicionCandidata{{CompetenciaCodigo: "COM-1"}}},
				{ID: "buena", Posiciones: []PosicionCandidata{posicionDePrueba("COM-1", 0)}},
			},
			esperada: "buena", nuevas: 1,
		},
		{
			nombre:    "si todas las competencias ya tienen evidencia, decide solo la cercanía a 0,5",
			evidencia: map[string]int{"COM-1": 2, "COM-2": 2},
			misiones: []MisionCandidata{
				{ID: "lejos", Posiciones: []PosicionCandidata{posicionDePrueba("COM-1", -1)}},
				{ID: "cerca", Posiciones: []PosicionCandidata{posicionDePrueba("COM-2", 1)}},
			},
			esperada: "cerca", nuevas: 0,
		},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			obtenida, err := RecomendarDiagnostico(map[string]float64{}, caso.evidencia, caso.misiones)
			if err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
			if obtenida.MisionID != caso.esperada || obtenida.CompetenciasNuevas != caso.nuevas {
				t.Errorf("recomendó %q (%d competencias nuevas); se esperaba %q (%d)",
					obtenida.MisionID, obtenida.CompetenciasNuevas, caso.esperada, caso.nuevas)
			}
		})
	}
}

// TestRecomendarDiagnostico_SinMisionesEvaluables: sin nada que evaluar devuelve ErrSinMisiones
// (regla K23: se informa de la falta de contenido, no se inventa nada).
func TestRecomendarDiagnostico_SinMisionesEvaluables(t *testing.T) {
	_, err := RecomendarDiagnostico(nil, nil, []MisionCandidata{{ID: "sin-posiciones"}})
	if !errors.Is(err, ErrSinMisiones) {
		t.Errorf("error = %v; se esperaba ErrSinMisiones", err)
	}
}
