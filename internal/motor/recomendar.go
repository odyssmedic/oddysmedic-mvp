// Paquete motor · recomendación de la siguiente misión.
//
// Capa: dominio puro.
// Responsabilidad: RECOMENDAR-MISIÓN del pseudocódigo: la adaptación ENTRE misiones.
// Dentro de una misión nada cambia; lo que se adapta es cuál viene después.
package motor

import (
	"errors"
	"fmt"
	"math"
)

// ErrSinMisiones indica que no hay ninguna misión entre la que recomendar.
// Regla K23 del banco: sin candidata válida se devuelve «falta de contenido», no se improvisa.
var ErrSinMisiones = errors.New("no hay misiones habilitadas para recomendar")

// ReglaAplicada dice cuál de las dos reglas de RECOMENDAR-MISIÓN produjo la recomendación.
type ReglaAplicada int

const (
	// ReglaErrorRepetido es la regla 1: el alumno repitió un error.
	ReglaErrorRepetido ReglaAplicada = 1
	// ReglaCercanaALaMeta es la regla 2: la misión de dificultad más cercana a la meta.
	ReglaCercanaALaMeta ReglaAplicada = 2
)

// PosicionCandidata es un paso de una misión, visto por el motor.
type PosicionCandidata struct {
	// CompetenciaCodigo es c_pos: la competencia principal de la pregunta de ese paso.
	CompetenciaCodigo string
	// Variantes son las permitidas en ese paso («v entre las permitidas de pos»).
	Variantes []NivelVariante
}

// MisionCandidata es una misión habilitada con sus pasos.
type MisionCandidata struct {
	ID         string
	Posiciones []PosicionCandidata
}

// ErrorCometido es un error probable que el alumno eligió, con cuántas veces lo hizo.
type ErrorCometido struct {
	// Codigo es el código lógico del error (ERR-0003).
	Codigo string
	// Veces es VECES(s, e).
	Veces int
	// CompetenciaCodigo es COMPETENCIA(e): la competencia a reforzar.
	CompetenciaCodigo string
}

// MisionEvaluada es una misión con la distancia que el motor le calculó. Sirve para dejar
// registro de por qué ganó la que ganó.
type MisionEvaluada struct {
	ID string
	// Distancia es D: el promedio, sobre sus posiciones, de la distancia mínima a la meta.
	Distancia float64
	// Probabilidad es el promedio de la P de las variantes que dieron esa distancia mínima.
	Probabilidad float64
}

// Recomendacion es el resultado de RECOMENDAR-MISIÓN.
type Recomendacion struct {
	// MisionID es la misión sugerida («mejor»).
	MisionID string
	// Regla dice si salió de la regla 1 o de la 2.
	Regla ReglaAplicada
	// Motivo es el texto del pseudocódigo: «repitió el error e» o «la más cercana a tu nivel».
	Motivo string
	// Distancia y Probabilidad son las de la misión elegida.
	Distancia    float64
	Probabilidad float64
	// ErrorCodigo y CompetenciaCodigo solo se llenan con la regla 1.
	ErrorCodigo       string
	CompetenciaCodigo string
	// Evaluadas son todas las misiones que se compararon, con su distancia.
	Evaluadas []MisionEvaluada
}

