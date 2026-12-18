// Paquete motor · elección de variante y dificultad inicial.
//
// Capa: dominio puro.
// Responsabilidad: ELEGIR-VARIANTE del pseudocódigo y la regla de «valores iniciales» que
// convierte la dificultad del médico en d.
package motor

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// ErrSinCandidatas indica que se pidió elegir entre cero variantes.
//
// Propio de Go: los errores son valores normales. Declararlo como variable permite que quien
// llama pregunte `errors.Is(err, motor.ErrSinCandidatas)`. En Java sería una excepción propia.
var ErrSinCandidatas = errors.New("no hay variantes permitidas entre las que elegir")

// NivelVariante son los datos de una variante que el motor necesita: d[v], n[v] y k[v].
type NivelVariante struct {
	// Dificultad es d[v].
	Dificultad float64
	// Respuestas es n[v]: respuestas de todos los alumnos a esta variante.
	Respuestas int
	// Opciones es k[v]: opciones reales de su pregunta.
	Opciones int
}

// Candidata es una variante permitida en una posición, lista para evaluarse.
type Candidata struct {
	// ID identifica la variante (el uuid de la tabla variante).
	ID string
	// Nivel son sus datos para el motor.
	Nivel NivelVariante
}

// CandidataEvaluada es una candidata con la P que el motor le calculó.
// Es la «P de cada candidata» que el pseudocódigo manda registrar.
type CandidataEvaluada struct {
	ID           string
	Probabilidad float64
	Distancia    float64
}

// EleccionDeVariante es el resultado de ELEGIR-VARIANTE.
type EleccionDeVariante struct {
	// Elegida es la candidata más cercana a la meta («mejor»).
	Elegida CandidataEvaluada
	// Evaluadas son todas las candidatas con su P, en el orden recibido, para dejar registro.
	Evaluadas []CandidataEvaluada
}

// ElegirVariante implementa ELEGIR-VARIANTE(s, pos) del pseudocódigo: de las variantes
// permitidas en una posición, devuelve la que deja la probabilidad de acierto más cerca de
// la meta.
//
//	for each variante v in PERMITIDAS(pos) do
//	    P ← PROBABILIDAD(θ[s, c], d[v], k[v])
//	    if |P − META| < dist then mejor ← v; dist ← |P − META|
//
// Parámetros:
//   - theta: θ[s, c], el nivel del alumno en la competencia de la pregunta de esa posición.
//   - permitidas: las variantes de POSICION_VARIANTE para esa posición.
//
// Devuelve la elegida y la P de todas las candidatas.
// Errores: ErrSinCandidatas si la lista está vacía.
// Existe para decidir, ANTES de empezar la misión, qué versión de cada pregunta verá el
// alumno. Leer las candidatas y registrar la decisión es tarea de MotorService.
//
// Empates: la comparación es «<» estricta, igual que en el pseudocódigo, así que en un empate
// gana la que venga primero en la lista. Quien llama decide ese orden (ver D-13).
func ElegirVariante(theta float64, permitidas []Candidata) (EleccionDeVariante, error) {
	if len(permitidas) == 0 {
		return EleccionDeVariante{}, ErrSinCandidatas
	}

	eleccion := EleccionDeVariante{Evaluadas: make([]CandidataEvaluada, 0, len(permitidas))}
	menorDistancia := math.Inf(1) // «dist, initially ∞»

	for _, candidata := range permitidas {
		probabilidad := Probabilidad(theta, candidata.Nivel.Dificultad, candidata.Nivel.Opciones)
		evaluada := CandidataEvaluada{
			ID:           candidata.ID,
			Probabilidad: probabilidad,
			Distancia:    DistanciaALaMeta(probabilidad),
		}
		eleccion.Evaluadas = append(eleccion.Evaluadas, evaluada)

		if evaluada.Distancia < menorDistancia {
			eleccion.Elegida = evaluada
			menorDistancia = evaluada.Distancia
		}
	}
	return eleccion, nil
}

// DificultadInicial implementa los «valores iniciales» del pseudocódigo para d:
//
//	d = dificultad del médico (baja −1, media 0, alta +1),
//	la variante guiada empieza en d − 0.5
//
// Parámetros:
//   - dificultadEditorial: «Básica», «Intermedia» o «Avanzada», como viene en el banco.
//   - esGuiada: true si la variante es la guiada.
//
// Devuelve el d con el que la variante entra al motor.
// Errores: una dificultad editorial que no es ninguna de las tres.
// Existe para que el importador calcule variante.dificultad_motor al crear la variante.
// Después el motor la recalibra sola con cada respuesta (ACTUALIZAR).
func DificultadInicial(dificultadEditorial string, esGuiada bool) (float64, error) {
	var dificultad float64
	switch dificultadEditorial {
	case DificultadEditorialBasica:
		dificultad = DificultadBaja
	case DificultadEditorialIntermedia:
		dificultad = DificultadMedia
	case DificultadEditorialAvanzada:
		dificultad = DificultadAlta
	default:
		return 0, fmt.Errorf("dificultad editorial desconocida: %q (se espera %s, %s o %s)",
			dificultadEditorial, DificultadEditorialBasica, DificultadEditorialIntermedia, DificultadEditorialAvanzada)
	}
	if esGuiada {
		dificultad -= AjusteGuiada
	}
	return dificultad, nil
}

// EsVarianteGuiada dice si el nombre de una variante corresponde a la guiada.
//
// Parámetro: nombre, tal como viene en el banco («Guiada», «Estándar»...).
// Devuelve true si es la guiada, sin distinguir mayúsculas ni espacios sobrantes.
// Existe para que la regla «la guiada empieza en d − 0.5» dependa de un solo sitio.
func EsVarianteGuiada(nombre string) bool {
	return strings.EqualFold(strings.TrimSpace(nombre), NombreVarianteGuiada)
}
