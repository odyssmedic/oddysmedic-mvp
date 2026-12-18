// Paquete motor · la regla 0: diagnóstico de inicio.
//
// Capa: dominio puro (sin base de datos ni HTTP).
// Responsabilidad: las primeras misiones de un alumno NUEVO sirven, de forma discreta, para
// conocer su nivel: el motor ya calibra θ con cada respuesta, y esta regla le da más material
// con qué calibrar. Mientras el alumno tenga pocas misiones completadas, en lugar de la regla 1
// (refuerzo) y la regla 2 (META) se recomienda lo que MÁS información da:
//
//  1. las misiones que miden más competencias SIN evidencia (n = 0) para ese alumno; y
//  2. a igual cobertura, la misión cuya probabilidad de acierto queda más cerca de 0,5, que es
//     donde una respuesta informa más sobre el nivel (ni demasiado fácil ni demasiado difícil).
//
// No es parte del pseudocódigo original (docs/motor_elo_pseudocodigo.pdf): se documenta como
// decisión D-44.
package motor

import "math"

// ProbabilidadDeMaximaInformacion es la P de acierto a la que una respuesta aporta más: con 0,5
// el resultado es lo más incierto posible. A diferencia de META (0,75), que busca un reto
// alcanzable, el diagnóstico busca informar.
const ProbabilidadDeMaximaInformacion = 0.5

// RecomendacionDeDiagnostico es el resultado de la regla 0.
type RecomendacionDeDiagnostico struct {
	// MisionID es la misión sugerida.
	MisionID string
	// CompetenciasNuevas es cuántas competencias distintas de la misión no tienen evidencia (n = 0).
	CompetenciasNuevas int
	// Distancia es el promedio, sobre las posiciones, de la distancia mínima de P a 0,5.
	Distancia float64
	// Probabilidad es el promedio de las P que dieron esas distancias mínimas.
	Probabilidad float64
}

// RecomendarDiagnostico implementa la regla 0.
//
// Parámetros:
//   - niveles: θ[s, c] del alumno por competencia (las que no estén valen ThetaInicial).
//   - evidencia: n[s, c], cuántas respuestas lleva el alumno en cada competencia. Una competencia
//     que no esté en el mapa vale 0 (sin evidencia).
//   - misiones: las habilitadas y permitidas, en el orden de desempate.
//
// Devuelve la misión que cubre más competencias sin evidencia y, a igualdad, la de P más cercana a
// 0,5; si aún empatan, la primera de la lista (orden estable).
// Errores: ErrSinMisiones si ninguna misión se puede evaluar (K23: no se improvisa).
func RecomendarDiagnostico(niveles map[string]float64, evidencia map[string]int, misiones []MisionCandidata) (RecomendacionDeDiagnostico, error) {
	mejor := RecomendacionDeDiagnostico{}
	hay := false
	for _, mision := range misiones {
		distancia, probabilidad, evaluable := distanciaAlMaximoDeInformacion(niveles, mision)
		if !evaluable {
			continue
		}
		candidata := RecomendacionDeDiagnostico{
			MisionID:           mision.ID,
			CompetenciasNuevas: competenciasSinEvidencia(evidencia, mision),
			Distancia:          distancia,
			Probabilidad:       probabilidad,
		}
		if !hay || esMejorParaDiagnosticar(candidata, mejor) {
			mejor, hay = candidata, true
		}
	}
	if !hay {
		return RecomendacionDeDiagnostico{}, ErrSinMisiones
	}
	return mejor, nil
}

// esMejorParaDiagnosticar compara dos candidatas: más competencias nuevas, y a igualdad, menor
// distancia a 0,5. En un empate total NO desplaza a la anterior (gana la primera).
func esMejorParaDiagnosticar(candidata, actual RecomendacionDeDiagnostico) bool {
	if candidata.CompetenciasNuevas != actual.CompetenciasNuevas {
		return candidata.CompetenciasNuevas > actual.CompetenciasNuevas
	}
	return candidata.Distancia < actual.Distancia
}

// competenciasSinEvidencia cuenta las competencias DISTINTAS de la misión en las que el alumno
// todavía no tiene ninguna respuesta (n = 0). Una posición sin competencia no cuenta.
func competenciasSinEvidencia(evidencia map[string]int, mision MisionCandidata) int {
	nuevas := map[string]bool{}
	for _, posicion := range mision.Posiciones {
		if posicion.CompetenciaCodigo != "" && evidencia[posicion.CompetenciaCodigo] == 0 {
			nuevas[posicion.CompetenciaCodigo] = true
		}
	}
	return len(nuevas)
}

// distanciaAlMaximoDeInformacion es el equivalente de distanciaPromedio para la regla 0: el
// promedio, sobre las posiciones, de la distancia mínima |P − 0,5| entre las variantes
// permitidas, y el promedio de las P que la consiguen.
//
// Devuelve la distancia, la probabilidad y si la misión se pudo evaluar (no lo es si no tiene
// posiciones o alguna no tiene variantes: no se podría jugar).
func distanciaAlMaximoDeInformacion(niveles map[string]float64, mision MisionCandidata) (distancia, probabilidad float64, evaluable bool) {
	if len(mision.Posiciones) == 0 {
		return 0, 0, false
	}
	for _, posicion := range mision.Posiciones {
		if len(posicion.Variantes) == 0 {
			return 0, 0, false
		}
		theta := nivelDe(niveles, posicion.CompetenciaCodigo)
		minima, p := math.Inf(1), 0.0
		for _, variante := range posicion.Variantes {
			candidata := Probabilidad(theta, variante.Dificultad, variante.Opciones)
			if d := math.Abs(candidata - ProbabilidadDeMaximaInformacion); d < minima {
				minima, p = d, candidata
			}
		}
		distancia += minima
		probabilidad += p
	}
	n := float64(len(mision.Posiciones))
	return distancia / n, probabilidad / n, true
}