// RecomendarMision implementa RECOMENDAR-MISIÓN(s) del pseudocódigo.
//
//	for each error e in ERRORES-COMETIDOS(s) do                 «regla 1: error repetido»
//	    if VECES(s, e) ≥ 2 then
//	        c ← COMPETENCIA(e)
//	        return (MISIÓN-DE-REFUERZO(c), «repitió el error e»)
//	for each misión m in HABILITADAS() do                       «regla 2: cercana a la meta»
//	    D ← promedio sobre pos de  min_v |PROBABILIDAD(θ[s, c_pos], d[v], k[v]) − META|
//	    if D < dist then mejor ← m; dist ← D
//	return (mejor, «la más cercana a tu nivel»)
//
// Parámetros:
//   - niveles: θ[s, c] del alumno por código de competencia. Una competencia que no esté en
//     el mapa vale ThetaInicial (el alumno aún no respondió nada de ella).
//   - errores: ERRORES-COMETIDOS(s), en el orden en que deben revisarse.
//   - habilitadas: HABILITADAS(), en el orden de desempate.
//
// Devuelve la misión recomendada, la regla que la produjo y el motivo.
// Errores: ErrSinMisiones si ninguna misión habilitada se puede evaluar.
// Existe para decidir qué practica el alumno después, de forma que siempre se pueda explicar.
//
// Qué errores cuentan, en qué orden van y qué misiones están habilitadas lo decide
// MotorService al armar los parámetros (ver docs/DECISIONES.md, D-13). Esta función solo
// hace la cuenta.
func RecomendarMision(niveles map[string]float64, errores []ErrorCometido, habilitadas []MisionCandidata) (Recomendacion, error) {
	evaluadas := evaluarMisiones(niveles, habilitadas, "")
	if len(evaluadas) == 0 {
		return Recomendacion{}, ErrSinMisiones
	}

	// Regla 1: error repetido.
	for _, cometido := range errores {
		if cometido.Veces < VecesParaRefuerzo {
			continue
		}
		refuerzo, hay := misionDeRefuerzo(niveles, habilitadas, cometido.CompetenciaCodigo)
		if !hay {
			// No existe una misión que practique esa competencia: se prueba con el siguiente
			// error y, si ninguno tiene, se cae en la regla 2.
			continue
		}
		return Recomendacion{
			MisionID:          refuerzo.ID,
			Regla:             ReglaErrorRepetido,
			Motivo:            fmt.Sprintf(MotivoErrorRepetido, cometido.Codigo),
			Distancia:         refuerzo.Distancia,
			Probabilidad:      refuerzo.Probabilidad,
			ErrorCodigo:       cometido.Codigo,
			CompetenciaCodigo: cometido.CompetenciaCodigo,
			Evaluadas:         evaluadas,
		}, nil
	}

	// Regla 2: dificultad cercana a la meta.
	mejor := masCercana(evaluadas)
	return Recomendacion{
		MisionID:     mejor.ID,
		Regla:        ReglaCercanaALaMeta,
		Motivo:       MotivoCercanaAlNivel,
		Distancia:    mejor.Distancia,
		Probabilidad: mejor.Probabilidad,
		Evaluadas:    evaluadas,
	}, nil
}

// misionDeRefuerzo implementa MISIÓN-DE-REFUERZO(c): la misión que mejor practica una
// competencia concreta.
//
// Parámetros: niveles del alumno; las misiones habilitadas; competencia, el código de c.
// Devuelve la misión elegida y true; o false si ninguna tiene posiciones de esa competencia.
// Existe porque el banco no marca misiones «de refuerzo»: se elige, entre las que tienen
// alguna posición de c, la de menor distancia a la meta mirando SOLO esas posiciones (D-13).
func misionDeRefuerzo(niveles map[string]float64, habilitadas []MisionCandidata, competencia string) (MisionEvaluada, bool) {
	if competencia == "" {
		return MisionEvaluada{}, false
	}
	evaluadas := evaluarMisiones(niveles, habilitadas, competencia)
	if len(evaluadas) == 0 {
		return MisionEvaluada{}, false
	}
	return masCercana(evaluadas), true
}

