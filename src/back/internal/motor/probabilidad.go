// Paquete motor · probabilidad y paso.
//
// Capa: dominio puro.
// Responsabilidad: las dos fórmulas base del motor, PROBABILIDAD y PASO. Todas las demás
// funciones del motor se construyen sobre estas dos.
package motor

import "math"

// Sigmoide es la curva en «S» que convierte cualquier número en uno entre 0 y 1.
//
//	σ(x) = 1 / (1 + e^(−x))
//
// Parámetro: x, normalmente la diferencia entre el nivel del alumno y la dificultad (θ − d).
// Devuelve un valor entre 0 y 1: 0,5 cuando x = 0, cerca de 1 si x es grande y positivo,
// cerca de 0 si es grande y negativo.
// No da errores.
// Existe porque la usan PROBABILIDAD (con θ − d) y ESTADO (con θ sola).
func Sigmoide(x float64) float64 {
	return 1 / (1 + math.Exp(-x))
}

// Probabilidad implementa PROBABILIDAD(θ, d, k) del pseudocódigo: la probabilidad de que el
// alumno acierte.
//
//	P = 1/k + (1 − 1/k) · σ(θ − d)        «azar + sigmoide»
//
// La primera parte (1/k) es lo que acertaría respondiendo al azar entre k opciones. La
// segunda reparte el resto según cuánto supera el alumno a la dificultad.
//
// Parámetros:
//   - theta: θ, nivel del alumno en la competencia de la pregunta.
//   - dificultad: d, dificultad de la variante.
//   - opciones: k, número de opciones reales de la pregunta («No sé» no cuenta).
//
// Devuelve la probabilidad, entre 1/k y 1.
// No da errores. Si opciones es menor que 1 se calcula «sin azar» (solo la sigmoide), que es
// justo lo que usa ESTADO; el importador garantiza que toda pregunta real tiene 2 o más.
// Existe porque es la predicción del motor: se usa para elegir variante, para recomendar
// misión y para medir la sorpresa al actualizar.
func Probabilidad(theta, dificultad float64, opciones int) float64 {
	azar := 0.0
	if opciones >= 1 {
		azar = 1 / float64(opciones)
	}
	return azar + (1-azar)*Sigmoide(theta-dificultad)
}

// Paso implementa PASO(n) del pseudocódigo: cuánto debe moverse el número.
//
//	PASO(n) = a / (1 + b · n)             «grande al inicio, pequeño con muchos datos»
//
// Parámetro: respuestas, n: las acumuladas del alumno en la competencia, o de la variante.
// Devuelve el tamaño del paso: 1 con cero respuestas, 0,5 con veinte.
// No da errores. Un n negativo no tiene sentido y se trata como cero.
// Existe para que las primeras respuestas muevan mucho la estimación (se sabe poco) y las
// siguientes cada vez menos (ya hay evidencia).
func Paso(respuestas int) float64 {
	if respuestas < 0 {
		respuestas = 0
	}
	return A / (1 + B*float64(respuestas))
}

// DistanciaALaMeta dice qué tan lejos queda una probabilidad de la meta del 75 %.
//
//	|P − META|
//
// Parámetro: probabilidad, la P estimada.
// Devuelve la distancia, siempre positiva o cero.
// Existe porque tanto ELEGIR-VARIANTE como RECOMENDAR-MISIÓN minimizan esta misma cantidad.
func DistanciaALaMeta(probabilidad float64) float64 {
	return math.Abs(probabilidad - Meta)
}