// evaluarMisiones calcula la distancia D de cada misión que se pueda evaluar.
//
// Parámetros: niveles del alumno; misiones; soloCompetencia, que si no está vacía limita la
// cuenta a las posiciones de esa competencia.
// Devuelve las misiones evaluables con su D, en el mismo orden en que llegaron.
// Existe para compartir la cuenta entre la regla 1 (filtrada) y la regla 2 (completa).
func evaluarMisiones(niveles map[string]float64, misiones []MisionCandidata, soloCompetencia string) []MisionEvaluada {
	evaluadas := make([]MisionEvaluada, 0, len(misiones))
	for _, mision := range misiones {
		distancia, probabilidad, evaluable := distanciaPromedio(niveles, mision, soloCompetencia)
		if !evaluable {
			continue
		}
		evaluadas = append(evaluadas, MisionEvaluada{ID: mision.ID, Distancia: distancia, Probabilidad: probabilidad})
	}
	return evaluadas
}

// distanciaPromedio es el cuerpo del bucle de la regla 2:
//
//	D ← 0
//	for each posición pos in POSICIONES(m) do
//	    D ← D + min_v |PROBABILIDAD(θ[s, c_pos], d[v], k[v]) − META|
//	D ← D / |POSICIONES(m)|                    «distancia promedio de la misión»
//
// Parámetros: niveles del alumno; mision; soloCompetencia (vacía = todas las posiciones).
// Devuelve D, el promedio de las P que dieron cada mínimo, y si la misión se pudo evaluar.
// No es evaluable si no tiene posiciones que cuenten o si alguna no tiene variantes: una
// misión así no se puede jugar y no debe recomendarse.
func distanciaPromedio(niveles map[string]float64, mision MisionCandidata, soloCompetencia string) (distancia, probabilidad float64, evaluable bool) {
	posicionesContadas := 0
	for _, posicion := range mision.Posiciones {
		if soloCompetencia != "" && posicion.CompetenciaCodigo != soloCompetencia {
			continue
		}
		if len(posicion.Variantes) == 0 {
			return 0, 0, false
		}
		theta := nivelDe(niveles, posicion.CompetenciaCodigo)
		minima, probabilidadDeLaMinima := varianteMasCercana(theta, posicion.Variantes)
		distancia += minima
		probabilidad += probabilidadDeLaMinima
		posicionesContadas++
	}
	if posicionesContadas == 0 {
		return 0, 0, false
	}
	return distancia / float64(posicionesContadas), probabilidad / float64(posicionesContadas), true
}

// varianteMasCercana calcula min_v |PROBABILIDAD(θ, d[v], k[v]) − META| para una posición.
//
// Parámetros: theta del alumno en la competencia de la posición; sus variantes (al menos una).
// Devuelve la distancia mínima y la P de la variante que la consigue.
// Existe porque el motor supone que, llegado el momento, ELEGIR-VARIANTE tomará la mejor
// variante de cada posición; por eso la misión se valora con su mejor versión.
func varianteMasCercana(theta float64, variantes []NivelVariante) (distancia, probabilidad float64) {
	distancia = math.Inf(1)
	for _, variante := range variantes {
		p := Probabilidad(theta, variante.Dificultad, variante.Opciones)
		if d := DistanciaALaMeta(p); d < distancia {
			distancia, probabilidad = d, p
		}
	}
	return distancia, probabilidad
}

// masCercana devuelve la misión de menor distancia. En un empate gana la primera.
//
// Parámetro: evaluadas, con al menos un elemento.
// Existe para aplicar el «if D < dist» del pseudocódigo en un solo sitio.
func masCercana(evaluadas []MisionEvaluada) MisionEvaluada {
	mejor := evaluadas[0]
	for _, candidata := range evaluadas[1:] {
		if candidata.Distancia < mejor.Distancia {
			mejor = candidata
		}
	}
	return mejor
}

// nivelDe devuelve θ[s, c] para una competencia, o el valor inicial si el alumno aún no
// tiene registro de ella.
//
// Parámetros: niveles por código de competencia; competencia, el código buscado.
// Existe porque «θ = 0» es el valor inicial del pseudocódigo para lo que nunca se respondió.
func nivelDe(niveles map[string]float64, competencia string) float64 {
	if theta, existe := niveles[competencia]; existe {
		return theta
	}
	return ThetaInicial
}
